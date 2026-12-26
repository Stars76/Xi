package store

import (
	"encoding/json"
	"maps"
	"slices"
	"strings"
)

// The tasks of all days are one value of the data file, KeyStateV2. It grows with every day the app is
// used, while a change touches a day or two of it, so turning all of it into JSON and checking it at
// every change got slower and slower. The store keeps it decoded in Store.tasks, and encodes it when
// the file is written. The value is in tasks, in data or, unchanged, in both.

// tasksLocked returns the decoded tasks.
func (s *Store) tasksLocked() *FocusState {
	if s.tasks == nil && s.decodeTasksLocked() {
		s.dirty = true
		s.scheduleFlushLocked(FlushDebounce)
	}
	return s.tasks
}

// decodeTasksLocked moves the tasks from data to s.tasks. It reports whether they had to be changed:
// repaired, or put aside because nothing can be made of them.
func (s *Store) decodeTasksLocked() bool {
	s.tasks = &FocusState{Days: map[string]*DayBucket{}}
	raw, ok := s.data[KeyStateV2]
	if !ok {
		return false
	}
	var errs, repaired, dropped []string
	checked := validateFocusState(raw, KeyStateV2, &errs, &repaired, &dropped)
	if checked == nil {
		s.quarantineKeyLocked(KeyStateV2, raw, strings.Join(errs, "; "))
		return true
	}
	if len(dropped) > 0 {
		s.keepDamagedLocked(KeyStateV2, raw, strings.Join(dropped, "; "))
	}
	if len(repaired) > 0 && s.log != nil {
		s.log.Info("加载修复：", strings.Join(repaired, " | "))
	}
	s.tasks = checked
	delete(s.data, KeyStateV2)
	return len(repaired) > 0 || len(dropped) > 0
}

// wholeLocked returns data with nothing missing.
func (s *Store) wholeLocked() map[string]json.RawMessage {
	encodeTasks(s.data, s.tasks)
	return s.data
}

// rawLocked returns the JSON of key.
func (s *Store) rawLocked(key string) (json.RawMessage, bool) {
	if key == KeyStateV2 {
		encodeTasks(s.data, s.tasks)
	}
	raw, ok := s.data[key]
	return raw, ok
}

// encodeTasks adds the tasks to data unless it has them.
func encodeTasks(data map[string]json.RawMessage, tasks *FocusState) {
	if _, has := data[KeyStateV2]; !has && tasks != nil && len(tasks.Days) > 0 {
		data[KeyStateV2] = mustMarshal(tasks)
	}
}

// Tasks returns the tasks of every day. They are shared: don't change them, save what is new with
// SaveTasks.
func (s *Store) Tasks() FocusState {
	s.mu.Lock()
	defer s.mu.Unlock()
	return *s.tasksLocked()
}

// SaveTasks stores the given days, and viewDay as the day in view. All other days stay as they are. What does
// not fit the format is left out, which the result has in Error, for the rest to be saved all the same.
func (s *Store) SaveTasks(viewDay string, days map[string]*DayBucket) SetResult {
	raw, err := json.Marshal(FocusState{ViewDay: viewDay, Days: days})
	if err != nil {
		return SetResult{Error: "值无法序列化: " + err.Error()}
	}
	var errs, repaired, dropped []string
	checked := validateFocusState(raw, KeyStateV2, &errs, &repaired, &dropped) // a copy, out of the caller's reach
	wrong := slices.Concat(errs, dropped)
	res := SetResult{OK: checked != nil}
	if len(wrong) > 0 {
		res.Error = "值不符合结构要求：" + strings.Join(wrong[:min(3, len(wrong))], "；")
	}
	if !res.OK {
		return res
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	all := maps.Clone(s.tasksLocked().Days) // others may be reading the map
	for k := range days {
		if day := checked.Days[k]; day != nil {
			all[k] = day
		}
	}
	s.tasks = &FocusState{ViewDay: checked.ViewDay, Days: all}
	delete(s.data, KeyStateV2)
	s.dirty = true
	s.scheduleFlushLocked(FlushDebounce)
	return res
}
