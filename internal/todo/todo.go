package todo

import (
	"maps"
	"slices"
	"strings"
	"time"

	"github.com/Stars76/Xi/internal/dateutil"
	"github.com/Stars76/Xi/internal/store"
)

// Service manages tasks, subtasks, daily templates, and task rollover in sisy-focus-state-v2.
type Service struct {
	st      *store.Store
	log     *store.Logger
	now     func() time.Time
	state   store.FocusState
	changed map[string]bool // the days handed out for changing since the last save, see day
}

func NewService(st *store.Store, logger *store.Logger, nowFn ...func() time.Time) *Service {
	nf := time.Now
	if len(nowFn) > 0 && nowFn[0] != nil {
		nf = nowFn[0]
	}
	return &Service{st: st, log: logger, now: nf}
}

func (s *Service) Init() {
	s.Load()
	s.RolloverOpenTasks()
	s.SyncDaily()
}

// BeginDay moves on to today after the date has changed while the app was open. A view of prev, the
// day that was today, follows.
func (s *Service) BeginDay(prev string) {
	if s.state.ViewDay == prev {
		s.SetViewDay(s.TodayKey())
	}
	s.RolloverOpenTasks()
	s.SyncDaily()
}

// Load reads the tasks and opens on today, whichever day was in view last time.
func (s *Service) Load() {
	s.state = store.FocusState{ViewDay: s.TodayKey(), Days: maps.Clone(s.st.Tasks().Days)}
	s.changed = map[string]bool{}
}

// persist saves the days that day handed out.
func (s *Service) persist() bool {
	days := make(map[string]*store.DayBucket, len(s.changed))
	for k := range s.changed {
		days[k] = s.state.Days[k]
	}
	res := s.st.SaveTasks(s.state.ViewDay, days)
	if res.Error != "" && s.log != nil {
		s.log.Error("保存今日事失败", res.Error)
	}
	if !res.OK {
		return false
	}
	clear(s.changed)
	return true
}

// day returns the bucket of key for changing it; persist saves it. Everything that changes a task has
// to come through here. The days loaded are shared with the store, so what is handed out is a copy.
func (s *Service) day(key string) *store.DayBucket {
	b := s.state.Days[key]
	if s.changed[key] {
		return b
	}
	own := &store.DayBucket{Tasks: []store.Task{}, DismissedDaily: map[string]bool{}}
	if b != nil {
		own.Tasks = append(own.Tasks, b.Tasks...)
		for i := range own.Tasks {
			own.Tasks[i].Subtasks = slices.Clone(own.Tasks[i].Subtasks)
		}
		maps.Copy(own.DismissedDaily, b.DismissedDaily)
	}
	s.state.Days[key] = own
	s.changed[key] = true
	return own
}

func (s *Service) TodayKey() string {
	return dateutil.TodayKey(s.now())
}

func (s *Service) ViewDay() string {
	return s.state.ViewDay
}

func (s *Service) IsToday() bool {
	return s.state.ViewDay == s.TodayKey()
}

// Tasks returns the tasks of the day in view. As with every list the service returns, change them
// through its methods only.
func (s *Service) Tasks() []store.Task {
	return s.TasksForDay(s.state.ViewDay)
}

// TasksForDay returns tasks for a specific YYYY-MM-DD day without changing ViewDay.
func (s *Service) TasksForDay(key string) []store.Task {
	nk := dateutil.NormalizeKey(key)
	if nk == "" {
		return nil
	}
	b := s.state.Days[nk]
	if b == nil {
		return nil
	}
	return b.Tasks
}

// ToggleTaskInDay toggles a task's completion status in a specific day bucket.
func (s *Service) ToggleTaskInDay(dayKey, id string) bool {
	nk := dateutil.NormalizeKey(dayKey)
	if nk == "" {
		nk = s.state.ViewDay
	}
	if s.state.Days[nk] == nil {
		return false
	}
	b := s.day(nk)
	for i := range b.Tasks {
		if b.Tasks[i].ID == id {
			b.Tasks[i].Done = !b.Tasks[i].Done
			s.doneToday(id)
			s.persist()
			return true
		}
	}
	return false
}

