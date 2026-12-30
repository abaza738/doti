package app

import (
	"bytes"
	"encoding/hex"
	"strings"
	"testing"
	"time"

	"doti/internal/config"
	"doti/internal/dates"
	"doti/internal/db"
	"github.com/google/uuid"
)

func TestHashToken(t *testing.T) {
	a, b := randomToken(), randomToken()
	if a == b || len(a) < 40 {
		t.Fatal("tokens must be random and long")
	}
	if !bytes.Equal(hashToken(a), hashToken(a)) || bytes.Equal(hashToken(a), hashToken(b)) {
		t.Fatal("hash must be deterministic and distinct")
	}
	// sha256("abc")
	if hex.EncodeToString(hashToken("abc")) != "ba7816bf8f01cfea414140de5dae2223b00361a396177a9cb410ff61f20015ad" {
		t.Fatal("hashToken must be sha256")
	}
}

func TestSlideExpiry(t *testing.T) {
	now := time.Date(2026, 12, 11, 12, 0, 0, 0, time.UTC)
	if exp, ext := slideExpiry(now, now.Add(20*24*time.Hour)); ext || !exp.Equal(now.Add(20*24*time.Hour)) {
		t.Error("20 days left: keep")
	}
	if exp, ext := slideExpiry(now, now.Add(14*24*time.Hour)); !ext || !exp.Equal(now.Add(30*24*time.Hour)) {
		t.Error("14 days left: extend to 30")
	}
}

func TestSignVerify(t *testing.T) {
	a := &App{cfg: &config.Config{SessionSecret: []byte(strings.Repeat("k", 32))}}
	s := a.sign([]byte("hello"))
	if p, ok := a.verify(s); !ok || string(p) != "hello" {
		t.Fatal("round trip failed")
	}
	if _, ok := a.verify(s[:len(s)-2] + "xx"); ok {
		t.Fatal("tampered signature accepted")
	}
}

func TestAllowlist(t *testing.T) {
	c := &config.Config{AllowedEmails: map[string]bool{"me@example.com": true}}
	if open := (&config.Config{AllowedEmails: map[string]bool{"*": true}}); !open.EmailAllowed("you@example.com") || open.EmailAllowed("") {
		t.Fatal("* must allow every email, but not a missing one")
	}
	if !c.EmailAllowed("Me@Example.com ") || c.EmailAllowed("you@example.com") || c.EmailAllowed("") {
		t.Fatal("allowlist check wrong")
	}
}

func TestTsQuery(t *testing.T) {
	cases := map[string]string{
		"Sam's PR":  "sam:* & s:* & pr:*",
		"  ":        "",
		"deploy!!":  "deploy:*",
		"a|b & c":   "a:* & b:* & c:*",
		"überprüfe": "überprüfe:*",
	}
	for in, want := range cases {
		if got := tsQuery(in); got != want {
			t.Errorf("tsQuery(%q) = %q, want %q", in, got, want)
		}
	}
}

func TestReviewDayReached(t *testing.T) {
	thu, fri, sun := dates.MustParse("2026-12-10"), dates.MustParse("2026-12-11"), dates.MustParse("2026-12-13")
	if reviewDayReached(thu, 1, 5) || !reviewDayReached(fri, 1, 5) || !reviewDayReached(sun, 1, 5) {
		t.Error("monday weeks, friday review")
	}
	// Sunday-start week, review on Friday: Sunday is the first day, not reached.
	if reviewDayReached(sun, 0, 5) {
		t.Error("sunday weeks: sunday is before friday")
	}
}

