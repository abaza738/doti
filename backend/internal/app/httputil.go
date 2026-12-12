package app

import (
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"strconv"
	"strings"
	"unicode/utf8"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"workledger/internal/dates"
)

// apiError is rendered as { "error": { code, message, fields } }.
type apiError struct {
	Status  int               `json:"-"`
	Code    string            `json:"code"`
	Message string            `json:"message"`
	Fields  map[string]string `json:"fields,omitempty"`
}

func (e *apiError) Error() string { return e.Code + ": " + e.Message }

func errNotFound() *apiError {
	return &apiError{Status: 404, Code: "not_found", Message: "Not found."}
}
func errBadRequest(msg string) *apiError {
	return &apiError{Status: 400, Code: "bad_request", Message: msg}
}
func errConflict(msg string) *apiError {
	return &apiError{Status: 409, Code: "conflict", Message: msg}
}
func errField(field, msg string) *apiError {
	return &apiError{Status: 400, Code: "validation_failed", Message: msg, Fields: map[string]string{field: msg}}
}

// handlerFunc returns an error instead of writing one; serve renders it.
type handlerFunc func(w http.ResponseWriter, r *http.Request) error

func (a *App) serve(h handlerFunc) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if err := h(w, r); err != nil {
			a.writeError(w, r, err)
		}
	}
}

func (a *App) writeError(w http.ResponseWriter, r *http.Request, err error) {
	var ae *apiError
	var pgErr *pgconn.PgError
	switch {
	case errors.As(err, &ae):
	case errors.Is(err, pgx.ErrNoRows):
		ae = errNotFound()
	case errors.As(err, &pgErr) && pgErr.Code == "23P01": // exclusion constraint on sessions and clock periods
		ae = errConflict("That time overlaps another session.")
	case errors.As(err, &pgErr) && pgErr.Code == "23505":
		ae = errConflict("This conflicts with an existing item.")
	case errors.As(err, &pgErr) && (pgErr.Code == "23514" || pgErr.Code == "22P02"):
		ae = &apiError{Status: 400, Code: "validation_failed", Message: "Invalid value."}
	case r.Context().Err() != nil: // the browser left; nobody reads the answer
		return
	default:
		a.log.ErrorContext(r.Context(), "request failed", "err", err, "request_id", requestID(r))
		ae = &apiError{Status: 500, Code: "internal", Message: "Something went wrong. Try again."}
	}
	writeJSON(w, ae.Status, map[string]any{"error": ae})
}

func writeJSON(w http.ResponseWriter, status int, v any) error {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	if v == nil {
		return nil
	}
	return json.NewEncoder(w).Encode(v)
}

func ok(w http.ResponseWriter, v any) error      { return writeJSON(w, 200, v) }
func created(w http.ResponseWriter, v any) error { return writeJSON(w, 201, v) }
func noContent(w http.ResponseWriter) error {
	w.WriteHeader(204)
	return nil
}

// decode reads a JSON body into v. Fields already set on v survive when the
// body omits them, which is how PATCH works: load, decode over, validate.
func decode(r *http.Request, v any) error {
	const max = 10 << 20
	body, err := io.ReadAll(io.LimitReader(r.Body, max+1))
	if err != nil {
		return errBadRequest("Could not read the request body.")
	}
	if len(body) > max {
		return errBadRequest("That is too large. The limit is 10 MB.")
	}
	if len(strings.TrimSpace(string(body))) == 0 {
		return nil
	}
	if err := json.Unmarshal(body, v); err != nil {
		var te *json.UnmarshalTypeError
		if errors.As(err, &te) && te.Field != "" {
			return errField(te.Field, "Invalid value")
		}
		return &apiError{Status: 400, Code: "validation_failed", Message: err.Error()}
	}
	return nil
}

func pathID(r *http.Request, name string) (uuid.UUID, error) {
	id, err := uuid.Parse(r.PathValue(name))
	if err != nil {
		return uuid.Nil, errNotFound()
	}
	return id, nil
}

// page is offset pagination behind an opaque cursor.
// ponytail: offset cursors are O(offset); switch to keyset if lists reach 100k+ rows.
type page struct{ Limit, Offset int32 }

