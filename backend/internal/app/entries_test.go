package app

import (
	"context"
	"errors"
	"slices"
	"sync"
	"testing"
	"time"

	"doti/internal/dates"
	"doti/internal/db"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgconn"
)

func TestSessionsCannotOverlap(t *testing.T) {
	integration(t)
	ctx := context.Background()
	var uid, tid uuid.UUID
	if err := pool.QueryRow(ctx, `insert into users (email) values ($1) returning id`, uuid.NewString()+"@x.test").Scan(&uid); err != nil {
		t.Fatal(err)
	}
	if err := pool.QueryRow(ctx, `insert into entries (user_id, text, date, status) values ($1, 'a', current_date, 'open') returning id`, uid).Scan(&tid); err != nil {
		t.Fatal(err)
	}
	ins := `insert into work_sessions (user_id, entry_id, started_at, ended_at) values ($1, $2, $3, $4)`
	t0 := time.Date(2026, 12, 1, 9, 0, 0, 0, time.UTC)
	if _, err := pool.Exec(ctx, ins, uid, tid, t0, t0.Add(time.Hour)); err != nil {
		t.Fatal(err)
	}
	var pgErr *pgconn.PgError
	_, err := pool.Exec(ctx, ins, uid, tid, t0.Add(30*time.Minute), nil) // open session overlapping
	if !errors.As(err, &pgErr) || pgErr.Code != "23P01" {
		t.Fatalf("want exclusion violation, got %v", err)
	}
	if _, err := pool.Exec(ctx, ins, uid, tid, t0.Add(time.Hour), nil); err != nil {
		t.Fatalf("touching ranges must be allowed: %v", err)
	}
	_, err = pool.Exec(ctx, ins, uid, tid, t0.Add(2*time.Hour), nil) // second running timer
	if !errors.As(err, &pgErr) || pgErr.Code != "23P01" {
		t.Fatalf("second open session accepted: %v", err)
	}
	// clock periods follow the same rule
	cins := `insert into clock_periods (user_id, started_at, ended_at) values ($1, $2, $3)`
	if _, err := pool.Exec(ctx, cins, uid, t0, nil); err != nil {
		t.Fatal(err)
	}
	_, err = pool.Exec(ctx, cins, uid, t0.Add(time.Minute), nil)
	if !errors.As(err, &pgErr) || pgErr.Code != "23P01" {
		t.Fatalf("second open clock period accepted: %v", err)
	}
}

func TestTaskTransitions(t *testing.T) {
	yes := [][2]string{{"open", "active"}, {"open", "parked"}, {"open", "done"}, {"open", "dropped"},
		{"active", "open"}, {"active", "parked"}, {"active", "done"}, {"active", "dropped"},
		{"parked", "open"}, {"parked", "active"}, {"parked", "parked"}, {"parked", "done"}, {"parked", "dropped"}, {"done", "open"}, {"dropped", "open"}}
	no := [][2]string{{"active", "active"}, {"done", "active"}, {"done", "parked"}, {"dropped", "active"}, {"open", "open"}, {"open", "bogus"}}
	for _, c := range yes {
		if !canTransition(c[0], c[1]) {
			t.Errorf("%s -> %s should be allowed", c[0], c[1])
		}
	}
	for _, c := range no {
		if canTransition(c[0], c[1]) {
			t.Errorf("%s -> %s should be refused", c[0], c[1])
		}
	}
}

func fieldErr(m map[string]any, field string) bool {
	e, _ := m["error"].(map[string]any)
	f, _ := e["fields"].(map[string]any)
	return f[field] != nil
}

