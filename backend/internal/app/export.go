package app

import (
	"archive/zip"
	"context"
	"encoding/csv"
	"encoding/json"
	"fmt"
	"net/http"
	"reflect"
	"strings"
	"time"

	"github.com/google/uuid"
	"workledger/internal/db"
)

// ExportData is the export file format: one array per table.
type ExportData struct {
	Version        int                        `json:"version"`
	ExportedAt     time.Time                  `json:"exportedAt"`
	People         []db.ExportPeopleRow       `json:"people"`
	LogEntries     []db.ExportLogEntriesRow   `json:"log_entries"`
	LogEntryPeople []db.LogEntryPerson        `json:"log_entry_people"`
	Commitments    []db.ExportCommitmentsRow  `json:"commitments"`
	Goals          []db.ExportGoalsRow        `json:"goals"`
	GoalCheckins   []db.ExportGoalCheckinsRow `json:"goal_checkins"`
	Wins           []db.ExportWinsRow         `json:"wins"`
	WeeklyReviews  []db.WeeklyReview          `json:"weekly_reviews"`
	Tasks          []db.ExportTasksRow        `json:"tasks"`
	TaskSessions   []db.ExportTaskSessionsRow `json:"task_sessions"`
	ClockPeriods   []db.ExportClockPeriodsRow `json:"clock_periods"`
}

func (a *App) collectExport(ctx context.Context, uid uuid.UUID) (ExportData, error) {
	d := ExportData{Version: 1, ExportedAt: a.now().UTC()}
	var err error
	steps := []func() error{
		func() error { d.People, err = a.q.ExportPeople(ctx, uid); return err },
		func() error { d.LogEntries, err = a.q.ExportLogEntries(ctx, uid); return err },
		func() error { d.LogEntryPeople, err = a.q.ExportLogEntryPeople(ctx, uid); return err },
		func() error { d.Commitments, err = a.q.ExportCommitments(ctx, uid); return err },
		func() error { d.Goals, err = a.q.ExportGoals(ctx, uid); return err },
		func() error { d.GoalCheckins, err = a.q.ExportGoalCheckins(ctx, uid); return err },
		func() error { d.Wins, err = a.q.ExportWins(ctx, uid); return err },
		func() error { d.WeeklyReviews, err = a.q.ExportWeeklyReviews(ctx, uid); return err },
		func() error { d.Tasks, err = a.q.ExportTasks(ctx, uid); return err },
		func() error { d.TaskSessions, err = a.q.ExportTaskSessions(ctx, uid); return err },
		func() error { d.ClockPeriods, err = a.q.ExportClockPeriods(ctx, uid); return err },
	}
	for _, s := range steps {
		if err := s(); err != nil {
			return d, err
		}
	}
	return d, nil
}

func exportName(ext string, now time.Time) string {
	return fmt.Sprintf("work-ledger-%s.%s", now.Format("2006-01-02"), ext)
}

func (a *App) exportJSON(w http.ResponseWriter, r *http.Request) error {
	d, err := a.collectExport(r.Context(), currentUser(r).ID)
	if err != nil {
		return err
	}
	w.Header().Set("Content-Disposition", `attachment; filename="`+exportName("json", a.now())+`"`)
	return ok(w, d)
}

func (a *App) exportZIP(w http.ResponseWriter, r *http.Request) error {
	d, err := a.collectExport(r.Context(), currentUser(r).ID)
	if err != nil {
		return err
	}
	w.Header().Set("Content-Type", "application/zip")
	w.Header().Set("Content-Disposition", `attachment; filename="`+exportName("zip", a.now())+`"`)
	zw := zip.NewWriter(w)
	tables := []struct {
		name string
		rows any
	}{
		{"people", d.People}, {"log_entries", d.LogEntries}, {"log_entry_people", d.LogEntryPeople},
		{"commitments", d.Commitments}, {"goals", d.Goals}, {"goal_checkins", d.GoalCheckins},
		{"wins", d.Wins}, {"weekly_reviews", d.WeeklyReviews},
		{"tasks", d.Tasks}, {"task_sessions", d.TaskSessions}, {"clock_periods", d.ClockPeriods},
	}
	for _, t := range tables {
		f, err := zw.Create(t.name + ".csv")
		if err != nil {
			return err
		}
		if err := writeCSV(f, t.rows); err != nil {
			return err
		}
	}
	return zw.Close()
}

