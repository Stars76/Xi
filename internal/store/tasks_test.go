package store

import (
	"bytes"
	"fmt"
	"os"
	"slices"
	"strings"
	"testing"
	"time"
)

func oneTask(title string) *DayBucket {
	return &DayBucket{Tasks: []Task{{ID: "t-" + title, Title: title}}}
}

// slowDisk has every write of the data file wait until it is let through.
type slowDisk struct {
	FS
	arrived, goOn chan struct{}
}

func (d *slowDisk) WriteFile(p string, b []byte, perm os.FileMode) error {
	if strings.HasSuffix(p, ".tmp") {
		d.arrived <- struct{}{}
		<-d.goOn
	}
	return d.FS.WriteFile(p, b, perm)
}

// Drawing a page reads the store many times. None of that may wait for the disk.
func TestNobodyWaitsForTheDisk(t *testing.T) {
	disk := &slowDisk{FS: osFS{}, arrived: make(chan struct{}), goOn: make(chan struct{})}
	dir := t.TempDir()
	s := NewStore(dir, nil, disk)
	s.data[KeyTimerStats] = mustMarshal(TimerStats{Day: "2026-09-09"}) // Load would write
	s.SaveTasks("2026-09-09", map[string]*DayBucket{"2026-09-09": oneTask("写周报")})
	<-disk.arrived

	used := make(chan error, 1)
	go func() {
		var st TimerStats
		s.GetJSON(KeyTimerStats, &st)
		s.History()
		s.SetJSON(KeyTimerStats, TimerStats{Day: "2026-09-09", Rounds: 1, Minutes: 25})
		s.SaveTasks("2026-09-10", map[string]*DayBucket{"2026-09-10": oneTask("读书")})
		if n := len(s.Tasks().Days); n != 2 {
			used <- fmt.Errorf("the tasks of %d days are there, want 2", n)
		}
		close(used)
	}()
	select {
	case err := <-used:
		if err != nil {
			t.Error(err)
		}
	case <-time.After(5 * time.Second):
		t.Error("the store can't be used while the disk is at work")
	}

	// What changed meanwhile is written next.
	disk.goOn <- struct{}{}
	select {
	case <-disk.arrived:
		disk.goOn <- struct{}{}
	case <-time.After(5 * time.Second):
		t.Fatal("the changes made during the write are not written")
	}
	if err := s.Flush(); err != nil {
		t.Fatal(err)
	}
	again := NewStore(dir, nil)
	again.Load()
	if days := again.Tasks().Days; len(days) != 2 || days["2026-09-10"].Tasks[0].Title != "读书" {
		t.Fatalf("after a restart: %v", days)
	}
}

// One value may take 5 MB, but the tasks of many busy years are more than that.
func TestManyYearsOfTasks(t *testing.T) {
	dir := t.TempDir()
	s := NewStore(dir, nil)
	t.Cleanup(func() { _ = s.Flush() }) // no write may be pending when dir goes away
	s.Load()
	first := time.Date(2020, 1, 1, 0, 0, 0, 0, time.Local)
	days := map[string]*DayBucket{}
	for d := range 700 {
		days[first.AddDate(0, 0, d).Format("2006-01-02")] = oneTask(strings.Repeat("核对材料并更新文档", 200))
	}
	if r := s.SaveTasks("2021-01-01", days); !r.OK {
		t.Fatal(r.Error)
	}
	if err := s.Flush(); err != nil {
		t.Fatal(err)
	}
	if fi, _ := os.Stat(s.File()); fi.Size() <= MaxValueBytes {
		t.Fatalf("the file has %d bytes, which tests nothing", fi.Size())
	}
	again := NewStore(dir, nil)
	again.Load()
	if n := len(again.Tasks().Days); n != len(days) {
		t.Fatalf("after a restart there are %d days, want %d", n, len(days))
	}
}

