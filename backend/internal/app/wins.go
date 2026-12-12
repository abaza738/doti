package app

import (
	"context"
	"encoding/json"
	"net/http"

	"github.com/google/uuid"
	"workledger/internal/dates"
	"workledger/internal/db"
)

type winInput struct {
	Text       string     `json:"text"`
	Date       dates.Date `json:"date"`
	Impact     *string    `json:"impact"`
	GoalID     *uuid.UUID `json:"goalId"`
	LogEntryID *uuid.UUID `json:"logEntryId"`
	Tags       []string   `json:"tags"`
}

func (in *winInput) validate() error {
	v := validator{}
	v.required("text", &in.Text, 1000)
	v.date("date", in.Date)
	v.optional("impact", &in.Impact, 1000)
	if in.Tags == nil {
		in.Tags = []string{}
	}
	v.tags("tags", &in.Tags)
	return v.err()
}

func (a *App) listWins(w http.ResponseWriter, r *http.Request) error {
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
	params := db.ListWinsParams{UserID: currentUser(r).ID, DateFrom: from, DateTo: to, Tag: queryStr(r, "tag"), Lim: p.Limit, Off: p.Offset}
	if g := r.URL.Query().Get("goal"); g == "none" {
		params.NoGoal = true
	} else if params.GoalID, err = queryUUID(r, "goal"); err != nil {
		return err
	}
	rows, err := a.q.ListWins(r.Context(), params)
	if err != nil {
		return err
	}
	return ok(w, paged(p, rows))
}

func (a *App) getWin(w http.ResponseWriter, r *http.Request) error {
	id, err := pathID(r, "id")
	if err != nil {
		return err
	}
	row, err := a.q.GetWin(r.Context(), db.GetWinParams{ID: id, UserID: currentUser(r).ID})
	if err != nil {
		return err
	}
	return ok(w, row)
}

func (a *App) createWin(w http.ResponseWriter, r *http.Request) error {
	var in winInput
	if err := decode(r, &in); err != nil {
		return err
	}
	return a.createWinFrom(w, r, in)
}

func (a *App) createWinFrom(w http.ResponseWriter, r *http.Request, in winInput) error {
	if err := in.validate(); err != nil {
		return err
	}
	uid := currentUser(r).ID
	id, err := a.q.CreateWin(r.Context(), db.CreateWinParams{
		UserID: uid, Text: in.Text, Date: in.Date, Impact: in.Impact, GoalID: in.GoalID, LogEntryID: in.LogEntryID, Tags: in.Tags,
	})
	if isNoRows(err) {
		if in.GoalID != nil {
			return errField("goalId", "Unknown goal")
		}
		return errField("logEntryId", "Unknown log entry")
	}
	if isUnique(err) {
		return errConflict("This entry is already saved as a win.")
	}
	if err != nil {
		return err
	}
	row, err := a.q.GetWin(r.Context(), db.GetWinParams{ID: id, UserID: uid})
	if err != nil {
		return err
	}
	a.publish(r, "wins", id)
	a.publish(r, "goals", id)
	if in.LogEntryID != nil {
		a.publish(r, "log-entries", *in.LogEntryID)
	}
	return created(w, row)
}

func (a *App) updateWin(w http.ResponseWriter, r *http.Request) error {
	id, err := pathID(r, "id")
	if err != nil {
		return err
	}
	uid := currentUser(r).ID
	cur, err := a.q.GetWin(r.Context(), db.GetWinParams{ID: id, UserID: uid})
	if err != nil {
		return err
	}
	in := winInput{Text: cur.Text, Date: cur.Date, Impact: cur.Impact, GoalID: cur.GoalID, Tags: cur.Tags}
	if err := decode(r, &in); err != nil {
		return err
	}
	if err := in.validate(); err != nil {
		return err
	}
	n, err := a.q.UpdateWin(r.Context(), db.UpdateWinParams{ID: id, UserID: uid, Text: in.Text, Date: in.Date, Impact: in.Impact, GoalID: in.GoalID, Tags: in.Tags})
	if err != nil {
		return err
	}
	if n == 0 {
		return errField("goalId", "Unknown goal")
	}
	row, err := a.q.GetWin(r.Context(), db.GetWinParams{ID: id, UserID: uid})
	if err != nil {
		return err
	}
	a.publish(r, "wins", id)
	a.publish(r, "goals", id)
	return ok(w, row)
}

