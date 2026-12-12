package app

import (
	"context"
	"net/http"
	"time"

	"github.com/google/uuid"
	"workledger/internal/db"
)

// --- clock in/out ---

func (a *App) clockIn(w http.ResponseWriter, r *http.Request) error {
	var in struct {
		At *time.Time `json:"at"`
	}
	if err := decode(r, &in); err != nil {
		return err
	}
	now := a.now()
	at := now
	if in.At != nil {
		if in.At.After(now.Add(clockSkew)) {
			return errField("at", "That is in the future")
		}
		if in.At.Before(now) {
			at = *in.At
		}
	}
	uid := currentUser(r).ID
	if _, err := a.q.GetOpenClock(r.Context(), uid); err == nil {
		return errConflict("You're already clocked in.")
	} else if !isNoRows(err) {
		return err
	}
	row, err := a.q.ClockIn(r.Context(), db.ClockInParams{UserID: uid, StartedAt: at})
	if err != nil {
		return err
	}
	a.publish(r, "clock", row.ID)
	return created(w, map[string]any{"id": row.ID, "since": row.StartedAt})
}

func (a *App) clockOut(w http.ResponseWriter, r *http.Request) error {
	var in struct {
		At *time.Time `json:"at"`
	}
	if err := decode(r, &in); err != nil {
		return err
	}
	now := a.now()
	at := now
	if in.At != nil {
		if in.At.After(now.Add(clockSkew)) {
			return errField("at", "That is in the future")
		}
		if in.At.Before(now) {
			at = *in.At
		}
	}
	uid := currentUser(r).ID
	var pid uuid.UUID
	err := a.inTx(r.Context(), func(q *db.Queries) error {
		p, err := q.GetOpenClock(r.Context(), uid)
		if isNoRows(err) {
			return errConflict("You're not clocked in.")
		}
		if err != nil {
			return err
		}
		pid = p.ID
		if err := checkAt("at", at, p.StartedAt, now); err != nil {
			return err
		}
		if err := a.closeOpen(r.Context(), q, uid, at, now); err != nil {
			return err
		}
		return q.EndClock(r.Context(), db.EndClockParams{EndedAt: &at, ID: p.ID})
	})
	if err != nil {
		return err
	}
	a.publish(r, "clock", pid)
	a.publish(r, "entries", pid)
	return ok(w, map[string]any{"id": pid, "until": at})
}

// --- now: everything the Now tab and the Focus page show ---

func (a *App) getNow(w http.ResponseWriter, r *http.Request) error {
	ctx := r.Context()
	d := a.day(r)
	uid := currentUser(r).ID
	rows, err := a.q.ListNowEntries(ctx, db.ListNowEntriesParams{Now: d.now, DayFrom: d.from, DayTo: d.to, UserID: uid, Today: d.today})
	if err != nil {
		return err
	}
	var active *db.ListNowEntriesRow
	queue, leftover, done := []db.ListNowEntriesRow{}, []db.ListNowEntriesRow{}, []db.ListNowEntriesRow{}
	for _, t := range rows {
		switch {
		case t.Status == "active":
			active = &t
		case t.Status == "done":
			done = append(done, t)
		case t.Status == "open" && t.Date.Before(d.today):
			leftover = append(leftover, t)
		default: // open today, or parked and due back
			queue = append(queue, t)
		}
	}
	secs, err := a.q.SecondsToday(ctx, db.SecondsTodayParams{Now: d.now, DayFrom: d.from, DayTo: d.to, UserID: uid})
	if err != nil {
		return err
	}
	var clock any
	stale := false
	if p, err := a.q.GetOpenClock(ctx, uid); err == nil {
		clock = map[string]any{"id": p.ID, "since": p.StartedAt}
		stale = p.StartedAt.Before(d.from)
	} else if !isNoRows(err) {
		return err
	}
	return ok(w, map[string]any{
		"serverNow": d.now.UTC(), "today": d.today, "clock": clock, "staleClock": stale,
		"clockedSeconds": secs.Clocked, "trackedSeconds": secs.Tracked,
		"active": active, "queue": queue, "leftover": leftover, "doneToday": done,
	})
}

