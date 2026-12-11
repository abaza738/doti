package app

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"net/http/cookiejar"
	"net/http/httptest"
	"os"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/testcontainers/testcontainers-go/modules/postgres"
	"workledger"
	"workledger/internal/config"
	"workledger/internal/dates"
)

const front = "http://ledger.test"

var (
	pool *pgxpool.Pool
	app  *App
	srv  *httptest.Server
	cfg  *config.Config
	mu   sync.Mutex
)

type fakeMailer struct {
	mu   sync.Mutex
	sent []Mail
}

func (f *fakeMailer) Send(_ context.Context, m Mail) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.sent = append(f.sent, m)
	return nil
}

func TestMain(m *testing.M) {
	if os.Getenv("SKIP_INTEGRATION") != "" {
		os.Exit(m.Run())
	}
	ctx := context.Background()
	ctr, err := postgres.Run(ctx, "postgres:16-alpine",
		postgres.WithDatabase("ledger"), postgres.WithUsername("ledger"), postgres.WithPassword("ledger"),
		postgres.BasicWaitStrategies())
	if err != nil {
		fmt.Println("postgres container:", err)
		os.Exit(1)
	}
	dsn, _ := ctr.ConnectionString(ctx, "sslmode=disable")
	pool, err = pgxpool.New(ctx, dsn)
	if err == nil {
		err = workledger.Migrate(ctx, pool)
	}
	if err != nil {
		fmt.Println("migrate:", err)
		os.Exit(1)
	}
	cfg = &config.Config{
		Env: "test", FrontendURL: front, APIURL: "http://api.test",
		SessionSecret: []byte(strings.Repeat("s", 32)), AllowedEmails: map[string]bool{},
	}
	app = New(cfg, pool, slog.New(slog.NewTextHandler(io.Discard, nil)), &fakeMailer{}, []byte("openapi: 3.1.0\n"))
	srv = httptest.NewServer(app.Handler())
	code := m.Run()
	srv.Close()
	pool.Close()
	_ = ctr.Terminate(ctx)
	os.Exit(code)
}

func integration(t *testing.T) {
	if pool == nil {
		t.Skip("SKIP_INTEGRATION set")
	}
}

type client struct {
	t     *testing.T
	http  *http.Client
	email string
}

func allow(email string) {
	mu.Lock()
	cfg.AllowedEmails[email] = true
	mu.Unlock()
}

// newUser signs in a fresh allowlisted user through the test-only endpoint.
func newUser(t *testing.T) *client {
	integration(t)
	jar, _ := cookiejar.New(nil)
	c := &client{t: t, http: &http.Client{Jar: jar, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }},
		email: fmt.Sprintf("u%s@example.com", uuid.NewString()[:8])}
	allow(c.email)
	if code := c.call("POST", "/auth/test-login", map[string]string{"email": c.email, "timeZone": "Europe/Berlin"}, nil); code != 204 {
		t.Fatalf("test login: %d", code)
	}
	return c
}

func (c *client) call(method, path string, body, out any) int {
	c.t.Helper()
	var rd io.Reader
	if body != nil {
		b, _ := json.Marshal(body)
		rd = bytes.NewReader(b)
	}
	req, _ := http.NewRequest(method, srv.URL+path, rd)
	req.Header.Set("Origin", front)
	req.Header.Set("Content-Type", "application/json")
	res, err := c.http.Do(req)
	if err != nil {
		c.t.Fatal(err)
	}
	defer res.Body.Close()
	raw, _ := io.ReadAll(res.Body)
	if out != nil && len(raw) > 0 {
		if err := json.Unmarshal(raw, out); err != nil {
			c.t.Fatalf("%s %s: decode %q: %v", method, path, raw, err)
		}
	}
	return res.StatusCode
}

// must calls and fails the test unless the status matches.
func (c *client) must(want int, method, path string, body any) map[string]any {
	c.t.Helper()
	var out map[string]any
	if got := c.call(method, path, body, &out); got != want {
		c.t.Fatalf("%s %s: status %d, want %d: %v", method, path, got, want, out)
	}
	return out
}

func items(m map[string]any) []any { return m["items"].([]any) }

func today() string { return dates.Today(time.Now(), mustLoc("Europe/Berlin")).String() }

func mustLoc(n string) *time.Location {
	l, _ := time.LoadLocation(n)
	return l
}

