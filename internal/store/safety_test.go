package store

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/Stars76/Xi/internal/dateutil"
)

// awayFS is a drive or a network folder that is not there while away is set. Windows reports it with
// errors that count as os.ErrNotExist, as for a file that never was.
type awayFS struct {
	FS
	away bool
}

var errAway = &os.PathError{Op: "open", Path: `\\server\profile`, Err: os.ErrNotExist}

func (f *awayFS) ReadFile(p string) ([]byte, error) {
	if f.away {
		return nil, errAway
	}
	return f.FS.ReadFile(p)
}

func (f *awayFS) MkdirAll(p string, m os.FileMode) error {
	if f.away {
		return errAway
	}
	return f.FS.MkdirAll(p, m)
}

func TestFolderThatIsAway(t *testing.T) {
	dir := t.TempDir()
	s := openTestStore(t, dir)
	s.SaveTasks("2026-09-09", map[string]*DayBucket{"2026-09-09": oneTask("三年的任务")})
	if err := s.Flush(); err != nil {
		t.Fatal(err)
	}
	fsys := &awayFS{FS: osFS{}, away: true}
	b := NewStore(dir, nil, fsys)
	t.Cleanup(func() { _ = b.Flush() })
	if res := b.Load(); !errors.Is(res.Err, ErrAway) {
		t.Fatalf("a folder that can't be reached passes for something else: %+v", res)
	}
	if res := b.OpenBackup(); !errors.Is(res.Err, ErrAway) {
		t.Fatalf("a folder that can't be reached can't have been opened: %+v", res)
	}
	fsys.away = false // it is back
	b.SetJSON(KeyDaily, DailyConfig{Tasks: []DailyTemplate{}})
	if b.Flush() == nil {
		t.Error("wrote over data it has never read")
	}
	if res := b.Load(); res.Err != nil || len(b.Tasks().Days) != 1 {
		t.Errorf("once it is back: %+v, %d days", res, len(b.Tasks().Days))
	}
}

// TestOneBadRecord: what can't be read is left out and kept aside, and costs nothing else.
func TestOneBadRecord(t *testing.T) {
	const file = `{"schema":2,"data":{
		"sisy-focus-state-v2":{"viewDay":"2026-09-09","days":{
			"2026-09-08":{"tasks":[{"id":"a","title":"昨天的","done":true,"subtasks":[]}],"dismissedDaily":{}},
			"2026-09-09":{"tasks":[{"id":"b","title":"今天的","done":false,"subtasks":[{"id":"s","title":"步骤","minutes":5}, 7]}, 42, {"id":"c"}],"dismissedDaily":{}},
			"2026-02-30":{"tasks":[]}}},
		"sisy-daily-config":{"tasks":[{"id":"d","title":"读书"},{"id":"e"}]},
		"sisy-timer-history":[
			{"day":"2026-09-09","phase":"focus","plannedMinutes":25,"actualMinutes":25,"result":"done"},
			{"day":"2026-09-09","phase":"nap","result":"done"}],
		"sisy-timer-prefs":{"sound":false,"phases":{"focus":"long"}}}}`
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "sisy-store.json"), []byte(file), 0o644); err != nil {
		t.Fatal(err)
	}
	s := NewStore(dir, nil)
	res := s.Load()
	t.Cleanup(func() { _ = s.Flush() })
	if want := []string{"任务", "重复任务", "专注记录"}; !res.Loaded || !sameNames(res.Damaged, want) {
		t.Errorf("loaded %v, damaged %q, want %q", res.Loaded, res.Damaged, want)
	}
	check := func(s *Store) {
		t.Helper()
		days := s.Tasks().Days
		if len(days) != 2 || len(days["2026-09-08"].Tasks) != 1 || len(days["2026-09-09"].Tasks) != 1 || len(days["2026-09-09"].Tasks[0].Subtasks) != 1 {
			t.Errorf("tasks left: %+v", days)
		}
		var daily DailyConfig
		var prefs TimerPrefs
		s.GetJSON(KeyDaily, &daily)
		s.GetJSON(KeyTimerPrefs, &prefs)
		if len(daily.Tasks) != 1 || len(s.History()) != 1 || prefs.Sound == nil || *prefs.Sound {
			t.Errorf("left: %+v, %+v, %+v", daily, s.History(), prefs)
		}
	}
	check(s)
	kept := 0
	for _, k := range s.Keys() {
		if IsCorruptKey(k) {
			kept++
		}
	}
	if kept != 3 {
		t.Errorf("%d damaged values kept aside, want 3: %q", kept, s.Keys())
	}

	// The next start has nothing to complain about.
	if err := s.Flush(); err != nil {
		t.Fatal(err)
	}
	b := NewStore(dir, nil)
	if res := b.Load(); len(res.Damaged) > 0 {
		t.Errorf("damaged again at the next start: %q", res.Damaged)
	}

	// As a backup it comes in just as well.
	c := openTestStore(t, t.TempDir())
	if r := c.ImportAll([]byte(file), "merge"); !r.OK || r.Skipped != 6 {
		t.Errorf("import: ok %v (%s), %d skipped", r.OK, r.Error, r.Skipped)
	}
	check(c)
}

