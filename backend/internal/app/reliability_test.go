package app

import (
	"bufio"
	"context"
	"io"
	"net"
	"net/http"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/google/uuid"
)

// parallel runs every fn at once and waits.
func parallel(fns ...func()) {
	var wg sync.WaitGroup
	for _, fn := range fns {
		wg.Add(1)
		go func() { defer wg.Done(); fn() }()
	}
	wg.Wait()
}

// Two fields saved at the same moment must both stick.
func TestConcurrentPatchesKeepBothFields(t *testing.T) {
	c := newUser(t)
	p := c.must(201, "POST", "/api/people", map[string]any{"name": "Ann"})
	id := p["id"].(string)
	co := c.must(201, "POST", "/api/commitments", map[string]any{"personId": id, "text": "x"})
	for i := range 25 {
		notes, status, due := uuid.NewString(), []string{"done", "open"}[i%2], "2026-12-"+[]string{"01", "02"}[i%2]
		name, theme := uuid.NewString(), []string{"dark", "light"}[i%2]
		parallel(
			func() { c.call("PATCH", "/api/commitments/"+co["id"].(string), map[string]any{"notes": notes}, nil) },
			func() { c.call("PATCH", "/api/commitments/"+co["id"].(string), map[string]any{"status": status}, nil) },
			func() { c.call("PATCH", "/api/commitments/"+co["id"].(string), map[string]any{"dueDate": due}, nil) },
		)
		got := c.must(200, "GET", "/api/commitments/"+co["id"].(string), nil)
		if got["notes"] != notes || got["status"] != status || got["dueDate"] != due {
			t.Fatalf("round %d: lost an update: %v", i, got)
		}
		parallel(
			func() { c.call("PATCH", "/api/me", map[string]any{"displayName": name}, nil) },
			func() { c.call("PATCH", "/api/me", map[string]any{"theme": theme}, nil) },
		)
		if me := c.must(200, "GET", "/api/me", nil); me["displayName"] != name || me["theme"] != theme {
			t.Fatalf("round %d: lost a setting: %v", i, me)
		}
		app.limiter = NewLimiter(120, time.Minute)
	}
}

// Starting several tasks at once: each request succeeds and one task runs.
func TestConcurrentStarts(t *testing.T) {
	c := newUser(t)
	ids := []string{}
	for _, n := range []string{"a", "b", "c", "d"} {
		ids = append(ids, c.must(201, "POST", "/api/entries", map[string]any{"text": n, "status": "open"})["id"].(string))
	}
	for round := range 10 {
		var mu sync.Mutex
		codes := []int{}
		fns := []func(){}
		for _, id := range ids {
			fns = append(fns, func() {
				code := c.call("POST", "/api/entries/"+id+"/transition", map[string]any{"to": "active"}, nil)
				mu.Lock()
				codes = append(codes, code)
				mu.Unlock()
			})
		}
		parallel(fns...)
		for _, code := range codes {
			// 409: the task was the one already running
			if code != 200 && !(round > 0 && code == 409) {
				t.Fatalf("round %d: codes %v", round, codes)
			}
		}
		if n := c.must(200, "GET", "/api/now", nil); n["active"] == nil {
			t.Fatalf("round %d: nothing runs", round)
		}
		app.limiter = NewLimiter(120, time.Minute)
	}
}

// Time on a deleted task must not block re-adding it elsewhere, and undo brings it back.
func TestDeletedTaskFreesItsTime(t *testing.T) {
	c := newUser(t)
	a := c.must(201, "POST", "/api/entries", map[string]any{"text": "wrong one", "status": "open"})["id"].(string)
	b := c.must(201, "POST", "/api/entries", map[string]any{"text": "right one", "status": "open"})["id"].(string)
	span := map[string]any{"startedAt": "2026-12-01T09:00:00Z", "endedAt": "2026-12-01T10:00:00Z"}
	c.must(201, "POST", "/api/entries/"+a+"/sessions", span)
	c.must(204, "DELETE", "/api/entries/"+a, nil)
	c.must(204, "POST", "/api/entries/"+a+"/restore", nil)
	if got := c.must(200, "GET", "/api/entries/"+a, nil); got["totalSeconds"] != float64(3600) {
		t.Fatalf("undo lost the time: %v", got)
	}
	c.must(204, "DELETE", "/api/entries/"+a, nil)
	c.must(201, "POST", "/api/entries/"+b+"/sessions", span)
}

