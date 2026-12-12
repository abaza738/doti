package app

import (
	"context"
	"net/http"
	"slices"
	"time"

	"github.com/google/uuid"
	"workledger/internal/dates"
	"workledger/internal/db"
)

// An entry is a line about work. Unfinished it is a task and shows on Now;
// done it is part of the log. The same record the whole way.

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

// transitions lists where an entry may go from each status. "Paused" is not a
// status: it is an open entry with time on it.
var transitions = map[string][]string{
	"open":    {"active", "parked", "done", "dropped"},
	"active":  {"open", "parked", "done", "dropped"},
	"parked":  {"open", "active", "parked", "done", "dropped"}, // parked again: a new return date
	"done":    {"open"},
	"dropped": {"open"},
}

func canTransition(from, to string) bool {
	return slices.Contains(transitions[from], to)
}

// clockSkew: how far ahead of the server a client's "at" may be.
const clockSkew = time.Minute

type entryInput struct {
	Date         dates.Date  `json:"date"`
	Text         string      `json:"text"`
	Notes        *string     `json:"notes"`
	Tags         []string    `json:"tags"`
	PersonIDs    []uuid.UUID `json:"personIds"`
	GoalID       *uuid.UUID  `json:"goalId"`
	CommitmentID *uuid.UUID  `json:"commitmentId"`
	EstimateMin  *int32      `json:"estimateMin"`
	Status       string      `json:"status"` // on create only: open, active or done
}

func (in *entryInput) validate() error {
	v := validator{}
	v.date("date", in.Date)
	v.required("text", &in.Text, 1000)
	v.optional("notes", &in.Notes, 5000)
	if in.Tags == nil {
		in.Tags = []string{}
	}
	v.tags("tags", &in.Tags)
	in.PersonIDs = uniqueIDs(in.PersonIDs)
	if len(in.PersonIDs) > 20 {
		v.fail("personIds", "Use 20 people or fewer")
	}
	if in.EstimateMin != nil && (*in.EstimateMin < 1 || *in.EstimateMin > 1440) {
		v.fail("estimateMin", "Must be between 1 and 1440 minutes")
	}
	return v.err()
}

// badLink says which link of an entry that could not be saved is unknown.
func (in *entryInput) badLink() error {
	if in.GoalID != nil {
		return errField("goalId", "Unknown goal")
	}
	if in.CommitmentID != nil {
		return errField("commitmentId", "Unknown commitment")
	}
	return errNotFound()
}

func setEntryPeople(ctx context.Context, q *db.Queries, entry, user uuid.UUID, people []uuid.UUID) error {
	if err := q.ClearEntryPeople(ctx, entry); err != nil {
		return err
	}
	if len(people) == 0 {
		return nil
	}
	n, err := q.AddEntryPeople(ctx, db.AddEntryPeopleParams{EntryID: entry, PersonIds: people, UserID: user})
	if err != nil {
		return err
	}
	if int(n) != len(people) {
		return errField("personIds", "Unknown person")
	}
	return nil
}

// day is the user's local today as [from, to) instants, plus now.
type day struct {
	today    dates.Date
	now      time.Time
	from, to time.Time
}

func (a *App) day(r *http.Request) day {
	t := a.today(r)
	from, to := dayBounds(t, t, userLoc(currentUser(r)))
	return day{today: t, now: a.now(), from: from, to: to}
}

func (a *App) entryRow(r *http.Request, id uuid.UUID) (db.GetEntryRow, error) {
	d := a.day(r)
	return a.q.GetEntry(r.Context(), db.GetEntryParams{Now: d.now, DayFrom: d.from, DayTo: d.to, ID: id, UserID: currentUser(r).ID})
}

// entryList fills in the user and the day, which every list of entries needs.
func (a *App) entryList(r *http.Request, p db.ListEntriesParams) ([]db.ListEntriesRow, error) {
	d := a.day(r)
	p.UserID, p.Now, p.DayFrom, p.DayTo = currentUser(r).ID, d.now, d.from, d.to
	return a.q.ListEntries(r.Context(), p)
}

var statusDone, statusParked = "done", "parked" // for the Status filter, which takes a pointer

func (a *App) listEntries(w http.ResponseWriter, r *http.Request) error {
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
	rows, err := a.entryList(r, db.ListEntriesParams{
		Status: queryStr(r, "status"), DateFrom: from, DateTo: to, Tag: queryStr(r, "tag"), PersonID: person, Lim: p.Limit, Off: p.Offset,
	})
	if err != nil {
		return err
	}
	return ok(w, paged(p, rows))
}

func (a *App) getEntry(w http.ResponseWriter, r *http.Request) error {
	id, err := pathID(r, "id")
	if err != nil {
		return err
	}
	row, err := a.entryRow(r, id)
	if err != nil {
		return err
	}
	return ok(w, row)
}