// writeCSV writes a slice of structs, one column per JSON field. Each value
// is its JSON form, with strings unquoted (arrays stay JSON, e.g. tags).
func writeCSV(w interface{ Write([]byte) (int, error) }, rows any) error {
	cw := csv.NewWriter(w)
	v := reflect.ValueOf(rows)
	t := v.Type().Elem()
	var cols []int
	var header []string
	for i := 0; i < t.NumField(); i++ {
		name, _, _ := strings.Cut(t.Field(i).Tag.Get("json"), ",")
		if name != "" && name != "-" {
			cols = append(cols, i)
			header = append(header, name)
		}
	}
	if err := cw.Write(header); err != nil {
		return err
	}
	for i := 0; i < v.Len(); i++ {
		rec := make([]string, len(cols))
		for j, c := range cols {
			b, _ := json.Marshal(v.Index(i).Field(c).Interface())
			s := string(b)
			var str string
			if s == "null" {
				s = ""
			} else if json.Unmarshal(b, &str) == nil {
				s = str
			}
			rec[j] = s
		}
		if err := cw.Write(rec); err != nil {
			return err
		}
	}
	cw.Flush()
	return cw.Error()
}

// --- import ---

// importPlan is the export data with fresh ids and remapped links. People
// whose name matches an existing person are merged into that person.
type importPlan struct {
	data         ExportData
	mergedPeople map[uuid.UUID]bool // new-side ids that point at existing people
}