func TestTaskLifecycle(t *testing.T) {
	c := newUser(t)
	a := c.must(201, "POST", "/api/entries", map[string]any{"text": " Write spec ", "tags": []string{"docs"}, "status": "open"})
	if a["text"] != "Write spec" || a["status"] != "open" || a["date"] != today() || a["runningSince"] != nil || a["totalSeconds"] != 0.0 {
		t.Fatalf("%v", a)
	}
	c.must(400, "POST", "/api/entries", map[string]any{"text": " ", "status": "open"})
	b := c.must(201, "POST", "/api/entries", map[string]any{"text": "Review PR", "status": "active"})
	if b["status"] != "active" || b["runningSince"] == nil {
		t.Fatalf("%v", b)
	}
	aid, bid := a["id"].(string), b["id"].(string)
	c.must(200, "POST", "/api/entries/"+aid+"/transition", map[string]any{"to": "active"})
	if got := c.must(200, "GET", "/api/entries/"+bid, nil); got["status"] != "open" || got["runningSince"] != nil {
		t.Fatalf("starting A must pause B: %v", got)
	}
	past := time.Now().Add(-time.Hour).UTC().Format(time.RFC3339)
	if e := c.must(400, "POST", "/api/entries/"+aid+"/transition", map[string]any{"to": "open", "at": past}); !fieldErr(e, "at") {
		t.Fatalf("at before start must fail: %v", e)
	}
	future := time.Now().Add(time.Hour).UTC().Format(time.RFC3339)
	if e := c.must(400, "POST", "/api/entries/"+aid+"/transition", map[string]any{"to": "open", "at": future}); !fieldErr(e, "at") {
		t.Fatalf("at in the future must fail: %v", e)
	}
	// PATCH edits fields, never the status
	pa := c.must(200, "PATCH", "/api/entries/"+aid, map[string]any{"text": "Write the spec", "status": "done", "estimateMin": 30})
	if pa["text"] != "Write the spec" || pa["status"] != "active" || pa["estimateMin"] != 30.0 {
		t.Fatalf("patch: %v", pa)
	}
	d := c.must(200, "POST", "/api/entries/"+aid+"/transition", map[string]any{"to": "done"})
	if d["status"] != "done" || d["completedAt"] == nil || d["runningSince"] != nil {
		t.Fatalf("%v", d)
	}
	c.must(409, "POST", "/api/entries/"+aid+"/transition", map[string]any{"to": "active"})
	c.must(400, "POST", "/api/entries/"+aid+"/transition", map[string]any{"to": "bogus"})
	tomorrow := dates.MustParse(today()).AddDays(1).String()
	p := c.must(200, "POST", "/api/entries/"+bid+"/transition", map[string]any{"to": "parked", "parkUntil": tomorrow})
	if p["status"] != "parked" || p["parkUntil"] != tomorrow {
		t.Fatalf("%v", p)
	}
	if n := len(items(c.must(200, "GET", "/api/entries?status=parked", nil))); n != 1 {
		t.Fatalf("parked filter: %d", n)
	}
	c.must(200, "POST", "/api/entries/"+bid+"/transition", map[string]any{"to": "active"})
	c.must(204, "DELETE", "/api/entries/"+bid, nil) // deleting a running task stops its session
	c.must(404, "GET", "/api/entries/"+bid, nil)
	n := c.must(201, "POST", "/api/entries", map[string]any{"text": "Next", "status": "active"}) // no overlap or active conflict left behind
	c.must(204, "POST", "/api/entries/"+bid+"/restore", nil)
	if got := c.must(200, "GET", "/api/entries/"+bid, nil); got["status"] != "open" {
		t.Fatalf("restored task must not run: %v", got)
	}
	// reorder
	c.must(204, "POST", "/api/entries/reorder", map[string]any{"ids": []any{n["id"], bid}})
	if got := c.must(200, "GET", "/api/entries/"+bid, nil); got["sortOrder"] != 2.0 {
		t.Fatalf("reorder: %v", got)
	}
	newUser(t).must(404, "GET", "/api/entries/"+aid, nil)
}