// createEntry adds an entry for today unless a date says otherwise. It is
// already done unless a status says otherwise; active starts it at once.
func (a *App) createEntry(w http.ResponseWriter, r *http.Request) error {
	d := a.day(r)
	in := entryInput{Date: d.today, Status: "done"}
	if err := decode(r, &in); err != nil {
		return err
	}
	if err := in.validate(); err != nil {
		return err
	}
	v := validator{}
	v.oneOf("status", in.Status, "open", "active", "done")
	if err := v.err(); err != nil {
		return err
	}
	start := in.Status == "active"
	if start {
		in.Status = "open"
	}
	uid := currentUser(r).ID
	var id uuid.UUID
	err := a.inTx(r.Context(), func(q *db.Queries) error {
		var err error
		id, err = q.CreateEntry(r.Context(), db.CreateEntryParams{
			UserID: uid, Date: in.Date, Text: in.Text, Notes: in.Notes, Tags: in.Tags, GoalID: in.GoalID,
			CommitmentID: in.CommitmentID, EstimateMin: in.EstimateMin, Status: in.Status,
		})
		if isNoRows(err) {
			return in.badLink()
		}
		if err != nil {
			return err
		}
		if err := setEntryPeople(r.Context(), q, id, uid, in.PersonIDs); err != nil || !start {
			return err
		}
		return a.startEntry(r.Context(), q, uid, id, d)
	})
	if err != nil {
		return err
	}
	row, err := a.entryRow(r, id)
	if err != nil {
		return err
	}
	a.publish(r, "entries", id)
	if start {
		a.publish(r, "clock", id)
	}
	return created(w, row)
}

// updateEntry edits fields. The status changes only through transitionEntry.
func (a *App) updateEntry(w http.ResponseWriter, r *http.Request) error {
	id, err := pathID(r, "id")
	if err != nil {
		return err
	}
	uid := currentUser(r).ID
	cur, err := a.entryRow(r, id)
	if err != nil {
		return err
	}
	in := entryInput{Date: cur.Date, Text: cur.Text, Notes: cur.Notes, Tags: cur.Tags, PersonIDs: cur.PersonIds,
		GoalID: cur.GoalID, CommitmentID: cur.CommitmentID, EstimateMin: cur.EstimateMin}
	if err := decode(r, &in); err != nil {
		return err
	}
	if err := in.validate(); err != nil {
		return err
	}
	err = a.inTx(r.Context(), func(q *db.Queries) error {
		n, err := q.UpdateEntry(r.Context(), db.UpdateEntryParams{
			Date: in.Date, Text: in.Text, Notes: in.Notes, Tags: in.Tags, GoalID: in.GoalID, CommitmentID: in.CommitmentID,
			EstimateMin: in.EstimateMin, ID: id, UserID: uid,
		})
		if err != nil {
			return err
		}
		if n == 0 {
			return in.badLink()
		}
		return setEntryPeople(r.Context(), q, id, uid, in.PersonIDs)
	})
	if err != nil {
		return err
	}
	row, err := a.entryRow(r, id)
	if err != nil {
		return err
	}
	a.publish(r, "entries", id)
	return ok(w, row)
}

func (a *App) deleteEntry(w http.ResponseWriter, r *http.Request) error {
	return a.softOp(func(ctx context.Context, id, u uuid.UUID) (int64, error) {
		return a.q.SoftDeleteEntry(ctx, db.SoftDeleteEntryParams{Now: a.now(), ID: id, UserID: u})
	}, "entries", "wins", "clock")(w, r)
}

func (a *App) restoreEntry(w http.ResponseWriter, r *http.Request) error {
	return a.softOp(func(ctx context.Context, id, u uuid.UUID) (int64, error) {
		return a.q.RestoreEntry(ctx, db.RestoreEntryParams{ID: id, UserID: u})
	}, "entries", "wins")(w, r)
}

// winFromEntry creates a win with the entry's text, date and tags.
func (a *App) winFromEntry(w http.ResponseWriter, r *http.Request) error {
	id, err := pathID(r, "id")
	if err != nil {
		return err
	}
	entry, err := a.entryRow(r, id)
	if err != nil {
		return err
	}
	if entry.WinID != nil {
		return errConflict("This entry is already saved as a win.")
	}
	if entry.Status != "done" {
		return errConflict("Finish this first, then save it as a win.")
	}
	var extra struct {
		GoalID *uuid.UUID `json:"goalId"`
		Impact *string    `json:"impact"`
	}
	extra.GoalID = entry.GoalID
	if err := decode(r, &extra); err != nil {
		return err
	}
	return a.createWinFrom(w, r, winInput{
		Text: entry.Text, Date: entry.Date, Tags: entry.Tags, EntryID: &id, GoalID: extra.GoalID, Impact: extra.Impact,
	})
}