func TestValidators(t *testing.T) {
	in := entryInput{Text: "  hi  ", Tags: []string{" a ", "A", "", "b"}}
	err := in.validate()
	if err == nil || err.(*apiError).Fields["date"] != "Required" {
		t.Fatalf("want date required, got %v", err)
	}
	if in.Text != "hi" || len(in.Tags) != 2 {
		t.Fatalf("trim/dedupe failed: %q %v", in.Text, in.Tags)
	}
	long := entryInput{Date: dates.MustParse("2026-01-01"), Text: strings.Repeat("x", 1001)}
	if err := long.validate(); err == nil || err.(*apiError).Fields["text"] == "" {
		t.Fatal("want text too long")
	}
	many := entryInput{Date: dates.MustParse("2026-01-01"), Text: "x", Tags: strings.Split("a,b,c,d,e,f,g,h,i,j,k", ",")}
	if err := many.validate(); err == nil {
		t.Fatal("want too many tags")
	}
	bigTag := entryInput{Date: dates.MustParse("2026-01-01"), Text: "x", Tags: []string{strings.Repeat("t", 31)}}
	if err := bigTag.validate(); err == nil {
		t.Fatal("want tag too long")
	}
	c := commitmentInput{Direction: "sideways", Text: "x", Status: "open", Source: ptr("Fax")}
	ae := c.validate().(*apiError)
	if ae.Fields["personId"] == "" || ae.Fields["direction"] == "" || ae.Fields["source"] == "" {
		t.Fatalf("commitment errors: %v", ae.Fields)
	}
	ci := checkinInput{Month: "2026-13", Text: "x"}
	if ci.validate() == nil {
		t.Fatal("bad month accepted")
	}
	p := personInput{Name: strings.Repeat("n", 101)}
	if p.validate() == nil {
		t.Fatal("long name accepted")
	}
}

func ptr[T any](v T) *T { return &v }

func TestPlanImportRemapsIDs(t *testing.T) {
	pAlice, pBob, le, g, w1, w2, c, ci := uuid.New(), uuid.New(), uuid.New(), uuid.New(), uuid.New(), uuid.New(), uuid.New(), uuid.New()
	missing := uuid.New()
	existingBob := uuid.New()
	in := ExportData{
		Version:      1,
		People:       []db.ExportPeopleRow{{ID: pAlice, Name: "Alice"}, {ID: pBob, Name: "bob"}},
		Entries:      []db.ExportEntriesRow{{ID: le, Text: "x"}},
		EntryPeople:  []db.EntryPerson{{EntryID: le, PersonID: pAlice}, {EntryID: le, PersonID: pBob}, {EntryID: le, PersonID: missing}},
		Commitments:  []db.ExportCommitmentsRow{{ID: c, PersonID: pBob}, {ID: uuid.New(), PersonID: missing}},
		Goals:        []db.ExportGoalsRow{{ID: g, Title: "G"}},
		GoalCheckins: []db.ExportGoalCheckinsRow{{ID: ci, GoalID: g}, {ID: uuid.New(), GoalID: missing}},
		Wins: []db.ExportWinsRow{
			{ID: w1, GoalID: &g, EntryID: &le},
			{ID: w2, GoalID: &missing, EntryID: &le}, // second win on same entry gets unlinked
		},
	}
	acc := accountState{userID: uuid.New(), people: map[string]uuid.UUID{"bob": existingBob}}
	d := planImport(in, acc).data
	if len(d.People) != 1 || d.People[0].Name != "Alice" || d.People[0].ID == pAlice {
		t.Fatalf("people: %+v", d.People)
	}
	newAlice, newLE, newG := d.People[0].ID, d.Entries[0].ID, d.Goals[0].ID
	if newLE == le || newG == g {
		t.Fatal("entries and goals need new ids")
	}
	if len(d.EntryPeople) != 2 || d.EntryPeople[0].PersonID != newAlice || d.EntryPeople[1].PersonID != existingBob {
		t.Fatalf("join rows: %+v", d.EntryPeople)
	}
	if len(d.Commitments) != 1 || d.Commitments[0].PersonID != existingBob || d.Commitments[0].ID == c {
		t.Fatalf("commitments: %+v", d.Commitments)
	}
	if len(d.GoalCheckins) != 1 || d.GoalCheckins[0].GoalID != newG {
		t.Fatalf("checkins: %+v", d.GoalCheckins)
	}
	if *d.Wins[0].GoalID != newG || *d.Wins[0].EntryID != newLE {
		t.Fatal("win 1 links not remapped")
	}
	if d.Wins[1].GoalID != nil || d.Wins[1].EntryID != nil {
		t.Fatal("win 2 should be unlinked")
	}
	// another account gets other ids from the same file
	if o := planImport(in, accountState{userID: uuid.New()}).data; o.Entries[0].ID == newLE {
		t.Fatal("two accounts share an id")
	}
}

func TestLimiter(t *testing.T) {
	l := NewLimiter(3, time.Minute)
	for i := 0; i < 3; i++ {
		if !l.Allow("s") {
			t.Fatal("under limit refused")
		}
	}
	if l.Allow("s") || !l.Allow("other") {
		t.Fatal("limit not per key")
	}
}
