package store

import (
	"slices"

	"github.com/Stars76/Xi/internal/dateutil"
)

// NormalizeWeekdays sorts days of the week, 1 (Monday) to 7 (Sunday), and drops what is not one. All
// seven are the same as none: every day.
func NormalizeWeekdays(days []int) []int {
	out := slices.Clone(days)
	slices.Sort(out)
	out = slices.DeleteFunc(slices.Compact(out), func(d int) bool { return d < 1 || d > 7 })
	if len(out) == 0 || len(out) == 7 {
		return nil
	}
	return out
}

// DueOn reports whether the task comes on day.
func (t DailyTemplate) DueOn(day string) bool {
	return len(t.Weekdays) == 0 || slices.Contains(t.Weekdays, dateutil.Weekday(day))
}

// dueSince reports whether the task has come on a day after day, up to today.
func (t DailyTemplate) dueSince(day, today string) bool {
	for range 7 { // whatever its days, one of them comes within a week
		if day = dateutil.ShiftDay(day, 1); day > today {
			return false
		}
		if t.DueOn(day) {
			return true
		}
	}
	return true
}

// CarryOver returns the rule by which unfinished tasks of earlier days are on the list today. They all
// come along, but one that repeats only until the next one comes: it stays on its day when its template
// has come since, there is a later one, or the template is gone.
func CarryOver(days map[string]*DayBucket, repeats []DailyTemplate, today string) func(t Task, day string) bool {
	latest := map[string]string{} // the last day up to today that has the repeating task
	for day, b := range days {
		if b == nil || day > today {
			continue
		}
		for _, t := range b.Tasks {
			if t.DailyID != "" {
				latest[t.DailyID] = max(latest[t.DailyID], day)
			}
		}
	}
	return func(t Task, day string) bool {
		if t.Done || t.DailyID == "" {
			return !t.Done
		}
		i := slices.IndexFunc(repeats, func(dt DailyTemplate) bool { return dt.ID == t.DailyID })
		return i >= 0 && latest[t.DailyID] <= day && !repeats[i].dueSince(day, today)
	}
}