func TestPurgeCoversTasks(t *testing.T) {
	c := newUser(t)
	ctx := context.Background()
	id := c.must(201, "POST", "/api/entries", map[string]any{"text": "old", "status": "open"})["id"].(string)
	c.must(201, "POST", "/api/entries/"+id+"/sessions", map[string]any{"startedAt": "2026-10-01T09:00:00Z", "endedAt": "2026-10-01T10:00:00Z"})
	if _, err := pool.Exec(ctx, `update entries set deleted_at = now() - interval '31 days' where id = $1`, id); err != nil {
		t.Fatal(err)
	}
	app.Purge(ctx)
	var n int
	if err := pool.QueryRow(ctx, `select (select count(*) from entries where id = $1) + (select count(*) from work_sessions where entry_id = $1)`, id).Scan(&n); err != nil || n != 0 {
		t.Fatalf("left %d rows, err %v", n, err)
	}
}

// An export taken while a timer runs keeps the time up to the export.
func TestExportKeepsRunningTime(t *testing.T) {
	c := newUser(t)
	id := c.must(201, "POST", "/api/entries", map[string]any{"text": "run", "status": "active"})["id"].(string)
	if _, err := pool.Exec(context.Background(), `update work_sessions set started_at = now() - interval '1 hour' where entry_id = $1`, id); err != nil {
		t.Fatal(err)
	}
	if _, err := pool.Exec(context.Background(), `update clock_periods set started_at = now() - interval '1 hour' where user_id = (select user_id from entries where id = $1)`, id); err != nil {
		t.Fatal(err)
	}
	dump := c.must(200, "GET", "/api/export.json", nil)
	d := newUser(t)
	d.must(200, "POST", "/api/import", dump)
	n := d.must(200, "GET", "/api/now", nil)
	q := n["queue"].([]any)[0].(map[string]any)
	if s := q["totalSeconds"].(float64); s < 3599 || s > 3700 {
		t.Fatalf("total %v", s)
	}
	if n["clock"] != nil {
		t.Fatalf("import left the clock running: %v", n["clock"])
	}
}

// Importing the same file again adds nothing and keeps later edits; what was
// deleted since comes back.
func TestImportTwice(t *testing.T) {
	a := newUser(t)
	p := a.must(201, "POST", "/api/people", map[string]any{"name": "Kim"})["id"]
	g := a.must(201, "POST", "/api/goals", map[string]any{"title": "Goal"})["id"].(string)
	a.must(201, "POST", "/api/goals/"+g+"/checkins", map[string]any{"text": "progress"})
	a.must(201, "POST", "/api/commitments", map[string]any{"personId": p, "text": "Owe"})
	keep := a.must(201, "POST", "/api/entries", map[string]any{"text": "Keep", "date": today(), "personIds": []any{p}})["id"].(string)
	a.must(201, "POST", "/api/entries/"+keep+"/win", map[string]any{"goalId": g})
	a.must(201, "POST", "/api/entries", map[string]any{"text": "Delete", "date": today()})
	file := a.must(200, "GET", "/api/export.json", nil)

	added := func(c *client, want map[string]float64) {
		t.Helper()
		counts := c.must(200, "POST", "/api/import", file)["counts"].(map[string]any)
		for k, n := range counts {
			if k != "peopleMerged" && n.(float64) != want[k] {
				t.Fatalf("%s: added %v, want %v (%v)", k, n, want[k], counts)
			}
		}
	}
	added(a, nil) // the account it came from has everything

	b := newUser(t)
	added(b, map[string]float64{"people": 1, "goals": 1, "goal_checkins": 1, "commitments": 1, "entries": 2, "entry_people": 1, "wins": 1})
	added(b, nil)

	person := items(b.must(200, "GET", "/api/people", nil))[0].(map[string]any)["id"].(string)
	b.must(200, "PATCH", "/api/people/"+person, map[string]any{"name": "Kimberly"})
	for _, x := range items(b.must(200, "GET", "/api/entries", nil)) {
		e := x.(map[string]any)
		if e["text"] == "Keep" {
			b.must(200, "PATCH", "/api/entries/"+e["id"].(string), map[string]any{"text": "Edited"})
		} else {
			b.must(204, "DELETE", "/api/entries/"+e["id"].(string), nil)
		}
	}
	added(b, map[string]float64{"entries": 1})
	added(b, nil)
	texts := map[any]int{}
	for _, x := range items(b.must(200, "GET", "/api/entries", nil)) {
		texts[x.(map[string]any)["text"]]++
	}
	if len(texts) != 2 || texts["Edited"] != 1 || texts["Delete"] != 1 {
		t.Fatalf("entries: %v", texts)
	}

	// a win written here for an entry whose imported win was deleted stays
	w := items(b.must(200, "GET", "/api/wins", nil))[0].(map[string]any)
	b.must(204, "DELETE", "/api/wins/"+w["id"].(string), nil)
	b.must(201, "POST", "/api/entries/"+w["entryId"].(string)+"/win", map[string]any{})
	added(b, map[string]float64{"wins": 1})
}