func (a *App) deleteWin(w http.ResponseWriter, r *http.Request) error {
	return a.softOp(func(ctx context.Context, id, u uuid.UUID) (int64, error) {
		return a.q.SoftDeleteWin(ctx, db.SoftDeleteWinParams{ID: id, UserID: u})
	}, "wins", "goals", "log-entries")(w, r)
}

func (a *App) restoreWin(w http.ResponseWriter, r *http.Request) error {
	return a.softOp(func(ctx context.Context, id, u uuid.UUID) (int64, error) {
		return a.q.RestoreWin(ctx, db.RestoreWinParams{ID: id, UserID: u})
	}, "wins", "goals", "log-entries")(w, r)
}

// --- weekly reviews ---

func (a *App) listWeeklyReviews(w http.ResponseWriter, r *http.Request) error {
	p, err := parsePage(r)
	if err != nil {
		return err
	}
	rows, err := a.q.ListWeeklyReviews(r.Context(), db.ListWeeklyReviewsParams{UserID: currentUser(r).ID, Lim: p.Limit, Off: p.Offset})
	if err != nil {
		return err
	}
	return ok(w, paged(p, rows))
}

func (a *App) getWeeklyReview(w http.ResponseWriter, r *http.Request) error {
	id, err := pathID(r, "id")
	if err != nil {
		return err
	}
	row, err := a.q.GetWeeklyReview(r.Context(), db.GetWeeklyReviewParams{ID: id, UserID: currentUser(r).ID})
	if err != nil {
		return err
	}
	return ok(w, row)
}

// weekRange: a past week runs seven days; the current week ends today.
func (a *App) weekRange(r *http.Request, ws dates.Date) (dates.Date, error) {
	u := currentUser(r)
	today := a.today(r)
	if dates.WeekStart(ws, int(u.WeekStart)) != ws {
		return ws, errField("weekStart", "Not the first day of a week")
	}
	if ws.After(today) {
		return ws, errField("weekStart", "That week has not started yet")
	}
	end := ws.AddDays(6)
	if end.After(today) {
		end = today
	}
	return end, nil
}

func (a *App) weekStats(r *http.Request, ws, end dates.Date) (db.WeekStatsRow, error) {
	from, to := dayBounds(ws, end, userLoc(currentUser(r)))
	return a.q.WeekStats(r.Context(), db.WeekStatsParams{UserID: currentUser(r).ID, DateFrom: ws, DateTo: end, TsFrom: from, TsTo: to})
}

func (a *App) completeWeeklyReview(w http.ResponseWriter, r *http.Request) error {
	var in struct {
		WeekStart dates.Date `json:"weekStart"`
		Notes     *string    `json:"notes"`
	}
	if err := decode(r, &in); err != nil {
		return err
	}
	v := validator{}
	v.date("weekStart", in.WeekStart)
	v.optional("notes", &in.Notes, 5000)
	if err := v.err(); err != nil {
		return err
	}
	end, err := a.weekRange(r, in.WeekStart)
	if err != nil {
		return err
	}
	stats, err := a.weekStats(r, in.WeekStart, end)
	if err != nil {
		return err
	}
	raw, _ := json.Marshal(stats)
	uid := currentUser(r).ID
	id, err := a.q.CompleteWeeklyReview(r.Context(), db.CompleteWeeklyReviewParams{UserID: uid, WeekStart: in.WeekStart, Notes: in.Notes, Stats: raw})
	if err != nil {
		return err
	}
	row, err := a.q.GetWeeklyReview(r.Context(), db.GetWeeklyReviewParams{ID: id, UserID: uid})
	if err != nil {
		return err
	}
	a.publish(r, "weekly-reviews", id)
	return created(w, row)
}

func (a *App) updateWeeklyReview(w http.ResponseWriter, r *http.Request) error {
	id, err := pathID(r, "id")
	if err != nil {
		return err
	}
	uid := currentUser(r).ID
	cur, err := a.q.GetWeeklyReview(r.Context(), db.GetWeeklyReviewParams{ID: id, UserID: uid})
	if err != nil {
		return err
	}
	in := struct {
		Notes *string `json:"notes"`
	}{cur.Notes}
	if err := decode(r, &in); err != nil {
		return err
	}
	v := validator{}
	v.optional("notes", &in.Notes, 5000)
	if err := v.err(); err != nil {
		return err
	}
	if _, err := a.q.UpdateWeeklyReviewNotes(r.Context(), db.UpdateWeeklyReviewNotesParams{ID: id, UserID: uid, Notes: in.Notes}); err != nil {
		return err
	}
	row, err := a.q.GetWeeklyReview(r.Context(), db.GetWeeklyReviewParams{ID: id, UserID: uid})
	if err != nil {
		return err
	}
	a.publish(r, "weekly-reviews", id)
	return ok(w, row)
}

