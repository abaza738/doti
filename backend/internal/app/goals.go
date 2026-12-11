package app

import (
	"context"
	"errors"
	"net/http"
	"regexp"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"workledger/internal/dates"
	"workledger/internal/db"
)

func isUnique(err error) bool {
	var pgErr *pgconn.PgError
	return errors.As(err, &pgErr) && pgErr.Code == "23505"
}

func isNoRows(err error) bool { return errors.Is(err, pgx.ErrNoRows) }

type goalInput struct {
	Title       string      `json:"title"`
	Description *string     `json:"description"`
	Status      string      `json:"status"`
	TargetDate  *dates.Date `json:"targetDate"`
	SortOrder   int32       `json:"sortOrder"`
}

func (in *goalInput) validate() error {
	v := validator{}
	v.required("title", &in.Title, 100)
	v.optional("description", &in.Description, 1000)
	v.oneOf("status", in.Status, "active", "achieved", "abandoned")
	return v.err()
}

func (a *App) listGoals(w http.ResponseWriter, r *http.Request) error {
	p, err := parsePage(r)
	if err != nil {
		return err
	}
	rows, err := a.q.ListGoals(r.Context(), db.ListGoalsParams{UserID: currentUser(r).ID, Status: queryStr(r, "status"), Lim: p.Limit, Off: p.Offset})
	if err != nil {
		return err
	}
	return ok(w, paged(p, rows))
}

func (a *App) getGoal(w http.ResponseWriter, r *http.Request) error {
	id, err := pathID(r, "id")
	if err != nil {
		return err
	}
	row, err := a.q.GetGoal(r.Context(), db.GetGoalParams{ID: id, UserID: currentUser(r).ID})
	if err != nil {
		return err
	}
	return ok(w, row)
}

func (a *App) createGoal(w http.ResponseWriter, r *http.Request) error {
	in := goalInput{Status: "active"}
	if err := decode(r, &in); err != nil {
		return err
	}
	if err := in.validate(); err != nil {
		return err
	}
	uid := currentUser(r).ID
	id, err := a.q.CreateGoal(r.Context(), db.CreateGoalParams{UserID: uid, Title: in.Title, Description: in.Description, Status: in.Status, TargetDate: in.TargetDate})
	if err != nil {
		return err
	}
	row, err := a.q.GetGoal(r.Context(), db.GetGoalParams{ID: id, UserID: uid})
	if err != nil {
		return err
	}
	a.publish(r, "goals", id)
	return created(w, row)
}

func (a *App) updateGoal(w http.ResponseWriter, r *http.Request) error {
	id, err := pathID(r, "id")
	if err != nil {
		return err
	}
	uid := currentUser(r).ID
	cur, err := a.q.GetGoal(r.Context(), db.GetGoalParams{ID: id, UserID: uid})
	if err != nil {
		return err
	}
	in := goalInput{Title: cur.Title, Description: cur.Description, Status: cur.Status, TargetDate: cur.TargetDate, SortOrder: cur.SortOrder}
	if err := decode(r, &in); err != nil {
		return err
	}
	if err := in.validate(); err != nil {
		return err
	}
	if _, err := a.q.UpdateGoal(r.Context(), db.UpdateGoalParams{ID: id, UserID: uid, Title: in.Title, Description: in.Description,
		Status: in.Status, TargetDate: in.TargetDate, SortOrder: in.SortOrder}); err != nil {
		return err
	}
	row, err := a.q.GetGoal(r.Context(), db.GetGoalParams{ID: id, UserID: uid})
	if err != nil {
		return err
	}
	a.publish(r, "goals", id)
	return ok(w, row)
}

func (a *App) reorderGoals(w http.ResponseWriter, r *http.Request) error {
	var in struct {
		IDs []uuid.UUID `json:"ids"`
	}
	if err := decode(r, &in); err != nil {
		return err
	}
	in.IDs = uniqueIDs(in.IDs)
	if len(in.IDs) == 0 || len(in.IDs) > 500 {
		return errField("ids", "Give the goal ids in their new order")
	}
	if _, err := a.q.ReorderGoals(r.Context(), db.ReorderGoalsParams{Ids: in.IDs, UserID: currentUser(r).ID}); err != nil {
		return err
	}
	a.publish(r, "goals", in.IDs[0])
	return noContent(w)
}

// Deleting a goal soft-deletes its check-ins too. Wins keep their goal_id but
// read as unlinked while the goal is deleted, so undo restores the links.
func (a *App) deleteGoal(w http.ResponseWriter, r *http.Request) error {
	return a.softOp(func(ctx context.Context, id, u uuid.UUID) (int64, error) {
		return a.q.SoftDeleteGoal(ctx, db.SoftDeleteGoalParams{ID: id, UserID: u})
	}, "goals", "wins")(w, r)
}

func (a *App) restoreGoal(w http.ResponseWriter, r *http.Request) error {
	return a.softOp(func(ctx context.Context, id, u uuid.UUID) (int64, error) {
		return a.q.RestoreGoal(ctx, db.RestoreGoalParams{ID: id, UserID: u})
	}, "goals", "wins")(w, r)
}

