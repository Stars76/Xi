package store

import (
	"slices"

	"github.com/Stars76/Xi/internal/dateutil"
)

// dueSince reports whether the task has come on a day after day, up to today.
func (t DailyTemplate) dueSince(day, today string) bool {
	next := t.Next(dateutil.ShiftDay(day, 1))
	return next <= today && t.On(next)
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
