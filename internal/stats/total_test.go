package stats

import (
	"fmt"
	"math/rand/v2"
	"testing"
	"time"

	"github.com/Stars76/Xi/internal/dateutil"
	"github.com/Stars76/Xi/internal/store"
)

func at(day, h, m int) time.Time { return time.Date(2026, 9, day, h, m, 0, 0, time.Local) }

// round is a round of focus on t1, of which mins were worked before its end.
func round(start, end time.Time, mins int, result string) store.HistoryEntry {
	return store.HistoryEntry{Day: dateutil.TodayKey(end), Phase: "focus", Result: result, PlannedMinutes: mins, ActualMinutes: mins, TaskID: "t1",
		StartedAt: start.UTC().Format(time.RFC3339Nano), FinishedAt: end.UTC().Format(time.RFC3339Nano)}
}

func drawn(blocks []TimelineBlock) string {
	out := ""
	for _, b := range blocks {
		out += fmt.Sprintf("%s–%s %d×%d分 ", ToHhmm(b.StartMin), ToHhmm(b.EndMin), b.Segments, b.Minutes)
	}
	return out
}

// TestRoundOfTwoDays: a round counts for the day it ended, and shows there when it was.
func TestRoundOfTwoDays(t *testing.T) {
	for name, c := range map[string]struct {
		h     store.HistoryEntry
		drawn string
		hours map[int]int
	}{
		"over midnight":       {round(at(8, 23, 50), at(9, 0, 15), 25, "done"), "00:00–00:15 1×25分 ", map[int]int{0: 25}},
		"paused for a night":  {round(at(8, 17, 0), at(9, 9, 10), 25, "done"), "08:45–09:10 1×25分 ", map[int]int{8: 15, 9: 10}},
		"over the full hour":  {round(at(9, 9, 50), at(9, 10, 15), 25, "done"), "09:50–10:15 1×25分 ", map[int]int{9: 10, 10: 15}},
		"three hours":         {round(at(9, 8, 30), at(9, 11, 30), 180, "done"), "08:30–11:30 1×180分 ", map[int]int{8: 30, 9: 60, 10: 60, 11: 30}},
		"without a beginning": {store.HistoryEntry{Day: "2026-09-09", Phase: "focus", Result: "done", PlannedMinutes: 30, ActualMinutes: 30, FinishedAt: at(9, 9, 0).UTC().Format(time.RFC3339)}, "08:30–09:00 1×30分 ", map[int]int{8: 30}},
	} {
		history := []store.HistoryEntry{c.h}
		if got := drawn(DayTimeline(history, "2026-09-09", nil)); got != c.drawn {
			t.Errorf("%s is drawn as %q, want %q", name, got, c.drawn)
		}
		sum := Summary(history, nil, "week", at(9, 23, 0))
		for h, m := range sum.Hours {
			if m != c.hours[h] {
				t.Errorf("%s: %d minutes from %d o'clock, want %d", name, m, h, c.hours[h])
			}
		}
	}
}

// TestChangedBlockLeavesLaterRoundsAlone: what was done to a block is not done to a round after it.
func TestChangedBlockLeavesLaterRoundsAlone(t *testing.T) {
	const day = "2026-09-09"
	first, second, later := round(at(9, 9, 0), at(9, 9, 25), 25, "done"), round(at(9, 9, 30), at(9, 9, 55), 25, "done"), round(at(9, 10, 0), at(9, 10, 25), 25, "done")
	block := DayTimeline([]store.HistoryEntry{first, second}, day, nil)[0]
	hide := true
	hidden := &store.TimelineOverrides{Edits: []store.TimelineEdit{{Key: block.Key, Hidden: &hide, Until: block.Until()}}}
	moved := &store.TimelineOverrides{Edits: []store.TimelineEdit{{Key: block.Key, Start: "08:50", End: "09:50", Until: block.Until()}}}
	all := []store.HistoryEntry{first, second, later}
	for _, c := range []struct {
		name string
		ov   *store.TimelineOverrides
		want string
	}{
		{"untouched", nil, "09:00–10:25 3×75分 "},
		{"hidden", hidden, "10:00–10:25 1×25分 "},
		{"moved", moved, "08:50–09:50 2×50分 10:00–10:25 1×25分 "},
	} {
		if got := drawn(DayTimeline(all, day, c.ov)); got != c.want {
			t.Errorf("%s: %q, want %q", c.name, got, c.want)
		}
	}
	// As an earlier version wrote it, without the end, it is as it was.
	hidden.Edits[0].Until = ""
	if got := drawn(DayTimeline(all, day, hidden)); got != "" {
		t.Errorf("hidden by an earlier version: %q", got)
	}
}

