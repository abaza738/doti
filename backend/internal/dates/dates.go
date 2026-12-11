// Package dates holds date-only and time-of-day types plus the calendar rules
// the app uses (today in a time zone, week start, month keys, streaks).
package dates

import (
	"encoding/json"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5/pgtype"
)

const layout = "2006-01-02"

// Date is a calendar date with no time zone. Stored as UTC midnight.
type Date struct{ t time.Time }

func New(y int, m time.Month, d int) Date { return Date{time.Date(y, m, d, 0, 0, 0, 0, time.UTC)} }

func Parse(s string) (Date, error) {
	t, err := time.Parse(layout, s)
	if err != nil {
		return Date{}, fmt.Errorf("invalid date %q, want YYYY-MM-DD", s)
	}
	return Date{t}, nil
}

func MustParse(s string) Date {
	d, err := Parse(s)
	if err != nil {
		panic(err)
	}
	return d
}

// Today returns the calendar date at instant now in the given zone.
func Today(now time.Time, loc *time.Location) Date {
	l := now.In(loc)
	return New(l.Year(), l.Month(), l.Day())
}

func (d Date) String() string        { return d.t.Format(layout) }
func (d Date) IsZero() bool          { return d.t.IsZero() }
func (d Date) AddDays(n int) Date    { return Date{d.t.AddDate(0, 0, n)} }
func (d Date) Weekday() time.Weekday { return d.t.Weekday() }
func (d Date) Before(o Date) bool    { return d.t.Before(o.t) }
func (d Date) After(o Date) bool     { return d.t.After(o.t) }
func (d Date) MonthKey() string      { return d.t.Format("2006-01") }
func (d Date) Time() time.Time       { return d.t }
func (d Date) DaysUntil(o Date) int  { return int(o.t.Sub(d.t).Hours() / 24) }
func (d Date) In(loc *time.Location) time.Time {
	return time.Date(d.t.Year(), d.t.Month(), d.t.Day(), 0, 0, 0, 0, loc)
}

// PrevMonthKey is the YYYY-MM key of the month before d's month.
func (d Date) PrevMonthKey() string {
	return time.Date(d.t.Year(), d.t.Month()-1, 1, 0, 0, 0, 0, time.UTC).Format("2006-01")
}

// WeekStart returns the first day of the week containing d, where weekStart
// is 0 (Sunday) to 6.
func WeekStart(d Date, weekStart int) Date {
	off := (int(d.Weekday()) - weekStart + 7) % 7
	return d.AddDays(-off)
}

// IsOverdue: a due date strictly before the user's local today.
func IsOverdue(due *Date, today Date) bool { return due != nil && due.Before(today) }

// IsWorkday: the first five days of the user's week.
func IsWorkday(d Date, weekStart int) bool {
	return (int(d.Weekday())-weekStart+7)%7 < 5
}

// Streak counts consecutive workdays with at least one entry, ending today or
// yesterday (or the last workday before today when today is not a workday).
// A workday without entries today does not break the streak yet.
func Streak(days map[Date]bool, today Date, weekStart int) int {
	d := today
	if !days[d] {
		d = d.AddDays(-1)
	}
	n := 0
	for i := 0; i < 3660; i++ { // ponytail: hard stop at ~10 years of history
		if IsWorkday(d, weekStart) {
			if !days[d] {
				break
			}
			n++
		}
		d = d.AddDays(-1)
	}
	return n
}

func (d Date) MarshalJSON() ([]byte, error) { return json.Marshal(d.String()) }

func (d *Date) UnmarshalJSON(b []byte) error {
	var s string
	if err := json.Unmarshal(b, &s); err != nil {
		return fmt.Errorf("invalid date, want YYYY-MM-DD")
	}
	p, err := Parse(s)
	if err != nil {
		return err
	}
	*d = p
	return nil
}

func (d *Date) ScanDate(v pgtype.Date) error {
	if !v.Valid {
		return fmt.Errorf("cannot scan NULL into dates.Date")
	}
	*d = New(v.Time.Year(), v.Time.Month(), v.Time.Day())
	return nil
}

func (d Date) DateValue() (pgtype.Date, error) {
	return pgtype.Date{Time: d.t, Valid: true}, nil
}

// Clock is a time of day with minute precision ("15:00").
type Clock struct{ Minutes int }

func ParseClock(s string) (Clock, error) {
	t, err := time.Parse("15:04", s)
	if err != nil {
		return Clock{}, fmt.Errorf("invalid time %q, want HH:MM", s)
	}
	return Clock{t.Hour()*60 + t.Minute()}, nil
}

func (c Clock) String() string { return fmt.Sprintf("%02d:%02d", c.Minutes/60, c.Minutes%60) }

func (c Clock) MarshalJSON() ([]byte, error) { return json.Marshal(c.String()) }

func (c *Clock) UnmarshalJSON(b []byte) error {
	var s string
	if err := json.Unmarshal(b, &s); err != nil {
		return fmt.Errorf("invalid time, want HH:MM")
	}
	p, err := ParseClock(s)
	if err != nil {
		return err
	}
	*c = p
	return nil
}

func (c *Clock) ScanTime(v pgtype.Time) error {
	if !v.Valid {
		return fmt.Errorf("cannot scan NULL into dates.Clock")
	}
	c.Minutes = int(v.Microseconds / 60_000_000)
	return nil
}

func (c Clock) TimeValue() (pgtype.Time, error) {
	return pgtype.Time{Microseconds: int64(c.Minutes) * 60_000_000, Valid: true}, nil
}
