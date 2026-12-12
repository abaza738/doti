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

// transitions lists where a task may go from each status. "Paused" is not a
// status: it is an open task with time on it.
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

type taskInput struct {
	Title        string      `json:"title"`
	Notes        *string     `json:"notes"`
	Tags         []string    `json:"tags"`
	GoalID       *uuid.UUID  `json:"goalId"`
	CommitmentID *uuid.UUID  `json:"commitmentId"`
	EstimateMin  *int32      `json:"estimateMin"`
	PlannedFor   *dates.Date `json:"plannedFor"`
	Start        bool        `json:"start"`
}

func (in *taskInput) validate() error {
	v := validator{}
	v.required("title", &in.Title, 200)
	v.optional("notes", &in.Notes, 5000)
	if in.Tags == nil {
		in.Tags = []string{}
	}
	v.tags("tags", &in.Tags)
	if in.EstimateMin != nil && (*in.EstimateMin < 1 || *in.EstimateMin > 1440) {
		v.fail("estimateMin", "Must be between 1 and 1440 minutes")
	}
	return v.err()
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

func (a *App) getTaskRow(ctx context.Context, q *db.Queries, r *http.Request, id uuid.UUID) (db.GetTaskRow, error) {
	d := a.day(r)
	return q.GetTask(ctx, db.GetTaskParams{Now: d.now, DayFrom: d.from, DayTo: d.to, ID: id, UserID: currentUser(r).ID})
}

func (a *App) listTasks(w http.ResponseWriter, r *http.Request) error {
	p, err := parsePage(r)
	if err != nil {
		return err
	}
	d := a.day(r)
	rows, err := a.q.ListTasks(r.Context(), db.ListTasksParams{
		Now: d.now, DayFrom: d.from, DayTo: d.to, UserID: currentUser(r).ID, Status: queryStr(r, "status"), Lim: p.Limit, Off: p.Offset,
	})
	if err != nil {
		return err
	}
	return ok(w, paged(p, rows))
}

func (a *App) getTask(w http.ResponseWriter, r *http.Request) error {
	id, err := pathID(r, "id")
	if err != nil {
		return err
	}
	row, err := a.getTaskRow(r.Context(), a.q, r, id)
	if err != nil {
		return err
	}
	return ok(w, row)
}

func (a *App) createTask(w http.ResponseWriter, r *http.Request) error {
	var in taskInput
	if err := decode(r, &in); err != nil {
		return err
	}
	if err := in.validate(); err != nil {
		return err
	}
	d := a.day(r)
	planned := d.today
	if in.PlannedFor != nil {
		planned = *in.PlannedFor
	}
	uid := currentUser(r).ID
	var id uuid.UUID
	err := a.inTx(r.Context(), func(q *db.Queries) error {
		var err error
		id, err = q.CreateTask(r.Context(), db.CreateTaskParams{
			UserID: uid, Title: in.Title, Notes: in.Notes, Tags: in.Tags, GoalID: in.GoalID,
			CommitmentID: in.CommitmentID, EstimateMin: in.EstimateMin, PlannedFor: planned,
		})
		if isNoRows(err) {
			if in.GoalID != nil {
				return errField("goalId", "Unknown goal")
			}
			return errField("commitmentId", "Unknown commitment")
		}
		if err != nil || !in.Start {
			return err
		}
		return a.startTask(r.Context(), q, uid, id, d)
	})
	if err != nil {
		return err
	}
	row, err := a.getTaskRow(r.Context(), a.q, r, id)
	if err != nil {
		return err
	}
	a.publish(r, "tasks", id)
	if in.Start {
		a.publish(r, "clock", id)
	}
	return created(w, row)
}

func (a *App) updateTask(w http.ResponseWriter, r *http.Request) error {
	id, err := pathID(r, "id")
	if err != nil {
		return err
	}
	cur, err := a.getTaskRow(r.Context(), a.q, r, id)
	if err != nil {
		return err
	}
	in := taskInput{Title: cur.Title, Notes: cur.Notes, Tags: cur.Tags, GoalID: cur.GoalID, CommitmentID: cur.CommitmentID,
		EstimateMin: cur.EstimateMin, PlannedFor: &cur.PlannedFor}
	if err := decode(r, &in); err != nil {
		return err
	}
	if err := in.validate(); err != nil {
		return err
	}
	if in.PlannedFor == nil {
		return errField("plannedFor", "Required")
	}
	n, err := a.q.UpdateTask(r.Context(), db.UpdateTaskParams{
		Title: in.Title, Notes: in.Notes, Tags: in.Tags, GoalID: in.GoalID, CommitmentID: in.CommitmentID,
		EstimateMin: in.EstimateMin, PlannedFor: *in.PlannedFor, ID: id, UserID: currentUser(r).ID,
	})
	if err != nil {
		return err
	}
	if n == 0 {
		if in.GoalID != nil {
			return errField("goalId", "Unknown goal")
		}
		return errField("commitmentId", "Unknown commitment")
	}
	row, err := a.getTaskRow(r.Context(), a.q, r, id)
	if err != nil {
		return err
	}
	a.publish(r, "tasks", id)
	return ok(w, row)
}

func (a *App) deleteTask(w http.ResponseWriter, r *http.Request) error {
	return a.softOp(func(ctx context.Context, id, u uuid.UUID) (int64, error) {
		return a.q.SoftDeleteTask(ctx, db.SoftDeleteTaskParams{Now: a.now(), ID: id, UserID: u})
	}, "tasks", "clock")(w, r)
}

func (a *App) restoreTask(w http.ResponseWriter, r *http.Request) error {
	return a.softOp(func(ctx context.Context, id, u uuid.UUID) (int64, error) {
		return a.q.RestoreTask(ctx, db.RestoreTaskParams{ID: id, UserID: u})
	}, "tasks")(w, r)
}

func (a *App) reorderTasks(w http.ResponseWriter, r *http.Request) error {
	var in struct {
		IDs []uuid.UUID `json:"ids"`
	}
	if err := decode(r, &in); err != nil {
		return err
	}
	in.IDs = uniqueIDs(in.IDs)
	if len(in.IDs) == 0 || len(in.IDs) > 500 {
		return errField("ids", "Give the task ids in their new order")
	}
	if _, err := a.q.ReorderTasks(r.Context(), db.ReorderTasksParams{Ids: in.IDs, UserID: currentUser(r).ID}); err != nil {
		return err
	}
	a.publish(r, "tasks", in.IDs[0])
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

// closeOpen ends the user's running session at `at` and sets its task back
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
	return q.PauseActiveTask(ctx, uid)
}

// startTask stops whatever runs, opens a session for id and clocks the user in.
// A task started from parked or an earlier day joins today.
func (a *App) startTask(ctx context.Context, q *db.Queries, uid, id uuid.UUID, d day) error {
	if err := a.closeOpen(ctx, q, uid, d.now, d.now); err != nil {
		return err
	}
	if err := q.OpenSession(ctx, db.OpenSessionParams{UserID: uid, TaskID: id, StartedAt: d.now}); err != nil {
		return err
	}
	if err := q.EnsureClockedIn(ctx, db.EnsureClockedInParams{UserID: uid, StartedAt: d.now}); err != nil {
		return err
	}
	return q.SetTaskState(ctx, db.SetTaskStateParams{Status: "active", PlannedFor: d.today, ID: id, UserID: uid})
}

type transitionInput struct {
	To         string      `json:"to"`
	At         *time.Time  `json:"at"`
	ParkUntil  *dates.Date `json:"parkUntil"`
	PlannedFor *dates.Date `json:"plannedFor"`
	Log        bool        `json:"log"`
}

func (a *App) transitionTask(w http.ResponseWriter, r *http.Request) error {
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
		cur, err := q.LockTask(r.Context(), db.LockTaskParams{ID: id, UserID: uid})
		if err != nil {
			return err
		}
		if !canTransition(cur.Status, in.To) {
			return errConflict("Can't move a " + cur.Status + " task to " + in.To + ".")
		}
		if in.To == "active" {
			return a.startTask(r.Context(), q, uid, id, d)
		}
		if cur.Status == "active" {
			if err := a.closeOpen(r.Context(), q, uid, at, d.now); err != nil {
				return err
			}
		}
		next := db.SetTaskStateParams{Status: in.To, PlannedFor: cur.PlannedFor, ID: id, UserID: uid}
		switch in.To {
		case "done":
			next.CompletedAt = &at
			if in.Log {
				leID, err := q.CreateLogEntry(r.Context(), db.CreateLogEntryParams{UserID: uid, Date: d.today, Text: cur.Title, Tags: cur.Tags})
				if err != nil {
					return err
				}
				next.LogEntryID = &leID
			}
		case "parked":
			next.ParkUntil = in.ParkUntil
		case "open":
			if cur.Status != "active" { // back from parked, done or dropped: onto today's queue
				next.PlannedFor = d.today
				if in.PlannedFor != nil {
					next.PlannedFor = *in.PlannedFor
				}
			}
		}
		return q.SetTaskState(r.Context(), next)
	})
	if err != nil {
		return err
	}
	row, err := a.getTaskRow(r.Context(), a.q, r, id)
	if err != nil {
		return err
	}
	a.publish(r, "tasks", id)
	a.publish(r, "clock", id)
	if in.Log {
		a.publish(r, "log-entries", id)
	}
	return ok(w, row)
}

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
	a.publish(r, "tasks", pid)
	return ok(w, map[string]any{"id": pid, "until": at})
}

