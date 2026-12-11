package app

import (
	"context"
	"net/http"
	"time"

	"github.com/google/uuid"
	"workledger/internal/dates"
	"workledger/internal/db"
)

type personInput struct {
	Name     string  `json:"name"`
	Role     *string `json:"role"`
	Notes    *string `json:"notes"`
	Archived bool    `json:"archived"`
}

func (in *personInput) validate() error {
	v := validator{}
	v.required("name", &in.Name, 100)
	v.optional("role", &in.Role, 100)
	v.optional("notes", &in.Notes, 1000)
	return v.err()
}

func (a *App) listPeople(w http.ResponseWriter, r *http.Request) error {
	p, err := parsePage(r)
	if err != nil {
		return err
	}
	var archived *bool
	switch r.URL.Query().Get("archived") {
	case "true":
		t := true
		archived = &t
	case "false":
		f := false
		archived = &f
	}
	rows, err := a.q.ListPeople(r.Context(), db.ListPeopleParams{UserID: currentUser(r).ID, Archived: archived, Lim: p.Limit, Off: p.Offset})
	if err != nil {
		return err
	}
	return ok(w, paged(p, rows))
}

func (a *App) getPerson(w http.ResponseWriter, r *http.Request) error {
	id, err := pathID(r, "id")
	if err != nil {
		return err
	}
	row, err := a.q.GetPerson(r.Context(), db.GetPersonParams{ID: id, UserID: currentUser(r).ID})
	if err != nil {
		return err
	}
	return ok(w, row)
}

func (a *App) createPerson(w http.ResponseWriter, r *http.Request) error {
	var in personInput
	if err := decode(r, &in); err != nil {
		return err
	}
	if err := in.validate(); err != nil {
		return err
	}
	uid := currentUser(r).ID
	id, err := a.q.CreatePerson(r.Context(), db.CreatePersonParams{UserID: uid, Name: in.Name, Role: in.Role, Notes: in.Notes})
	if err != nil {
		if isUnique(err) {
			return errField("name", "Someone with this name already exists")
		}
		return err
	}
	row, err := a.q.GetPerson(r.Context(), db.GetPersonParams{ID: id, UserID: uid})
	if err != nil {
		return err
	}
	a.publish(r, "people", id)
	return created(w, row)
}

func (a *App) updatePerson(w http.ResponseWriter, r *http.Request) error {
	id, err := pathID(r, "id")
	if err != nil {
		return err
	}
	uid := currentUser(r).ID
	cur, err := a.q.GetPerson(r.Context(), db.GetPersonParams{ID: id, UserID: uid})
	if err != nil {
		return err
	}
	in := personInput{Name: cur.Name, Role: cur.Role, Notes: cur.Notes, Archived: cur.Archived}
	if err := decode(r, &in); err != nil {
		return err
	}
	if err := in.validate(); err != nil {
		return err
	}
	if _, err := a.q.UpdatePerson(r.Context(), db.UpdatePersonParams{
		ID: id, UserID: uid, Name: in.Name, Role: in.Role, Notes: in.Notes, Archived: in.Archived,
	}); err != nil {
		if isUnique(err) {
			return errField("name", "Someone with this name already exists")
		}
		return err
	}
	row, err := a.q.GetPerson(r.Context(), db.GetPersonParams{ID: id, UserID: uid})
	if err != nil {
		return err
	}
	a.publish(r, "people", id)
	a.publish(r, "commitments", id) // person names appear on commitment rows
	return ok(w, row)
}

func (a *App) deletePerson(w http.ResponseWriter, r *http.Request) error {
	id, err := pathID(r, "id")
	if err != nil {
		return err
	}
	uid := currentUser(r).ID
	n, err := a.q.CountPersonCommitments(r.Context(), db.CountPersonCommitmentsParams{PersonID: id, UserID: uid})
	if err != nil {
		return err
	}
	if n > 0 {
		return errConflict("Archive instead, or delete their commitments first.")
	}
	return a.softOp(func(ctx context.Context, id, u uuid.UUID) (int64, error) {
		return a.q.SoftDeletePerson(ctx, db.SoftDeletePersonParams{ID: id, UserID: u})
	}, "people", "log-entries")(w, r)
}