// --- sessions: edit them, delete them, add past time ---

// checkSpan validates a session's start and end against each other and now.
func checkSpan(start time.Time, end *time.Time, now time.Time) error {
	if start.IsZero() {
		return errField("startedAt", "Required")
	}
	if start.After(now.Add(clockSkew)) {
		return errField("startedAt", "That is in the future")
	}
	if end != nil {
		return checkAt("endedAt", *end, start, now)
	}
	return nil
}

func (a *App) listWorkSessions(w http.ResponseWriter, r *http.Request) error {
	id, err := pathID(r, "id")
	if err != nil {
		return err
	}
	uid := currentUser(r).ID
	if _, err := a.q.LockEntry(r.Context(), db.LockEntryParams{ID: id, UserID: uid}); err != nil {
		return err
	}
	rows, err := a.q.ListWorkSessions(r.Context(), db.ListWorkSessionsParams{EntryID: id, UserID: uid})
	if err != nil {
		return err
	}
	return ok(w, map[string]any{"items": rows, "nextCursor": nil})
}

func (a *App) addWorkSession(w http.ResponseWriter, r *http.Request) error {
	id, err := pathID(r, "id")
	if err != nil {
		return err
	}
	var in struct {
		StartedAt time.Time  `json:"startedAt"`
		EndedAt   *time.Time `json:"endedAt"`
	}
	if err := decode(r, &in); err != nil {
		return err
	}
	if in.EndedAt == nil {
		return errField("endedAt", "Required")
	}
	if err := checkSpan(in.StartedAt, in.EndedAt, a.now()); err != nil {
		return err
	}
	row, err := a.q.AddWorkSession(r.Context(), db.AddWorkSessionParams{UserID: currentUser(r).ID, StartedAt: in.StartedAt, EndedAt: *in.EndedAt, EntryID: id})
	if err != nil {
		return err
	}
	a.publish(r, "entries", id)
	return created(w, row)
}

func (a *App) updateWorkSession(w http.ResponseWriter, r *http.Request) error {
	id, err := pathID(r, "id")
	if err != nil {
		return err
	}
	uid := currentUser(r).ID
	cur, err := a.q.GetWorkSession(r.Context(), db.GetWorkSessionParams{ID: id, UserID: uid})
	if err != nil {
		return err
	}
	in := struct {
		StartedAt time.Time  `json:"startedAt"`
		EndedAt   *time.Time `json:"endedAt"`
	}{cur.StartedAt, cur.EndedAt}
	if err := decode(r, &in); err != nil {
		return err
	}
	switch {
	case cur.EndedAt != nil && in.EndedAt == nil:
		return errField("endedAt", "Required")
	case cur.EndedAt == nil && in.EndedAt != nil:
		return errField("endedAt", "Pause or finish it to end this session")
	}
	if err := checkSpan(in.StartedAt, in.EndedAt, a.now()); err != nil {
		return err
	}
	if _, err := a.q.UpdateWorkSession(r.Context(), db.UpdateWorkSessionParams{StartedAt: in.StartedAt, EndedAt: in.EndedAt, ID: id, UserID: uid}); err != nil {
		return err
	}
	row, err := a.q.GetWorkSession(r.Context(), db.GetWorkSessionParams{ID: id, UserID: uid})
	if err != nil {
		return err
	}
	a.publish(r, "entries", cur.EntryID)
	return ok(w, row)
}

func (a *App) deleteWorkSession(w http.ResponseWriter, r *http.Request) error {
	return a.softOp(func(ctx context.Context, id, u uuid.UUID) (int64, error) {
		return a.q.SoftDeleteWorkSession(ctx, db.SoftDeleteWorkSessionParams{ID: id, UserID: u})
	}, "entries")(w, r)
}

func (a *App) restoreWorkSession(w http.ResponseWriter, r *http.Request) error {
	return a.softOp(func(ctx context.Context, id, u uuid.UUID) (int64, error) {
		return a.q.RestoreWorkSession(ctx, db.RestoreWorkSessionParams{ID: id, UserID: u})
	}, "entries")(w, r)
}
