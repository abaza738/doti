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

	"doti/internal/db"
	"github.com/google/uuid"
)

// exportVersion goes up when the file format changes; import takes only this one.
const exportVersion = 2

// ExportData is the export file format: one array per table.
type ExportData struct {
	Version       int                        `json:"version"`
	ExportedAt    time.Time                  `json:"exportedAt"`
	People        []db.ExportPeopleRow       `json:"people"`
	Commitments   []db.ExportCommitmentsRow  `json:"commitments"`
	Goals         []db.ExportGoalsRow        `json:"goals"`
	GoalCheckins  []db.ExportGoalCheckinsRow `json:"goal_checkins"`
	Entries       []db.ExportEntriesRow      `json:"entries"`
	EntryPeople   []db.EntryPerson           `json:"entry_people"`
	Wins          []db.ExportWinsRow         `json:"wins"`
	WeeklyReviews []db.WeeklyReview          `json:"weekly_reviews"`
	WorkSessions  []db.ExportWorkSessionsRow `json:"work_sessions"`
	ClockPeriods  []db.ExportClockPeriodsRow `json:"clock_periods"`
}

func (a *App) collectExport(ctx context.Context, uid uuid.UUID) (ExportData, error) {
	d := ExportData{Version: exportVersion, ExportedAt: a.now().UTC()}
	var err error
	steps := []func() error{
		func() error { d.People, err = a.q.ExportPeople(ctx, uid); return err },
		func() error { d.Entries, err = a.q.ExportEntries(ctx, uid); return err },
		func() error { d.EntryPeople, err = a.q.ExportEntryPeople(ctx, uid); return err },
		func() error { d.Commitments, err = a.q.ExportCommitments(ctx, uid); return err },
		func() error { d.Goals, err = a.q.ExportGoals(ctx, uid); return err },
		func() error { d.GoalCheckins, err = a.q.ExportGoalCheckins(ctx, uid); return err },
		func() error { d.Wins, err = a.q.ExportWins(ctx, uid); return err },
		func() error { d.WeeklyReviews, err = a.q.ExportWeeklyReviews(ctx, uid); return err },
		func() error { d.WorkSessions, err = a.q.ExportWorkSessions(ctx, uid); return err },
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
	return fmt.Sprintf("doti-%s.%s", now.Format("2006-01-02"), ext)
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
		{"people", d.People}, {"entries", d.Entries}, {"entry_people", d.EntryPeople},
		{"commitments", d.Commitments}, {"goals", d.Goals}, {"goal_checkins", d.GoalCheckins},
		{"wins", d.Wins}, {"weekly_reviews", d.WeeklyReviews},
		{"work_sessions", d.WorkSessions}, {"clock_periods", d.ClockPeriods},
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

// importPlan is the export data with new ids and remapped links. People whose
// name matches an existing person are merged into that person.
type importPlan struct {
	data ExportData
}

// accountState is what an import has to know about the account it goes into.
type accountState struct {
	userID uuid.UUID
	people map[string]uuid.UUID // lower-case name to id
	ids    map[uuid.UUID]bool   // every id on the account; true when deleted
	won    map[uuid.UUID]bool   // entries that already have a win
}

// planImport assigns new ids and rewrites every link. A new id is derived from
// the user and the id in the file, so a row that was imported before is found
// again and left as it is. A row that was deleted since is added back. Rows that
// point at something missing from the file are dropped (join rows, commitments,
// check-ins) or unlinked (a win's goal or entry).
func planImport(in ExportData, acc accountState) importPlan {
	out := ExportData{Version: in.Version}
	taken := map[uuid.UUID]bool{}
	for id, deleted := range acc.ids {
		taken[id] = deleted
	}
	ids := map[uuid.UUID]uuid.UUID{}
	// find returns the row's id on this account and whether it is there now.
	find := func(old uuid.UUID) (uuid.UUID, bool) {
		if old == uuid.Nil { // no id in the file
			return uuid.New(), false
		}
		if deleted, ok := taken[old]; ok && !deleted { // this account's own export
			return old, true
		}
		id := uuid.NewSHA1(acc.userID, old[:])
		deleted, ok := taken[id]
		for ok && deleted {
			id = uuid.NewSHA1(acc.userID, id[:])
			deleted, ok = taken[id]
		}
		return id, ok
	}
	// remap links the row to its id and says whether it has to be added.
	remap := func(old uuid.UUID) (uuid.UUID, bool) {
		id, here := find(old)
		ids[old] = id
		taken[id] = false
		return id, !here
	}

	byName := map[string]uuid.UUID{}
	for k, v := range acc.people {
		byName[k] = v
	}
	for _, p := range in.People {
		if id, here := find(p.ID); here { // also when renamed since
			ids[p.ID] = id
			continue
		}
		key := strings.ToLower(strings.TrimSpace(p.Name))
		if id, ok := byName[key]; ok {
			ids[p.ID] = id
			continue
		}
		p.ID, _ = remap(p.ID)
		byName[key] = p.ID
		out.People = append(out.People, p)
	}
	for _, c := range in.Commitments {
		p, ok := ids[c.PersonID]
		if !ok {
			continue
		}
		c.PersonID = p
		id, add := remap(c.ID)
		if !add {
			continue
		}
		c.ID = id
		out.Commitments = append(out.Commitments, c)
	}
	for _, g := range in.Goals {
		id, add := remap(g.ID)
		if !add {
			continue
		}
		g.ID = id
		out.Goals = append(out.Goals, g)
	}
	for _, c := range in.GoalCheckins {
		g, ok := ids[c.GoalID]
		if !ok {
			continue
		}
		c.GoalID = g
		id, add := remap(c.ID)
		if !add {
			continue
		}
		c.ID = id
		out.GoalCheckins = append(out.GoalCheckins, c)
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
	added := map[uuid.UUID]bool{}
	for _, e := range in.Entries {
		id, add := remap(e.ID)
		if !add {
			continue
		}
		added[id] = true
		e.ID, e.GoalID, e.CommitmentID = id, opt(e.GoalID), opt(e.CommitmentID)
		if e.Status == "active" { // an import never adds a second running timer
			e.Status = "open"
		}
		out.Entries = append(out.Entries, e)
	}
	for _, j := range in.EntryPeople {
		e, ok1 := ids[j.EntryID]
		p, ok2 := ids[j.PersonID]
		if ok1 && ok2 && added[e] { // an entry already here keeps the people it has
			out.EntryPeople = append(out.EntryPeople, db.EntryPerson{EntryID: e, PersonID: p})
		}
	}
	linked := map[uuid.UUID]bool{}
	for id := range acc.won {
		linked[id] = true
	}
	for _, w := range in.Wins {
		id, add := remap(w.ID)
		if !add {
			continue
		}
		w.ID, w.GoalID, w.EntryID = id, opt(w.GoalID), opt(w.EntryID)
		if w.EntryID != nil {
			if linked[*w.EntryID] {
				w.EntryID = nil
			} else {
				linked[*w.EntryID] = true // at most one win per entry
			}
		}
		out.Wins = append(out.Wins, w)
	}
	for _, r := range in.WeeklyReviews {
		id, add := remap(r.ID)
		if !add {
			continue
		}
		r.ID = id
		out.WeeklyReviews = append(out.WeeklyReviews, r)
	}
	// What ran during the export ends at the export.
	endAt := func(start time.Time) *time.Time {
		end := in.ExportedAt
		if end.Before(start) {
			end = start
		}
		return &end
	}
	for _, s := range in.WorkSessions {
		eid, ok := ids[s.EntryID]
		if !ok {
			continue
		}
		id, add := remap(s.ID)
		if !add {
			continue
		}
		s.ID, s.EntryID = id, eid
		if s.EndedAt == nil {
			s.EndedAt = endAt(s.StartedAt)
		}
		out.WorkSessions = append(out.WorkSessions, s)
	}
	for _, c := range in.ClockPeriods {
		id, add := remap(c.ID)
		if !add {
			continue
		}
		c.ID = id
		if c.EndedAt == nil {
			c.EndedAt = endAt(c.StartedAt)
		}
		out.ClockPeriods = append(out.ClockPeriods, c)
	}
	return importPlan{data: out}
}

func (p importPlan) counts(mergedFromFile int) map[string]any {
	d := p.data
	return map[string]any{
		"people":         len(d.People),
		"peopleMerged":   mergedFromFile,
		"entries":        len(d.Entries),
		"entry_people":   len(d.EntryPeople),
		"commitments":    len(d.Commitments),
		"goals":          len(d.Goals),
		"goal_checkins":  len(d.GoalCheckins),
		"wins":           len(d.Wins),
		"weekly_reviews": len(d.WeeklyReviews),
		"work_sessions":  len(d.WorkSessions),
		"clock_periods":  len(d.ClockPeriods),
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
	for i, e := range d.Entries {
		in := entryInput{Date: e.Date, Text: e.Text, Notes: e.Notes, Tags: e.Tags, EstimateMin: e.EstimateMin}
		if err := in.validate(); err != nil {
			return fail("entries", i, err)
		}
		if _, ok := transitions[e.Status]; !ok {
			return fail("entries", i, errField("status", "Invalid value"))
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
	for i, s := range d.WorkSessions {
		if s.StartedAt.IsZero() || (s.EndedAt != nil && s.EndedAt.Before(s.StartedAt)) {
			return fail("work_sessions", i, errField("endedAt", "Invalid value"))
		}
	}
	for i, c := range d.ClockPeriods {
		if c.StartedAt.IsZero() || (c.EndedAt != nil && c.EndedAt.Before(c.StartedAt)) {
			return fail("clock_periods", i, errField("endedAt", "Invalid value"))
		}
	}
	return nil
}

func (a *App) accountState(ctx context.Context, uid uuid.UUID) (accountState, error) {
	acc := accountState{userID: uid, people: map[string]uuid.UUID{}, ids: map[uuid.UUID]bool{}, won: map[uuid.UUID]bool{}}
	people, err := a.q.ExportPeople(ctx, uid)
	if err != nil {
		return acc, err
	}
	for _, p := range people {
		acc.people[strings.ToLower(p.Name)] = p.ID
	}
	rows, err := a.q.AccountIDs(ctx, uid)
	if err != nil {
		return acc, err
	}
	for _, r := range rows {
		acc.ids[r.ID] = r.Deleted
	}
	wins, err := a.q.ExportWins(ctx, uid)
	if err != nil {
		return acc, err
	}
	for _, w := range wins {
		if w.EntryID != nil {
			acc.won[*w.EntryID] = true
		}
	}
	return acc, nil
}

func (a *App) importData(w http.ResponseWriter, r *http.Request) error {
	var in ExportData
	if err := decode(r, &in); err != nil {
		return err
	}
	if in.Version != exportVersion {
		return errBadRequest("This file is not a doti export.")
	}
	if err := validateImport(in); err != nil {
		return err
	}
	ctx := r.Context()
	uid := currentUser(r).ID
	acc, err := a.accountState(ctx, uid)
	if err != nil {
		return err
	}
	plan := planImport(in, acc)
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
		for _, e := range d.Entries {
			if err := q.ImportEntry(ctx, db.ImportEntryParams{ID: e.ID, UserID: uid, Date: e.Date, Text: e.Text, Notes: e.Notes, Tags: nonNil(e.Tags),
				GoalID: e.GoalID, CommitmentID: e.CommitmentID, EstimateMin: e.EstimateMin, Status: e.Status, ParkUntil: e.ParkUntil,
				SortOrder: e.SortOrder, CompletedAt: e.CompletedAt, CreatedAt: orNow(e.CreatedAt)}); err != nil {
				return err
			}
		}
		for _, j := range d.EntryPeople {
			if err := q.ImportEntryPerson(ctx, db.ImportEntryPersonParams(j)); err != nil {
				return err
			}
		}
		for _, wn := range d.Wins {
			if err := q.ImportWin(ctx, db.ImportWinParams{ID: wn.ID, UserID: uid, Text: wn.Text, Date: wn.Date, Impact: wn.Impact, GoalID: wn.GoalID,
				EntryID: wn.EntryID, Tags: nonNil(wn.Tags), CreatedAt: orNow(wn.CreatedAt)}); err != nil {
				return err
			}
		}
		for _, s := range d.WorkSessions {
			if err := q.ImportWorkSession(ctx, db.ImportWorkSessionParams{ID: s.ID, UserID: uid, EntryID: s.EntryID, StartedAt: s.StartedAt,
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
	for _, res := range []string{"people", "entries", "commitments", "goals", "wins", "weekly-reviews", "clock"} {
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