func sameNames(a, b []string) bool {
	return slices.Equal(slices.Sorted(slices.Values(a)), slices.Sorted(slices.Values(b)))
}

func TestImportErrorsAreForReading(t *testing.T) {
	s := openTestStore(t, t.TempDir())
	for file, want := range map[string]string{
		`[1,2]`:                                "这不是汐的备份文件",
		`{"name":"x"}`:                         "这不是汐的备份文件",
		`{"data":{}}`:                          "这个备份是空的",
		`{"data":{"sisy-focus-state-v2":[1]}}`: "备份里的任务读不懂，没有导入任何内容",
		`{"data":{"sisy-timer-history-2026-09":{"a":1}}}`: "备份里的专注记录读不懂，没有导入任何内容",
	} {
		if r := s.ImportAll([]byte(file), "merge"); r.OK || r.Error != want {
			t.Errorf("%s: %q, want %q", file, r.Error, want)
		}
	}
}

func TestBackupsOfDaysAndOfImports(t *testing.T) {
	dir := t.TempDir()
	s := openTestStore(t, dir)
	s.SaveTasks("2026-09-09", map[string]*DayBucket{"2026-09-09": oneTask("x")})
	_ = s.Flush()
	if err := os.MkdirAll(s.BackupDir(), 0o755); err != nil {
		t.Fatal(err)
	}
	raw, _ := os.ReadFile(s.File())
	for d := range 10 {
		p := filepath.Join(s.BackupDir(), fmt.Sprintf("sisy-store-202609%02d.json", d+1))
		at := time.Now().AddDate(0, 0, d-11)
		if os.WriteFile(p, raw, 0o644) != nil || os.Chtimes(p, at, at) != nil {
			t.Fatal("can't make a backup")
		}
	}
	// Someone looks for the right one, and all of it within a second.
	for i := range 14 {
		r := s.ImportAll(raw, "replace")
		if n := len(s.Backups()); !r.OK || n != 10+min(i+1, MaxBackups) {
			t.Fatalf("import %d: %v, %d copies in the folder", i+1, r.OK, n)
		}
	}
	tags := map[string]int{}
	list := s.Backups()
	for i, b := range list {
		tags[b.Tag]++
		if i > 0 && b.Time.After(list[i-1].Time) {
			t.Errorf("not the newest first: %v", list)
		}
	}
	if tags[""] != 10 || tags["pre-import"] != MaxBackups {
		t.Errorf("left: %v", tags)
	}
	if r := s.Backup(""); !r.OK || !strings.HasSuffix(r.Path, "-manual.json") {
		t.Errorf("a copy made by hand: %+v", r)
	}
}

func TestADailyBackupIsWholeOrNotThere(t *testing.T) {
	s := openTestStore(t, t.TempDir())
	s.SaveTasks("2026-09-09", map[string]*DayBucket{"2026-09-09": oneTask("x")})
	_ = s.Flush()
	real := s.fs
	s.fs = halfCopyFS{real}
	if got := s.RollingBackup(); got != "" || len(s.Backups()) != 0 {
		t.Errorf("half a copy passes for a backup: %q, %v", got, s.Backups())
	}
	s.fs = real
	if got := s.RollingBackup(); got == "" || len(s.Backups()) != 1 {
		t.Errorf("no backup once copying works: %q, %v", got, s.Backups())
	}
}

type halfCopyFS struct{ FS }

func (f halfCopyFS) CopyFile(src, dst string) error {
	raw, err := f.ReadFile(src)
	if err != nil {
		return err
	}
	_ = f.WriteFile(dst, raw[:len(raw)/2], 0o644)
	return os.ErrClosed
}