func TestStartTwiceIsSafe(t *testing.T) {
	c := newUser(t)
	x := c.must(201, "POST", "/api/entries", map[string]any{"text": "x", "status": "open"})["id"].(string)
	y := c.must(201, "POST", "/api/entries", map[string]any{"text": "y", "status": "open"})["id"].(string)
	var wg sync.WaitGroup
	for _, id := range []string{x, x, y, y, x, y} {
		wg.Add(1)
		go func(id string) {
			defer wg.Done()
			c.call("POST", "/api/entries/"+id+"/transition", map[string]any{"to": "active"}, nil)
		}(id)
	}
	wg.Wait()
	if n := len(items(c.must(200, "GET", "/api/entries?status=active", nil))); n != 1 {
		t.Fatalf("active tasks: %d", n)
	}
}

func TestClockInOut(t *testing.T) {
	c := newUser(t)
	c.must(201, "POST", "/api/clock/in", nil)
	c.must(409, "POST", "/api/clock/in", nil)
	id := c.must(201, "POST", "/api/entries", map[string]any{"text": "t", "status": "active"})["id"].(string)
	c.must(200, "POST", "/api/clock/out", nil)
	if got := c.must(200, "GET", "/api/entries/"+id, nil); got["status"] != "open" {
		t.Fatal("clock out must pause the task")
	}
	c.must(409, "POST", "/api/clock/out", nil)
	c.must(200, "POST", "/api/entries/"+id+"/transition", map[string]any{"to": "active"}) // clocks in again
	future := time.Now().Add(time.Hour).UTC().Format(time.RFC3339)
	if e := c.must(400, "POST", "/api/clock/out", map[string]any{"at": future}); !fieldErr(e, "at") {
		t.Fatalf("clock out in the future: %v", e)
	}
	c.must(200, "POST", "/api/clock/out", nil)
}

func ids(list any) []string {
	var out []string
	for _, x := range list.([]any) {
		out = append(out, x.(map[string]any)["id"].(string))
	}
	return out
}