func TestAuthAndCSRF(t *testing.T) {
	c := newUser(t)
	// not signed in
	anon := &client{t: t, http: &http.Client{}}
	anon.must(401, "GET", "/api/me", nil)
	// allowlist
	if code := anon.call("POST", "/auth/test-login", map[string]string{"email": "stranger@example.com"}, nil); code != 403 {
		t.Fatalf("not allowed email: %d", code)
	}
	me := c.must(200, "GET", "/api/me", nil)
	if me["email"] != c.email || me["timeZone"] != "Europe/Berlin" || me["weekStart"] != 1.0 {
		t.Fatalf("me: %v", me)
	}
	// CSRF: bad origin
	req, _ := http.NewRequest("POST", srv.URL+"/api/people", strings.NewReader(`{"name":"X"}`))
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Origin", "https://evil.test")
	res, _ := c.http.Do(req)
	if res.StatusCode != 403 {
		t.Fatalf("bad origin: %d", res.StatusCode)
	}
	// CSRF: not JSON
	req, _ = http.NewRequest("POST", srv.URL+"/api/people", strings.NewReader(`name=X`))
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	req.Header.Set("Origin", front)
	res, _ = c.http.Do(req)
	if res.StatusCode != 403 {
		t.Fatalf("form post: %d", res.StatusCode)
	}
	// CORS preflight
	req, _ = http.NewRequest("OPTIONS", srv.URL+"/api/people", nil)
	req.Header.Set("Origin", front)
	res, _ = http.DefaultClient.Do(req)
	if res.StatusCode != 204 || res.Header.Get("Access-Control-Allow-Origin") != front || res.Header.Get("Access-Control-Allow-Credentials") != "true" {
		t.Fatalf("preflight: %d %v", res.StatusCode, res.Header)
	}
	if res.Header.Get("X-Request-ID") == "" || res.Header.Get("X-Content-Type-Options") != "nosniff" {
		t.Fatal("missing request id or security headers")
	}
	// settings
	c.must(200, "PATCH", "/api/me", map[string]any{"displayName": "  Me ", "theme": "dark", "digestTime": "08:30"})
	me = c.must(200, "GET", "/api/me", nil)
	if me["displayName"] != "Me" || me["theme"] != "dark" || me["digestTime"] != "08:30" {
		t.Fatalf("patch me: %v", me)
	}
	e := c.must(400, "PATCH", "/api/me", map[string]any{"timeZone": "Mars/Base"})
	if e["error"].(map[string]any)["fields"].(map[string]any)["timeZone"] == nil {
		t.Fatal("want field error")
	}
	// sessions: second device, sign it out from the first
	jar2, _ := cookiejar.New(nil)
	c2 := &client{t: t, http: &http.Client{Jar: jar2}, email: c.email}
	c2.must(204, "POST", "/auth/test-login", map[string]string{"email": c.email})
	ss := items(c.must(200, "GET", "/api/sessions", nil))
	if len(ss) != 2 {
		t.Fatalf("sessions: %v", ss)
	}
	for _, s := range ss {
		if !s.(map[string]any)["current"].(bool) {
			c.must(204, "DELETE", "/api/sessions/"+s.(map[string]any)["id"].(string), nil)
		}
	}
	c2.must(401, "GET", "/api/me", nil)
	c.must(204, "POST", "/auth/logout", nil)
	c.must(401, "GET", "/api/me", nil)
}

