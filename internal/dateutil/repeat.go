package dateutil

import (
	"slices"
	"time"
)

// Someday is the day of a task that has none yet. Whatever keeps or moves tasks takes it for a day like the
// others, one that never comes.
const Someday = "9999-12-31"

// Repeat says on which days something comes back: on those days of the week, 1 for Monday to 7, or on the
// day MonthDay of the month, which is the last one where a month is shorter, or else every day.
type Repeat struct {
	Weekdays []int  `json:"weekdays,omitempty"`
	MonthDay int    `json:"monthDay,omitempty"`
	From     string `json:"from,omitempty"` // not before this day
}

// Tidy sorts the days of the week and drops what is no day. All seven of them are the same as none.
func (r Repeat) Tidy() Repeat {
	out := Repeat{From: NormalizeKey(r.From)}
	if r.MonthDay >= 1 && r.MonthDay <= 31 {
		out.MonthDay = r.MonthDay
		return out
	}
	days := slices.Clone(r.Weekdays)
	slices.Sort(days)
	days = slices.DeleteFunc(slices.Compact(days), func(d int) bool { return d < 1 || d > 7 })
	if len(days) > 0 && len(days) < 7 {
		out.Weekdays = days
	}
	return out
}

// Same reports whether both come on the same days, whenever they begin.
func (r Repeat) Same(o Repeat) bool {
	return r.MonthDay == o.MonthDay && slices.Equal(r.Weekdays, o.Weekdays)
}

// On reports whether it comes on day.
func (r Repeat) On(day string) bool {
	t, ok := ParseKey(day)
	switch {
	case !ok || day < r.From:
		return false
	case r.MonthDay > 0:
		return t.Day() == min(r.MonthDay, daysIn(t.Year(), t.Month()))
	case len(r.Weekdays) > 0:
		return slices.Contains(r.Weekdays, Weekday(day))
	}
	return true
}

// Next returns the first day it comes on, from day on.
func (r Repeat) Next(day string) string {
	day = max(day, r.From)
	for range 31 { // from the last day of a month to that of the next
		if r.On(day) {
			break
		}
		day = ShiftDay(day, 1)
	}
	return day
}

func daysIn(year int, month time.Month) int {
	return time.Date(year, month+1, 0, 12, 0, 0, 0, time.UTC).Day()
}
