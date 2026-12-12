// Command seed fills the development database with sample data for the dev
// user. It replaces that user's existing data. It refuses to run in production.
package main

import (
	"context"
	"fmt"
	"os"
	"strings"
	"time"
	_ "time/tzdata"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"
	"workledger"
	"workledger/internal/dates"
	"workledger/internal/db"
)

func main() {
	if err := run(); err != nil {
		fmt.Fprintln(os.Stderr, "seed:", err)
		os.Exit(1)
	}
}

func run() error {
	if os.Getenv("APP_ENV") == "production" {
		return fmt.Errorf("refusing to seed with APP_ENV=production")
	}
	email := os.Getenv("SEED_EMAIL")
	if email == "" {
		email = strings.TrimSpace(strings.Split(os.Getenv("ALLOWED_EMAILS"), ",")[0])
	}
	if email == "" || os.Getenv("DATABASE_URL") == "" {
		return fmt.Errorf("set DATABASE_URL and SEED_EMAIL (or ALLOWED_EMAILS)")
	}
	ctx := context.Background()
	pool, err := pgxpool.New(ctx, os.Getenv("DATABASE_URL"))
	if err != nil {
		return err
	}
	defer pool.Close()
	if err := workledger.Migrate(ctx, pool); err != nil {
		return err
	}
	q := db.New(pool)
	u, err := q.GetUserByEmail(ctx, email)
	if err != nil {
		tz := os.Getenv("SEED_TZ")
		if tz == "" {
			tz = "Europe/Berlin"
		}
		name := "Dev User"
		u, err = q.CreateUser(ctx, db.CreateUserParams{Email: strings.ToLower(email), DisplayName: &name, TimeZone: tz})
		if err != nil {
			return err
		}
	}
	for _, t := range []string{"task_sessions", "clock_periods", "tasks", "wins", "goal_checkins", "goals", "commitments", "log_entries", "people", "weekly_reviews", "reminder_log"} {
		if _, err := pool.Exec(ctx, "delete from "+t+" where user_id = $1", u.ID); err != nil {
			return err
		}
	}
	loc, _ := time.LoadLocation(u.TimeZone)
	if loc == nil {
		loc = time.UTC
	}
	today := dates.Today(time.Now(), loc)
	s := func(v string) *string { return &v }
	d := func(offset int) *dates.Date { x := today.AddDays(offset); return &x }

	// people
	type person struct{ name, role, notes string }
	ps := []person{
		{"Sam Rivera", "Backend engineer", "Prefers Slack over email"},
		{"Priya Nair", "Engineering manager", "1:1 every other Tuesday"},
		{"Jonas Weber", "Product manager", ""},
		{"Mei Chen", "Designer", "Likes Figma comments over meetings"},
		{"Alex Kim", "SRE", "On call most Mondays"},
		{"Fatima Okafor", "Staff engineer", "Good sounding board for design docs"},
	}
	people := make([]uuid.UUID, len(ps))
	for i, p := range ps {
		var notes *string
		if p.notes != "" {
			notes = s(p.notes)
		}
		if people[i], err = q.CreatePerson(ctx, db.CreatePersonParams{UserID: u.ID, Name: p.name, Role: s(p.role), Notes: notes}); err != nil {
			return err
		}
	}

	// 40 log entries over the last 4 weeks, on workdays
	texts := []string{
		"Reviewed Sam's PR for the billing retries", "Unblocked the deploy pipeline after a flaky test", "Wrote the RFC for queue sharding",
		"Paired with Alex on the alert noise cleanup", "Fixed N+1 query on the orders page", "Demoed search to the product team",
		"Mentored a new hire through the codebase", "Cut CI time by caching Go modules", "1:1 with Priya about the promo packet",
		"Triaged incoming bugs for the sprint", "Shipped the export feature behind a flag", "Investigated p95 latency spike",
		"Updated the on-call runbook", "Design review for the settings page with Mei", "Migrated cron jobs to the new scheduler",
		"Wrote integration tests for the import flow", "Planned Q1 roadmap items with Jonas", "Removed dead feature flags",
		"Debugged a timezone bug in reminders", "Answered support escalations",
	}
	tags := [][]string{{"code-review"}, {"ci"}, {"design-doc"}, {"oncall"}, {"perf"}, {"demo"}, {"mentoring"}, {"ci", "perf"}, {"1:1"}, {}}
	var entries []uuid.UUID
	for i, day := 0, 0; len(entries) < 40; day++ {
		date := today.AddDays(-day)
		if !dates.IsWorkday(date, int(u.WeekStart)) {
			continue
		}
		for k := 0; k < 2 && len(entries) < 40; k++ {
			id, err := q.CreateLogEntry(ctx, db.CreateLogEntryParams{UserID: u.ID, Date: date, Text: texts[i%len(texts)], Tags: tags[i%len(tags)]})
			if err != nil {
				return err
			}
			who := []uuid.UUID{people[i%len(people)]}
			if i%9 == 8 {
				who = []uuid.UUID{people[1]} // the 1:1 entries are with Priya
			}
			if i%3 != 2 {
				if _, err := q.AddLogEntryPeople(ctx, db.AddLogEntryPeopleParams{LogEntryID: id, PersonIds: who, UserID: u.ID}); err != nil {
					return err
				}
			}
			entries = append(entries, id)
			i++
		}
	}

	// 12 commitments
	type cm struct {
		person    int
		direction string
		text      string
		due       *dates.Date
		status    string
		source    string
	}
	cms := []cm{
		{0, "i_owe", "Review the retry PR", d(-2), "open", "Code review"},
		{1, "i_owe", "Send self-review draft", d(-1), "open", "1:1"},
		{2, "i_owe", "Estimate the export epic", d(0), "open", "Meeting"},
		{3, "i_owe", "Feedback on settings mockups", d(1), "open", "Slack"},
		{4, "i_owe", "Write postmortem for Tuesday's outage", d(5), "open", "Email"},
		{5, "i_owe", "Read the caching design doc", nil, "open", "Slack"},
		{0, "i_owe", "Pair on flaky test", d(-6), "done", "Slack"},
		{0, "they_owe", "Benchmarks for the new index", d(-3), "open", "Code review"},
		{1, "they_owe", "Promo timeline details", d(3), "open", "1:1"},
		{2, "they_owe", "Final copy for the export dialog", nil, "open", "Meeting"},
		{4, "they_owe", "Access to the staging cluster", d(-8), "done", "Email"},
		{3, "they_owe", "Icon set for the tab bar", d(-4), "dropped", "Slack"},
	}
	for _, c := range cms {
		if _, err := q.CreateCommitment(ctx, db.CreateCommitmentParams{UserID: u.ID, PersonID: people[c.person], Direction: c.direction,
			Text: c.text, DueDate: c.due, Status: c.status, Source: s(c.source)}); err != nil {
			return err
		}
	}

	// 3 goals; check-ins for the last 2 months, one goal missing this month
	goalTitles := []struct{ title, desc string }{
		{"Lead the queue sharding project", "From the mid-year review"},
		{"Cut p95 latency on checkout below 300ms", "Agreed with Priya in our 1:1"},
		{"Mentor two engineers", ""},
	}
	goals := make([]uuid.UUID, 3)
	for i, g := range goalTitles {
		var desc *string
		if g.desc != "" {
			desc = s(g.desc)
		}
		if goals[i], err = q.CreateGoal(ctx, db.CreateGoalParams{UserID: u.ID, Title: g.title, Description: desc, Status: "active", TargetDate: d(90 + 30*i)}); err != nil {
			return err
		}
		months := []string{today.PrevMonthKey(), today.MonthKey()}
		if i == 2 {
			months = months[:1]
		}
		for _, m := range months {
			if _, err := q.UpsertCheckin(ctx, db.UpsertCheckinParams{UserID: u.ID, GoalID: goals[i], Month: m, Text: "Progress for " + m + ": steady, see wins."}); err != nil {
				return err
			}
		}
	}

	// 10 wins, some from log entries and linked to goals
	for i := 0; i < 10; i++ {
		var goal, entry *uuid.UUID
		if i%3 != 2 {
			goal = &goals[i%3]
		}
		date := today.AddDays(-3 * i)
		text := fmt.Sprintf("Win #%d: shipped an improvement", i+1)
		if i < 5 {
			entry = &entries[i*7]
			le, err := q.GetLogEntry(ctx, db.GetLogEntryParams{ID: *entry, UserID: u.ID})
			if err != nil {
				return err
			}
			text, date = le.Text, le.Date
		}
		var impact *string
		if i%2 == 0 {
			impact = s("Saved the team about two hours a week")
		}
		if _, err := q.CreateWin(ctx, db.CreateWinParams{UserID: u.ID, Text: text, Date: date, Impact: impact, GoalID: goal, LogEntryID: entry, Tags: []string{}}); err != nil {
			return err
		}
	}
	// tasks: two done yesterday with their time, a leftover, a parked one, today's queue
	at := func(dayOffset, h, m int) time.Time {
		n := time.Now().In(loc).AddDate(0, 0, dayOffset)
		return time.Date(n.Year(), n.Month(), n.Day(), h, m, 0, 0, loc)
	}
	clock, err := q.ClockIn(ctx, db.ClockInParams{UserID: u.ID, StartedAt: at(-1, 8, 50)})
	if err != nil {
		return err
	}
	end := at(-1, 17, 30)
	if err := q.EndClock(ctx, db.EndClockParams{EndedAt: &end, ID: clock.ID}); err != nil {
		return err
	}
	type task struct {
		title   string
		goal    *uuid.UUID
		planned int
		status  string
		from    [2]int // yesterday's session, hour and minute
		mins    int
	}
	for _, t := range []task{
		{"Review the export PR", &goals[0], -1, "done", [2]int{9, 0}, 50},
		{"Write the incident summary", nil, -1, "done", [2]int{10, 30}, 75},
		{"Update the onboarding doc", nil, -1, "open", [2]int{14, 0}, 30},
		{"Try the new chart library", nil, -1, "parked", [2]int{}, 0},
		{"Reply to Priya about the Q1 budget", nil, 0, "open", [2]int{}, 0},
		{"Prepare 1:1 notes for Sam", nil, 0, "open", [2]int{}, 0},
		{"Fix the flaky sign-in test", &goals[1], 0, "open", [2]int{}, 0},
	} {
		id, err := q.CreateTask(ctx, db.CreateTaskParams{UserID: u.ID, Title: t.title, Tags: []string{}, GoalID: t.goal, PlannedFor: *d(t.planned)})
		if err != nil {
			return err
		}
		if t.mins > 0 {
			start := at(-1, t.from[0], t.from[1])
			if _, err := q.AddTaskSession(ctx, db.AddTaskSessionParams{UserID: u.ID, TaskID: id, StartedAt: start, EndedAt: start.Add(time.Duration(t.mins) * time.Minute)}); err != nil {
				return err
			}
		}
		if t.status != "open" {
			var done *time.Time
			if t.status == "done" {
				x := at(-1, t.from[0], t.from[1]).Add(time.Duration(t.mins) * time.Minute)
				done = &x
			}
			if err := q.SetTaskState(ctx, db.SetTaskStateParams{Status: t.status, CompletedAt: done, PlannedFor: *d(t.planned), ID: id, UserID: u.ID}); err != nil {
				return err
			}
		}
	}
	fmt.Printf("seeded %s: 6 people, 40 log entries, 12 commitments, 3 goals, 10 wins, 7 tasks\n", email)
	return nil
}