func TestLogWinGoalFlow(t *testing.T) {
	c := newUser(t)
	sam := c.must(201, "POST", "/api/people", map[string]any{"name": "Sam"})
	entry := c.must(201, "POST", "/api/log-entries", map[string]any{
		"date": today(), "text": " Reviewed Sam's PR ", "tags": []string{"review", "review", " deploy"}, "personIds": []any{sam["id"]},
	})
	if entry["text"] != "Reviewed Sam's PR" || len(entry["tags"].([]any)) != 2 || entry["personIds"].([]any)[0] != sam["id"] || entry["winId"] != nil {
		t.Fatalf("entry: %v", entry)
	}
	id := entry["id"].(string)
	goal := c.must(201, "POST", "/api/goals", map[string]any{"title": "Ship it"})
	win := c.must(201, "POST", "/api/log-entries/"+id+"/win", map[string]any{"goalId": goal["id"], "impact": "Faster deploys"})
	if win["logEntryId"] != id || win["goalId"] != goal["id"] || win["text"] != "Reviewed Sam's PR" {
		t.Fatalf("win: %v", win)
	}
	c.must(409, "POST", "/api/log-entries/"+id+"/win", nil)
	if got := c.must(200, "GET", "/api/log-entries/"+id, nil); got["winId"] != win["id"] {
		t.Fatal("entry should show saved as win")
	}
	if g := c.must(200, "GET", "/api/goals/"+goal["id"].(string), nil); g["winCount"] != 1.0 {
		t.Fatalf("goal win count: %v", g)
	}
	// filters
	if n := len(items(c.must(200, "GET", "/api/log-entries?tag=deploy", nil))); n != 1 {
		t.Fatalf("tag filter: %d", n)
	}
	if n := len(items(c.must(200, "GET", "/api/log-entries?person="+sam["id"].(string), nil))); n != 1 {
		t.Fatalf("person filter: %d", n)
	}
	if n := len(items(c.must(200, "GET", "/api/log-entries?to=2000-01-01", nil))); n != 0 {
		t.Fatalf("date filter: %d", n)
	}
	if n := len(items(c.must(200, "GET", "/api/wins?goal="+goal["id"].(string), nil))); n != 1 {
		t.Fatalf("wins goal filter: %d", n)
	}
	if n := len(items(c.must(200, "GET", "/api/wins?goal=none", nil))); n != 0 {
		t.Fatalf("wins none filter: %d", n)
	}
	// deleting the win brings back "Save as win"; undo brings it back
	c.must(204, "DELETE", "/api/wins/"+win["id"].(string), nil)
	if got := c.must(200, "GET", "/api/log-entries/"+id, nil); got["winId"] != nil {
		t.Fatal("deleted win should clear saved flag")
	}
	c.must(204, "POST", "/api/wins/"+win["id"].(string)+"/restore", nil)
	if got := c.must(200, "GET", "/api/log-entries/"+id, nil); got["winId"] != win["id"] {
		t.Fatal("restored win should set saved flag")
	}
	// delete a goal: wins unlink; restore relinks with check-ins
	c.must(201, "POST", "/api/goals/"+goal["id"].(string)+"/checkins", map[string]any{"text": "Started"})
	c.must(204, "DELETE", "/api/goals/"+goal["id"].(string), nil)
	if w := c.must(200, "GET", "/api/wins/"+win["id"].(string), nil); w["goalId"] != nil {
		t.Fatal("win should read unlinked while goal is deleted")
	}
	c.must(204, "POST", "/api/goals/"+goal["id"].(string)+"/restore", nil)
	g := c.must(200, "GET", "/api/goals/"+goal["id"].(string), nil)
	if len(g["checkins"].([]any)) != 1 {
		t.Fatalf("check-ins should come back: %v", g)
	}
	if w := c.must(200, "GET", "/api/wins/"+win["id"].(string), nil); w["goalId"] != goal["id"] {
		t.Fatal("win should relink")
	}
	// edit entry: people and text, validation
	c.must(400, "PATCH", "/api/log-entries/"+id, map[string]any{"text": "  "})
	upd := c.must(200, "PATCH", "/api/log-entries/"+id, map[string]any{"personIds": []any{}})
	if len(upd["personIds"].([]any)) != 0 || upd["text"] != "Reviewed Sam's PR" {
		t.Fatalf("patch: %v", upd)
	}
	c.must(400, "PATCH", "/api/log-entries/"+id, map[string]any{"personIds": []any{uuid.NewString()}})
	// delete + restore keeps id and links
	c.must(204, "DELETE", "/api/log-entries/"+id, nil)
	c.must(404, "GET", "/api/log-entries/"+id, nil)
	if w := c.must(200, "GET", "/api/wins/"+win["id"].(string), nil); w["logEntryId"] != nil {
		t.Fatal("win should hide deleted entry link")
	}
	c.must(204, "POST", "/api/log-entries/"+id+"/restore", nil)
	c.must(404, "POST", "/api/log-entries/"+id+"/restore", nil)
	if got := c.must(200, "GET", "/api/log-entries/"+id, nil); got["winId"] != win["id"] {
		t.Fatal("restore lost the link")
	}
	// stats
	st := c.must(200, "GET", "/api/stats/log", nil)
	if st["last7Days"] != 1.0 || st["streak"].(float64) < 0 || len(st["heatmap"].([]any)) < 78 {
		t.Fatalf("stats: %v", st)
	}
	// tags
	if tags := items(c.must(200, "GET", "/api/tags", nil)); len(tags) != 2 {
		t.Fatalf("tags: %v", tags)
	}
}