// ToggleSubtaskInDay toggles a subtask's completion status in a specific day bucket.
func (s *Service) ToggleSubtaskInDay(dayKey, taskID, subID string) bool {
	nk := dateutil.NormalizeKey(dayKey)
	if nk == "" {
		nk = s.state.ViewDay
	}
	if s.state.Days[nk] == nil {
		return false
	}
	b := s.day(nk)
	for i := range b.Tasks {
		if b.Tasks[i].ID == taskID {
			for j := range b.Tasks[i].Subtasks {
				if b.Tasks[i].Subtasks[j].ID == subID {
					b.Tasks[i].Subtasks[j].Done = !b.Tasks[i].Subtasks[j].Done
					s.persist()
					return true
				}
			}
			return false
		}
	}
	return false
}

func (s *Service) HasTasks(key string) bool {
	b := s.state.Days[key]
	return b != nil && len(b.Tasks) > 0
}

func (s *Service) Days() map[string]*store.DayBucket {
	return s.state.Days
}

// SetViewDay changes the day in view. The next change of a task saves it, which is soon enough: the app
// opens on today anyway.
func (s *Service) SetViewDay(key string) {
	if nk := dateutil.NormalizeKey(key); nk != "" {
		s.state.ViewDay = nk
	}
}

func (s *Service) ShiftView(delta int) {
	s.SetViewDay(dateutil.ShiftDay(s.state.ViewDay, delta))
}

func (s *Service) GoToday() {
	s.SetViewDay(s.TodayKey())
	s.SyncDaily()
}

// RolloverOpenTasks carries unfinished tasks from earlier dates to today at top, as store.CarryOver has it.
// Those that it carried to a day still to come, as the computer's date was wrong, are brought back.
func (s *Service) RolloverOpenTasks() bool {
	today := s.TodayKey()
	carried := store.CarryOver(s.state.Days, s.DailyConfig().Tasks, today)
	keys := slices.Sorted(maps.Keys(s.state.Days))

	moved := false
	for _, k := range keys {
		dd := s.state.Days[k]
		if dd == nil || len(dd.Tasks) == 0 || k == today {
			continue
		}
		var goTasks []store.Task
		keep := []store.Task{}
		for _, t := range dd.Tasks {
			comes := false
			if k < today {
				comes = carried(t, k)
			} else {
				comes = !t.Done && t.RolledFrom != "" && t.RolledFrom <= today
			}
			if comes {
				switch t.RolledFrom {
				case "":
					t.RolledFrom = k
				case today:
					t.RolledFrom = "" // it was never late
				}
				goTasks = append(goTasks, t)
				moved = true
			} else {
				keep = append(keep, t)
			}
		}
		if len(goTasks) > 0 {
			s.day(k).Tasks = keep
			todayBucket := s.day(today)
			todayBucket.Tasks = append(goTasks, todayBucket.Tasks...)
		}
	}
	if moved {
		s.persist()
	}
	return moved
}

func (s *Service) DailyConfig() store.DailyConfig {
	var cfg store.DailyConfig
	if s.st.GetJSON(store.KeyDaily, &cfg) && cfg.Tasks != nil {
		out := make([]store.DailyTemplate, 0, len(cfg.Tasks))
		for _, t := range cfg.Tasks {
			title := strings.TrimSpace(t.Title)
			if title == "" {
				continue
			}
			id := t.ID
			if id == "" {
				id = store.RandID("d")
			}
			out = append(out, store.DailyTemplate{ID: id, Title: title, Repeat: t.Repeat.Tidy(), Alarm: t.Alarm})
		}
		return store.DailyConfig{Tasks: out}
	}
	return store.DailyConfig{Tasks: []store.DailyTemplate{}}
}

// SyncDaily adds the repeating tasks that come today.
func (s *Service) SyncDaily() bool {
	cfg := s.DailyConfig()
	if len(cfg.Tasks) == 0 {
		return false
	}
	today := s.TodayKey()
	dd := s.day(today)
	had := map[string]bool{}
	for _, t := range dd.Tasks {
		if t.DailyID != "" {
			had[t.DailyID] = true
		}
	}
	added := false
	for _, dt := range cfg.Tasks {
		if had[dt.ID] || dd.DismissedDaily[dt.ID] || !dt.On(today) {
			continue
		}
		dd.Tasks = append(dd.Tasks, s.nextOf(dt, today))
		added = true
	}
	if added {
		s.persist()
	}
	return added
}

