// Package app is the Work Ledger HTTP API: routes, middleware, handlers,
// realtime events and the reminder scheduler.
package app

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"log/slog"
	"net/http"
	"net/url"
	"strings"
	"sync"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"
	"golang.org/x/oauth2"
	"workledger/internal/config"
	"workledger/internal/db"
)

type App struct {
	cfg     *config.Config
	pool    *pgxpool.Pool
	q       *db.Queries
	log     *slog.Logger
	hub     *Hub
	limiter *Limiter
	mailer  Mailer
	oauth   map[string]*oauth2.Config
	openapi []byte
	now     func() time.Time
	writes  sync.Map // user id -> *sync.Mutex, see lockUser
	routes  []string // registered patterns, checked against openapi.yaml in tests
}

func New(cfg *config.Config, pool *pgxpool.Pool, log *slog.Logger, mailer Mailer, openapi []byte) *App {
	a := &App{
		cfg:     cfg,
		pool:    pool,
		q:       db.New(pool),
		log:     log,
		hub:     NewHub(),
		limiter: NewLimiter(120, time.Minute),
		mailer:  mailer,
		openapi: openapi,
		now:     time.Now,
	}
	a.initOAuth()
	return a
}

func (a *App) Handler() http.Handler {
	mux := http.NewServeMux()
	a.routes = nil
	h := func(pattern string, fn handlerFunc) {
		a.routes = append(a.routes, pattern)
		mux.Handle(pattern, a.serve(fn))
	}
	auth := func(pattern string, fn handlerFunc) {
		a.routes = append(a.routes, pattern)
		mux.Handle(pattern, a.requireAuth(a.serve(fn)))
	}

	h("GET /healthz", a.healthz)
	h("GET /api/openapi.yaml", a.openapiSpec)

	h("GET /auth/{provider}/start", a.oauthStart)
	h("GET /auth/{provider}/callback", a.oauthCallback)
	h("POST /auth/logout", a.logout)
	auth("POST /auth/logout-all", a.logoutAll)
	if a.cfg.Test() {
		h("POST /auth/test-login", a.testLogin)
	}
	h("GET /api/unsubscribe", a.unsubscribe)

	auth("GET /api/me", a.getMe)
	auth("PATCH /api/me", a.patchMe)
	auth("DELETE /api/me", a.deleteMe)
	auth("POST /api/me/test-email", a.sendTestEmail)
	auth("GET /api/sessions", a.listSessions)
	auth("DELETE /api/sessions/{id}", a.deleteSession)
	auth("GET /api/badges", a.badges)
	auth("GET /api/events", a.events)
	auth("GET /api/search", a.search)
	auth("GET /api/tags", a.listTags)

	auth("GET /api/log-entries", a.listLogEntries)
	auth("POST /api/log-entries", a.createLogEntry)
	auth("GET /api/log-entries/{id}", a.getLogEntry)
	auth("PATCH /api/log-entries/{id}", a.updateLogEntry)
	auth("DELETE /api/log-entries/{id}", a.deleteLogEntry)
	auth("POST /api/log-entries/{id}/restore", a.restoreLogEntry)
	auth("POST /api/log-entries/{id}/win", a.winFromLogEntry)
	auth("GET /api/stats/log", a.logStats)

	auth("GET /api/people", a.listPeople)
	auth("POST /api/people", a.createPerson)
	auth("GET /api/people/{id}", a.getPerson)
	auth("PATCH /api/people/{id}", a.updatePerson)
	auth("DELETE /api/people/{id}", a.deletePerson)
	auth("POST /api/people/{id}/restore", a.restorePerson)
	auth("GET /api/people/{id}/one-on-one", a.oneOnOne)

	auth("GET /api/commitments", a.listCommitments)
	auth("POST /api/commitments", a.createCommitment)
	auth("GET /api/commitments/{id}", a.getCommitment)
	auth("PATCH /api/commitments/{id}", a.updateCommitment)
	auth("DELETE /api/commitments/{id}", a.deleteCommitment)
	auth("POST /api/commitments/{id}/restore", a.restoreCommitment)

	auth("GET /api/goals", a.listGoals)
	auth("POST /api/goals", a.createGoal)
	auth("POST /api/goals/reorder", a.reorderGoals)
	auth("GET /api/goals/{id}", a.getGoal)
	auth("PATCH /api/goals/{id}", a.updateGoal)
	auth("DELETE /api/goals/{id}", a.deleteGoal)
	auth("POST /api/goals/{id}/restore", a.restoreGoal)
	auth("GET /api/goals/{id}/checkins", a.listCheckins)
	auth("POST /api/goals/{id}/checkins", a.upsertCheckin)
	auth("GET /api/goals/{id}/checkins/{cid}", a.getCheckin)
	auth("PATCH /api/goals/{id}/checkins/{cid}", a.updateCheckin)
	auth("DELETE /api/goals/{id}/checkins/{cid}", a.deleteCheckin)
	auth("POST /api/goals/{id}/checkins/{cid}/restore", a.restoreCheckin)

	auth("GET /api/wins", a.listWins)
	auth("POST /api/wins", a.createWin)
	auth("GET /api/wins/{id}", a.getWin)
	auth("PATCH /api/wins/{id}", a.updateWin)
	auth("DELETE /api/wins/{id}", a.deleteWin)
	auth("POST /api/wins/{id}/restore", a.restoreWin)

	auth("GET /api/weekly-reviews", a.listWeeklyReviews)
	auth("POST /api/weekly-reviews", a.completeWeeklyReview)
	auth("GET /api/weekly-reviews/{id}", a.getWeeklyReview)
	auth("PATCH /api/weekly-reviews/{id}", a.updateWeeklyReview)
	auth("DELETE /api/weekly-reviews/{id}", a.deleteWeeklyReview)
	auth("POST /api/weekly-reviews/{id}/restore", a.restoreWeeklyReview)
	auth("GET /api/review/current", a.reviewCurrent)
	auth("GET /api/review/week", a.reviewWeek)

	auth("GET /api/now", a.getNow)
	auth("GET /api/tasks", a.listTasks)
	auth("POST /api/tasks", a.createTask)
	auth("POST /api/tasks/reorder", a.reorderTasks)
	auth("GET /api/tasks/{id}", a.getTask)
	auth("PATCH /api/tasks/{id}", a.updateTask)
	auth("DELETE /api/tasks/{id}", a.deleteTask)
	auth("POST /api/tasks/{id}/restore", a.restoreTask)
	auth("POST /api/tasks/{id}/transition", a.transitionTask)
	auth("GET /api/tasks/{id}/sessions", a.listTaskSessions)
	auth("POST /api/tasks/{id}/sessions", a.addTaskSession)
	auth("PATCH /api/task-sessions/{id}", a.updateTaskSession)
	auth("DELETE /api/task-sessions/{id}", a.deleteTaskSession)
	auth("POST /api/task-sessions/{id}/restore", a.restoreTaskSession)
	auth("POST /api/clock/in", a.clockIn)
	auth("POST /api/clock/out", a.clockOut)

	auth("GET /api/export.json", a.exportJSON)
	auth("GET /api/export.zip", a.exportZIP)
	auth("POST /api/import", a.importData)

	mux.HandleFunc("/", func(w http.ResponseWriter, r *http.Request) {
		writeJSON(w, 404, map[string]any{"error": errNotFound()})
	})

	return a.requestLog(a.securityHeaders(a.cors(a.csrf(mux))))
}