func TestPeopleAndCommitments(t *testing.T) {
	c := newUser(t)
	ann := c.must(201, "POST", "/api/people", map[string]any{"name": "Ann", "role": "PM"})
	c.must(400, "POST", "/api/people", map[string]any{"name": "ann"}) // case-insensitive unique
	yesterday := dates.MustParse(today()).AddDays(-1).String()
	cm := c.must(201, "POST", "/api/commitments", map[string]any{"personId": ann["id"], "text": "Send doc", "dueDate": yesterday, "source": "Slack"})
	c.must(201, "POST", "/api/commitments", map[string]any{"personId": ann["id"], "text": "Review RFC", "direction": "they_owe"})
	c.must(400, "POST", "/api/commitments", map[string]any{"personId": uuid.NewString(), "text": "x"})
	// undated items sort after dated ones, overdue first (NULLs must not jump the queue)
	undated := c.must(201, "POST", "/api/commitments", map[string]any{"personId": ann["id"], "text": "Someday"})
	later := c.must(201, "POST", "/api/commitments", map[string]any{"personId": ann["id"], "text": "Later", "dueDate": "2999-01-01"})
	order := items(c.must(200, "GET", "/api/commitments?status=open&direction=i_owe", nil))
	if len(order) != 3 || order[0].(map[string]any)["id"] != cm["id"] || order[1].(map[string]any)["id"] != later["id"] || order[2].(map[string]any)["id"] != undated["id"] {
		t.Fatalf("sort order: %v", order)
	}
	c.must(204, "DELETE", "/api/commitments/"+undated["id"].(string), nil)
	c.must(204, "DELETE", "/api/commitments/"+later["id"].(string), nil)
	b := c.must(200, "GET", "/api/badges", nil)
	if b["overdueIOwe"] != 1.0 {
		t.Fatalf("badge: %v", b)
	}
	p := c.must(200, "GET", "/api/people/"+ann["id"].(string), nil)
	if p["openIOwe"] != 1.0 || p["openTheyOwe"] != 1.0 {
		t.Fatalf("counts: %v", p)
	}
	c.must(409, "DELETE", "/api/people/"+ann["id"].(string), nil)
	done := c.must(200, "PATCH", "/api/commitments/"+cm["id"].(string), map[string]any{"status": "done"})
	if done["completedAt"] == nil {
		t.Fatal("completedAt not set")
	}
	if b := c.must(200, "GET", "/api/badges", nil); b["overdueIOwe"] != 0.0 {
		t.Fatalf("badge should clear: %v", b)
	}
	reopened := c.must(200, "PATCH", "/api/commitments/"+cm["id"].(string), map[string]any{"status": "open", "dueDate": nil})
	if reopened["completedAt"] != nil || reopened["dueDate"] != nil {
		t.Fatalf("reopen: %v", reopened)
	}
	if n := len(items(c.must(200, "GET", "/api/commitments?status=closed", nil))); n != 0 {
		t.Fatalf("closed: %d", n)
	}
	if n := len(items(c.must(200, "GET", "/api/commitments?direction=they_owe", nil))); n != 1 {
		t.Fatalf("direction: %d", n)
	}
	// 1:1 prep
	c.must(201, "POST", "/api/log-entries", map[string]any{"date": today(), "text": "Paired on API", "personIds": []any{ann["id"]}})
	prep := c.must(200, "GET", "/api/people/"+ann["id"].(string)+"/one-on-one", nil)
	if len(prep["iOwe"].([]any)) != 1 || len(prep["theyOwe"].([]any)) != 1 || len(prep["logEntries"].([]any)) != 1 {
		t.Fatalf("prep: %v", prep)
	}
	// archive, then delete after commitments are gone
	c.must(200, "PATCH", "/api/people/"+ann["id"].(string), map[string]any{"archived": true})
	if n := len(items(c.must(200, "GET", "/api/people?archived=false", nil))); n != 0 {
		t.Fatal("archived filter")
	}
	for _, it := range items(c.must(200, "GET", "/api/commitments?status=all", nil)) {
		c.must(204, "DELETE", "/api/commitments/"+it.(map[string]any)["id"].(string), nil)
	}
	c.must(204, "DELETE", "/api/people/"+ann["id"].(string), nil)
	// a commitment cannot come back while its person is deleted
	c.must(404, "POST", "/api/commitments/"+cm["id"].(string)+"/restore", nil)
	c.must(204, "POST", "/api/people/"+ann["id"].(string)+"/restore", nil)
	c.must(204, "POST", "/api/commitments/"+cm["id"].(string)+"/restore", nil)
}