// planImport assigns new ids and rewrites every link. Rows that point at
// something missing from the file are dropped (join rows, commitments,
// check-ins) or unlinked (a win's goal or log entry).
func planImport(in ExportData, existingPeople map[string]uuid.UUID, newID func() uuid.UUID) importPlan {
	out := ExportData{Version: in.Version}
	merged := map[uuid.UUID]bool{}
	ids := map[uuid.UUID]uuid.UUID{}
	remap := func(old uuid.UUID) uuid.UUID {
		id := newID()
		ids[old] = id
		return id
	}

	byName := map[string]uuid.UUID{}
	for k, v := range existingPeople {
		byName[k] = v
	}
	for _, p := range in.People {
		key := strings.ToLower(strings.TrimSpace(p.Name))
		if id, ok := byName[key]; ok {
			ids[p.ID] = id
			merged[id] = true
			continue
		}
		p.ID = remap(p.ID)
		byName[key] = p.ID
		out.People = append(out.People, p)
	}
	for _, e := range in.LogEntries {
		e.ID = remap(e.ID)
		out.LogEntries = append(out.LogEntries, e)
	}
	for _, j := range in.LogEntryPeople {
		le, ok1 := ids[j.LogEntryID]
		p, ok2 := ids[j.PersonID]
		if ok1 && ok2 {
			out.LogEntryPeople = append(out.LogEntryPeople, db.LogEntryPerson{LogEntryID: le, PersonID: p})
		}
	}
	for _, c := range in.Commitments {
		p, ok := ids[c.PersonID]
		if !ok {
			continue
		}
		c.PersonID = p
		c.ID = remap(c.ID)
		out.Commitments = append(out.Commitments, c)
	}
	for _, g := range in.Goals {
		g.ID = remap(g.ID)
		out.Goals = append(out.Goals, g)
	}
	for _, c := range in.GoalCheckins {
		g, ok := ids[c.GoalID]
		if !ok {
			continue
		}
		c.GoalID = g
		c.ID = remap(c.ID)
		out.GoalCheckins = append(out.GoalCheckins, c)
	}
	linked := map[uuid.UUID]bool{}
	for _, w := range in.Wins {
		w.ID = remap(w.ID)
		if w.GoalID != nil {
			if g, ok := ids[*w.GoalID]; ok {
				w.GoalID = &g
			} else {
				w.GoalID = nil
			}
		}
		if w.LogEntryID != nil {
			if le, ok := ids[*w.LogEntryID]; ok && !linked[le] {
				w.LogEntryID = &le
				linked[le] = true // at most one win per log entry
			} else {
				w.LogEntryID = nil
			}
		}
		out.Wins = append(out.Wins, w)
	}
	for _, r := range in.WeeklyReviews {
		r.ID = remap(r.ID)
		out.WeeklyReviews = append(out.WeeklyReviews, r)
	}
	// Tasks: links to rows missing from the file clear. Nothing imports as
	// running, so an import never adds a second running timer: what ran during
	// the export ends at the export.
	endAt := func(start time.Time) *time.Time {
		end := in.ExportedAt
		if end.Before(start) {
			end = start
		}
		return &end
	}
	opt := func(id *uuid.UUID) *uuid.UUID {
		if id == nil {
			return nil
		}
		if n, ok := ids[*id]; ok {
			return &n
		}
		return nil
	}
	fromTask := map[uuid.UUID]bool{}
	for _, t := range in.Tasks {
		t.ID = remap(t.ID)
		t.GoalID, t.CommitmentID, t.LogEntryID = opt(t.GoalID), opt(t.CommitmentID), opt(t.LogEntryID)
		if t.LogEntryID != nil {
			if fromTask[*t.LogEntryID] {
				t.LogEntryID = nil
			} else {
				fromTask[*t.LogEntryID] = true // at most one task per log entry
			}
		}
		if t.Status == "active" {
			t.Status = "open"
		}
		out.Tasks = append(out.Tasks, t)
	}
	for _, s := range in.TaskSessions {
		tid, ok := ids[s.TaskID]
		if !ok {
			continue
		}
		s.ID, s.TaskID = remap(s.ID), tid
		if s.EndedAt == nil {
			s.EndedAt = endAt(s.StartedAt)
		}
		out.TaskSessions = append(out.TaskSessions, s)
	}
	for _, c := range in.ClockPeriods {
		c.ID = remap(c.ID)
		if c.EndedAt == nil {
			c.EndedAt = endAt(c.StartedAt)
		}
		out.ClockPeriods = append(out.ClockPeriods, c)
	}
	return importPlan{data: out, mergedPeople: merged}
}

func (p importPlan) counts(mergedFromFile int) map[string]any {
	d := p.data
	return map[string]any{
		"people":           len(d.People),
		"peopleMerged":     mergedFromFile,
		"log_entries":      len(d.LogEntries),
		"log_entry_people": len(d.LogEntryPeople),
		"commitments":      len(d.Commitments),
		"goals":            len(d.Goals),
		"goal_checkins":    len(d.GoalCheckins),
		"wins":             len(d.Wins),
		"weekly_reviews":   len(d.WeeklyReviews),
		"tasks":            len(d.Tasks),
		"task_sessions":    len(d.TaskSessions),
		"clock_periods":    len(d.ClockPeriods),
	}
}