// TestMerge: the backup only adds what is missing here.
func TestMerge(t *testing.T) {
	put := func(s *Store, key string, v any) {
		t.Helper()
		if r := s.SetJSON(key, v); !r.OK {
			t.Fatal(key, r.Error)
		}
	}
	task := func(id, title string) Task { return Task{ID: id, Title: title, Subtasks: []Subtask{}} }
	bucket := func(tasks ...Task) *DayBucket {
		return &DayBucket{Tasks: tasks, DismissedDaily: map[string]bool{}}
	}
	round := func(day, start, end string) HistoryEntry {
		return HistoryEntry{Day: day, Phase: "focus", StartedAt: day + "T" + start + ":00Z", FinishedAt: day + "T" + end + ":00Z", PlannedMinutes: 25, ActualMinutes: 25, Result: "done"}
	}
	yes, no := true, false

	old := openTestStore(t, t.TempDir())
	chore := task("chore-there", "倒垃圾")
	chore.DailyID = "d1"
	old.SaveTasks("2026-09-08", map[string]*DayBucket{
		"2026-09-07": bucket(task("gone", "只在备份里")),
		"2026-09-08": bucket(task("t1", "旧标题"), chore),
	})
	put(old, KeyDaily, DailyConfig{Tasks: []DailyTemplate{{ID: "d1", Title: "倒垃圾"}, {ID: "d2", Title: "读书"}, {ID: "d9", Title: "跑步"}}})
	put(old, KeyTimelineOverrides, TimelineOverrides{Edits: []TimelineEdit{{Key: "k", Start: "08:00"}, {Key: "k2", Start: "10:00"}}, Manual: []ManualBlock{{ID: "m1", Day: "2026-09-08", Start: "09:00", End: "10:00"}}})
	put(old, KeyExportTemplate, ExportTemplate{Templates: map[string]NoteTemplateEntry{"daily": {Name: "每日", Text: "旧"}, "weekly": {Name: "每周", Text: "周报"}}})
	put(old, KeySeaScene, SeaSceneConfig{WeatherMode: "snow", Sightings: map[string]int{"whale": 3, "angler": 1}, LastSeen: map[string]string{"whale": "2026-09-01"}, FishCaught: 9})
	put(old, KeyTimerPrefs, TimerPrefs{Sound: &no})
	put(old, KeyTimerState, PersistedTimerState{Phase: "focus", TotalSec: 1500, LeftMs: 1000, Running: true, EndAt: 1, Round: 1})
	put(old, KeyTimerStats, TimerStats{Day: "2026-09-08", Rounds: 9, Minutes: 225})
	old.AddHistory(round("2026-09-07", "01:00", "01:25"), round("2026-09-08", "01:00", "01:25"))
	backup, _ := json.Marshal(old.ExportAll())

	s := openTestStore(t, t.TempDir())
	here := task("chore-here", "倒垃圾")
	here.DailyID, here.Done = "d1", true
	renamed := task("t1", "新标题")
	renamed.Done = true
	s.SaveTasks("2026-09-09", map[string]*DayBucket{
		"2026-09-08": bucket(here),
		"2026-09-09": bucket(renamed, task("t2", "备份之后加的")),
	})
	put(s, KeyDaily, DailyConfig{Tasks: []DailyTemplate{{ID: "d1", Title: "倒垃圾", Repeat: dateutil.Repeat{Weekdays: []int{1}}}, {ID: "d3", Title: "跑步"}}})
	put(s, KeyTimelineOverrides, TimelineOverrides{Edits: []TimelineEdit{{Key: "k", Start: "07:00"}}, Manual: []ManualBlock{{ID: "m2", Day: "2026-09-09", Start: "09:00", End: "10:00"}}})
	put(s, KeyExportTemplate, ExportTemplate{Templates: map[string]NoteTemplateEntry{"daily": {Name: "每日", Text: "新"}}})
	put(s, KeySeaScene, SeaSceneConfig{WeatherMode: "rain", Sightings: map[string]int{"whale": 1, "pirate": 2}, FishCaught: 2})
	put(s, KeyTimerPrefs, TimerPrefs{Sound: &yes})
	put(s, KeyTimerState, PersistedTimerState{Phase: "focus", TotalSec: 1500, LeftMs: 900000, Running: true, EndAt: 99, Round: 2})
	s.AddHistory(round("2026-09-08", "01:00", "01:25"), round("2026-09-09", "01:00", "01:25"))

	for i := range 2 { // a second time adds nothing
		if r := s.ImportAll(backup, "merge"); !r.OK {
			t.Fatal(r.Error)
		}
		titles := map[string]string{}
		for day, b := range s.Tasks().Days {
			for _, tk := range b.Tasks {
				titles[day] += fmt.Sprintf("%s:%v ", tk.Title, tk.Done)
			}
		}
		want := map[string]string{"2026-09-07": "只在备份里:false ", "2026-09-08": "倒垃圾:true ", "2026-09-09": "新标题:true 备份之后加的:false "}
		if fmt.Sprint(titles) != fmt.Sprint(want) || s.Tasks().ViewDay != "2026-09-09" {
			t.Errorf("import %d: tasks %v, want %v", i+1, titles, want)
		}
		var daily DailyConfig
		var times TimelineOverrides
		var tpl ExportTemplate
		var sea SeaSceneConfig
		var prefs TimerPrefs
		var clock PersistedTimerState
		s.GetJSON(KeyDaily, &daily)
		s.GetJSON(KeyTimelineOverrides, &times)
		s.GetJSON(KeyExportTemplate, &tpl)
		s.GetJSON(KeySeaScene, &sea)
		s.GetJSON(KeyTimerPrefs, &prefs)
		s.GetJSON(KeyTimerState, &clock)
		repeats := ""
		for _, dt := range daily.Tasks {
			repeats += fmt.Sprint(dt.ID, dt.Title, dt.Weekdays, " ")
		}
		if repeats != "d1倒垃圾[1] d3跑步[] d2读书[] " {
			t.Errorf("repeating tasks: %s", repeats)
		}
		if len(times.Edits) != 2 || times.Edits[0].Start != "07:00" || len(times.Manual) != 2 {
			t.Errorf("times: %+v", times)
		}
		if tpl.Templates["daily"].Text != "新" || tpl.Templates["weekly"].Text != "周报" {
			t.Errorf("templates: %+v", tpl)
		}
		if sea.WeatherMode != "rain" || fmt.Sprint(sea.Sightings) != "map[angler:1 pirate:2 whale:3]" || sea.LastSeen["whale"] != "2026-09-01" || sea.FishCaught != 9 {
			t.Errorf("the sea: %+v", sea)
		}
		if !*prefs.Sound || clock.LeftMs != 900000 {
			t.Errorf("settings %+v and clock %+v came from the backup", prefs, clock)
		}
		if _, has := s.GetRaw(KeyTimerStats); has {
			t.Error("the count of another day came along")
		}
		if n := len(s.History()); n != 3 {
			t.Errorf("%d focus records, want 3", n)
		}
	}
}