func TestCheckinUpsert(t *testing.T) {
	c := newUser(t)
	g := c.must(201, "POST", "/api/goals", map[string]any{"title": "Mentor"})
	gid := g["id"].(string)
	if b := c.must(200, "GET", "/api/badges", nil); b["goalsMissingCheckin"] != 1.0 {
		t.Fatalf("badge: %v", b)
	}
	a := c.must(201, "POST", "/api/goals/"+gid+"/checkins", map[string]any{"text": "First"})
	b := c.must(201, "POST", "/api/goals/"+gid+"/checkins", map[string]any{"text": "Second"})
	if a["id"] != b["id"] || b["text"] != "Second" || a["month"] != today()[:7] {
		t.Fatalf("upsert: %v %v", a, b)
	}
	c.must(201, "POST", "/api/goals/"+gid+"/checkins", map[string]any{"text": "Old", "month": "2020-01"})
	if n := len(items(c.must(200, "GET", "/api/goals/"+gid+"/checkins", nil))); n != 2 {
		t.Fatalf("checkins: %d", n)
	}
	if b := c.must(200, "GET", "/api/badges", nil); b["goalsMissingCheckin"] != 0.0 {
		t.Fatalf("badge: %v", b)
	}
	cid := a["id"].(string)
	c.must(200, "PATCH", "/api/goals/"+gid+"/checkins/"+cid, map[string]any{"text": "Edited"})
	c.must(204, "DELETE", "/api/goals/"+gid+"/checkins/"+cid, nil)
	// a new check-in for the same month blocks restoring the old one
	c.must(201, "POST", "/api/goals/"+gid+"/checkins", map[string]any{"text": "Again"})
	c.must(409, "POST", "/api/goals/"+gid+"/checkins/"+cid+"/restore", nil)
	// reorder
	g2 := c.must(201, "POST", "/api/goals", map[string]any{"title": "Second"})
	c.must(204, "POST", "/api/goals/reorder", map[string]any{"ids": []any{g2["id"], gid}})
	list := items(c.must(200, "GET", "/api/goals", nil))
	if list[0].(map[string]any)["id"] != g2["id"] {
		t.Fatal("reorder failed")
	}
}

func TestIsolationBetweenUsers(t *testing.T) {
	a, b := newUser(t), newUser(t)
	p := a.must(201, "POST", "/api/people", map[string]any{"name": "Pat"})
	e := a.must(201, "POST", "/api/log-entries", map[string]any{"date": today(), "text": "secret", "personIds": []any{p["id"]}})
	cm := a.must(201, "POST", "/api/commitments", map[string]any{"personId": p["id"], "text": "secret"})
	g := a.must(201, "POST", "/api/goals", map[string]any{"title": "secret"})
	ci := a.must(201, "POST", "/api/goals/"+g["id"].(string)+"/checkins", map[string]any{"text": "secret"})
	w := a.must(201, "POST", "/api/wins", map[string]any{"text": "secret", "date": today()})
	rv := a.must(201, "POST", "/api/weekly-reviews", map[string]any{"weekStart": dates.WeekStart(dates.MustParse(today()), 1).String()})

	paths := []string{
		"/api/people/" + p["id"].(string), "/api/log-entries/" + e["id"].(string), "/api/commitments/" + cm["id"].(string),
		"/api/goals/" + g["id"].(string), "/api/goals/" + g["id"].(string) + "/checkins/" + ci["id"].(string),
		"/api/wins/" + w["id"].(string), "/api/weekly-reviews/" + rv["id"].(string),
	}
	for _, path := range paths {
		b.must(404, "GET", path, nil)
		b.must(404, "PATCH", path, map[string]any{"text": "mine"})
		b.must(404, "DELETE", path, nil)
		b.must(404, "POST", path+"/restore", nil)
	}
	b.must(404, "GET", "/api/goals/"+g["id"].(string)+"/checkins", nil)
	b.must(404, "POST", "/api/goals/"+g["id"].(string)+"/checkins", map[string]any{"text": "x"})
	b.must(404, "GET", "/api/people/"+p["id"].(string)+"/one-on-one", nil)
	b.must(404, "POST", "/api/log-entries/"+e["id"].(string)+"/win", nil)
	b.must(400, "POST", "/api/commitments", map[string]any{"personId": p["id"], "text": "x"})
	b.must(400, "POST", "/api/wins", map[string]any{"text": "x", "date": today(), "goalId": g["id"]})
	b.must(400, "POST", "/api/log-entries", map[string]any{"text": "x", "date": today(), "personIds": []any{p["id"]}})
	b.must(204, "POST", "/api/goals/reorder", map[string]any{"ids": []any{g["id"]}}) // no-op for others' ids
	for _, list := range []string{"/api/people", "/api/log-entries", "/api/commitments", "/api/goals", "/api/wins", "/api/weekly-reviews"} {
		if n := len(items(b.must(200, "GET", list, nil))); n != 0 {
			t.Fatalf("%s leaked %d rows", list, n)
		}
	}
	res := b.must(200, "GET", "/api/search?q=secret", nil)
	for k, v := range res {
		if len(v.([]any)) != 0 {
			t.Fatalf("search leaked %s", k)
		}
	}
	// and a still sees everything
	a.must(200, "GET", "/api/people/"+p["id"].(string), nil)
	if g := a.must(200, "GET", "/api/goals/"+g["id"].(string), nil); g["title"] != "secret" {
		t.Fatal("owner lost data")
	}
}