func TestNow(t *testing.T) {
	c := newUser(t)
	ctx := context.Background()
	loc := mustLoc("Europe/Berlin")
	td := dates.MustParse(today())
	yesterday, tomorrow := td.AddDays(-1).String(), td.AddDays(1).String()

	now := c.must(200, "GET", "/api/now", nil)
	st, _ := time.Parse(time.RFC3339, now["serverNow"].(string))
	if d := time.Since(st); d > 5*time.Second || d < -5*time.Second || now["today"] != today() || now["clock"] != nil || now["active"] != nil {
		t.Fatalf("empty now: %v", now)
	}

	left := c.must(201, "POST", "/api/entries", map[string]any{"text": "From yesterday", "date": yesterday, "status": "open"})["id"].(string)
	now = c.must(200, "GET", "/api/now", nil)
	if !slices.Contains(ids(now["leftover"]), left) || slices.Contains(ids(now["queue"]), left) {
		t.Fatalf("leftover: %v", now)
	}
	c.must(200, "PATCH", "/api/entries/"+left, map[string]any{"date": today()})
	now = c.must(200, "GET", "/api/now", nil)
	if slices.Contains(ids(now["leftover"]), left) || !slices.Contains(ids(now["queue"]), left) {
		t.Fatalf("moved to today: %v", now)
	}

	back := c.must(201, "POST", "/api/entries", map[string]any{"text": "Back today", "status": "open"})["id"].(string)
	c.must(200, "POST", "/api/entries/"+back+"/transition", map[string]any{"to": "parked", "parkUntil": today()})
	later := c.must(201, "POST", "/api/entries", map[string]any{"text": "Later", "status": "open"})["id"].(string)
	c.must(200, "POST", "/api/entries/"+later+"/transition", map[string]any{"to": "parked", "parkUntil": tomorrow})
	fin := c.must(201, "POST", "/api/entries", map[string]any{"text": "Finished", "status": "active"})["id"].(string)
	c.must(200, "POST", "/api/entries/"+fin+"/transition", map[string]any{"to": "done"})
	run := c.must(201, "POST", "/api/entries", map[string]any{"text": "Running", "status": "active"})["id"].(string)
	now = c.must(200, "GET", "/api/now", nil)
	q := ids(now["queue"])
	if !slices.Contains(q, back) || slices.Contains(q, later) || slices.Contains(q, run) || !slices.Contains(ids(now["doneToday"]), fin) {
		t.Fatalf("queue/done: %v", now)
	}
	if now["active"].(map[string]any)["id"] != run || now["clock"] == nil || now["staleClock"] != false {
		t.Fatalf("active/clock: %v", now)
	}
	c.must(200, "POST", "/api/clock/out", nil)

	// a clock period left open since yesterday
	y17 := td.AddDays(-1).In(loc).Add(17 * time.Hour).UTC().Format(time.RFC3339)
	y18 := td.AddDays(-1).In(loc).Add(18 * time.Hour).UTC().Format(time.RFC3339)
	c2 := newUser(t)
	c2.must(201, "POST", "/api/clock/in", map[string]any{"at": y17})
	if now := c2.must(200, "GET", "/api/now", nil); now["staleClock"] != true {
		t.Fatalf("stale clock: %v", now)
	}
	c2.must(200, "POST", "/api/clock/out", map[string]any{"at": y18})
	if now := c2.must(200, "GET", "/api/now", nil); now["staleClock"] != false || now["clock"] != nil {
		t.Fatalf("after clock out: %v", now)
	}

	// a session across midnight counts only its part inside today
	mid := td.In(loc)
	if time.Now().Before(mid.Add(31 * time.Minute)) {
		t.Skip("too close to midnight for the split check")
	}
	split := c.must(201, "POST", "/api/entries", map[string]any{"text": "Late night", "status": "open"})["id"].(string)
	if _, err := pool.Exec(ctx, `insert into work_sessions (user_id, entry_id, started_at, ended_at)
		select user_id, id, $2, $3 from entries where id = $1`, split, mid.Add(-30*time.Minute), mid.Add(30*time.Minute)); err != nil {
		t.Fatal(err)
	}
	got := c.must(200, "GET", "/api/entries/"+split, nil)
	if got["todaySeconds"] != 1800.0 || got["totalSeconds"] != 3600.0 {
		t.Fatalf("midnight split: %v", got)
	}
	if now := c.must(200, "GET", "/api/now", nil); now["trackedSeconds"].(float64) < 1800 {
		t.Fatalf("tracked today: %v", now["trackedSeconds"])
	}
}

