package stats

import (
	"fmt"
	"slices"
	"testing"
	"time"

	"github.com/Stars76/Xi/internal/store"
)

func TestPeriodEnds(t *testing.T) {
	at := func(s string) time.Time {
		d, err := time.ParseInLocation("2006-01-02 15:04:05", s, time.Local)
		if err != nil {
			t.Fatal(err)
		}
		return d
	}
	for _, tc := range []struct {
		period      string
		back        int
		now         string
		end, before string
	}{
		// A Wednesday: this week as far as it goes, against the last one as far as that.
		{"week", 0, "2026-09-09 14:30:00", "2026-09-09 14:30:00", "2026-09-02 14:30:00"},
		{"week", 1, "2026-09-09 14:30:00", "2026-09-06 23:59:59", "2026-08-30 23:59:59"},
		{"week", 37, "2026-09-13 23:00:00", "2025-12-28 23:59:59", "2025-12-21 23:59:59"},
		{"month", 0, "2026-09-09 14:30:00", "2026-09-09 14:30:00", "2026-08-09 14:30:00"},
		{"month", 1, "2026-09-09 14:30:00", "2026-08-31 23:59:59", "2026-07-31 23:59:59"},
		{"month", 9, "2026-09-09 14:30:00", "2025-12-31 23:59:59", "2025-11-30 23:59:59"},
		// The month before has no such day.
		{"month", 0, "2026-03-31 08:00:00", "2026-03-31 08:00:00", "2026-02-28 23:59:59"},
		{"month", 1, "2026-03-31 08:00:00", "2026-02-28 23:59:59", "2026-01-31 23:59:59"},
	} {
		end, before := PeriodEnds(tc.period, tc.back, at(tc.now))
		if !end.Equal(at(tc.end)) || !before.Equal(at(tc.before)) {
			t.Errorf("%s %d at %s: %s and %s, want %s and %s", tc.period, tc.back, tc.now, end, before, tc.end, tc.before)
		}
	}
}

func TestSummaryByDayAndTask(t *testing.T) {
	round := func(day, task, title string, minutes int, result string) store.HistoryEntry {
		d, _ := time.ParseInLocation("2006-01-02 15", day+" 10", time.Local)
		return store.HistoryEntry{Day: day, Phase: "focus", Result: result, PlannedMinutes: minutes, ActualMinutes: minutes, TaskID: task,
			TaskDay: day, TaskTitle: title, StartedAt: d.Format(time.RFC3339), FinishedAt: d.Add(time.Duration(minutes) * time.Minute).Format(time.RFC3339)}
	}
	history := []store.HistoryEntry{
		round("2026-08-30", "old", "上周的事", 25, "done"),
		round("2026-08-31", "a", "写方案", 25, "done"),
		round("2026-09-01", "b", "背单词", 50, "done"),
		round("2026-09-01", "c", "", 25, "abandoned"),
		round("2026-09-02", "d", "背单词", 25, "recovered"), // the same task on another day
		round("2026-09-06", "", "", 10, "done"),
	}
	history = WithManual(history, &store.TimelineOverrides{Manual: []store.ManualBlock{{ID: "m", Day: "2026-09-06", Start: "20:00", End: "20:30", Title: "看书"}}})
	days := map[string]*store.DayBucket{"2026-08-31": {Tasks: []store.Task{{ID: "a", Title: "写季度方案"}}}} // it has been renamed since
	end, _ := PeriodEnds("week", 1, time.Date(2026, 9, 9, 12, 0, 0, 0, time.Local))

	sum := Summary(history, days, "week", end)
	if sum.Since != "2026-08-31" || sum.Until != "2026-09-06" || !slices.Equal(sum.ByDay, []int{25, 50, 25, 0, 0, 0, 40}) || !sum.Earlier {
		t.Fatalf("the week = %+v", sum)
	}
	if got := fmt.Sprint(sum.ByTask); got != "[{背单词 75} {看书 30} {写季度方案 25} { 10}]" {
		t.Fatalf("by task = %s", got)
	}
	total := 0
	for _, n := range sum.ByDay {
		total += n
	}
	if total != sum.Minutes {
		t.Fatalf("the days add up to %d of %d minutes", total, sum.Minutes)
	}

	// A month has as many days as it has, and the first one has nothing before it.
	aug := Summary(history, days, "month", time.Date(2026, 8, 31, 23, 59, 59, 0, time.Local))
	if len(aug.ByDay) != 31 || aug.ByDay[29] != 25 || aug.ByDay[30] != 25 || aug.Earlier {
		t.Fatalf("August = %+v", aug)
	}
}
