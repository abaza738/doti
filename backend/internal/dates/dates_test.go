package dates

import (
	"encoding/json"
	"testing"
	"time"
)

func TestToday(t *testing.T) {
	now := time.Date(2026, 12, 11, 23, 30, 0, 0, time.UTC)
	tokyo, _ := time.LoadLocation("Asia/Tokyo")
	ny, _ := time.LoadLocation("America/New_York")
	if got := Today(now, tokyo).String(); got != "2026-12-12" {
		t.Errorf("tokyo today = %s", got)
	}
	if got := Today(now, ny).String(); got != "2026-12-11" {
		t.Errorf("ny today = %s", got)
	}
}

func TestWeekStart(t *testing.T) {
	fri := MustParse("2026-12-11") // a Friday
	if got := WeekStart(fri, 1).String(); got != "2026-12-07" {
		t.Errorf("monday start = %s", got)
	}
	if got := WeekStart(fri, 0).String(); got != "2026-12-06" {
		t.Errorf("sunday start = %s", got)
	}
	sun := MustParse("2026-12-13")
	if got := WeekStart(sun, 1).String(); got != "2026-12-07" {
		t.Errorf("sunday in monday week = %s", got)
	}
	if got := WeekStart(sun, 0).String(); got != "2026-12-13" {
		t.Errorf("sunday in sunday week = %s", got)
	}
}

func TestOverdue(t *testing.T) {
	today := MustParse("2026-12-11")
	y, td := MustParse("2026-12-10"), MustParse("2026-12-11")
	if !IsOverdue(&y, today) || IsOverdue(&td, today) || IsOverdue(nil, today) {
		t.Error("overdue logic wrong")
	}
}

func TestMonthKey(t *testing.T) {
	if got := MustParse("2026-12-11").MonthKey(); got != "2026-12" {
		t.Error(got)
	}
	if got := MustParse("2026-01-31").PrevMonthKey(); got != "2025-12" {
		t.Error(got)
	}
	if got := MustParse("2026-03-31").PrevMonthKey(); got != "2026-02" {
		t.Error(got)
	}
}

func TestStreak(t *testing.T) {
	set := func(ds ...string) map[Date]bool {
		m := map[Date]bool{}
		for _, d := range ds {
			m[MustParse(d)] = true
		}
		return m
	}
	fri := MustParse("2026-12-11")
	cases := []struct {
		name  string
		days  map[Date]bool
		today Date
		want  int
	}{
		{"empty", set(), fri, 0},
		{"today only", set("2026-12-11"), fri, 1},
		{"yesterday only", set("2026-12-10"), fri, 1},
		{"week", set("2026-12-07", "2026-12-08", "2026-12-09", "2026-12-10", "2026-12-11"), fri, 5},
		{"gap breaks", set("2026-12-07", "2026-12-09", "2026-12-10"), fri, 2},
		{"spans weekend", set("2026-12-04", "2026-12-07"), MustParse("2026-12-07"), 2},
		{"monday nothing yet", set("2026-12-04"), MustParse("2026-12-07"), 1},
		{"two days ago is broken", set("2026-12-09"), fri, 0},
	}
	for _, c := range cases {
		if got := Streak(c.days, c.today, 1); got != c.want {
			t.Errorf("%s: got %d want %d", c.name, got, c.want)
		}
	}
}

func TestJSON(t *testing.T) {
	var v struct {
		D *Date `json:"d"`
		C Clock `json:"c"`
	}
	if err := json.Unmarshal([]byte(`{"d":"2026-02-03","c":"09:30"}`), &v); err != nil {
		t.Fatal(err)
	}
	b, _ := json.Marshal(v)
	if string(b) != `{"d":"2026-02-03","c":"09:30"}` {
		t.Error(string(b))
	}
	if err := json.Unmarshal([]byte(`{"d":"2026-13-03"}`), &v); err == nil {
		t.Error("want error for bad month")
	}
}