func TestSessionEdits(t *testing.T) {
	c := newUser(t)
	loc := mustLoc("Europe/Berlin")
	y := dates.MustParse(today()).AddDays(-1).In(loc)
	at := func(h, m int) string {
		return y.Add(time.Duration(h)*time.Hour + time.Duration(m)*time.Minute).UTC().Format(time.RFC3339)
	}
	id := c.must(201, "POST", "/api/entries", map[string]any{"text": "Past work", "status": "open"})["id"].(string)
	total := func() float64 { return c.must(200, "GET", "/api/entries/"+id, nil)["totalSeconds"].(float64) }

	s := c.must(201, "POST", "/api/entries/"+id+"/sessions", map[string]any{"startedAt": at(9, 0), "endedAt": at(10, 0)})
	if s["entryId"] != id || total() != 3600 {
		t.Fatalf("add: %v", s)
	}
	sid := s["id"].(string)
	if e := c.must(409, "POST", "/api/entries/"+id+"/sessions", map[string]any{"startedAt": at(9, 30), "endedAt": at(10, 30)}); e["error"].(map[string]any)["message"] != "That time overlaps another session." {
		t.Fatalf("overlap: %v", e)
	}
	if e := c.must(400, "POST", "/api/entries/"+id+"/sessions", map[string]any{"startedAt": at(12, 0), "endedAt": at(11, 0)}); !fieldErr(e, "endedAt") {
		t.Fatalf("end before start: %v", e)
	}
	future := time.Now().Add(time.Hour).UTC().Format(time.RFC3339)
	if e := c.must(400, "POST", "/api/entries/"+id+"/sessions", map[string]any{"startedAt": at(12, 0), "endedAt": future}); !fieldErr(e, "endedAt") {
		t.Fatalf("future end: %v", e)
	}
	c.must(400, "POST", "/api/entries/"+id+"/sessions", map[string]any{"startedAt": at(12, 0)})
	if got := c.must(200, "PATCH", "/api/work-sessions/"+sid, map[string]any{"endedAt": at(9, 45)}); got["endedAt"] == nil || total() != 2700 {
		t.Fatalf("patch: %v", got)
	}
	c.must(400, "PATCH", "/api/work-sessions/"+sid, map[string]any{"endedAt": nil})
	if list := c.must(200, "GET", "/api/entries/"+id+"/sessions", nil); len(items(list)) != 1 {
		t.Fatalf("list: %v", list)
	}
	c.must(204, "DELETE", "/api/work-sessions/"+sid, nil)
	if total() != 0 {
		t.Fatal("delete")
	}
	c.must(204, "POST", "/api/work-sessions/"+sid+"/restore", nil)
	if total() != 2700 {
		t.Fatal("restore")
	}
	// a running session can move its start, not end through PATCH
	c.must(200, "POST", "/api/entries/"+id+"/transition", map[string]any{"to": "active"})
	running := items(c.must(200, "GET", "/api/entries/"+id+"/sessions", nil))[0].(map[string]any)
	if running["endedAt"] != nil {
		t.Fatalf("newest first: %v", running)
	}
	earlier := time.Now().Add(-10 * time.Minute).UTC().Format(time.RFC3339)
	c.must(200, "PATCH", "/api/work-sessions/"+running["id"].(string), map[string]any{"startedAt": earlier})
	c.must(400, "PATCH", "/api/work-sessions/"+running["id"].(string), map[string]any{"endedAt": earlier})
	newUser(t).must(404, "PATCH", "/api/work-sessions/"+sid, map[string]any{"endedAt": at(9, 30)})
}