// nextOf returns the task that dt has come on day: with the note and the steps of the one before it, if
// there was one, and the steps still to do.
func (s *Service) nextOf(dt store.DailyTemplate, day string) store.Task {
	t := store.Task{
		ID:        store.RandID("t"),
		DailyID:   dt.ID,
		Title:     dt.Title,
		Subtasks:  []store.Subtask{},
		CreatedAt: s.now().UTC().Format(time.RFC3339Nano),
		Alarm:     dt.Alarm,
	}
	last, before := "", store.Task{}
	for k, b := range s.state.Days {
		if b == nil || k <= last || k >= day {
			continue
		}
		if i := slices.IndexFunc(b.Tasks, func(t store.Task) bool { return t.DailyID == dt.ID }); i >= 0 {
			last, before = k, b.Tasks[i]
		}
	}
	t.Note = before.Note
	for _, sub := range before.Subtasks {
		t.Subtasks = append(t.Subtasks, store.Subtask{ID: store.RandID("s"), Title: sub.Title, Minutes: sub.Minutes})
	}
	return t
}

func (s *Service) findTask(id string) (*store.Task, int) {
	tasks := s.day(s.state.ViewDay).Tasks
	for i := range tasks {
		if tasks[i].ID == id {
			return &tasks[i], i
		}
	}
	return nil, -1
}

// AddTask adds a task to the day in view.
func (s *Service) AddTask(title string) *store.Task {
	return s.AddTaskOn(s.state.ViewDay, title, "")
}

// AddTaskOn adds a task on top of the list of day, with the time to remind of it or "".
func (s *Service) AddTaskOn(day, title, alarm string) *store.Task {
	v := strings.TrimSpace(title)
	if v == "" || !dateutil.IsValidKey(day) {
		return nil
	}
	t := store.Task{
		ID:        store.RandID("t"),
		Title:     v,
		Subtasks:  []store.Subtask{},
		Done:      false,
		CreatedAt: s.now().UTC().Format(time.RFC3339Nano),
		Alarm:     alarm,
	}
	dd := s.day(day)
	dd.Tasks = append([]store.Task{t}, dd.Tasks...)
	s.persist()
	return &dd.Tasks[0]
}

// SetTaskTitle, SetTaskNote, SetSubTitle and AddSubtask take what has been typed about a task. They find it
// on whatever day it is: it may have moved while that was being typed.
func (s *Service) SetTaskTitle(id, title string) bool {
	v := strings.TrimSpace(title)
	return v != "" && s.changeFound(id, func(t *store.Task) { t.Title = v })
}

// changeTask changes the task id of day, and reports whether it is there.
func (s *Service) changeTask(day, id string, change func(*store.Task)) bool {
	i := slices.IndexFunc(s.TasksForDay(day), func(t store.Task) bool { return t.ID == id })
	if i < 0 {
		return false
	}
	change(&s.day(dateutil.NormalizeKey(day)).Tasks[i])
	s.persist()
	return true
}

// taskOf returns the task id of day, to look at.
func (s *Service) taskOf(day, id string) (store.Task, bool) {
	for _, t := range s.TasksForDay(day) {
		if t.ID == id {
			return t, true
		}
	}
	return store.Task{}, false
}

// Find returns the task id, to look at, with the day that it is on.
func (s *Service) Find(id string) (day string, t store.Task, ok bool) {
	if t, ok := s.taskOf(s.state.ViewDay, id); ok {
		return s.state.ViewDay, t, true
	}
	for day := range s.state.Days {
		if t, ok := s.taskOf(day, id); ok {
			return day, t, true
		}
	}
	return "", store.Task{}, false
}

// changeFound is changeTask for a task on whatever day it is.
func (s *Service) changeFound(id string, change func(*store.Task)) bool {
	day, _, _ := s.Find(id)
	return s.changeTask(day, id, change)
}