func (a *App) reorderEntries(w http.ResponseWriter, r *http.Request) error {
	var in struct {
		IDs []uuid.UUID `json:"ids"`
	}
	if err := decode(r, &in); err != nil {
		return err
	}
	in.IDs = uniqueIDs(in.IDs)
	if len(in.IDs) == 0 || len(in.IDs) > 500 {
		return errField("ids", "Give the entry ids in their new order")
	}
	if _, err := a.q.ReorderEntries(r.Context(), db.ReorderEntriesParams{Ids: in.IDs, UserID: currentUser(r).ID}); err != nil {
		return err
	}
	a.publish(r, "entries", in.IDs[0])
	return noContent(w)
}

// checkAt: an end time no earlier than start and not in the future.
func checkAt(field string, at, start, now time.Time) error {
	if at.Before(start) {
		return errField(field, "That is before it started")
	}
	if at.After(now.Add(clockSkew)) {
		return errField(field, "That is in the future")
	}
	return nil
}

// closeOpen ends the user's running session at `at` and sets its entry back
// to open. Nothing running is fine.
func (a *App) closeOpen(ctx context.Context, q *db.Queries, uid uuid.UUID, at time.Time, now time.Time) error {
	s, err := q.GetOpenSession(ctx, uid)
	if isNoRows(err) {
		return nil
	}
	if err != nil {
		return err
	}
	if err := checkAt("at", at, s.StartedAt, now); err != nil {
		return err
	}
	if err := q.EndSession(ctx, db.EndSessionParams{EndedAt: &at, ID: s.ID}); err != nil {
		return err
	}
	return q.PauseActiveEntry(ctx, uid)
}

// startEntry stops whatever runs, opens a session for id and clocks the user in.
// One started from parked or an earlier day joins today.
func (a *App) startEntry(ctx context.Context, q *db.Queries, uid, id uuid.UUID, d day) error {
	if err := a.closeOpen(ctx, q, uid, d.now, d.now); err != nil {
		return err
	}
	if err := q.OpenSession(ctx, db.OpenSessionParams{UserID: uid, EntryID: id, StartedAt: d.now}); err != nil {
		return err
	}
	if err := q.EnsureClockedIn(ctx, db.EnsureClockedInParams{UserID: uid, StartedAt: d.now}); err != nil {
		return err
	}
	return q.SetEntryState(ctx, db.SetEntryStateParams{Status: "active", Date: d.today, ID: id, UserID: uid})
}

type transitionInput struct {
	To        string      `json:"to"`
	At        *time.Time  `json:"at"`
	ParkUntil *dates.Date `json:"parkUntil"`
	Date      *dates.Date `json:"date"` // with open or done: the day it goes on
}

func (a *App) transitionEntry(w http.ResponseWriter, r *http.Request) error {
	id, err := pathID(r, "id")
	if err != nil {
		return err
	}
	var in transitionInput
	if err := decode(r, &in); err != nil {
		return err
	}
	v := validator{}
	v.oneOf("to", in.To, "open", "active", "parked", "done", "dropped")
	if err := v.err(); err != nil {
		return err
	}
	d := a.day(r)
	uid := currentUser(r).ID
	at := d.now
	if in.At != nil {
		if in.At.After(d.now.Add(clockSkew)) {
			return errField("at", "That is in the future")
		}
		if in.At.Before(d.now) {
			at = *in.At
		}
	}
	err = a.inTx(r.Context(), func(q *db.Queries) error {
		cur, err := q.LockEntry(r.Context(), db.LockEntryParams{ID: id, UserID: uid})
		if err != nil {
			return err
		}
		if !canTransition(cur.Status, in.To) {
			return errConflict("Can't move " + cur.Status + " entry to " + in.To + ".")
		}
		if in.To == "active" {
			return a.startEntry(r.Context(), q, uid, id, d)
		}
		if cur.Status == "active" {
			if err := a.closeOpen(r.Context(), q, uid, at, d.now); err != nil {
				return err
			}
		}
		next := db.SetEntryStateParams{Status: in.To, Date: cur.Date, ID: id, UserID: uid}
		switch in.To {
		case "done": // into the log, on the day it was finished
			next.CompletedAt = &at
			next.Date = dates.Today(at, userLoc(currentUser(r)))
		case "parked":
			next.ParkUntil = in.ParkUntil
		case "open":
			if cur.Status != "active" { // back from parked, done or dropped: onto today's queue
				next.Date = d.today
			}
		}
		if in.Date != nil && (in.To == "done" || in.To == "open") {
			next.Date = *in.Date
		}
		return q.SetEntryState(r.Context(), next)
	})
	if err != nil {
		return err
	}
	row, err := a.entryRow(r, id)
	if err != nil {
		return err
	}
	a.publish(r, "entries", id)
	a.publish(r, "clock", id)
	return ok(w, row)
}