// One record the whole way: a finished task is the log entry, and reopening it
// takes it out of the log and back onto today.
func TestTaskIsLogEntry(t *testing.T) {
	c := newUser(t)
	sam := c.must(201, "POST", "/api/people", map[string]any{"name": "Sam"})["id"].(string)
	log := func() []any { return items(c.must(200, "GET", "/api/entries?status=done", nil)) }
	id := c.must(201, "POST", "/api/entries", map[string]any{"text": "Ship release", "tags": []string{"ops"}, "personIds": []string{sam}, "status": "active"})["id"].(string)
	if n := len(log()); n != 0 {
		t.Fatalf("unfinished entry in the log: %d", n)
	}
	c.must(409, "POST", "/api/entries/"+id+"/win", nil) // not finished yet
	c.must(200, "POST", "/api/entries/"+id+"/transition", map[string]any{"to": "done"})
	for range 2 { // finishing again must not add a second entry
		l := log()
		if len(l) != 1 {
			t.Fatalf("log: %v", l)
		}
		e := l[0].(map[string]any)
		if e["id"] != id || e["text"] != "Ship release" || e["date"] != today() || e["tags"].([]any)[0] != "ops" || e["personIds"].([]any)[0] != sam || e["completedAt"] == nil {
			t.Fatalf("entry: %v", e)
		}
		if r := c.must(200, "POST", "/api/entries/"+id+"/transition", map[string]any{"to": "open"}); r["completedAt"] != nil || len(log()) != 0 {
			t.Fatalf("reopened: %v", r)
		}
		c.must(200, "POST", "/api/entries/"+id+"/transition", map[string]any{"to": "done"})
	}

	// written down as already done: in the log and among today's finished
	free := c.must(201, "POST", "/api/entries", map[string]any{"text": "Helped Alex", "date": today()})
	if free["status"] != "done" || free["completedAt"] != nil {
		t.Fatalf("free entry: %v", free)
	}
	if now := c.must(200, "GET", "/api/now", nil); !slices.Contains(ids(now["doneToday"]), free["id"].(string)) || !slices.Contains(ids(now["doneToday"]), id) {
		t.Fatalf("done today: %v", now["doneToday"])
	}
	c.must(400, "POST", "/api/entries", map[string]any{"text": "x", "status": "parked"})

	// an older entry reopens onto today, and can go back to its own day
	old := dates.MustParse(today()).AddDays(-9).String()
	oid := c.must(201, "POST", "/api/entries", map[string]any{"text": "Old", "date": old})["id"].(string)
	if r := c.must(200, "POST", "/api/entries/"+oid+"/transition", map[string]any{"to": "open"}); r["date"] != today() || r["status"] != "open" {
		t.Fatalf("reopened old: %v", r)
	}
	if r := c.must(200, "POST", "/api/entries/"+oid+"/transition", map[string]any{"to": "done", "date": old}); r["date"] != old {
		t.Fatalf("back to its day: %v", r)
	}

	// finished for a moment yesterday: logged on that day
	y := dates.MustParse(today()).AddDays(-1)
	late := c.must(201, "POST", "/api/entries", map[string]any{"text": "Late", "status": "open"})["id"].(string)
	noon := y.In(mustLoc("Europe/Berlin")).Add(12 * time.Hour).UTC().Format(time.RFC3339)
	if r := c.must(200, "POST", "/api/entries/"+late+"/transition", map[string]any{"to": "done", "at": noon}); r["date"] != y.String() {
		t.Fatalf("finished yesterday: %v", r)
	}

	// a deleted goal clears from the entry, so it can still be edited
	g := c.must(201, "POST", "/api/goals", map[string]any{"title": "G"})["id"].(string)
	c.must(200, "PATCH", "/api/entries/"+id, map[string]any{"goalId": g})
	c.must(204, "DELETE", "/api/goals/"+g, nil)
	if r := c.must(200, "PATCH", "/api/entries/"+id, map[string]any{"notes": "n"}); r["goalId"] != nil || r["notes"] != "n" {
		t.Fatalf("deleted goal: %v", r)
	}
}

func TestSearchFindsTasks(t *testing.T) {
	c := newUser(t)
	open := c.must(201, "POST", "/api/entries", map[string]any{"text": "Zebra crossing", "status": "open"})["id"].(string)
	c.must(201, "POST", "/api/entries", map[string]any{"text": "Other", "notes": "about the zebra"})
	gone := c.must(201, "POST", "/api/entries", map[string]any{"text": "Zebra dropped", "status": "open"})["id"].(string)
	c.must(200, "POST", "/api/entries/"+gone+"/transition", map[string]any{"to": "dropped"})
	found := c.must(200, "GET", "/api/search?q=zebra", nil)["entries"].([]any)
	if len(found) != 2 || found[0].(map[string]any)["id"] != open || found[0].(map[string]any)["status"] != "open" {
		t.Fatalf("search: %v", found)
	}
}