// SnoozeTask has a task of day remind once more, at a time of its own beside its alarm. undo takes that back.
func (s *Service) SnoozeTask(day, id string, at time.Time) (undo func(), ok bool) {
	t, there := s.taskOf(day, id)
	if !there || t.Done {
		return nil, false
	}
	set := func(to string) { s.changeTask(day, id, func(t *store.Task) { t.Snooze = to }) }
	set(at.Format(dateutil.MinuteLayout))
	return func() { set(t.Snooze) }, true
}

// SetTaskAlarm sets the time to remind of a task of day, or none for "". One that repeats comes with it from
// now on. undo has both as they were.
func (s *Service) SetTaskAlarm(day, id, hhmm string) (undo func(), ok bool) {
	t, there := s.taskOf(day, id)
	alarm, ok := normalizeAlarm(hhmm)
	if !there || !ok {
		return nil, false
	}
	daily, dailyWas := t.DailyID, ""
	follows := daily != "" && day >= s.TodayKey() &&
		s.changeDaily(daily, func(dt *store.DailyTemplate) { dailyWas, dt.Alarm = dt.Alarm, alarm })
	s.changeTask(day, id, func(t *store.Task) { t.Alarm, t.Snooze = alarm, "" })
	return func() {
		if follows {
			s.changeDaily(daily, func(dt *store.DailyTemplate) { dt.Alarm = dailyWas })
		}
		s.changeTask(day, id, func(now *store.Task) { now.Alarm, now.Snooze = t.Alarm, t.Snooze })
	}, true
}

// normalizeAlarm is dateutil.NormalizeAlarm with "" for no alarm.
func normalizeAlarm(hhmm string) (string, bool) {
	v := strings.TrimSpace(hhmm)
	if v == "" {
		return "", true
	}
	return dateutil.NormalizeAlarm(v)
}

func (s *Service) ToggleTask(id string) (bool, bool) {
	t, _ := s.findTask(id)
	if t == nil {
		return false, false
	}
	t.Done = !t.Done
	done := t.Done
	s.doneToday(id)
	s.persist()
	return done, true
}

// doneToday moves a task that is done without ever having had a day to today, for the day to count it.
func (s *Service) doneToday(id string) {
	i := slices.IndexFunc(s.TasksForDay(dateutil.Someday), func(t store.Task) bool { return t.ID == id && t.Done })
	if i < 0 {
		return
	}
	later, today := s.day(dateutil.Someday), s.day(s.TodayKey())
	today.Tasks = slices.Insert(today.Tasks, 0, later.Tasks[i])
	later.Tasks = slices.Delete(later.Tasks, i, i+1)
}

// NotDone takes back that a task without a day has been done, which is one of day now.
func (s *Service) NotDone(day, id string) bool {
	i := slices.IndexFunc(s.TasksForDay(day), func(t store.Task) bool { return t.ID == id })
	if i < 0 {
		return false
	}
	dd, later := s.day(day), s.day(dateutil.Someday)
	t := dd.Tasks[i]
	t.Done = false
	dd.Tasks = slices.Delete(dd.Tasks, i, i+1)
	later.Tasks = slices.Insert(later.Tasks, 0, t)
	s.persist()
	return true
}

// SetTaskNote sets the note of a task, or takes it away for "".
func (s *Service) SetTaskNote(id, note string) bool {
	return s.changeFound(id, func(t *store.Task) { t.Note = strings.TrimSpace(note) })
}

// TakeBack removes a task of day that has just been added, as if it had never been.
func (s *Service) TakeBack(day, id string) {
	if slices.ContainsFunc(s.TasksForDay(day), func(t store.Task) bool { return t.ID == id }) {
		dd := s.day(day)
		dd.Tasks = slices.DeleteFunc(dd.Tasks, func(t store.Task) bool { return t.ID == id })
		s.persist()
	}
}

// DeleteTask deletes the task and returns a snapshot for undo.
func (s *Service) DeleteTask(id string) (store.Task, int, bool) {
	dd := s.day(s.state.ViewDay)
	t, idx := s.findTask(id)
	if t == nil {
		return store.Task{}, -1, false
	}
	removed := *t
	removed.Subtasks = slices.Clone(t.Subtasks)
	if t.DailyID != "" {
		dd.DismissedDaily[t.DailyID] = true
	}
	dd.Tasks = append(dd.Tasks[:idx], dd.Tasks[idx+1:]...)
	s.persist()
	return removed, idx, true
}