func (a *App) restorePerson(w http.ResponseWriter, r *http.Request) error {
	return a.softOp(func(ctx context.Context, id, u uuid.UUID) (int64, error) {
		return a.q.RestorePerson(ctx, db.RestorePersonParams{ID: id, UserID: u})
	}, "people", "log-entries")(w, r)
}

// --- commitments ---

var sources = []string{"Slack", "Email", "1:1", "Meeting", "Code review", "Other"}

type commitmentInput struct {
	PersonID  uuid.UUID   `json:"personId"`
	Direction string      `json:"direction"`
	Text      string      `json:"text"`
	DueDate   *dates.Date `json:"dueDate"`
	Status    string      `json:"status"`
	Source    *string     `json:"source"`
	Notes     *string     `json:"notes"`
}

func (in *commitmentInput) validate() error {
	v := validator{}
	if in.PersonID == uuid.Nil {
		v.fail("personId", "Required")
	}
	v.oneOf("direction", in.Direction, "i_owe", "they_owe")
	v.required("text", &in.Text, 1000)
	v.oneOf("status", in.Status, "open", "done", "dropped")
	v.optional("source", &in.Source, 30)
	if in.Source != nil {
		v.oneOf("source", *in.Source, sources...)
	}
	v.optional("notes", &in.Notes, 1000)
	return v.err()
}

// dayBounds converts a local date range to [start, end) instants.
func dayBounds(from, to dates.Date, loc *time.Location) (time.Time, time.Time) {
	return from.In(loc), to.AddDays(1).In(loc)
}

func (a *App) listCommitments(w http.ResponseWriter, r *http.Request) error {
	p, err := parsePage(r)
	if err != nil {
		return err
	}
	u := currentUser(r)
	person, err := queryUUID(r, "person")
	if err != nil {
		return err
	}
	status := queryStr(r, "status")
	if status != nil && *status == "all" {
		status = nil
	}
	params := db.ListCommitmentsParams{
		UserID: u.ID, Status: status, Direction: queryStr(r, "direction"), PersonID: person,
		Today: a.today(r), Lim: p.Limit, Off: p.Offset,
	}
	from, err := queryDate(r, "createdFrom")
	if err != nil {
		return err
	}
	to, err := queryDate(r, "createdTo")
	if err != nil {
		return err
	}
	if from != nil {
		t := from.In(userLoc(u))
		params.CreatedFrom = &t
	}
	if to != nil {
		t := to.AddDays(1).In(userLoc(u))
		params.CreatedTo = &t
	}
	rows, err := a.q.ListCommitments(r.Context(), params)
	if err != nil {
		return err
	}
	return ok(w, paged(p, rows))
}

func (a *App) getCommitment(w http.ResponseWriter, r *http.Request) error {
	id, err := pathID(r, "id")
	if err != nil {
		return err
	}
	row, err := a.q.GetCommitment(r.Context(), db.GetCommitmentParams{ID: id, UserID: currentUser(r).ID})
	if err != nil {
		return err
	}
	return ok(w, row)
}

func (a *App) createCommitment(w http.ResponseWriter, r *http.Request) error {
	in := commitmentInput{Direction: "i_owe", Status: "open"}
	if err := decode(r, &in); err != nil {
		return err
	}
	if err := in.validate(); err != nil {
		return err
	}
	uid := currentUser(r).ID
	id, err := a.q.CreateCommitment(r.Context(), db.CreateCommitmentParams{
		UserID: uid, PersonID: in.PersonID, Direction: in.Direction, Text: in.Text, DueDate: in.DueDate,
		Status: in.Status, Source: in.Source, Notes: in.Notes,
	})
	if isNoRows(err) {
		return errField("personId", "Unknown person")
	}
	if err != nil {
		return err
	}
	row, err := a.q.GetCommitment(r.Context(), db.GetCommitmentParams{ID: id, UserID: uid})
	if err != nil {
		return err
	}
	a.publish(r, "commitments", id)
	return created(w, row)
}