func (a *App) healthz(w http.ResponseWriter, r *http.Request) error {
	ctx, cancel := context.WithTimeout(r.Context(), 2*time.Second)
	defer cancel()
	if err := a.pool.Ping(ctx); err != nil {
		return err
	}
	w.Header().Set("Content-Type", "text/plain")
	_, err := w.Write([]byte("ok"))
	return err
}

func (a *App) openapiSpec(w http.ResponseWriter, r *http.Request) error {
	w.Header().Set("Content-Type", "application/yaml")
	_, err := w.Write(a.openapi)
	return err
}

// --- middleware ---

type ctxKey int

const (
	keyRequestID ctxKey = iota
	keyUser
	keySession
)

func requestID(r *http.Request) string {
	s, _ := r.Context().Value(keyRequestID).(string)
	return s
}

type statusRecorder struct {
	http.ResponseWriter
	status int
}

func (s *statusRecorder) WriteHeader(code int) {
	s.status = code
	s.ResponseWriter.WriteHeader(code)
}
func (s *statusRecorder) Unwrap() http.ResponseWriter { return s.ResponseWriter }

func (a *App) requestLog(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		id := r.Header.Get("X-Request-ID")
		if id == "" || len(id) > 64 {
			b := make([]byte, 8)
			rand.Read(b)
			id = hex.EncodeToString(b)
		}
		w.Header().Set("X-Request-ID", id)
		r = r.WithContext(context.WithValue(r.Context(), keyRequestID, id))
		rec := &statusRecorder{ResponseWriter: w, status: 200}
		start := time.Now()
		defer func() {
			if p := recover(); p != nil {
				a.log.Error("panic", "panic", p, "request_id", id)
				if rec.status == 200 {
					writeJSON(rec, 500, map[string]any{"error": apiError{Code: "internal", Message: "Something went wrong. Try again."}})
				}
			}
			if r.URL.Path != "/healthz" {
				a.log.Info("request", "method", r.Method, "path", r.URL.Path, "status", rec.status,
					"duration_ms", time.Since(start).Milliseconds(), "request_id", id)
			}
		}()
		next.ServeHTTP(rec, r)
	})
}

