package app

import (
	"context"
	"math"
	"net/http"
	"strings"
	"time"

	"doti/internal/dates"
	"doti/internal/db"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
)

// sameEmail ignores case. The length check stops lookalike letters that fold to
// ASCII ones, such as the Kelvin sign for k: they take more bytes.
func sameEmail(a, b string) bool {
	return a != "" && len(a) == len(b) && strings.EqualFold(a, b)
}

// isAdmin: the user signed in with Google as ADMIN_EMAIL. The account's email is
// not enough, so test logins and other providers never make an admin.
func (a *App) isAdmin(ctx context.Context, user uuid.UUID) (bool, error) {
	if a.cfg.AdminEmail == "" {
		return false, nil
	}
	ids, err := a.q.ListIdentities(ctx, user)
	if err != nil {
		return false, err
	}
	for _, i := range ids {
		if i.Provider == "google" && sameEmail(a.cfg.AdminEmail, i.Email) {
			return true, nil
		}
	}
	return false, nil
}

// requireAdmin answers everyone else like an address that does not exist.
func (a *App) requireAdmin(next handlerFunc) handlerFunc {
	return func(w http.ResponseWriter, r *http.Request) error {
		admin, err := a.isAdmin(r.Context(), currentUser(r).ID)
		if err != nil {
			return err
		}
		if !admin {
			return errNotFound()
		}
		return next(w, r)
	}
}

// What the admin page gets: totals only. Never add a name, an email, a text or an id.
type adminStats struct {
	Daily    bool           `json:"daily"` // periods are days, not weeks
	Periods  []adminPeriod  `json:"periods"`
	People   adminPeople    `json:"people"`
	Started  adminStarted   `json:"started"`
	Features []adminFeature `json:"features"`
	Follow   adminFollow    `json:"followThrough"`
	Health   adminHealth    `json:"health"`
}

type adminPeriod struct {
	From     dates.Date `json:"from"`
	To       dates.Date `json:"to"`
	Active   int        `json:"active"`
	DaysUsed float64    `json:"daysUsed"` // in the 7 days up to To, per active person
	New      int        `json:"new"`
	Total    int        `json:"total"`
}

// adminPeople: the last 7 days, and the 7 days before them.
type adminPeople struct {
	Total          int     `json:"total"`
	New            int     `json:"new"`
	NewBefore      int     `json:"newBefore"`
	Active         int     `json:"active"`
	ActiveBefore   int     `json:"activeBefore"`
	DaysUsed       float64 `json:"daysUsed"`
	DaysUsedBefore float64 `json:"daysUsedBefore"`
}

type adminShare struct {
	Count int `json:"count"`
	Of    int `json:"of"`
}

type adminStarted struct {
	SignedUp     int        `json:"signedUp"`
	FinishedTask int        `json:"finishedTask"`
	Week2        adminShare `json:"week2"` // active 7 to 13 days after signing up
	Week4        adminShare `json:"week4"` // active 28 days or more after signing up
	Quiet        adminShare `json:"quiet"` // was active, but not in the last 14 days
}

// adminFeature: Last7 and Before7 are null when fewer than minPeople made them.
type adminFeature struct {
	Key     string `json:"key"`
	Tried   int    `json:"tried"`
	Still   int    `json:"still"` // used it in the last Window days
	Window  int    `json:"window"`
	Last7   *int   `json:"last7"`
	Before7 *int   `json:"before7"`
}

type adminFollow struct { // percent; null when fewer than minPeople are in it
	Tasks       *int `json:"tasks"`
	Commitments *int `json:"commitments"`
}

type adminHealth struct {
	Errors        int32      `json:"errors"`
	StuckClocks   int32      `json:"stuckClocks"`
	LastBackupAt  *time.Time `json:"lastBackupAt"`
	DatabaseBytes int64      `json:"databaseBytes"`
	OpenNow       int        `json:"openNow"`
}

// minPeople: an amount made by fewer people says too much about one of them.
const minPeople = 3

var adminFeatures = []struct {
	key    string
	window int
}{
	{"tasks", 7}, {"log", 7}, {"time", 7}, {"clock", 7}, {"commitments", 7},
	{"goals", 31}, // check-ins are monthly
	{"wins", 7}, {"reviews", 7},
}

func (a *App) adminStats(w http.ResponseWriter, r *http.Request) error {
	ctx := r.Context()
	loc := userLoc(currentUser(r))
	today, tz := dates.Today(a.now(), loc), loc.String()

	tx, err := a.pool.BeginTx(ctx, pgx.TxOptions{IsoLevel: pgx.RepeatableRead, AccessMode: pgx.ReadOnly})
	if err != nil {
		return err
	}
	defer tx.Rollback(ctx)
	if _, err := tx.Exec(ctx, "set local statement_timeout = '5s'"); err != nil {
		return err
	}
	q := a.q.WithTx(tx)
	users, err := q.AdminUsers(ctx, tz)
	if err != nil {
		return err
	}
	// ponytail: one row per user, feature and day, added up here; move the sums to SQL past a few thousand users.
	activity, err := q.AdminActivity(ctx, tz)
	if err != nil {
		return err
	}
	ft, err := q.AdminFollowThrough(ctx, db.AdminFollowThroughParams{Today: today, Tz: tz})
	if err != nil {
		return err
	}
	health, err := q.AdminHealth(ctx)
	if err != nil {
		return err
	}
	backups, err := q.AdminLastBackup(ctx)
	if err != nil {
		return err
	}

	s := summarize(today, users, activity)
	s.Follow = adminFollow{
		Tasks:       percent(ft.TasksDone, ft.Tasks, ft.TasksPeople),
		Commitments: percent(ft.CommitmentsKept, ft.Commitments, ft.CommitmentsPeople),
	}
	s.Health = adminHealth{Errors: health.Errors, StuckClocks: health.StuckClocks, DatabaseBytes: health.DatabaseBytes, OpenNow: a.hub.Users()}
	if len(backups) > 0 {
		s.Health.LastBackupAt = &backups[0]
	}
	return ok(w, s)
}

