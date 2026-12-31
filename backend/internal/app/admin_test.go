package app

import (
	"context"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"doti/internal/config"
	"doti/internal/dates"
	"doti/internal/db"
	"github.com/google/uuid"
)

func TestSameEmail(t *testing.T) {
	for _, c := range []struct {
		a, b string
		want bool
	}{
		{"boss@example.com", "Boss@Example.com", true},
		{"boss@example.com", "other@example.com", false},
		{"kim@example.com", "\u212aim@example.com", false}, // Kelvin sign folds to k
		{"boss@example.com", "bo\u017fs@example.com", false},
		{"", "", false},
	} {
		if got := sameEmail(c.a, c.b); got != c.want {
			t.Errorf("sameEmail(%q, %q) = %v", c.a, c.b, got)
		}
	}
}

func TestAdminEmailConfig(t *testing.T) {
	for k, v := range map[string]string{
		"APP_ENV": "test", "DATABASE_URL": "x", "FRONTEND_URL": front, "API_URL": front,
		"SESSION_SECRET": strings.Repeat("s", 32), "ALLOWED_EMAILS": "*",
	} {
		t.Setenv(k, v)
	}
	for v, valid := range map[string]bool{
		"": true, "boss@example.com": true, " boss@example.com ": true,
		"*": false, "*@example.com": false, "a@example.com,b@example.com": false, "boss": false, "\u212aim@example.com": false,
	} {
		t.Setenv("ADMIN_EMAIL", v)
		c, err := config.Load()
		if (err == nil) != valid {
			t.Errorf("ADMIN_EMAIL=%q: err %v", v, err)
		}
		if err == nil && c.AdminEmail != strings.TrimSpace(v) {
			t.Errorf("ADMIN_EMAIL=%q read as %q", v, c.AdminEmail)
		}
	}
}

func setAdmin(t *testing.T, email string) {
	cfg.AdminEmail = email
	t.Cleanup(func() { cfg.AdminEmail = "" })
}

func identity(t *testing.T, c *client, provider, email string) uuid.UUID {
	t.Helper()
	id := uuid.MustParse(c.must(200, "GET", "/api/me", nil)["id"].(string))
	if err := app.q.CreateIdentity(context.Background(), db.CreateIdentityParams{
		UserID: id, Provider: provider, ProviderUserID: uuid.NewString(), Email: email}); err != nil {
		t.Fatal(err)
	}
	return id
}

func (c *client) raw(path string) (int, string) {
	res, err := c.http.Get(srv.URL + path)
	if err != nil {
		c.t.Fatal(err)
	}
	defer res.Body.Close()
	b, _ := io.ReadAll(res.Body)
	return res.StatusCode, string(b)
}

func TestAdminAccess(t *testing.T) {
	c := newUser(t)
	refused := func(why string) {
		t.Helper()
		code, body := c.raw("/api/admin/stats")
		_, unknown := c.raw("/api/no-such-address")
		if code != 404 || body != unknown {
			t.Fatalf("%s: %d %s", why, code, body)
		}
		if c.must(200, "GET", "/api/me", nil)["isAdmin"] != false {
			t.Fatalf("%s: isAdmin", why)
		}
	}
	(&client{t: t, http: &http.Client{}}).must(401, "GET", "/api/admin/stats", nil)
	refused("no admin set")
	setAdmin(t, c.email)
	refused("test login with the admin email")
	identity(t, c, "github", c.email)
	refused("GitHub identity")
	identity(t, c, "google", "someone-else@example.com")
	refused("Google identity with another email")
	identity(t, c, "google", c.email)
	c.must(200, "GET", "/api/admin/stats", nil)
	if c.must(200, "GET", "/api/me", nil)["isAdmin"] != true {
		t.Fatal("admin is not told so")
	}
	cfg.AdminEmail = ""
	refused("ADMIN_EMAIL removed")
}