// RestoreTask puts a deleted task back at idx on day, where it was deleted. If that day has gone by since,
// the task moves on to today with the rest.
func (s *Service) RestoreTask(day string, task store.Task, idx int) bool {
	dd := s.day(day)
	if task.DailyID != "" {
		delete(dd.DismissedDaily, task.DailyID)
	}
	if idx < 0 || idx > len(dd.Tasks) {
		idx = len(dd.Tasks)
	}
	dd.Tasks = slices.Insert(dd.Tasks, idx, task)
	s.persist()
	s.catchUp(day)
	return true
}

// RescheduleTask moves an unfinished task from one day to the top of another, today or later. One that goes to
// dateutil.Someday no longer rings nor comes back.
// undo takes it back to where it was, with what has been done to it since; it reports false when the
// task is no longer on that day.
func (s *Service) RescheduleTask(from, id, day string) (undo func() bool, ok bool) {
	to, today := dateutil.NormalizeKey(day), s.TodayKey()
	was, there := s.taskOf(from, id)
	if !there || was.Done || to == from || to < today {
		return nil, false
	}
	moved := was
	moved.RolledFrom = "" // it is on the new day by plan, not by delay
	moved.Snooze = ""
	src, dst := s.day(from), s.day(to)
	idx := slices.IndexFunc(src.Tasks, func(t store.Task) bool { return t.ID == id })
	dismiss := was.DailyID != "" && !src.DismissedDaily[was.DailyID] && (from == today || s.beginsOn(was.DailyID, from))
	if dismiss {
		src.DismissedDaily[was.DailyID] = true // or SyncDaily brings another one
	}
	if was.DailyID != "" && slices.ContainsFunc(dst.Tasks, func(t store.Task) bool { return t.DailyID == was.DailyID }) {
		moved.DailyID = "" // the day has its own already: this one is a task like the rest
	}
	if to == dateutil.Someday {
		moved.DailyID, moved.Alarm = "", ""
	}
	src.Tasks = slices.Delete(src.Tasks, idx, idx+1)
	dst.Tasks = slices.Insert(dst.Tasks, 0, moved)
	s.persist()

	return func() bool {
		dst := s.day(to)
		i := slices.IndexFunc(dst.Tasks, func(t store.Task) bool { return t.ID == id })
		if i < 0 {
			return false
		}
		back := dst.Tasks[i]
		back.DailyID, back.RolledFrom, back.Snooze = was.DailyID, was.RolledFrom, was.Snooze
		if to == dateutil.Someday {
			back.Alarm = was.Alarm
		}
		dst.Tasks = slices.Delete(dst.Tasks, i, i+1)
		src := s.day(from)
		if dismiss {
			delete(src.DismissedDaily, was.DailyID)
		}
		src.Tasks = slices.Insert(src.Tasks, min(idx, len(src.Tasks)), back)
		s.persist()
		s.catchUp(from)
		return true
	}, true
}

// catchUp carries on to today what has come back to day, if that has gone by since.
func (s *Service) catchUp(day string) {
	if day < s.TodayKey() {
		s.RolloverOpenTasks()
		s.SyncDaily()
	}
}

// beginsOn reports whether day is the first on which the repeating task id comes.
func (s *Service) beginsOn(id, day string) bool {
	return slices.ContainsFunc(s.DailyConfig().Tasks, func(dt store.DailyTemplate) bool { return dt.ID == id && dt.From == day })
}

// MoveTask moves a task before or after another one in the list in view, today's or a later one.
func (s *Service) MoveTask(id, targetID string, after bool) bool {
	if s.state.ViewDay < s.TodayKey() || id == targetID {
		return false
	}
	dd := s.day(s.state.ViewDay)
	from := -1
	for i := range dd.Tasks {
		if dd.Tasks[i].ID == id {
			from = i
			break
		}
	}
	if from < 0 {
		return false
	}
	if targetID != "" {
		found := false
		for i := range dd.Tasks {
			if dd.Tasks[i].ID == targetID {
				found = true
				break
			}
		}
		if !found {
			return false
		}
	}
	item := dd.Tasks[from]
	dd.Tasks = append(dd.Tasks[:from], dd.Tasks[from+1:]...)
	to := len(dd.Tasks)
	if targetID != "" {
		for i := range dd.Tasks {
			if dd.Tasks[i].ID == targetID {
				to = i
				if after {
					to++
				}
				break
			}
		}
	}
	dd.Tasks = slices.Insert(dd.Tasks, to, item)
	s.persist()
	return true
}