func (a *App) updateCommitment(w http.ResponseWriter, r *http.Request) error {
	id, err := pathID(r, "id")
	if err != nil {
		return err
	}
	uid := currentUser(r).ID
	cur, err := a.q.GetCommitment(r.Context(), db.GetCommitmentParams{ID: id, UserID: uid})
	if err != nil {
		return err
	}
	in := commitmentInput{PersonID: cur.PersonID, Direction: cur.Direction, Text: cur.Text, DueDate: cur.DueDate,
		Status: cur.Status, Source: cur.Source, Notes: cur.Notes}
	if err := decode(r, &in); err != nil {
		return err
	}
	if err := in.validate(); err != nil {
		return err
	}
	n, err := a.q.UpdateCommitment(r.Context(), db.UpdateCommitmentParams{
		ID: id, UserID: uid, PersonID: in.PersonID, Direction: in.Direction, Text: in.Text, DueDate: in.DueDate,
		Status: in.Status, Source: in.Source, Notes: in.Notes,
	})
	if err != nil {
		return err
	}
	if n == 0 {
		return errField("personId", "Unknown person")
	}
	row, err := a.q.GetCommitment(r.Context(), db.GetCommitmentParams{ID: id, UserID: uid})
	if err != nil {
		return err
	}
	a.publish(r, "commitments", id)
	return ok(w, row)
}

func (a *App) deleteCommitment(w http.ResponseWriter, r *http.Request) error {
	return a.softOp(func(ctx context.Context, id, u uuid.UUID) (int64, error) {
		return a.q.SoftDeleteCommitment(ctx, db.SoftDeleteCommitmentParams{ID: id, UserID: u})
	}, "commitments")(w, r)
}

func (a *App) restoreCommitment(w http.ResponseWriter, r *http.Request) error {
	return a.softOp(func(ctx context.Context, id, u uuid.UUID) (int64, error) {
		return a.q.RestoreCommitment(ctx, db.RestoreCommitmentParams{ID: id, UserID: u})
	}, "commitments")(w, r)
}

// oneOnOne gathers 1:1 prep: open items both ways and log entries with the
// person since the last 1:1. The last 1:1 is the latest earlier log entry
// with this person tagged "1:1"; without one, the last 30 days.
func (a *App) oneOnOne(w http.ResponseWriter, r *http.Request) error {
	id, err := pathID(r, "id")
	if err != nil {
		return err
	}
	ctx := r.Context()
	uid := currentUser(r).ID
	today := a.today(r)
	person, err := a.q.GetPerson(ctx, db.GetPersonParams{ID: id, UserID: uid})
	if err != nil {
		return err
	}
	open := "open"
	items, err := a.q.ListCommitments(ctx, db.ListCommitmentsParams{UserID: uid, Status: &open, PersonID: &id, Today: today, Lim: 200})
	if err != nil {
		return err
	}
	tag, yesterday := "1:1", today.AddDays(-1)
	last, err := a.q.ListLogEntries(ctx, db.ListLogEntriesParams{UserID: uid, Tag: &tag, PersonID: &id, DateTo: &yesterday, Lim: 1})
	if err != nil {
		return err
	}
	var since *dates.Date
	from := today.AddDays(-30)
	if len(last) > 0 {
		since = &last[0].Date
		from = last[0].Date.AddDays(1)
	}
	entries, err := a.q.ListLogEntries(ctx, db.ListLogEntriesParams{UserID: uid, PersonID: &id, DateFrom: &from, DateTo: &today, Lim: 200})
	if err != nil {
		return err
	}
	iOwe, theyOwe := []db.ListCommitmentsRow{}, []db.ListCommitmentsRow{}
	for _, c := range items {
		if c.Direction == "i_owe" {
			iOwe = append(iOwe, c)
		} else {
			theyOwe = append(theyOwe, c)
		}
	}
	return ok(w, map[string]any{
		"person": person, "today": today, "lastOneOnOne": since,
		"iOwe": iOwe, "theyOwe": theyOwe, "logEntries": entries,
	})
}