func parsePage(r *http.Request) (page, error) {
	p := page{Limit: 50}
	if s := r.URL.Query().Get("limit"); s != "" {
		n, err := strconv.Atoi(s)
		if err != nil || n < 1 || n > 200 {
			return p, errField("limit", "Limit must be between 1 and 200")
		}
		p.Limit = int32(n)
	}
	if c := r.URL.Query().Get("cursor"); c != "" {
		b, err := base64.RawURLEncoding.DecodeString(c)
		n, err2 := strconv.Atoi(string(b))
		if err != nil || err2 != nil || n < 0 {
			return p, errField("cursor", "Invalid cursor")
		}
		p.Offset = int32(n)
	}
	return p, nil
}

type pageResult[T any] struct {
	Items      []T     `json:"items"`
	NextCursor *string `json:"nextCursor"`
}

func paged[T any](p page, items []T) pageResult[T] {
	if items == nil {
		items = []T{}
	}
	res := pageResult[T]{Items: items}
	if int32(len(items)) == p.Limit {
		c := base64.RawURLEncoding.EncodeToString([]byte(strconv.Itoa(int(p.Offset + p.Limit))))
		res.NextCursor = &c
	}
	return res
}

func queryDate(r *http.Request, key string) (*dates.Date, error) {
	s := r.URL.Query().Get(key)
	if s == "" {
		return nil, nil
	}
	d, err := dates.Parse(s)
	if err != nil {
		return nil, errField(key, "Use YYYY-MM-DD")
	}
	return &d, nil
}

func queryUUID(r *http.Request, key string) (*uuid.UUID, error) {
	s := r.URL.Query().Get(key)
	if s == "" {
		return nil, nil
	}
	id, err := uuid.Parse(s)
	if err != nil {
		return nil, errField(key, "Invalid id")
	}
	return &id, nil
}

func queryStr(r *http.Request, key string) *string {
	if s := strings.TrimSpace(r.URL.Query().Get(key)); s != "" {
		return &s
	}
	return nil
}

// validator collects field errors. Its methods also trim strings in place.
type validator map[string]string

func (v validator) fail(field, msg string) {
	if _, ok := v[field]; !ok {
		v[field] = msg
	}
}

func (v validator) required(field string, s *string, max int) {
	*s = strings.TrimSpace(*s)
	switch {
	case *s == "":
		v.fail(field, "Required")
	case utf8.RuneCountInString(*s) > max:
		v.fail(field, fmt.Sprintf("Must be %d characters or fewer", max))
	}
}

// optional trims; an empty string becomes nil.
func (v validator) optional(field string, s **string, max int) {
	if *s == nil {
		return
	}
	t := strings.TrimSpace(**s)
	if t == "" {
		*s = nil
		return
	}
	*s = &t
	if utf8.RuneCountInString(t) > max {
		v.fail(field, fmt.Sprintf("Must be %d characters or fewer", max))
	}
}

func (v validator) oneOf(field, s string, allowed ...string) {
	for _, a := range allowed {
		if s == a {
			return
		}
	}
	v.fail(field, "Must be one of: "+strings.Join(allowed, ", "))
}

func (v validator) date(field string, d dates.Date) {
	if d.IsZero() {
		v.fail(field, "Required")
	}
}

// tags trims, drops empties and duplicates, and enforces 10 tags of 30 chars.
func (v validator) tags(field string, tags *[]string) {
	seen := map[string]bool{}
	out := []string{}
	for _, t := range *tags {
		t = strings.TrimSpace(t)
		if t == "" || seen[strings.ToLower(t)] {
			continue
		}
		seen[strings.ToLower(t)] = true
		if utf8.RuneCountInString(t) > 30 {
			v.fail(field, "Each tag must be 30 characters or fewer")
		}
		out = append(out, t)
	}
	if len(out) > 10 {
		v.fail(field, "Use 10 tags or fewer")
	}
	*tags = out
}

func (v validator) err() error {
	if len(v) == 0 {
		return nil
	}
	msg := "Check the highlighted fields."
	for _, m := range v {
		if len(v) == 1 {
			msg = m
		}
	}
	return &apiError{Status: 400, Code: "validation_failed", Message: msg, Fields: v}
}