func (s *Service) MoveTaskIndex(from, to int) bool {
	if !s.IsToday() {
		return false
	}
	dd := s.day(s.state.ViewDay)
	if from < 0 || from >= len(dd.Tasks) || to < 0 || to > len(dd.Tasks) || from == to {
		return false
	}
	item := dd.Tasks[from]
	dd.Tasks = append(dd.Tasks[:from], dd.Tasks[from+1:]...)
	if to > from {
		to--
	}
	if to < 0 {
		to = 0
	}
	if to > len(dd.Tasks) {
		to = len(dd.Tasks)
	}
	dd.Tasks = slices.Insert(dd.Tasks, to, item)
	s.persist()
	return true
}

func (s *Service) AddSubtask(taskID, title string) (sub *store.Subtask) {
	v := strings.TrimSpace(title)
	if v == "" {
		return nil
	}
	s.changeFound(taskID, func(t *store.Task) {
		t.Subtasks = append(t.Subtasks, store.Subtask{ID: store.RandID("s"), Title: v, Minutes: 5})
		t.Done = false
		sub = &t.Subtasks[len(t.Subtasks)-1]
	})
	return sub
}

// AddSteps adds steps to a task of day.
func (s *Service) AddSteps(day, id string, titles []string) {
	if len(titles) == 0 {
		return
	}
	s.changeTask(day, id, func(t *store.Task) {
		for _, title := range titles {
			t.Subtasks = append(t.Subtasks, store.Subtask{ID: store.RandID("s"), Title: title, Minutes: 5})
		}
	})
}

func (s *Service) SetSubTitle(taskID, subID, title string) (ok bool) {
	v := strings.TrimSpace(title)
	if v == "" {
		return false
	}
	s.changeFound(taskID, func(t *store.Task) {
		i := slices.IndexFunc(t.Subtasks, func(sub store.Subtask) bool { return sub.ID == subID })
		if ok = i >= 0; ok {
			t.Subtasks[i].Title = v
		}
	})
	return ok
}

func (s *Service) ToggleSubtask(taskID, subID string) (justCompleted bool, allDone bool, ok bool) {
	t, _ := s.findTask(taskID)
	if t == nil {
		return false, false, false
	}
	hit := -1
	for i := range t.Subtasks {
		if t.Subtasks[i].ID == subID {
			hit = i
			break
		}
	}
	if hit < 0 {
		return false, false, false
	}
	t.Subtasks[hit].Done = !t.Subtasks[hit].Done
	allDone = len(t.Subtasks) > 0
	for _, sub := range t.Subtasks {
		if !sub.Done {
			allDone = false
			break
		}
	}
	if allDone && !t.Done {
		t.Done = true
		justCompleted = true
	} else if !allDone {
		t.Done = false
	}
	s.doneToday(taskID)
	s.persist()
	return justCompleted, allDone, true
}

// DeleteSubtask deletes a step of a task of the day in view, which leaves the task as done or open as it
// was. undo puts it back wherever the task is by then, and reports false when that is gone.
func (s *Service) DeleteSubtask(taskID, subID string) (undo func() bool, ok bool) {
	t, _ := s.findTask(taskID)
	if t == nil {
		return nil, false
	}
	idx := slices.IndexFunc(t.Subtasks, func(sub store.Subtask) bool { return sub.ID == subID })
	if idx < 0 {
		return nil, false
	}
	was, title := t.Subtasks[idx], t.Title
	t.Subtasks = slices.Delete(t.Subtasks, idx, idx+1)
	if len(t.Subtasks) == 0 && t.Title == "" {
		t.Title = unnamedTask // the store takes no task with neither a title nor steps
	}
	s.persist()

	return func() bool {
		return s.changeFound(taskID, func(t *store.Task) {
			t.Subtasks = slices.Insert(t.Subtasks, min(idx, len(t.Subtasks)), was)
			if t.Title == unnamedTask {
				t.Title = title
			}
		})
	}, true
}