func (a *App) deleteWeeklyReview(w http.ResponseWriter, r *http.Request) error {
	return a.softOp(func(ctx context.Context, id, u uuid.UUID) (int64, error) {
		return a.q.SoftDeleteWeeklyReview(ctx, db.SoftDeleteWeeklyReviewParams{ID: id, UserID: u})
	}, "weekly-reviews")(w, r)
}

func (a *App) restoreWeeklyReview(w http.ResponseWriter, r *http.Request) error {
	return a.softOp(func(ctx context.Context, id, u uuid.UUID) (int64, error) {
		return a.q.RestoreWeeklyReview(ctx, db.RestoreWeeklyReviewParams{ID: id, UserID: u})
	}, "weekly-reviews")(w, r)
}

func (a *App) reviewCurrent(w http.ResponseWriter, r *http.Request) error {
	u := currentUser(r)
	return a.reviewFor(w, r, dates.WeekStart(a.today(r), int(u.WeekStart)), true)
}

func (a *App) reviewWeek(w http.ResponseWriter, r *http.Request) error {
	ws, err := queryDate(r, "start")
	if err != nil {
		return err
	}
	if ws == nil {
		return errField("start", "Required")
	}
	return a.reviewFor(w, r, *ws, false)
}

// reviewFor returns everything the review wizard needs for one week.
func (a *App) reviewFor(w http.ResponseWriter, r *http.Request, ws dates.Date, current bool) error {
	end, err := a.weekRange(r, ws)
	if err != nil {
		return err
	}
	ctx := r.Context()
	u := currentUser(r)
	today := a.today(r)
	open, iOwe, theyOwe := "open", "i_owe", "they_owe"
	base := db.ListCommitmentsParams{UserID: u.ID, Status: &open, Today: today, Lim: 200}

	p := base
	p.Direction = &iOwe
	owe, err := a.q.ListCommitments(ctx, p)
	if err != nil {
		return err
	}
	p.Direction = &theyOwe
	owed, err := a.q.ListCommitments(ctx, p)
	if err != nil {
		return err
	}
	from, to := dayBounds(ws, end, userLoc(u))
	createdThisWeek, err := a.q.ListCommitments(ctx, db.ListCommitmentsParams{UserID: u.ID, Today: today, CreatedFrom: &from, CreatedTo: &to, Lim: 200})
	if err != nil {
		return err
	}
	entries, err := a.q.ListLogEntries(ctx, db.ListLogEntriesParams{UserID: u.ID, DateFrom: &ws, DateTo: &end, Lim: 200})
	if err != nil {
		return err
	}
	active := "active"
	goals, err := a.q.ListGoals(ctx, db.ListGoalsParams{UserID: u.ID, Status: &active, Lim: 200})
	if err != nil {
		return err
	}
	stats, err := a.weekStats(r, ws, end)
	if err != nil {
		return err
	}
	parked := "parked"
	dd := a.day(r)
	parkedTasks, err := a.q.ListTasks(ctx, db.ListTasksParams{Now: dd.now, DayFrom: dd.from, DayTo: dd.to, UserID: u.ID, Status: &parked, Lim: 200})
	if err != nil {
		return err
	}
	var review any
	if rv, err := a.q.GetWeeklyReviewByWeek(ctx, db.GetWeeklyReviewByWeekParams{WeekStart: ws, UserID: u.ID}); err == nil {
		review = rv
	} else if !isNoRows(err) {
		return err
	}
	prev := ws.AddDays(-7)
	prevSkipped := false
	if current && u.CreatedAt.Before(ws.In(userLoc(u))) {
		rv, err := a.q.GetWeeklyReviewByWeek(ctx, db.GetWeeklyReviewByWeekParams{WeekStart: prev, UserID: u.ID})
		if err != nil && !isNoRows(err) {
			return err
		}
		prevSkipped = err != nil || rv.CompletedAt == nil
	}
	return ok(w, map[string]any{
		"weekStart": ws, "weekEnd": end, "today": today, "month": today.MonthKey(),
		"iOwe": owe, "theyOwe": owed, "commitmentsCreated": createdThisWeek,
		"logEntries": entries, "goals": goals, "stats": stats, "review": review,
		"previousWeekStart": prev, "previousWeekSkipped": prevSkipped, "parkedTasks": parkedTasks,
	})
}