func TestSearchAndPagination(t *testing.T) {
	c := newUser(t)
	p := c.must(201, "POST", "/api/people", map[string]any{"name": "Jordan", "notes": "prefers Slack"})
	c.must(201, "POST", "/api/log-entries", map[string]any{"date": today(), "text": "Unblocked the deploy pipeline"})
	c.must(201, "POST", "/api/commitments", map[string]any{"personId": p["id"], "text": "Deploy checklist"})
	g := c.must(201, "POST", "/api/goals", map[string]any{"title": "Faster deploys"})
	c.must(201, "POST", "/api/goals/"+g["id"].(string)+"/checkins", map[string]any{"text": "Deploys down to 5 min"})
	c.must(201, "POST", "/api/wins", map[string]any{"text": "New pipeline", "impact": "deploys 3x faster", "date": today()})
	res := c.must(200, "GET", "/api/search?q=depl", nil)
	for _, k := range []string{"logEntries", "commitments", "goals", "checkins", "wins"} {
		if len(res[k].([]any)) != 1 {
			t.Fatalf("search %s: %v", k, res[k])
		}
	}
	if len(c.must(200, "GET", "/api/search?q=slack", nil)["people"].([]any)) != 1 {
		t.Fatal("people search by notes")
	}
	for i := 0; i < 5; i++ {
		c.must(201, "POST", "/api/log-entries", map[string]any{"date": today(), "text": fmt.Sprintf("entry %d", i)})
	}
	first := c.must(200, "GET", "/api/log-entries?limit=4", nil)
	if len(items(first)) != 4 || first["nextCursor"] == nil {
		t.Fatalf("page 1: %v", first)
	}
	second := c.must(200, "GET", "/api/log-entries?limit=4&cursor="+first["nextCursor"].(string), nil)
	if len(items(second)) != 2 || second["nextCursor"] != nil {
		t.Fatalf("page 2: %v", second)
	}
	c.must(400, "GET", "/api/log-entries?limit=500", nil)
}

func TestWeeklyReview(t *testing.T) {
	c := newUser(t)
	cur := c.must(200, "GET", "/api/review/current", nil)
	ws := cur["weekStart"].(string)
	if cur["review"] != nil || cur["previousWeekSkipped"] != false {
		t.Fatalf("review current: %v", cur)
	}
	p := c.must(201, "POST", "/api/people", map[string]any{"name": "Lee"})
	cm := c.must(201, "POST", "/api/commitments", map[string]any{"personId": p["id"], "text": "Draft plan"})
	c.must(201, "POST", "/api/commitments", map[string]any{"personId": p["id"], "text": "Feedback", "direction": "they_owe"})
	c.must(200, "PATCH", "/api/commitments/"+cm["id"].(string), map[string]any{"status": "done"})
	c.must(201, "POST", "/api/log-entries", map[string]any{"date": today(), "text": "Worked"})
	c.must(201, "POST", "/api/wins", map[string]any{"text": "Won", "date": today()})
	cur = c.must(200, "GET", "/api/review/current", nil)
	if len(cur["theyOwe"].([]any)) != 1 || len(cur["iOwe"].([]any)) != 0 || len(cur["commitmentsCreated"].([]any)) != 2 || len(cur["logEntries"].([]any)) != 1 {
		t.Fatalf("review data: %v", cur)
	}
	rv := c.must(201, "POST", "/api/weekly-reviews", map[string]any{"weekStart": ws, "notes": "Good week"})
	stats := rv["stats"].(map[string]any)
	if stats["logEntries"] != 1.0 || stats["commitmentsCompleted"] != 1.0 || stats["openIOwe"] != 0.0 ||
		stats["openTheyOwe"] != 1.0 || stats["winsAdded"] != 1.0 || rv["completedAt"] == nil {
		t.Fatalf("stats: %v", stats)
	}
	if hist := items(c.must(200, "GET", "/api/weekly-reviews", nil)); len(hist) != 1 {
		t.Fatal("history")
	}
	if b := c.must(200, "GET", "/api/badges", nil); b["reviewDue"] != false {
		t.Fatal("review done, badge should be off")
	}
	c.must(400, "POST", "/api/weekly-reviews", map[string]any{"weekStart": dates.MustParse(ws).AddDays(1).String()})
	c.must(200, "GET", "/api/review/week?start="+dates.MustParse(ws).AddDays(-7).String(), nil)
	// completing again updates the same row
	rv2 := c.must(201, "POST", "/api/weekly-reviews", map[string]any{"weekStart": ws, "notes": "Edited"})
	if rv2["id"] != rv["id"] || rv2["notes"] != "Edited" {
		t.Fatal("re-complete should upsert")
	}
}