func TestPlanImportRemapsEntries(t *testing.T) {
	g, cm, e1, e2, missing := uuid.New(), uuid.New(), uuid.New(), uuid.New(), uuid.New()
	p := uuid.New()
	start := time.Date(2026, 12, 1, 9, 0, 0, 0, time.UTC)
	in := ExportData{
		Version:     exportVersion,
		People:      []db.ExportPeopleRow{{ID: p, Name: "P"}},
		Commitments: []db.ExportCommitmentsRow{{ID: cm, PersonID: p}},
		Goals:       []db.ExportGoalsRow{{ID: g, Title: "G"}},
		Entries: []db.ExportEntriesRow{
			{ID: e1, Text: "T", Status: "active", GoalID: &g, CommitmentID: &cm},
			{ID: e2, Text: "U", Status: "done", GoalID: &missing},
		},
		WorkSessions: []db.ExportWorkSessionsRow{{ID: uuid.New(), EntryID: e1, StartedAt: start}, {ID: uuid.New(), EntryID: missing, StartedAt: start}},
		ClockPeriods: []db.ExportClockPeriodsRow{{ID: uuid.New(), StartedAt: start}},
	}
	d := planImport(in, accountState{userID: uuid.New()}).data
	if len(d.Entries) != 2 || len(d.WorkSessions) != 1 || len(d.ClockPeriods) != 1 {
		t.Fatalf("rows: %+v", d)
	}
	ne := d.Entries[0]
	if ne.ID == e1 || ne.Status != "open" || *ne.GoalID != d.Goals[0].ID || *ne.CommitmentID != d.Commitments[0].ID {
		t.Fatalf("entry: %+v", ne)
	}
	if d.Entries[1].GoalID != nil || d.Entries[1].Status != "done" {
		t.Fatalf("missing links must clear: %+v", d.Entries[1])
	}
	s := d.WorkSessions[0]
	if s.EntryID != ne.ID || s.EndedAt == nil || !s.EndedAt.Equal(start) {
		t.Fatalf("session: %+v", s)
	}
	if c := d.ClockPeriods[0]; c.EndedAt == nil || !c.EndedAt.Equal(start) {
		t.Fatalf("open clock period must close: %+v", c)
	}
}

func TestExportImportTime(t *testing.T) {
	a := newUser(t)
	id := a.must(201, "POST", "/api/entries", map[string]any{"text": "Exported", "status": "active"})["id"].(string)
	time.Sleep(1100 * time.Millisecond)
	orig := a.must(200, "POST", "/api/entries/"+id+"/transition", map[string]any{"to": "done"})
	a.must(200, "POST", "/api/clock/out", nil)
	var export map[string]any
	if code := a.call("GET", "/api/export.json", nil, &export); code != 200 {
		t.Fatal("export failed")
	}
	if len(export["entries"].([]any)) != 1 || len(export["work_sessions"].([]any)) != 1 || len(export["clock_periods"].([]any)) != 1 {
		t.Fatalf("export: %v", export)
	}
	b := newUser(t)
	if dry := b.must(200, "POST", "/api/import?dry_run=true", export); dry["counts"].(map[string]any)["entries"] != 1.0 {
		t.Fatalf("dry run: %v", dry)
	}
	b.must(200, "POST", "/api/import", export)
	list := items(b.must(200, "GET", "/api/entries", nil))
	if len(list) != 1 {
		t.Fatalf("imported: %v", list)
	}
	got := list[0].(map[string]any)
	if got["id"] == id || got["text"] != "Exported" || got["totalSeconds"] != orig["totalSeconds"] || got["totalSeconds"].(float64) < 1 {
		t.Fatalf("imported task: %v vs %v", got, orig)
	}
	export["version"] = 1
	b.must(400, "POST", "/api/import", export) // the file format from before tasks and the log were one
	export["version"] = exportVersion
	b.must(200, "POST", "/api/import", export) // importing twice adds nothing
	if list := items(b.must(200, "GET", "/api/entries", nil)); len(list) != 1 {
		t.Fatalf("imported twice: %v", list)
	}
}

func TestTaskBadgesAndReview(t *testing.T) {
	c := newUser(t)
	yesterday := dates.MustParse(today()).AddDays(-1).String()
	c.must(201, "POST", "/api/entries", map[string]any{"text": "Left", "date": yesterday, "status": "open"})
	if b := c.must(200, "GET", "/api/badges", nil); b["tasksLeftover"] != 1.0 {
		t.Fatalf("badges: %v", b)
	}
	p := c.must(201, "POST", "/api/entries", map[string]any{"text": "Parked", "status": "open"})["id"].(string)
	c.must(200, "POST", "/api/entries/"+p+"/transition", map[string]any{"to": "parked"})
	rv := c.must(200, "GET", "/api/review/current", nil)
	if !slices.Contains(ids(rv["parkedTasks"]), p) {
		t.Fatalf("review parked: %v", rv["parkedTasks"])
	}
}