// validateImport runs the same rules the create endpoints use.
func validateImport(d ExportData) error {
	fail := func(table string, i int, err error) error {
		msg := err.Error()
		if ae, ok := err.(*apiError); ok {
			for f, m := range ae.Fields {
				msg = f + ": " + m
			}
		}
		return errBadRequest(fmt.Sprintf("%s row %d: %s", table, i+1, msg))
	}
	for i, p := range d.People {
		in := personInput{Name: p.Name, Role: p.Role, Notes: p.Notes}
		if err := in.validate(); err != nil {
			return fail("people", i, err)
		}
	}
	for i, e := range d.LogEntries {
		in := logInput{Date: e.Date, Text: e.Text, Tags: e.Tags}
		if err := in.validate(); err != nil {
			return fail("log_entries", i, err)
		}
	}
	for i, c := range d.Commitments {
		in := commitmentInput{PersonID: c.PersonID, Direction: c.Direction, Text: c.Text, Status: c.Status, Source: c.Source, Notes: c.Notes}
		if err := in.validate(); err != nil {
			return fail("commitments", i, err)
		}
	}
	for i, g := range d.Goals {
		in := goalInput{Title: g.Title, Description: g.Description, Status: g.Status}
		if err := in.validate(); err != nil {
			return fail("goals", i, err)
		}
	}
	for i, c := range d.GoalCheckins {
		in := checkinInput{Month: c.Month, Text: c.Text}
		if err := in.validate(); err != nil {
			return fail("goal_checkins", i, err)
		}
	}
	for i, w := range d.Wins {
		in := winInput{Text: w.Text, Date: w.Date, Impact: w.Impact, Tags: w.Tags}
		if err := in.validate(); err != nil {
			return fail("wins", i, err)
		}
	}
	for i, r := range d.WeeklyReviews {
		if r.WeekStart.IsZero() {
			return fail("weekly_reviews", i, errField("weekStart", "Required"))
		}
	}
	for i, t := range d.Tasks {
		in := taskInput{Title: t.Title, Notes: t.Notes, Tags: t.Tags, EstimateMin: t.EstimateMin}
		if err := in.validate(); err != nil {
			return fail("tasks", i, err)
		}
		if _, ok := transitions[t.Status]; !ok || t.PlannedFor.IsZero() {
			return fail("tasks", i, errField("status", "Invalid value"))
		}
	}
	for i, s := range d.TaskSessions {
		if s.StartedAt.IsZero() || (s.EndedAt != nil && s.EndedAt.Before(s.StartedAt)) {
			return fail("task_sessions", i, errField("endedAt", "Invalid value"))
		}
	}
	for i, c := range d.ClockPeriods {
		if c.StartedAt.IsZero() || (c.EndedAt != nil && c.EndedAt.Before(c.StartedAt)) {
			return fail("clock_periods", i, errField("endedAt", "Invalid value"))
		}
	}
	return nil
}