func TestSummarize(t *testing.T) {
	now := dates.Today(time.Date(2027, 3, 19, 12, 0, 0, 0, time.UTC), time.UTC)
	ago := func(n int) dates.Date { return now.AddDays(-n) }

	empty := summarize(now, nil, nil)
	if empty.People.Total != 0 || !empty.Daily || len(empty.Features) != 8 || *empty.Features[0].Last7 != 0 {
		t.Fatalf("empty: %+v", empty)
	}

	a, b, c, d := uuid.New(), uuid.New(), uuid.New(), uuid.New()
	users := []db.AdminUsersRow{{ID: a, Day: ago(60)}, {ID: b, Day: ago(35)}, {ID: c, Day: ago(14)}, {ID: d, Day: ago(3)}}
	act := func(u uuid.UUID, f string, n int, amount float64) db.AdminActivityRow {
		return db.AdminActivityRow{UserID: u, Feature: f, Day: ago(n), Amount: amount}
	}
	s := summarize(now, users, []db.AdminActivityRow{
		act(a, "tasks", 60, 1), act(a, "tasks", 47, 2), // day 13: week 2; then quiet
		act(b, "tasks", 21, 1),                     // day 14: too late for week 2, too early for 4 weeks
		act(b, "tasks", 7, 1),                      // day 28, and just outside the last 7 days
		act(c, "tasks", 6, 5), act(c, "log", 6, 1), // one day of use, two features
		act(d, "tasks", 0, 1), act(d, "time", 1, 5400),
		act(d, "goals", 3, 1), act(b, "goals", 30, 1), act(a, "goals", 31, 1),
	})
	if s.Daily || len(s.Periods) != 9 || s.Periods[8].To != now || s.Periods[8].From != ago(6) {
		t.Fatalf("periods: %v %+v", s.Daily, s.Periods)
	}
	if s.People != (adminPeople{Total: 4, New: 1, NewBefore: 0, Active: 2, ActiveBefore: 1, DaysUsed: 2, DaysUsedBefore: 1}) {
		t.Fatalf("people: %+v", s.People)
	}
	if s.Started != (adminStarted{SignedUp: 4, FinishedTask: 4, Week2: adminShare{2, 3}, Week4: adminShare{2, 2}, Quiet: adminShare{1, 4}}) {
		t.Fatalf("started: %+v", s.Started)
	}
	f := map[string]adminFeature{}
	for _, x := range s.Features {
		f[x.Key] = x
	}
	if x := f["tasks"]; x.Tried != 4 || x.Still != 2 || x.Last7 != nil || x.Before7 != nil {
		t.Fatalf("two people's amount must be hidden: %+v", x)
	}
	if x := f["goals"]; x.Tried != 3 || x.Still != 2 || x.Window != 31 {
		t.Fatalf("goals: %+v", x)
	}
	if x := f["wins"]; x.Tried != 0 || x.Last7 == nil || *x.Last7 != 0 {
		t.Fatalf("nobody is a plain zero: %+v", x)
	}

	three := summarize(now, users[1:], []db.AdminActivityRow{act(b, "time", 1, 5400), act(c, "time", 1, 5400), act(d, "time", 1, 5400)})
	if x := three.Features[2]; x.Key != "time" || *x.Last7 != 5 { // 4.5 h, rounded
		t.Fatalf("hours: %+v", x)
	}
	young := summarize(now, users[2:], nil)
	if !young.Daily || len(young.Periods) != 12 || young.Periods[11].From != now {
		t.Fatalf("daily: %+v", young)
	}
}

func TestAdminStatsFromRows(t *testing.T) {
	c := newUser(t)
	setAdmin(t, c.email)
	id := identity(t, c, "google", c.email)
	ctx := context.Background()
	stats := func() (s adminStats) {
		t.Helper()
		if code := c.call("GET", "/api/admin/stats", nil, &s); code != 200 {
			t.Fatalf("stats: %d", code)
		}
		return s
	}
	tried := func(s adminStats, key string) int {
		for _, f := range s.Features {
			if f.Key == key {
				return f.Tried
			}
		}
		t.Fatal("no feature " + key)
		return 0
	}
	before := stats()
	exec := func(sql string, args ...any) {
		t.Helper()
		if _, err := pool.Exec(ctx, sql, args...); err != nil {
			t.Fatal(err)
		}
	}
	// history brought in from before the sign-up does not count
	exec(`insert into wins (user_id, text, date, created_at) values ($1, 'zebra secret', '2020-01-01', '2020-01-01')`, id)
	// a broken time zone and a clock left running
	exec(`update users set time_zone = 'Not/AZone', created_at = now() - interval '2 days' where id = $1`, id)
	exec(`insert into clock_periods (user_id, started_at) values ($1, now() - interval '17 hours')`, id)
	exec(`insert into entries (id, user_id, date, text, status, completed_at) values ($1, $1, current_date, 'zebra secret', 'done', now())`, id)
	exec(`insert into work_sessions (user_id, entry_id, started_at) values ($1, $1, now() - interval '30 hours')`, id)
	exec(`insert into backup_runs default values`)
	after := stats()
	for key, want := range map[string]int{"tasks": 1, "time": 1, "clock": 1, "wins": 0, "log": 0} {
		if got := tried(after, key) - tried(before, key); got != want {
			t.Errorf("%s: %d more people, want %d", key, got, want)
		}
	}
	if after.Health.StuckClocks != before.Health.StuckClocks+1 || after.Health.LastBackupAt == nil || after.Health.DatabaseBytes == 0 {
		t.Errorf("health: %+v", after.Health)
	}
	rows, err := app.q.AdminActivity(ctx, "UTC")
	if err != nil {
		t.Fatal(err)
	}
	for _, r := range rows {
		if r.UserID == id && r.Feature == "time" && r.Amount != 0 {
			t.Errorf("a running timer added %v seconds", r.Amount)
		}
	}
	_, body := c.raw("/api/admin/stats")
	for _, private := range []string{"@", "zebra", id.String(), "Europe", "Not/AZone"} {
		if strings.Contains(body, private) {
			t.Errorf("the answer contains %q: %s", private, body)
		}
	}
}

func TestServerErrorsAreCounted(t *testing.T) {
	integration(t)
	count := func() (n int) {
		_ = pool.QueryRow(context.Background(), "select coalesce(sum(count), 0) from error_counts").Scan(&n)
		return n
	}
	before := count()
	for _, code := range []int{200, 404, 500} {
		h := app.requestLog(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) { w.WriteHeader(code) }))
		h.ServeHTTP(httptest.NewRecorder(), httptest.NewRequest("GET", "/x", nil))
	}
	h := app.requestLog(http.HandlerFunc(func(http.ResponseWriter, *http.Request) { panic("boom") }))
	h.ServeHTTP(httptest.NewRecorder(), httptest.NewRequest("GET", "/x", nil))
	if got := count() - before; got != 2 {
		t.Fatalf("%d errors counted, want 2", got)
	}
}
