package app

import (
	"net/http"
	"sort"
	"strings"
	"time"
	"unicode"

	"doti/internal/dates"
	"doti/internal/db"
)

func userLoc(u db.User) *time.Location {
	if l, err := time.LoadLocation(u.TimeZone); err == nil {
		return l
	}
	return time.UTC
}

// today is always the user's local date, never the server's.
func (a *App) today(r *http.Request) dates.Date {
	return dates.Today(a.now(), userLoc(currentUser(r)))
}

// reviewDayReached: today is on or after the review day within the user's week.
func reviewDayReached(today dates.Date, weekStart, reviewDay int) bool {
	ws := dates.WeekStart(today, weekStart)
	return ws.DaysUntil(today) >= (reviewDay-weekStart+7)%7
}

type identityOut struct {
	Provider string `json:"provider"`
	Email    string `json:"email"`
}

type meOut struct {
	db.User
	Identities   []identityOut `json:"identities"`
	Providers    []string      `json:"providers"`
	Today        dates.Date    `json:"today"`
	EmailEnabled bool          `json:"emailEnabled"`
	IsAdmin      bool          `json:"isAdmin"` // only shows the link; requireAdmin decides
}

func (a *App) meResponse(r *http.Request, u db.User) (meOut, error) {
	ids, err := a.q.ListIdentities(r.Context(), u.ID)
	if err != nil {
		return meOut{}, err
	}
	admin, err := a.isAdmin(r.Context(), u.ID)
	if err != nil {
		return meOut{}, err
	}
	out := meOut{User: u, IsAdmin: admin, Identities: []identityOut{}, Providers: []string{},
		Today: dates.Today(a.now(), userLoc(u)), EmailEnabled: a.cfg.SMTPHost != ""}
	for _, i := range ids {
		out.Identities = append(out.Identities, identityOut{i.Provider, i.Email})
	}
	for p := range a.oauth {
		out.Providers = append(out.Providers, p)
	}
	sort.Strings(out.Providers)
	return out, nil
}

func (a *App) getMe(w http.ResponseWriter, r *http.Request) error {
	out, err := a.meResponse(r, currentUser(r))
	if err != nil {
		return err
	}
	return ok(w, out)
}

type meInput struct {
	DisplayName           *string     `json:"displayName"`
	TimeZone              string      `json:"timeZone"`
	WeekStart             int32       `json:"weekStart"`
	ReviewDay             int32       `json:"reviewDay"`
	Theme                 string      `json:"theme"`
	ReviewReminderEnabled bool        `json:"reviewReminderEnabled"`
	ReviewReminderTime    dates.Clock `json:"reviewReminderTime"`
	DigestEnabled         bool        `json:"digestEnabled"`
	DigestTime            dates.Clock `json:"digestTime"`
}

func (in *meInput) validate() error {
	v := validator{}
	v.optional("displayName", &in.DisplayName, 100)
	if _, err := time.LoadLocation(in.TimeZone); err != nil || in.TimeZone == "" || in.TimeZone == "Local" {
		v.fail("timeZone", "Unknown time zone")
	}
	if in.WeekStart < 0 || in.WeekStart > 6 {
		v.fail("weekStart", "Must be 0 to 6")
	}
	if in.ReviewDay < 0 || in.ReviewDay > 6 {
		v.fail("reviewDay", "Must be 0 to 6")
	}
	v.oneOf("theme", in.Theme, "system", "light", "dark")
	return v.err()
}

func (a *App) patchMe(w http.ResponseWriter, r *http.Request) error {
	u := currentUser(r)
	in := meInput{
		DisplayName: u.DisplayName, TimeZone: u.TimeZone, WeekStart: u.WeekStart, ReviewDay: u.ReviewDay,
		Theme: u.Theme, ReviewReminderEnabled: u.ReviewReminderEnabled, ReviewReminderTime: u.ReviewReminderTime,
		DigestEnabled: u.DigestEnabled, DigestTime: u.DigestTime,
	}
	if err := decode(r, &in); err != nil {
		return err
	}
	if err := in.validate(); err != nil {
		return err
	}
	u, err := a.q.UpdateUser(r.Context(), db.UpdateUserParams{
		ID: u.ID, DisplayName: in.DisplayName, TimeZone: in.TimeZone, WeekStart: in.WeekStart,
		ReviewDay: in.ReviewDay, Theme: in.Theme, ReviewReminderEnabled: in.ReviewReminderEnabled,
		ReviewReminderTime: in.ReviewReminderTime, DigestEnabled: in.DigestEnabled, DigestTime: in.DigestTime,
	})
	if err != nil {
		return err
	}
	a.publish(r, "me", u.ID)
	out, err := a.meResponse(r, u)
	if err != nil {
		return err
	}
	return ok(w, out)
}