// Seconds are cut, not rounded, so a timer never steps back on a refetch.
func TestSecondsAreFloored(t *testing.T) {
	integration(t)
	var n int
	if err := pool.QueryRow(context.Background(), `select overlap_seconds('2026-12-01 09:00:00', '2026-12-01 09:00:10.9', '-infinity', 'infinity')`).Scan(&n); err != nil || n != 10 {
		t.Fatalf("got %d, err %v", n, err)
	}
}

// A client too slow to keep up is disconnected, so that it reconnects and
// reads everything again instead of silently missing a change.
func TestSlowSubscriberIsDisconnected(t *testing.T) {
	h := NewHub()
	u := uuid.New()
	ch, stop := h.Subscribe(u)
	defer stop()
	for range 100 {
		h.Publish(u, Event{})
	}
	n := 0
	for {
		select {
		case _, ok := <-ch:
			if !ok {
				return
			}
			n++
		case <-time.After(time.Second):
			t.Fatalf("stream still open after %d of 100 events", n)
		}
	}
}

// The server's ReadTimeout must not end an event stream.
func TestEventStreamOutlivesReadTimeout(t *testing.T) {
	c := newUser(t)
	s := &http.Server{Addr: "127.0.0.1:0", Handler: app.Handler(), ReadTimeout: 500 * time.Millisecond}
	ln := listen(t)
	go s.Serve(ln)
	defer s.Close()
	req, _ := http.NewRequest("GET", "http://"+ln.Addr().String()+"/api/events", nil)
	base, _ := http.NewRequest("GET", srv.URL, nil)
	for _, ck := range c.http.Jar.Cookies(base.URL) {
		req.AddCookie(ck)
	}
	res, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer res.Body.Close()
	got := make(chan bool, 1)
	go func() {
		sc := bufio.NewScanner(res.Body)
		for sc.Scan() {
			if strings.HasPrefix(sc.Text(), "data:") {
				got <- true
				return
			}
		}
		got <- false
	}()
	time.Sleep(1500 * time.Millisecond)
	c.must(201, "POST", "/api/entries", map[string]any{"text": "x", "date": "2026-12-01"})
	select {
	case ok := <-got:
		if !ok {
			t.Fatal("the stream was cut")
		}
	case <-time.After(3 * time.Second):
		t.Fatal("no event arrived")
	}
}

func listen(t *testing.T) net.Listener {
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	return ln
}

// Ending a session also ends its live updates, so the open tab finds out.
func TestSignOutEndsEventStreams(t *testing.T) {
	for _, end := range [][2]string{{"POST", "/auth/logout-all"}, {"POST", "/auth/logout"}} {
		c := newUser(t)
		res, err := c.http.Get(srv.URL + "/api/events")
		if err != nil {
			t.Fatal(err)
		}
		defer res.Body.Close()
		closed := make(chan struct{})
		go func() { _, _ = io.Copy(io.Discard, res.Body); close(closed) }()
		c.must(204, end[0], end[1], map[string]any{})
		select {
		case <-closed:
		case <-time.After(2 * time.Second):
			t.Fatalf("%s: the stream is still open", end[1])
		}
	}
}