func TestExportImport(t *testing.T) {
	a := newUser(t)
	p := a.must(201, "POST", "/api/people", map[string]any{"name": "Kim"})
	e := a.must(201, "POST", "/api/log-entries", map[string]any{"date": today(), "text": "Did a thing", "personIds": []any{p["id"]}, "tags": []string{"x"}})
	g := a.must(201, "POST", "/api/goals", map[string]any{"title": "Goal"})
	a.must(201, "POST", "/api/goals/"+g["id"].(string)+"/checkins", map[string]any{"text": "progress"})
	a.must(201, "POST", "/api/log-entries/"+e["id"].(string)+"/win", map[string]any{"goalId": g["id"]})
	a.must(201, "POST", "/api/commitments", map[string]any{"personId": p["id"], "text": "Owe"})
	var export map[string]any
	if code := a.call("GET", "/api/export.json", nil, &export); code != 200 {
		t.Fatal("export failed")
	}
	if len(export["people"].([]any)) != 1 || len(export["log_entry_people"].([]any)) != 1 {
		t.Fatalf("export: %v", export)
	}
	req, _ := http.NewRequest("GET", srv.URL+"/api/export.zip", nil)
	res, _ := a.http.Do(req)
	zipBody, _ := io.ReadAll(res.Body)
	if res.StatusCode != 200 || !bytes.HasPrefix(zipBody, []byte("PK")) {
		t.Fatal("zip export failed")
	}

	b := newUser(t)
	b.must(201, "POST", "/api/people", map[string]any{"name": "kim"}) // merges
	dry := b.must(200, "POST", "/api/import?dry_run=true", export)
	counts := dry["counts"].(map[string]any)
	if counts["people"] != 0.0 || counts["peopleMerged"] != 1.0 || counts["wins"] != 1.0 {
		t.Fatalf("dry run: %v", counts)
	}
	if n := len(items(b.must(200, "GET", "/api/log-entries", nil))); n != 0 {
		t.Fatal("dry run wrote data")
	}
	b.must(200, "POST", "/api/import", export)
	entries := items(b.must(200, "GET", "/api/log-entries", nil))
	if len(entries) != 1 {
		t.Fatal("import missing entries")
	}
	ne := entries[0].(map[string]any)
	if ne["id"] == e["id"] || ne["winId"] == nil || len(ne["personIds"].([]any)) != 1 {
		t.Fatalf("imported entry: %v", ne)
	}
	people := items(b.must(200, "GET", "/api/people", nil))
	if len(people) != 1 || people[0].(map[string]any)["openIOwe"] != 1.0 {
		t.Fatalf("merged person: %v", people)
	}
	goals := items(b.must(200, "GET", "/api/goals", nil))
	if goals[0].(map[string]any)["winCount"] != 1.0 || len(goals[0].(map[string]any)["checkins"].([]any)) != 1 {
		t.Fatalf("imported goal: %v", goals)
	}
	b.must(400, "POST", "/api/import", map[string]any{"version": 2})

	// delete account
	b.must(400, "DELETE", "/api/me", map[string]any{"confirm": "nope"})
	b.must(204, "DELETE", "/api/me", map[string]any{"confirm": "delete my data"})
	b.must(401, "GET", "/api/me", nil)
}