func (a *App) importData(w http.ResponseWriter, r *http.Request) error {
	var in ExportData
	if err := decode(r, &in); err != nil {
		return err
	}
	if in.Version != 1 {
		return errBadRequest("This file is not a Work Ledger export.")
	}
	if err := validateImport(in); err != nil {
		return err
	}
	ctx := r.Context()
	uid := currentUser(r).ID
	existing, err := a.q.ExportPeople(ctx, uid)
	if err != nil {
		return err
	}
	byName := map[string]uuid.UUID{}
	for _, p := range existing {
		byName[strings.ToLower(p.Name)] = p.ID
	}
	plan := planImport(in, byName, uuid.New)
	counts := plan.counts(len(in.People) - len(plan.data.People))
	if r.URL.Query().Get("dry_run") == "true" {
		return ok(w, map[string]any{"dryRun": true, "counts": counts})
	}
	d := plan.data
	err = a.inTx(ctx, func(q *db.Queries) error {
		for _, p := range d.People {
			if err := q.ImportPerson(ctx, db.ImportPersonParams{ID: p.ID, UserID: uid, Name: strings.TrimSpace(p.Name), Role: p.Role, Notes: p.Notes, Archived: p.Archived, CreatedAt: orNow(p.CreatedAt)}); err != nil {
				return err
			}
		}
		for _, e := range d.LogEntries {
			if err := q.ImportLogEntry(ctx, db.ImportLogEntryParams{ID: e.ID, UserID: uid, Date: e.Date, Text: e.Text, Tags: nonNil(e.Tags), CreatedAt: orNow(e.CreatedAt)}); err != nil {
				return err
			}
		}
		for _, j := range d.LogEntryPeople {
			if err := q.ImportLogEntryPerson(ctx, db.ImportLogEntryPersonParams(j)); err != nil {
				return err
			}
		}
		for _, c := range d.Commitments {
			if err := q.ImportCommitment(ctx, db.ImportCommitmentParams{ID: c.ID, UserID: uid, PersonID: c.PersonID, Direction: c.Direction, Text: c.Text,
				DueDate: c.DueDate, Status: c.Status, CompletedAt: c.CompletedAt, Source: c.Source, Notes: c.Notes, CreatedAt: orNow(c.CreatedAt)}); err != nil {
				return err
			}
		}
		next, err := q.NextGoalSortOrder(ctx, uid)
		if err != nil {
			return err
		}
		for i, g := range d.Goals {
			if err := q.ImportGoal(ctx, db.ImportGoalParams{ID: g.ID, UserID: uid, Title: g.Title, Description: g.Description, Status: g.Status,
				TargetDate: g.TargetDate, SortOrder: next + int32(i), CreatedAt: orNow(g.CreatedAt)}); err != nil {
				return err
			}
		}
		for _, c := range d.GoalCheckins {
			if err := q.ImportGoalCheckin(ctx, db.ImportGoalCheckinParams{ID: c.ID, UserID: uid, GoalID: c.GoalID, Month: c.Month, Text: c.Text, CreatedAt: orNow(c.CreatedAt)}); err != nil {
				return err
			}
		}
		for _, wn := range d.Wins {
			if err := q.ImportWin(ctx, db.ImportWinParams{ID: wn.ID, UserID: uid, Text: wn.Text, Date: wn.Date, Impact: wn.Impact, GoalID: wn.GoalID,
				LogEntryID: wn.LogEntryID, Tags: nonNil(wn.Tags), CreatedAt: orNow(wn.CreatedAt)}); err != nil {
				return err
			}
		}
		for _, t := range d.Tasks {
			if err := q.ImportTask(ctx, db.ImportTaskParams{ID: t.ID, UserID: uid, Title: t.Title, Notes: t.Notes, Tags: nonNil(t.Tags), GoalID: t.GoalID,
				CommitmentID: t.CommitmentID, LogEntryID: t.LogEntryID, EstimateMin: t.EstimateMin, Status: t.Status, PlannedFor: t.PlannedFor,
				ParkUntil: t.ParkUntil, SortOrder: t.SortOrder, CompletedAt: t.CompletedAt, CreatedAt: orNow(t.CreatedAt)}); err != nil {
				return err
			}
		}
		for _, s := range d.TaskSessions {
			if err := q.ImportTaskSession(ctx, db.ImportTaskSessionParams{ID: s.ID, UserID: uid, TaskID: s.TaskID, StartedAt: s.StartedAt,
				EndedAt: s.EndedAt, CreatedAt: orNow(s.CreatedAt)}); err != nil {
				return err
			}
		}
		for _, c := range d.ClockPeriods {
			if err := q.ImportClockPeriod(ctx, db.ImportClockPeriodParams{ID: c.ID, UserID: uid, StartedAt: c.StartedAt, EndedAt: c.EndedAt, CreatedAt: orNow(c.CreatedAt)}); err != nil {
				return err
			}
		}
		for _, rv := range d.WeeklyReviews {
			if err := q.ImportWeeklyReview(ctx, db.ImportWeeklyReviewParams{ID: rv.ID, UserID: uid, WeekStart: rv.WeekStart, CompletedAt: rv.CompletedAt,
				Notes: rv.Notes, Stats: rv.Stats, CreatedAt: orNow(rv.CreatedAt)}); err != nil {
				return err
			}
		}
		return nil
	})
	if err != nil {
		return err
	}
	for _, res := range []string{"people", "log-entries", "commitments", "goals", "wins", "weekly-reviews", "tasks", "clock"} {
		a.publish(r, res, uid)
	}
	return ok(w, map[string]any{"dryRun": false, "counts": counts})
}

func nonNil(s []string) []string {
	if s == nil {
		return []string{}
	}
	return s
}

func orNow(t time.Time) time.Time {
	if t.IsZero() {
		return time.Now()
	}
	return t
}