func (a *App) deleteMe(w http.ResponseWriter, r *http.Request) error {
	var in struct {
		Confirm string `json:"confirm"`
	}
	if err := decode(r, &in); err != nil {
		return err
	}
	if strings.TrimSpace(strings.ToLower(in.Confirm)) != "delete my data" {
		return errField("confirm", `Type "delete my data" to confirm`)
	}
	if err := a.q.DeleteUser(r.Context(), currentUser(r).ID); err != nil {
		return err
	}
	a.hub.Close(currentUser(r).ID)
	a.setSession(w, "")
	return noContent(w)
}

func (a *App) badges(w http.ResponseWriter, r *http.Request) error {
	u := currentUser(r)
	today := a.today(r)
	ws := dates.WeekStart(today, int(u.WeekStart))
	b, err := a.q.Badges(r.Context(), db.BadgesParams{UserID: u.ID, Today: today, Month: today.MonthKey(), WeekStart: ws})
	if err != nil {
		return err
	}
	return ok(w, map[string]any{
		"overdueIOwe":         b.OverdueIOwe,
		"goalsMissingCheckin": b.GoalsMissingCheckin,
		"tasksLeftover":       b.TasksLeftover,
		"reviewDue":           !b.ReviewDone && reviewDayReached(today, int(u.WeekStart), int(u.ReviewDay)),
	})
}

type dayCount struct {
	Date  dates.Date `json:"date"`
	Count int32      `json:"count"`
}

func (a *App) logStats(w http.ResponseWriter, r *http.Request) error {
	u := currentUser(r)
	today := a.today(r)
	rows, err := a.q.LogCountsByDay(r.Context(), db.LogCountsByDayParams{
		UserID: u.ID, DateFrom: today.AddDays(-400), DateTo: today, // ponytail: streaks cap at ~400 days of history
	})
	if err != nil {
		return err
	}
	counts := map[dates.Date]int32{}
	has := map[dates.Date]bool{}
	for _, row := range rows {
		counts[row.Date] = row.Count
		has[row.Date] = true
	}
	var last7 int32
	for i := 0; i < 7; i++ {
		last7 += counts[today.AddDays(-i)]
	}
	start := dates.WeekStart(today, int(u.WeekStart)).AddDays(-77)
	heat := []dayCount{}
	for d := start; !d.After(today); d = d.AddDays(1) {
		heat = append(heat, dayCount{d, counts[d]})
	}
	return ok(w, map[string]any{
		"last7Days": last7,
		"streak":    dates.Streak(has, today, int(u.WeekStart)),
		"heatmap":   heat,
		"today":     today,
	})
}

// tsQuery turns free text into a prefix-matching tsquery: "sam pr" -> "sam:* & pr:*".
func tsQuery(q string) string {
	words := strings.FieldsFunc(strings.ToLower(q), func(r rune) bool {
		return !unicode.IsLetter(r) && !unicode.IsDigit(r)
	})
	if len(words) > 8 {
		words = words[:8]
	}
	for i, w := range words {
		words[i] = w + ":*"
	}
	return strings.Join(words, " & ")
}

func (a *App) search(w http.ResponseWriter, r *http.Request) error {
	q := tsQuery(r.URL.Query().Get("q"))
	lim := int32(5)
	if r.URL.Query().Get("all") == "1" {
		lim = 50
	}
	res := map[string]any{
		"entries": []any{}, "commitments": []any{}, "people": []any{},
		"goals": []any{}, "checkins": []any{}, "wins": []any{},
	}
	if q == "" {
		return ok(w, res)
	}
	uid := currentUser(r).ID
	ctx := r.Context()
	var err error
	if res["entries"], err = a.q.SearchEntries(ctx, db.SearchEntriesParams{UserID: uid, Q: q, Lim: lim}); err != nil {
		return err
	}
	if res["commitments"], err = a.q.SearchCommitments(ctx, db.SearchCommitmentsParams{UserID: uid, Q: q, Lim: lim}); err != nil {
		return err
	}
	if res["people"], err = a.q.SearchPeople(ctx, db.SearchPeopleParams{UserID: uid, Q: q, Lim: lim}); err != nil {
		return err
	}
	if res["goals"], err = a.q.SearchGoals(ctx, db.SearchGoalsParams{UserID: uid, Q: q, Lim: lim}); err != nil {
		return err
	}
	if res["checkins"], err = a.q.SearchCheckins(ctx, db.SearchCheckinsParams{UserID: uid, Q: q, Lim: lim}); err != nil {
		return err
	}
	if res["wins"], err = a.q.SearchWins(ctx, db.SearchWinsParams{UserID: uid, Q: q, Lim: lim}); err != nil {
		return err
	}
	return ok(w, res)
}

func (a *App) listTags(w http.ResponseWriter, r *http.Request) error {
	tags, err := a.q.ListTags(r.Context(), currentUser(r).ID)
	if err != nil {
		return err
	}
	return ok(w, map[string]any{"items": tags})
}