func (a *App) securityHeaders(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		h := w.Header()
		h.Set("X-Content-Type-Options", "nosniff")
		h.Set("Referrer-Policy", "strict-origin-when-cross-origin")
		h.Set("X-Frame-Options", "DENY")
		h.Set("Cache-Control", "no-store")
		next.ServeHTTP(w, r)
	})
}

func (a *App) originAllowed(origin string) bool {
	if origin == "" {
		return false
	}
	if origin == a.cfg.FrontendURL {
		return true
	}
	if a.cfg.Dev() {
		u, err := url.Parse(origin)
		return err == nil && (u.Hostname() == "localhost" || u.Hostname() == "127.0.0.1")
	}
	return false
}

func (a *App) cors(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		origin := r.Header.Get("Origin")
		w.Header().Add("Vary", "Origin")
		if a.originAllowed(origin) {
			h := w.Header()
			h.Set("Access-Control-Allow-Origin", origin)
			h.Set("Access-Control-Allow-Credentials", "true")
			h.Set("Access-Control-Expose-Headers", "X-Request-ID")
			if r.Method == http.MethodOptions {
				h.Set("Access-Control-Allow-Methods", "GET, POST, PATCH, DELETE")
				h.Set("Access-Control-Allow-Headers", "Content-Type, X-Request-ID")
				h.Set("Access-Control-Max-Age", "600")
				w.WriteHeader(204)
				return
			}
		} else if r.Method == http.MethodOptions {
			w.WriteHeader(403)
			return
		}
		next.ServeHTTP(w, r)
	})
}

// csrf: state-changing requests must be JSON and come from the frontend origin.
func (a *App) csrf(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.Method {
		case http.MethodGet, http.MethodHead, http.MethodOptions:
			next.ServeHTTP(w, r)
			return
		}
		if a.cfg.Test() && r.URL.Path == "/auth/test-login" {
			next.ServeHTTP(w, r)
			return
		}
		ct := r.Header.Get("Content-Type")
		if !a.originAllowed(r.Header.Get("Origin")) || !strings.HasPrefix(strings.ToLower(ct), "application/json") {
			writeJSON(w, 403, map[string]any{"error": apiError{Code: "forbidden", Message: "Request blocked by CSRF protection."}})
			return
		}
		next.ServeHTTP(w, r)
	})
}

// lockUser lets one write per user run at a time. A PATCH reads the row, applies
// the body and writes the row back, so two at once would lose one's change.
// ponytail: in-memory, single instance, like Hub; use pg_advisory_lock with several replicas.
func (a *App) lockUser(id uuid.UUID) (unlock func()) {
	m, _ := a.writes.LoadOrStore(id, &sync.Mutex{})
	m.(*sync.Mutex).Lock()
	return m.(*sync.Mutex).Unlock
}

// publish tells every open event stream of the user that a resource changed.
func (a *App) publish(r *http.Request, resource string, id uuid.UUID) {
	a.hub.Publish(currentUser(r).ID, Event{Type: "changed", Resource: resource, ID: id.String()})
}