const unnamedTask = "未命名任务"

// AddDaily adds a task that comes back.
func (s *Service) AddDaily(title string, on dateutil.Repeat) *store.DailyTemplate {
	return s.addDaily(store.DailyTemplate{ID: store.RandID("d"), Title: strings.TrimSpace(title), Repeat: on.Tidy()})
}

func (s *Service) addDaily(dt store.DailyTemplate) *store.DailyTemplate {
	if dt.Title == "" {
		return nil
	}
	cfg := s.DailyConfig()
	cfg.Tasks = append(cfg.Tasks, dt)
	if r := s.st.SetJSON(store.KeyDaily, cfg); !r.OK {
		return nil
	}
	s.SyncDaily()
	return &dt
}

// changeDaily changes the repeating task id.
func (s *Service) changeDaily(id string, change func(*store.DailyTemplate)) bool {
	cfg := s.DailyConfig()
	i := slices.IndexFunc(cfg.Tasks, func(dt store.DailyTemplate) bool { return dt.ID == id })
	if i < 0 {
		return false
	}
	change(&cfg.Tasks[i])
	return s.st.SetJSON(store.KeyDaily, cfg).OK
}

// SetDailyAlarm changes the time to remind of a repeating task, "" for none. Its unfinished tasks from
// today on that have the time it had follow.
func (s *Service) SetDailyAlarm(id, hhmm string) bool {
	alarm, ok := normalizeAlarm(hhmm)
	if !ok {
		return false
	}
	old := ""
	if !s.changeDaily(id, func(dt *store.DailyTemplate) { old, dt.Alarm = dt.Alarm, alarm }) {
		return false
	}
	s.changeFromToday(func(t store.Task) bool { return t.DailyID == id && !t.Done && t.Alarm == old },
		func(t *store.Task) { t.Alarm, t.Snooze = alarm, "" })
	return true
}

// changeFromToday changes the tasks of today and later days that which picks.
func (s *Service) changeFromToday(which func(store.Task) bool, change func(*store.Task)) {
	today := s.TodayKey()
	var days []string
	for k, b := range s.state.Days {
		if k >= today && b != nil && slices.ContainsFunc(b.Tasks, which) {
			days = append(days, k)
		}
	}
	for _, k := range days {
		tasks := s.day(k).Tasks
		for i := range tasks {
			if which(tasks[i]) {
				change(&tasks[i])
			}
		}
	}
	if len(days) > 0 {
		s.persist()
	}
}

func (s *Service) RenameDaily(id, title string) bool {
	v := strings.TrimSpace(title)
	if v == "" {
		return false
	}
	old := ""
	if !s.changeDaily(id, func(dt *store.DailyTemplate) { old, dt.Title = dt.Title, v }) {
		return false
	}
	s.changeFromToday(func(t store.Task) bool { return t.DailyID == id && t.Title == old },
		func(t *store.Task) { t.Title = v })
	return true
}

// SetDailyRepeat changes the days a repeating task comes on. Today's list follows: the task comes, or goes
// unless something has been done with it. busy is a task that stays as well, as the timer is on it.
func (s *Service) SetDailyRepeat(id string, on dateutil.Repeat, busy string) bool {
	cfg := s.DailyConfig()
	i := slices.IndexFunc(cfg.Tasks, func(dt store.DailyTemplate) bool { return dt.ID == id })
	if i < 0 {
		return false
	}
	cfg.Tasks[i].Repeat = on.Tidy()
	if r := s.st.SetJSON(store.KeyDaily, cfg); !r.OK {
		return false
	}
	if cfg.Tasks[i].On(s.TodayKey()) {
		s.SyncDaily()
	} else {
		s.withdraw(cfg.Tasks[i], busy)
	}
	return true
}

