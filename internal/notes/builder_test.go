package notes

import (
	"strings"
	"testing"
	"time"

	"github.com/Stars76/Xi/internal/store"
)

// noteStore has two days of two weeks: Friday 4 September with a finished round, and Wednesday the 9th with
// a finished round, one broken off, and a time entered by hand.
func noteStore(t *testing.T) *store.Store {
	t.Helper()
	st := store.NewStore(t.TempDir(), nil)
	t.Cleanup(func() { _ = st.Flush() })
	st.Load()
	done := func(id, title string) *store.DayBucket {
		return &store.DayBucket{Tasks: []store.Task{{ID: id, Title: title, Done: true, Subtasks: []store.Subtask{}}}, DismissedDaily: map[string]bool{}}
	}
	st.SetJSON(store.KeyStateV2, store.FocusState{ViewDay: "2026-09-09", Days: map[string]*store.DayBucket{
		"2026-09-04": done("t1", "写方案"), "2026-09-09": done("t2", "读书"),
	}})
	round := func(day, id, title, result string, start time.Time, planned, actual int) store.HistoryEntry {
		return store.HistoryEntry{Day: day, Phase: "focus", Result: result, TaskID: id, TaskDay: day, TaskTitle: title,
			StartedAt: start.Format(time.RFC3339), FinishedAt: start.Add(time.Duration(actual) * time.Minute).Format(time.RFC3339),
			PlannedMinutes: planned, ActualMinutes: actual}
	}
	st.SetJSON(store.KeyTimerHistory, []store.HistoryEntry{
		round("2026-09-04", "t1", "写方案", "done", time.Date(2026, 9, 4, 14, 0, 0, 0, time.Local), 25, 25),
		round("2026-09-09", "t2", "读书", "done", time.Date(2026, 9, 9, 9, 0, 0, 0, time.Local), 45, 45),
		round("2026-09-09", "t2", "读书", "abandoned", time.Date(2026, 9, 9, 11, 0, 0, 0, time.Local), 25, 8),
	})
	st.SetJSON(store.KeyTimelineOverrides, store.TimelineOverrides{Edits: []store.TimelineEdit{}, Manual: []store.ManualBlock{
		{ID: "m1", Day: "2026-09-09", Start: "07:00", End: "07:30", Title: "路上听课"},
	}})
	return st
}

func TestNotesCountAsTheAppDoes(t *testing.T) {
	st, now := noteStore(t), time.Date(2026, 9, 9, 18, 0, 0, 0, time.Local)
	for _, tc := range []struct {
		req  BuildRequest
		want []string
		not  []string
	}{
		{BuildRequest{Kind: "daily", Day: "2026-09-09"},
			[]string{"专注 75 分钟", "1 轮", "`07:00–07:30` 路上听课", "`09:00–09:45` 读书", "`11:00–11:08` 读书（中断）"}, nil},
		{BuildRequest{Kind: "task", TaskID: "t2", TaskDay: "2026-09-09"},
			[]string{"45 分钟", "`11:00–11:08`"}, []string{"路上听课", "53 分钟"}},
		// The week of a day long gone, whichever day of it.
		{BuildRequest{Kind: "weekly", Day: "2026-09-02"},
			[]string{"2026-08-31", "2026-09-06", "专注 25 分钟", "写方案"}, []string{"读书"}},
		{BuildRequest{Kind: "weekly", Day: "2026-09-09"},
			[]string{"2026-09-07", "2026-09-09", "专注 75 分钟", "读书"}, []string{"写方案"}},
	} {
		res := BuildNote(st, tc.req, now)
		for _, s := range tc.want {
			if !strings.Contains(res.Text, s) {
				t.Errorf("%+v: %q is missing in\n%s", tc.req, s, res.Text)
			}
		}
		for _, s := range tc.not {
			if strings.Contains(res.Text, s) {
				t.Errorf("%+v: %q is wrong in\n%s", tc.req, s, res.Text)
			}
		}
	}
}

func TestEveryWordIsFilledIn(t *testing.T) {
	full, empty := noteStore(t), store.NewStore(t.TempDir(), nil)
	empty.Load()
	now := time.Date(2026, 9, 9, 18, 0, 0, 0, time.Local)
	for kind, def := range DefaultTemplates {
		words := Words(kind)
		if len(words) == 0 {
			t.Errorf("no words for %s", kind)
		}
		for name, st := range map[string]*store.Store{"with data": full, "at the beginning": empty} {
			for _, w := range words {
				got := Preview(st, kind, w.Text, now)
				if strings.Contains(got, "{{") || st == full && strings.TrimSpace(got) == "" {
					t.Errorf("%s, %s: %s gives %q", kind, name, w.What, got)
				}
			}
			if got := Preview(st, kind, def.Text, now); strings.Contains(got, "{{") {
				t.Errorf("%s, %s: the template leaves\n%s", kind, name, got)
			}
		}
	}
	if got := Preview(full, "task", "{{task_title}}", now); got != "读书" {
		t.Errorf("the preview is about %q, want the task focused on last", got)
	}
}