// TestOneTotal: completed rounds and time entered by hand count, everywhere; interrupted rounds don't.
func TestOneTotal(t *testing.T) {
	now := at(9, 23, 0)
	history := []store.HistoryEntry{
		round(at(9, 9, 0), at(9, 9, 25), 25, "done"), round(at(9, 11, 0), at(9, 11, 10), 10, "abandoned"),
		{Day: "2026-09-09", Phase: "short", Result: "done", PlannedMinutes: 5, StartedAt: at(9, 9, 25).Format(time.RFC3339), FinishedAt: at(9, 9, 30).Format(time.RFC3339)},
	}
	ov := &store.TimelineOverrides{Manual: []store.ManualBlock{
		{ID: "m", Day: "2026-09-09", Start: "23:00", End: "24:00", Title: "读书"}, {ID: "n", Day: "2026-09-08", Start: "07:30", End: "08:15"},
		{ID: "x", Day: "2026-09-09", Start: "10:00", End: "09:00"},
	}}
	if m, r := FocusTime(history, ov, "2026-09-09"); m != 85 || r != 1 {
		t.Errorf("the day: %d minutes, %d rounds", m, r)
	}
	all := WithManual(history, ov)
	if len(history) != 3 {
		t.Error("the records were changed")
	}
	week := Summary(all, nil, "week", now)
	if week.Minutes != 130 || week.Rounds != 1 || week.Streak != 2 || week.Hours[23] != 60 || week.Hours[7] != 30 || week.Hours[8] != 15 {
		t.Errorf("the week: %+v", week)
	}
	if year := YearlySummary(all, nil, now); year.TotalMinutes != 130 || year.TotalRounds != 1 || year.CurrentStreak != 2 || year.LongestStreak != 2 {
		t.Errorf("the year: %d minutes, %d rounds, streaks %d and %d", year.TotalMinutes, year.TotalRounds, year.CurrentStreak, year.LongestStreak)
	}
	if n := TaskTotals(all)["t1"]; n != 0 { // the round has no day of its task
		t.Errorf("the task: %d minutes", n)
	}
}

func TestLongestStreakIsOfAllTime(t *testing.T) {
	now := at(9, 20, 0)
	var history []store.HistoryEntry
	for d := range 400 { // every day but one, half a year ago
		if d != 180 {
			end := now.AddDate(0, 0, -d)
			history = append(history, round(end.Add(-25*time.Minute), end, 25, "done"))
		}
	}
	y := YearlySummary(history, nil, now)
	if y.CurrentStreak != 180 || y.LongestStreak != 219 {
		t.Errorf("streaks: %d now, %d the longest, want 180 and 219", y.CurrentStreak, y.LongestStreak)
	}
}

// TestTotalsAddUp: over any rounds, the hours, the days and the periods say the same.
func TestTotalsAddUp(t *testing.T) {
	r := rand.New(rand.NewPCG(1, 2))
	now := at(30, 23, 59)
	var history []store.HistoryEntry
	byDay := map[string]int{}
	for range 400 {
		start := now.Add(-time.Duration(r.IntN(60*24*60)) * time.Minute)
		mins := 1 + r.IntN(180)
		end := start.Add(time.Duration(mins+r.IntN(600)) * time.Minute)
		if end.After(now) {
			continue
		}
		h := round(start, end, mins, []string{"done", "recovered", "abandoned"}[r.IntN(3)])
		history = append(history, h)
		byDay[h.Day] += FocusMinutes(h)
	}
	month, hours, want := Summary(history, nil, "month", now), 0, 0
	for _, m := range month.Hours {
		hours += m
	}
	for day, m := range byDay {
		if day >= month.Since {
			want += m
		}
		if got, _ := FocusTime(history, nil, day); got != m {
			t.Errorf("%s: %d minutes, want %d", day, got, m)
		}
		shown := 0
		for _, b := range DayTimeline(history, day, nil) {
			if b.Result != "abandoned" {
				shown += b.Minutes
			}
		}
		if shown != m {
			t.Errorf("%s: the timeline has %d minutes, want %d", day, shown, m)
		}
	}
	if month.Minutes != want || hours != want {
		t.Errorf("the month has %d minutes and its hours %d, want %d", month.Minutes, hours, want)
	}
}
