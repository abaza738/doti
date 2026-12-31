package app

import (
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"sync"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
)

type Event struct {
	Type     string `json:"type"`
	Resource string `json:"resource"`
	ID       string `json:"id"`
}

// Hub fans events out to every open stream of a user.
// ponytail: in-memory, single instance; use Postgres LISTEN/NOTIFY if the API ever runs as several replicas.
type Hub struct {
	mu   sync.Mutex
	subs map[uuid.UUID]map[chan Event]struct{}
}

func NewHub() *Hub { return &Hub{subs: map[uuid.UUID]map[chan Event]struct{}{}} }

func (h *Hub) Subscribe(user uuid.UUID) (chan Event, func()) {
	ch := make(chan Event, 32)
	h.mu.Lock()
	if h.subs[user] == nil {
		h.subs[user] = map[chan Event]struct{}{}
	}
	h.subs[user][ch] = struct{}{}
	h.mu.Unlock()
	return ch, func() {
		h.mu.Lock()
		delete(h.subs[user], ch)
		if len(h.subs[user]) == 0 {
			delete(h.subs, user)
		}
		h.mu.Unlock()
	}
}

// Users counts the people with the app open.
func (h *Hub) Users() int {
	h.mu.Lock()
	defer h.mu.Unlock()
	return len(h.subs)
}

func (h *Hub) Publish(user uuid.UUID, ev Event) {
	h.mu.Lock()
	defer h.mu.Unlock()
	for ch := range h.subs[user] {
		select {
		case ch <- ev:
		default: // slow client: end its stream; it reconnects and reads everything again
			delete(h.subs[user], ch)
			close(ch)
		}
	}
}

// Close ends every stream of a user. Tabs still signed in reconnect; the others
// find out that their session is over.
func (h *Hub) Close(user uuid.UUID) {
	h.mu.Lock()
	defer h.mu.Unlock()
	for ch := range h.subs[user] {
		close(ch)
	}
	delete(h.subs, user)
}

func (a *App) events(w http.ResponseWriter, r *http.Request) error {
	rc := http.NewResponseController(w)
	h := w.Header()
	h.Set("Content-Type", "text/event-stream")
	h.Set("Cache-Control", "no-cache")
	h.Set("X-Accel-Buffering", "no")
	w.WriteHeader(200)
	ch, unsubscribe := a.hub.Subscribe(currentUser(r).ID)
	defer unsubscribe()
	fmt.Fprint(w, "retry: 3000\n: connected\n\n")
	if err := rc.Flush(); err != nil {
		return nil
	}
	ping := time.NewTicker(25 * time.Second) // keeps proxies from closing an idle stream
	defer ping.Stop()
	for {
		select {
		case <-r.Context().Done():
			return nil
		case ev, open := <-ch:
			if !open {
				return nil
			}
			b, _ := json.Marshal(ev)
			fmt.Fprintf(w, "data: %s\n\n", b)
		case <-ping.C:
			if _, _, err := a.sessionUser(r); errors.Is(err, pgx.ErrNoRows) {
				return nil // the session expired
			}
			fmt.Fprint(w, "event: ping\ndata: 1\n\n") // the client reconnects when these stop
		}
		if err := rc.Flush(); err != nil {
			return nil
		}
	}
}

// Limiter is a fixed-window counter per key.
// ponytail: in-memory and per instance, as the spec allows.
type Limiter struct {
	mu     sync.Mutex
	max    int
	window time.Duration
	hits   map[string]*bucket
}

type bucket struct {
	start time.Time
	n     int
}

func NewLimiter(max int, window time.Duration) *Limiter {
	return &Limiter{max: max, window: window, hits: map[string]*bucket{}}
}

func (l *Limiter) Allow(key string) bool {
	l.mu.Lock()
	defer l.mu.Unlock()
	now := time.Now()
	b := l.hits[key]
	if b == nil || now.Sub(b.start) >= l.window {
		if len(l.hits) > 10000 { // drop stale buckets now and then
			for k, v := range l.hits {
				if now.Sub(v.start) >= l.window {
					delete(l.hits, k)
				}
			}
		}
		b = &bucket{start: now}
		l.hits[key] = b
	}
	b.n++
	return b.n <= l.max
}