// The tasks are kept apart from the other values. What works on all of them must not miss them.
func TestTasksAreAValueLikeAnyOther(t *testing.T) {
	s := NewStore(t.TempDir(), nil)
	s.Load()
	t.Cleanup(func() { _ = s.Flush() })
	save := func() {
		t.Helper()
		if r := s.SaveTasks("2026-09-09", map[string]*DayBucket{"2026-09-09": oneTask("写周报")}); !r.OK {
			t.Fatal(r.Error)
		}
	}
	reads := map[string]func() bool{
		"Tasks":     func() bool { return len(s.Tasks().Days) > 0 },
		"GetRaw":    func() bool { _, ok := s.GetRaw(KeyStateV2); return ok },
		"Keys":      func() bool { return slices.Contains(s.Keys(), KeyStateV2) },
		"ExportAll": func() bool { return s.ExportAll().Data[KeyStateV2] != nil },
		"Backup": func() bool {
			raw, err := os.ReadFile(s.Backup("manual").Path)
			return err == nil && bytes.Contains(raw, []byte("写周报"))
		},
	}
	gone := func(when string) {
		t.Helper()
		for name, read := range reads {
			if read() {
				t.Errorf("%s still finds the tasks after they were %s", name, when)
			}
		}
	}
	for name, read := range reads {
		save() // a read may leave the tasks where the next one finds them
		if !read() {
			t.Errorf("%s does not find the tasks", name)
		}
	}

	save()
	backup, err := os.ReadFile(s.Backup("manual").Path)
	if err != nil {
		t.Fatal(err)
	}
	save()
	if r := s.Clear([]string{"tasks"}); !r.OK || r.Removed != 1 {
		t.Fatalf("clear: %+v", r)
	}
	gone("cleared")
	if r := s.ImportAll(backup, "merge"); !r.OK || !reads["Tasks"]() {
		t.Fatalf("import: %+v", r)
	}
	save()
	if r := s.ImportAll([]byte(`{"data":{"sisy-daily-config":{"tasks":[]}}}`), "merge"); !r.OK || !reads["Tasks"]() {
		t.Fatalf("import of something else: %+v", r)
	}
	save()
	if r := s.ImportAll([]byte(`{"data":{"sisy-daily-config":{"tasks":[]}}}`), "replace"); !r.OK {
		t.Fatal(r.Error)
	}
	gone("replaced by a backup without any")
	save()
	s.Remove(KeyStateV2)
	gone("removed")
}

// A bucket handed to the store is not the store's: its owner goes on changing it.
func TestSavedTasksAreCopies(t *testing.T) {
	s := NewStore(t.TempDir(), nil)
	s.Load()
	t.Cleanup(func() { _ = s.Flush() })
	b := oneTask("写周报")
	s.SaveTasks("2026-09-09", map[string]*DayBucket{"2026-09-09": b})
	before := s.Tasks()
	b.Tasks[0].Title = "改了"
	s.SaveTasks("2026-09-10", map[string]*DayBucket{"2026-09-10": oneTask("读书")})
	if len(before.Days) != 1 || s.Tasks().Days["2026-09-09"].Tasks[0].Title != "写周报" {
		t.Fatalf("handed out before: %d days; stored title %q", len(before.Days), s.Tasks().Days["2026-09-09"].Tasks[0].Title)
	}
}

// What the store does not take is left out, and must not keep the rest from being saved.
func TestSavesWhatIsRight(t *testing.T) {
	s := NewStore(t.TempDir(), nil)
	t.Cleanup(func() { _ = s.Flush() })
	s.Load()
	s.SaveTasks("2026-09-09", map[string]*DayBucket{"2026-09-08": oneTask("寄信")})
	r := s.SaveTasks("2026-09-09", map[string]*DayBucket{
		"":           oneTask("没有日子的"),
		"2026-09-09": {Tasks: []Task{{ID: "空的"}, {ID: "a", Title: "写周报"}}},
	})
	if !r.OK || !strings.Contains(r.Error, "日期键非法") || !strings.Contains(r.Error, "既无标题") {
		t.Errorf("saving says %+v", r)
	}
	days := s.Tasks().Days
	if len(days) != 2 || len(days["2026-09-08"].Tasks) != 1 || len(days["2026-09-09"].Tasks) != 1 || days["2026-09-09"].Tasks[0].Title != "写周报" {
		t.Errorf("saved are %+v", days)
	}
}