func TestRemindersSendOnceAcrossRestarts(t *testing.T) {
	c := newUser(t)
	c.must(200, "PATCH", "/api/me", map[string]any{
		"timeZone": "America/New_York", "reviewReminderEnabled": true, "reviewReminderTime": "15:00",
		"digestEnabled": true, "digestTime": "09:00",
	})
	p := c.must(201, "POST", "/api/people", map[string]any{"name": "Robin"})
	// 2026-12-11 is a Friday. 15:30 New York = 20:30 UTC.
	c.must(201, "POST", "/api/commitments", map[string]any{"personId": p["id"], "text": "Overdue thing", "dueDate": "2026-12-01"})
	friday := time.Date(2026, 12, 11, 20, 30, 0, 0, time.UTC)
	mailer := &fakeMailer{}
	mine := func() []Mail {
		var out []Mail
		for _, m := range mailer.sent {
			if m.To == c.email {
				out = append(out, m)
			}
		}
		return out
	}
	run := func(now time.Time) {
		// a fresh App each time: a restart keeps nothing in memory
		inst := New(cfg, pool, app.log, mailer, nil)
		inst.now = func() time.Time { return now }
		if err := inst.RunReminders(context.Background(), now); err != nil {
			t.Fatal(err)
		}
	}
	run(friday.Add(-4 * time.Hour)) // 11:30 local: digest only
	if got := mine(); len(got) != 1 || !strings.Contains(got[0].Text, "Overdue thing") {
		t.Fatalf("digest: %+v", got)
	}
	run(friday)
	run(friday.Add(time.Minute))
	run(friday.Add(2 * time.Hour))
	got := mine()
	if len(got) != 2 || got[1].Subject != "Time for your weekly review" || !strings.Contains(got[1].Text, "/api/unsubscribe?t=") {
		t.Fatalf("want digest + one review mail, got %d", len(got))
	}
	// one-click unsubscribe
	link := got[1].Text[strings.Index(got[1].Text, "/api/unsubscribe"):]
	link = strings.TrimSpace(link)
	res, err := c.http.Get(srv.URL + link)
	if err != nil || res.StatusCode != 302 {
		t.Fatalf("unsubscribe: %v %v", err, res)
	}
	if me := c.must(200, "GET", "/api/me", nil); me["reviewReminderEnabled"] != false || me["digestEnabled"] != true {
		t.Fatalf("unsubscribe should only turn off review: %v", me)
	}
	if r, _ := c.http.Get(srv.URL + "/api/unsubscribe?t=bogus"); r.StatusCode != 400 {
		t.Fatal("bogus token accepted")
	}
	// next Monday's digest goes out again, Saturday's does not
	run(friday.Add(24 * time.Hour).Add(-4 * time.Hour))
	if len(mine()) != 2 {
		t.Fatal("no digest on weekends")
	}
	run(friday.Add(72 * time.Hour).Add(-4 * time.Hour))
	if len(mine()) != 3 {
		t.Fatal("monday digest missing")
	}
}

func TestMiscEndpoints(t *testing.T) {
	c := newUser(t)
	res, _ := http.Get(srv.URL + "/healthz")
	if res.StatusCode != 200 {
		t.Fatal("healthz")
	}
	res, _ = http.Get(srv.URL + "/api/openapi.yaml")
	if res.StatusCode != 200 {
		t.Fatal("openapi")
	}
	c.must(404, "GET", "/api/nope", nil)
	c.must(404, "GET", "/api/log-entries/not-a-uuid", nil)
	c.must(204, "POST", "/api/me/test-email", nil)
	c.must(404, "GET", "/auth/unknown/start", nil)

	// SSE: a write from another session arrives on the stream
	req, _ := http.NewRequest("GET", srv.URL+"/api/events", nil)
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	res, err := c.http.Do(req.WithContext(ctx))
	if err != nil || res.Header.Get("Content-Type") != "text/event-stream" {
		t.Fatalf("events: %v", err)
	}
	got := make(chan string, 1)
	go func() {
		buf := make([]byte, 4096)
		var acc string
		for {
			n, err := res.Body.Read(buf)
			acc += string(buf[:n])
			if strings.Contains(acc, "data: ") {
				got <- acc
				return
			}
			if err != nil {
				return
			}
		}
	}()
	time.Sleep(100 * time.Millisecond)
	c.must(201, "POST", "/api/people", map[string]any{"name": "Live"})
	select {
	case s := <-got:
		if !strings.Contains(s, `"resource":"people"`) {
			t.Fatalf("event: %s", s)
		}
	case <-ctx.Done():
		t.Fatal("no event")
	}
}