// --- now: everything the Now tab and the Focus page show ---

func (a *App) getNow(w http.ResponseWriter, r *http.Request) error {
	ctx := r.Context()
	d := a.day(r)
	uid := currentUser(r).ID
	rows, err := a.q.ListNowTasks(ctx, db.ListNowTasksParams{Now: d.now, DayFrom: d.from, DayTo: d.to, UserID: uid, Today: d.today})
	if err != nil {
		return err
	}
	var active *db.ListNowTasksRow
	queue, leftover, done := []db.ListNowTasksRow{}, []db.ListNowTasksRow{}, []db.ListNowTasksRow{}
	for _, t := range rows {
		switch {
		case t.Status == "active":
			active = &t
		case t.Status == "done":
			done = append(done, t)
		case t.Status == "open" && t.PlannedFor.Before(d.today):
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

func (a *App) listTaskSessions(w http.ResponseWriter, r *http.Request) error {
	id, err := pathID(r, "id")
	if err != nil {
		return err
	}
	uid := currentUser(r).ID
	if _, err := a.q.LockTask(r.Context(), db.LockTaskParams{ID: id, UserID: uid}); err != nil {
		return err
	}
	rows, err := a.q.ListTaskSessions(r.Context(), db.ListTaskSessionsParams{TaskID: id, UserID: uid})
	if err != nil {
		return err
	}
	return ok(w, map[string]any{"items": rows, "nextCursor": nil})
}

func (a *App) addTaskSession(w http.ResponseWriter, r *http.Request) error {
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
	row, err := a.q.AddTaskSession(r.Context(), db.AddTaskSessionParams{UserID: currentUser(r).ID, StartedAt: in.StartedAt, EndedAt: *in.EndedAt, TaskID: id})
	if err != nil {
		return err
	}
	a.publish(r, "tasks", id)
	return created(w, row)
}

func (a *App) updateTaskSession(w http.ResponseWriter, r *http.Request) error {
	id, err := pathID(r, "id")
	if err != nil {
		return err
	}
	uid := currentUser(r).ID
	cur, err := a.q.GetTaskSession(r.Context(), db.GetTaskSessionParams{ID: id, UserID: uid})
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
		return errField("endedAt", "Pause or finish the task to end this session")
	}
	if err := checkSpan(in.StartedAt, in.EndedAt, a.now()); err != nil {
		return err
	}
	if _, err := a.q.UpdateTaskSession(r.Context(), db.UpdateTaskSessionParams{StartedAt: in.StartedAt, EndedAt: in.EndedAt, ID: id, UserID: uid}); err != nil {
		return err
	}
	row, err := a.q.GetTaskSession(r.Context(), db.GetTaskSessionParams{ID: id, UserID: uid})
	if err != nil {
		return err
	}
	a.publish(r, "tasks", cur.TaskID)
	return ok(w, row)
}

func (a *App) deleteTaskSession(w http.ResponseWriter, r *http.Request) error {
	return a.softOp(func(ctx context.Context, id, u uuid.UUID) (int64, error) {
		return a.q.SoftDeleteTaskSession(ctx, db.SoftDeleteTaskSessionParams{ID: id, UserID: u})
	}, "tasks")(w, r)
}

func (a *App) restoreTaskSession(w http.ResponseWriter, r *http.Request) error {
	return a.softOp(func(ctx context.Context, id, u uuid.UUID) (int64, error) {
		return a.q.RestoreTaskSession(ctx, db.RestoreTaskSessionParams{ID: id, UserID: u})
	}, "tasks")(w, r)
}