// withdraw takes the task that dt has brought today off the list again, unless something has been done with it
// or it is keep.
func (s *Service) withdraw(dt store.DailyTemplate, keep string) {
	today := s.TodayKey()
	came := s.nextOf(dt, today)
	untouched := func(t store.Task) bool {
		created, _ := time.Parse(time.RFC3339Nano, t.CreatedAt)
		return t.DailyID == dt.ID && t.ID != keep && dateutil.TodayKey(created) == today && // not moved here
			t.Title == came.Title && !t.Done && t.Alarm == came.Alarm && t.Note == came.Note &&
			slices.EqualFunc(t.Subtasks, came.Subtasks, func(a, b store.Subtask) bool { return a.Title == b.Title && a.Done == b.Done }) &&
			!slices.ContainsFunc(s.st.HistoryBetween(today, today), func(h store.HistoryEntry) bool { return h.TaskID == t.ID })
	}
	if slices.ContainsFunc(s.TasksForDay(today), untouched) {
		dd := s.day(today)
		dd.Tasks = slices.DeleteFunc(dd.Tasks, untouched)
		s.persist()
	}
}

// RepeatTask has a task of day come back on the days of on, from that day on, or no more for nil. The task
// itself stays as it is. undo has all as it was.
func (s *Service) RepeatTask(day, id string, on *dateutil.Repeat) (undo func(), ok bool) {
	t, ok := s.taskOf(day, id)
	if !ok {
		return nil, false
	}
	daily, title, alarm := t.DailyID, t.Title, t.Alarm
	link := func(dailyID string) { // on whatever day it is by then
		s.changeFound(id, func(t *store.Task) { t.DailyID = dailyID })
	}
	var next dateutil.Repeat
	if on != nil {
		if next = on.Tidy(); day > s.TodayKey() {
			next.From = day
		}
	}
	cfg := s.DailyConfig()
	i := slices.IndexFunc(cfg.Tasks, func(dt store.DailyTemplate) bool { return dt.ID == daily })
	switch {
	case i < 0 && on == nil:
		return nil, false
	case i < 0:
		dt := store.DailyTemplate{ID: store.RandID("d"), Title: title, Repeat: next, Alarm: alarm}
		link(dt.ID) // first, or today gets another one
		if s.addDaily(dt) == nil {
			link(daily)
			return nil, false
		}
		return func() {
			s.withdraw(dt, id)
			s.RemoveDaily(dt.ID)
			link(daily)
			s.changeFromToday(func(t store.Task) bool { return t.DailyID == dt.ID }, func(t *store.Task) { t.DailyID = "" })
			day, _, _ := s.Find(id)
			s.catchUp(day)
		}, true
	case on == nil:
		back, ok := s.RemoveDaily(daily)
		if !ok {
			return nil, false
		}
		link("") // a task like the rest: it goes on to the next day until it is done
		return func() {
			link(daily)
			back()
		}, true
	}
	was := cfg.Tasks[i].Repeat
	if !s.SetDailyRepeat(daily, next, id) {
		return nil, false
	}
	return func() { s.SetDailyRepeat(daily, was, id) }, true
}

// RemoveDaily has a repeating task come no more. undo has it back, unless it is there again already.
func (s *Service) RemoveDaily(id string) (undo func(), ok bool) {
	cfg := s.DailyConfig()
	i := slices.IndexFunc(cfg.Tasks, func(dt store.DailyTemplate) bool { return dt.ID == id })
	if i < 0 {
		return nil, false
	}
	was := cfg.Tasks[i]
	cfg.Tasks = slices.Delete(cfg.Tasks, i, i+1)
	if r := s.st.SetJSON(store.KeyDaily, cfg); !r.OK {
		return nil, false
	}
	return func() {
		cfg := s.DailyConfig()
		if slices.ContainsFunc(cfg.Tasks, func(dt store.DailyTemplate) bool { return dt.ID == id }) {
			return
		}
		cfg.Tasks = slices.Insert(cfg.Tasks, min(i, len(cfg.Tasks)), was)
		s.st.SetJSON(store.KeyDaily, cfg)
		s.SyncDaily()
	}, true
}

func (s *Service) ViewPrefs() store.TodoViewPrefs {
	var vp store.TodoViewPrefs
	if s.st.GetJSON(store.KeyTodoView, &vp) {
		if vp.Collapsed == nil {
			vp.Collapsed = []string{}
		}
		return vp
	}
	return store.TodoViewPrefs{Collapsed: []string{}}
}

func (s *Service) SaveViewPrefs(vp store.TodoViewPrefs) {
	if vp.Collapsed == nil {
		vp.Collapsed = []string{}
	}
	s.st.SetJSON(store.KeyTodoView, vp)
}
