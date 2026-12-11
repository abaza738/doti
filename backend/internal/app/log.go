package app

import (
	"context"
	"net/http"

	"github.com/google/uuid"
	"workledger/internal/dates"
	"workledger/internal/db"
)

func (a *App) inTx(ctx context.Context, fn func(q *db.Queries) error) error {
	tx, err := a.pool.Begin(ctx)
	if err != nil {
		return err
	}
	defer tx.Rollback(ctx)
	if err := fn(a.q.WithTx(tx)); err != nil {
		return err
	}
	return tx.Commit(ctx)
}

// softOp wraps a delete or restore query: 404 when nothing matched, then
// announce the change on the event stream.
func (a *App) softOp(op func(ctx context.Context, id, user uuid.UUID) (int64, error), resources ...string) handlerFunc {
	return func(w http.ResponseWriter, r *http.Request) error {
		id, err := pathID(r, "id")
		if err != nil {
			return err
		}
		n, err := op(r.Context(), id, currentUser(r).ID)
		if err != nil {
			return err
		}
		if n == 0 {
			return errNotFound()
		}
		for _, res := range resources {
			a.publish(r, res, id)
		}
		return noContent(w)
	}
}

func uniqueIDs(ids []uuid.UUID) []uuid.UUID {
	seen := map[uuid.UUID]bool{}
	out := []uuid.UUID{}
	for _, id := range ids {
		if !seen[id] {
			seen[id] = true
			out = append(out, id)
		}
	}
	return out
}

type logInput struct {
	Date      dates.Date  `json:"date"`
	Text      string      `json:"text"`
	Tags      []string    `json:"tags"`
	PersonIDs []uuid.UUID `json:"personIds"`
}

func (in *logInput) validate() error {
	v := validator{}
	v.date("date", in.Date)
	v.required("text", &in.Text, 1000)
	if in.Tags == nil {
		in.Tags = []string{}
	}
	v.tags("tags", &in.Tags)
	in.PersonIDs = uniqueIDs(in.PersonIDs)
	if len(in.PersonIDs) > 20 {
		v.fail("personIds", "Use 20 people or fewer")
	}
	return v.err()
}

func setLogPeople(ctx context.Context, q *db.Queries, entry, user uuid.UUID, people []uuid.UUID) error {
	if err := q.ClearLogEntryPeople(ctx, entry); err != nil {
		return err
	}
	if len(people) == 0 {
		return nil
	}
	n, err := q.AddLogEntryPeople(ctx, db.AddLogEntryPeopleParams{LogEntryID: entry, PersonIds: people, UserID: user})
	if err != nil {
		return err
	}
	if int(n) != len(people) {
		return errField("personIds", "Unknown person")
	}
	return nil
}

func (a *App) listLogEntries(w http.ResponseWriter, r *http.Request) error {
	p, err := parsePage(r)
	if err != nil {
		return err
	}
	from, err := queryDate(r, "from")
	if err != nil {
		return err
	}
	to, err := queryDate(r, "to")
	if err != nil {
		return err
	}
	person, err := queryUUID(r, "person")
	if err != nil {
		return err
	}
	rows, err := a.q.ListLogEntries(r.Context(), db.ListLogEntriesParams{
		UserID: currentUser(r).ID, DateFrom: from, DateTo: to, Tag: queryStr(r, "tag"), PersonID: person,
		Lim: p.Limit, Off: p.Offset,
	})
	if err != nil {
		return err
	}
	return ok(w, paged(p, rows))
}

func (a *App) getLogEntry(w http.ResponseWriter, r *http.Request) error {
	id, err := pathID(r, "id")
	if err != nil {
		return err
	}
	row, err := a.q.GetLogEntry(r.Context(), db.GetLogEntryParams{ID: id, UserID: currentUser(r).ID})
	if err != nil {
		return err
	}
	return ok(w, row)
}

func (a *App) createLogEntry(w http.ResponseWriter, r *http.Request) error {
	var in logInput
	if err := decode(r, &in); err != nil {
		return err
	}
	if err := in.validate(); err != nil {
		return err
	}
	uid := currentUser(r).ID
	var id uuid.UUID
	err := a.inTx(r.Context(), func(q *db.Queries) error {
		var err error
		id, err = q.CreateLogEntry(r.Context(), db.CreateLogEntryParams{UserID: uid, Date: in.Date, Text: in.Text, Tags: in.Tags})
		if err != nil {
			return err
		}
		return setLogPeople(r.Context(), q, id, uid, in.PersonIDs)
	})
	if err != nil {
		return err
	}
	row, err := a.q.GetLogEntry(r.Context(), db.GetLogEntryParams{ID: id, UserID: uid})
	if err != nil {
		return err
	}
	a.publish(r, "log-entries", id)
	return created(w, row)
}

func (a *App) updateLogEntry(w http.ResponseWriter, r *http.Request) error {
	id, err := pathID(r, "id")
	if err != nil {
		return err
	}
	uid := currentUser(r).ID
	cur, err := a.q.GetLogEntry(r.Context(), db.GetLogEntryParams{ID: id, UserID: uid})
	if err != nil {
		return err
	}
	in := logInput{Date: cur.Date, Text: cur.Text, Tags: cur.Tags, PersonIDs: cur.PersonIds}
	if err := decode(r, &in); err != nil {
		return err
	}
	if err := in.validate(); err != nil {
		return err
	}
	err = a.inTx(r.Context(), func(q *db.Queries) error {
		if _, err := q.UpdateLogEntry(r.Context(), db.UpdateLogEntryParams{ID: id, UserID: uid, Date: in.Date, Text: in.Text, Tags: in.Tags}); err != nil {
			return err
		}
		return setLogPeople(r.Context(), q, id, uid, in.PersonIDs)
	})
	if err != nil {
		return err
	}
	row, err := a.q.GetLogEntry(r.Context(), db.GetLogEntryParams{ID: id, UserID: uid})
	if err != nil {
		return err
	}
	a.publish(r, "log-entries", id)
	return ok(w, row)
}

func (a *App) deleteLogEntry(w http.ResponseWriter, r *http.Request) error {
	return a.softOp(func(ctx context.Context, id, u uuid.UUID) (int64, error) {
		return a.q.SoftDeleteLogEntry(ctx, db.SoftDeleteLogEntryParams{ID: id, UserID: u})
	}, "log-entries", "wins")(w, r)
}

func (a *App) restoreLogEntry(w http.ResponseWriter, r *http.Request) error {
	return a.softOp(func(ctx context.Context, id, u uuid.UUID) (int64, error) {
		return a.q.RestoreLogEntry(ctx, db.RestoreLogEntryParams{ID: id, UserID: u})
	}, "log-entries", "wins")(w, r)
}

// winFromLogEntry creates a win with the entry's text, date and tags.
func (a *App) winFromLogEntry(w http.ResponseWriter, r *http.Request) error {
	id, err := pathID(r, "id")
	if err != nil {
		return err
	}
	uid := currentUser(r).ID
	entry, err := a.q.GetLogEntry(r.Context(), db.GetLogEntryParams{ID: id, UserID: uid})
	if err != nil {
		return err
	}
	if entry.WinID != nil {
		return errConflict("This entry is already saved as a win.")
	}
	var extra struct {
		GoalID *uuid.UUID `json:"goalId"`
		Impact *string    `json:"impact"`
	}
	if err := decode(r, &extra); err != nil {
		return err
	}
	return a.createWinFrom(w, r, winInput{
		Text: entry.Text, Date: entry.Date, Tags: entry.Tags, LogEntryID: &id, GoalID: extra.GoalID, Impact: extra.Impact,
	})
}