// --- check-ins ---

var monthRe = regexp.MustCompile(`^\d{4}-(0[1-9]|1[0-2])$`)

type checkinInput struct {
	Month string `json:"month"`
	Text  string `json:"text"`
}

func (in *checkinInput) validate() error {
	v := validator{}
	if !monthRe.MatchString(in.Month) {
		v.fail("month", "Use YYYY-MM")
	}
	v.required("text", &in.Text, 1000)
	return v.err()
}

func (a *App) listCheckins(w http.ResponseWriter, r *http.Request) error {
	id, err := pathID(r, "id")
	if err != nil {
		return err
	}
	p, err := parsePage(r)
	if err != nil {
		return err
	}
	uid := currentUser(r).ID
	if _, err := a.q.GetGoal(r.Context(), db.GetGoalParams{ID: id, UserID: uid}); err != nil {
		return err
	}
	rows, err := a.q.ListCheckins(r.Context(), db.ListCheckinsParams{GoalID: id, UserID: uid, Lim: p.Limit, Off: p.Offset})
	if err != nil {
		return err
	}
	return ok(w, paged(p, rows))
}

func (a *App) getCheckin(w http.ResponseWriter, r *http.Request) error {
	gid, err := pathID(r, "id")
	if err != nil {
		return err
	}
	cid, err := pathID(r, "cid")
	if err != nil {
		return err
	}
	row, err := a.q.GetCheckin(r.Context(), db.GetCheckinParams{ID: cid, GoalID: gid, UserID: currentUser(r).ID})
	if err != nil {
		return err
	}
	return ok(w, row)
}

// upsertCheckin: one check-in per goal and month; posting again updates it.
func (a *App) upsertCheckin(w http.ResponseWriter, r *http.Request) error {
	gid, err := pathID(r, "id")
	if err != nil {
		return err
	}
	in := checkinInput{Month: a.today(r).MonthKey()}
	if err := decode(r, &in); err != nil {
		return err
	}
	if err := in.validate(); err != nil {
		return err
	}
	uid := currentUser(r).ID
	cid, err := a.q.UpsertCheckin(r.Context(), db.UpsertCheckinParams{UserID: uid, GoalID: gid, Month: in.Month, Text: in.Text})
	if err != nil {
		return err // no rows: goal not found
	}
	row, err := a.q.GetCheckin(r.Context(), db.GetCheckinParams{ID: cid, GoalID: gid, UserID: uid})
	if err != nil {
		return err
	}
	a.publish(r, "goals", gid)
	return created(w, row)
}

func (a *App) updateCheckin(w http.ResponseWriter, r *http.Request) error {
	gid, err := pathID(r, "id")
	if err != nil {
		return err
	}
	cid, err := pathID(r, "cid")
	if err != nil {
		return err
	}
	uid := currentUser(r).ID
	cur, err := a.q.GetCheckin(r.Context(), db.GetCheckinParams{ID: cid, GoalID: gid, UserID: uid})
	if err != nil {
		return err
	}
	in := checkinInput{Month: cur.Month, Text: cur.Text}
	if err := decode(r, &in); err != nil {
		return err
	}
	if err := in.validate(); err != nil {
		return err
	}
	if _, err := a.q.UpdateCheckin(r.Context(), db.UpdateCheckinParams{ID: cid, GoalID: gid, UserID: uid, Month: in.Month, Text: in.Text}); err != nil {
		return err
	}
	row, err := a.q.GetCheckin(r.Context(), db.GetCheckinParams{ID: cid, GoalID: gid, UserID: uid})
	if err != nil {
		return err
	}
	a.publish(r, "goals", gid)
	return ok(w, row)
}

func (a *App) checkinOp(op func(ctx context.Context, cid, gid, u uuid.UUID) (int64, error)) handlerFunc {
	return func(w http.ResponseWriter, r *http.Request) error {
		gid, err := pathID(r, "id")
		if err != nil {
			return err
		}
		cid, err := pathID(r, "cid")
		if err != nil {
			return err
		}
		n, err := op(r.Context(), cid, gid, currentUser(r).ID)
		if err != nil {
			return err
		}
		if n == 0 {
			return errNotFound()
		}
		a.publish(r, "goals", gid)
		return noContent(w)
	}
}

func (a *App) deleteCheckin(w http.ResponseWriter, r *http.Request) error {
	return a.checkinOp(func(ctx context.Context, cid, gid, u uuid.UUID) (int64, error) {
		return a.q.SoftDeleteCheckin(ctx, db.SoftDeleteCheckinParams{ID: cid, GoalID: gid, UserID: u})
	})(w, r)
}

func (a *App) restoreCheckin(w http.ResponseWriter, r *http.Request) error {
	return a.checkinOp(func(ctx context.Context, cid, gid, u uuid.UUID) (int64, error) {
		return a.q.RestoreCheckin(ctx, db.RestoreCheckinParams{ID: cid, GoalID: gid, UserID: u})
	})(w, r)
}