func percent(n, of, people int32) *int {
	if people < minPeople {
		return nil
	}
	p := int(math.Round(float64(n) / float64(of) * 100))
	return &p
}

// summarize turns rows per user and day into totals. A window of n days ends with
// its last day: the last 7 days are today and the 6 before it.
func summarize(today dates.Date, users []db.AdminUsersRow, activity []db.AdminActivityRow) adminStats {
	within := func(d, to dates.Date, days int) bool { return !d.After(to) && d.After(to.AddDays(-days)) }
	active := func(to dates.Date, days int) int {
		seen := map[uuid.UUID]bool{}
		for _, x := range activity {
			if within(x.Day, to, days) {
				seen[x.UserID] = true
			}
		}
		return len(seen)
	}
	daysUsed := func(to dates.Date) float64 {
		type userDay struct {
			user uuid.UUID
			day  dates.Date
		}
		seen := map[userDay]bool{}
		for _, x := range activity {
			if within(x.Day, to, 7) {
				seen[userDay{x.UserID, x.Day}] = true
			}
		}
		if len(seen) == 0 {
			return 0
		}
		return math.Round(float64(len(seen))/float64(active(to, 7))*10) / 10
	}
	joined := func(to dates.Date, days int) (n int) {
		for _, u := range users {
			if within(u.Day, to, days) {
				n++
			}
		}
		return n
	}

	s := adminStats{Periods: []adminPeriod{}, Features: []adminFeature{}}
	week := today.AddDays(-7)
	s.People = adminPeople{
		Total: len(users), New: joined(today, 7), NewBefore: joined(week, 7),
		Active: active(today, 7), ActiveBefore: active(week, 7),
		DaysUsed: daysUsed(today), DaysUsedBefore: daysUsed(week),
	}

	signup := map[uuid.UUID]dates.Date{}
	launch := today
	for _, u := range users {
		signup[u.ID] = u.Day
		if u.Day.Before(launch) {
			launch = u.Day
		}
	}
	size := 7
	if s.Daily = launch.DaysUntil(today) < 21; s.Daily {
		size = 1
	}
	for to := today; len(users) > 0 && !to.Before(launch) && len(s.Periods) < 12; to = to.AddDays(-size) {
		total := 0
		for _, u := range users {
			if !u.Day.After(to) {
				total++
			}
		}
		s.Periods = append([]adminPeriod{{From: to.AddDays(1 - size), To: to, Active: active(to, size),
			DaysUsed: daysUsed(to), New: joined(to, size), Total: total}}, s.Periods...)
	}

	finished, week2, week4 := map[uuid.UUID]bool{}, map[uuid.UUID]bool{}, map[uuid.UUID]bool{}
	last := map[uuid.UUID]dates.Date{}
	for _, x := range activity {
		since := signup[x.UserID].DaysUntil(x.Day)
		if x.Feature == "tasks" {
			finished[x.UserID] = true
		}
		if since >= 7 && since < 14 {
			week2[x.UserID] = true
		}
		if since >= 28 {
			week4[x.UserID] = true
		}
		if d, seen := last[x.UserID]; !seen || x.Day.After(d) {
			last[x.UserID] = x.Day
		}
	}
	s.Started = adminStarted{SignedUp: len(users), FinishedTask: len(finished)}
	for _, u := range users { // only those who have had the time to get there
		age := u.Day.DaysUntil(today)
		if age >= 14 {
			s.Started.Week2.Of++
			if week2[u.ID] {
				s.Started.Week2.Count++
			}
		}
		if age >= 35 {
			s.Started.Week4.Of++
			if week4[u.ID] {
				s.Started.Week4.Count++
			}
		}
	}
	s.Started.Quiet.Of = len(last)
	for _, d := range last {
		if d.DaysUntil(today) >= 14 {
			s.Started.Quiet.Count++
		}
	}

	for _, f := range adminFeatures {
		use := func(to dates.Date, days int) (int, *int) {
			people, amount := map[uuid.UUID]bool{}, 0.0
			for _, x := range activity {
				if x.Feature == f.key && within(x.Day, to, days) {
					people[x.UserID] = true
					amount += x.Amount
				}
			}
			if n := len(people); n > 0 && n < minPeople {
				return n, nil
			}
			if f.key == "time" {
				amount /= 3600
			}
			total := int(math.Round(amount))
			return len(people), &total
		}
		out := adminFeature{Key: f.key, Window: f.window}
		out.Tried, _ = use(today, launch.DaysUntil(today)+1)
		out.Still, _ = use(today, f.window)
		_, out.Last7 = use(today, 7)
		_, out.Before7 = use(week, 7)
		s.Features = append(s.Features, out)
	}
	return s
}

// countError adds one to today's failed requests, for the admin page.
func (a *App) countError() {
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
	defer cancel()
	if err := a.q.CountError(ctx); err != nil {
		a.log.Warn("counting an error failed", "err", err)
	}
}
