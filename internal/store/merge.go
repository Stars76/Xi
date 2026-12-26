package store

import (
	"encoding/json"
	"maps"
	"slices"
)

// mergeData returns mine with what only theirs has: tasks, repeating tasks, focus records, times added by
// hand, note templates and sightings. Where both have something, and in the settings, mine stays.
func mergeData(mine, theirs map[string]json.RawMessage) (merged map[string]json.RawMessage, history []HistoryEntry) {
	out := maps.Clone(mine)
	for k, v := range theirs {
		if _, has := mine[k]; !has && !isMoment(k) && !isHistoryKey(k) {
			out[k] = v
		}
	}
	both(mine, theirs, KeyStateV2, func(a, b FocusState) { out[KeyStateV2] = mustMarshal(mergeTasks(a, b)) })
	both(mine, theirs, KeyDaily, func(a, b DailyConfig) {
		for _, t := range b.Tasks {
			if !slices.ContainsFunc(a.Tasks, func(o DailyTemplate) bool {
				return o.ID == t.ID || o.Title == t.Title && slices.Equal(o.Weekdays, t.Weekdays)
			}) {
				a.Tasks = append(a.Tasks, t)
			}
		}
		out[KeyDaily] = mustMarshal(a)
	})
	both(mine, theirs, KeyTimelineOverrides, func(a, b TimelineOverrides) {
		for _, e := range b.Edits {
			if !slices.ContainsFunc(a.Edits, func(o TimelineEdit) bool { return o.Key == e.Key }) {
				a.Edits = append(a.Edits, e)
			}
		}
		for _, m := range b.Manual {
			if !slices.ContainsFunc(a.Manual, func(o ManualBlock) bool { return o.ID == m.ID }) {
				a.Manual = append(a.Manual, m)
			}
		}
		out[KeyTimelineOverrides] = mustMarshal(a)
	})
	both(mine, theirs, KeyExportTemplate, func(a, b ExportTemplate) {
		templates := maps.Clone(b.Templates)
		if templates == nil {
			templates = map[string]NoteTemplateEntry{}
		}
		maps.Copy(templates, a.Templates)
		out[KeyExportTemplate] = mustMarshal(ExportTemplate{Templates: templates})
	})
	both(mine, theirs, KeySeaScene, func(a, b SeaSceneConfig) {
		a.Normalize() // makes the maps
		for k, n := range b.Sightings {
			a.Sightings[k] = max(a.Sightings[k], n)
		}
		for k, day := range b.LastSeen {
			a.LastSeen[k] = max(a.LastSeen[k], day)
		}
		a.FishCaught = max(a.FishCaught, b.FishCaught)
		out[KeySeaScene] = mustMarshal(a)
	})
	old, _ := decodeHistory(mine)
	add, _ := decodeHistory(theirs)
	return out, mergeHistory(old, add)
}

// isMoment reports whether key is about the moment the backup was made: a round that was running, and
// what the app has worked out by itself.
func isMoment(key string) bool {
	return slices.Contains([]string{KeyTimerState, KeyTimerRun, KeyTimerStats, KeyApp}, key)
}

// both calls fn if key is in a and in b.
func both[T any](a, b map[string]json.RawMessage, key string, fn func(a, b T)) {
	var x, y T
	if json.Unmarshal(a[key], &x) == nil && json.Unmarshal(b[key], &y) == nil {
		fn(x, y)
	}
}

func mergeTasks(mine, theirs FocusState) FocusState {
	have := map[string]bool{}
	for _, b := range mine.Days {
		for _, t := range b.Tasks {
			have[t.ID] = true
		}
	}
	for day, b := range theirs.Days {
		old := mine.Days[day]
		if old == nil {
			old = &DayBucket{}
		}
		sum := &DayBucket{Tasks: old.Tasks, DismissedDaily: map[string]bool{}}
		maps.Copy(sum.DismissedDaily, b.DismissedDaily)
		maps.Copy(sum.DismissedDaily, old.DismissedDaily)
		for _, t := range b.Tasks {
			// A repeating task shows up on every computer by itself.
			came := t.DailyID != "" && slices.ContainsFunc(old.Tasks, func(o Task) bool { return o.DailyID == t.DailyID })
			if !have[t.ID] && !came {
				sum.Tasks = append(sum.Tasks, t)
			}
		}
		mine.Days[day] = sum
	}
	return mine
}