func TestSaveState(t *testing.T) {
	s := openTestStore(t, t.TempDir())
	changed := make(chan struct{}, 9)
	s.OnSaveState(func() { changed <- struct{}{} })
	real := s.fs
	s.fs = fullDiskFS{real}
	s.SaveTasks("2026-09-09", map[string]*DayBucket{"2026-09-09": oneTask("x")})
	for range 2 {
		if s.Flush() == nil || s.SaveError() == nil {
			t.Fatal("a failed write goes unnoticed")
		}
	}
	<-changed
	s.fs = real
	if err := s.Flush(); err != nil || s.SaveError() != nil {
		t.Fatalf("after the disk has room again: %v, %v", err, s.SaveError())
	}
	<-changed
	if len(changed) != 0 {
		t.Error("told more often than the state changed")
	}
}

type fullDiskFS struct{ FS }

func (fullDiskFS) WriteFile(string, []byte, os.FileMode) error {
	return &os.PathError{Op: "write", Path: "x", Err: os.ErrInvalid}
}

func TestRoundOfATaskWithALongTitle(t *testing.T) {
	long := strings.Repeat("长", 800)
	started := "2026-09-09T01:00:00Z"
	vr := ValidateValue(KeyTimerState, mustMarshal(PersistedTimerState{Phase: "focus", TotalSec: 1500, LeftMs: 9000, StartedAt: &started, Task: &TaskRef{ID: "t", Day: "2026-09-09", Title: long}}))
	var st PersistedTimerState
	if !vr.OK || json.Unmarshal(vr.Raw, &st) != nil || st.Task == nil || len([]rune(st.Task.Title)) != MaxTitleLen {
		t.Errorf("ok %v, errors %q, task %+v", vr.OK, vr.Errors, st.Task)
	}
}

func TestGoalThatCanNotBe(t *testing.T) {
	s := openTestStore(t, t.TempDir())
	for raw, want := range map[string]int{`120`: 120, `-5`: 0, `100000`: 0} {
		if r := s.ImportAll([]byte(`{"data":{"sisy-app":{"goalMin":`+raw+`}}}`), "replace"); !r.OK {
			t.Fatalf("%s: %s", raw, r.Error)
		}
		var ap AppPrefs
		s.GetJSON(KeyApp, &ap)
		if ap.GoalMin != want {
			t.Errorf("a goal of %s minutes is read as %d", raw, ap.GoalMin)
		}
	}
}

func TestSnoozeIsKept(t *testing.T) {
	s := openTestStore(t, t.TempDir())
	if r := s.ImportAll([]byte(`{"data":{"sisy-focus-state-v2":{"viewDay":"2026-09-09","days":{"2026-09-09":{"tasks":[
		{"id":"a","title":"a","alarm":"16:30","snooze":"2026-09-09 16:40"},
		{"id":"b","title":"b","alarm":"16:30","snooze":"soon"},
		{"id":"c","title":"c","alarm":"16:30","snooze":7}]}}}}}`), "replace"); !r.OK {
		t.Fatal(r.Error)
	}
	var got []string
	for _, task := range s.Tasks().Days["2026-09-09"].Tasks {
		got = append(got, task.Snooze)
	}
	if want := []string{"2026-09-09 16:40", "", ""}; !slices.Equal(got, want) {
		t.Errorf("%q, want %q", got, want)
	}
}
