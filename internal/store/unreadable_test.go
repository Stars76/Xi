package store

import (
	"bytes"
	"errors"
	"os"
	"path/filepath"
	"testing"
	"time"
)

// lockedStore prepares a data file whose newest backup is out of date, and a store that can't read the
// file for the next lockedReads attempts.
func lockedStore(t *testing.T, lockedReads int) (*Store, *faultyFS) {
	t.Helper()
	delays := readRetryDelays
	readRetryDelays = []time.Duration{0, 0, 0}
	t.Cleanup(func() { readRetryDelays = delays })

	dir := t.TempDir()
	s := openTestStore(t, dir)
	s.SetJSON(KeyTimerStats, TimerStats{Day: "2026-09-09", Rounds: 1, Minutes: 25})
	_ = s.Flush()
	s.RollingBackup()
	s.SetJSON(KeyTimerStats, TimerStats{Day: "2026-09-09", Rounds: 8, Minutes: 200})
	_ = s.Flush()

	ffs := &faultyFS{FS: osFS{}, fileTarget: s.File(), lockedReads: lockedReads}
	locked := NewStore(dir, NewLogger(filepath.Join(dir, "logs")), ffs)
	t.Cleanup(func() { _ = locked.Flush() })
	return locked, ffs
}

func rounds(s *Store) int {
	var st TimerStats
	s.GetJSON(KeyTimerStats, &st)
	return st.Rounds
}

func TestLoadWaitsForALockedFile(t *testing.T) {
	s, _ := lockedStore(t, 3)
	if res := s.Load(); !res.Loaded || res.Recovered != "" || res.Err != nil {
		t.Fatalf("load = %+v, want the data file itself", res)
	}
	if got := rounds(s); got != 8 {
		t.Fatalf("rounds = %d, want 8, not the older backup", got)
	}
}

func TestLockedFileIsLeftAlone(t *testing.T) {
	s, ffs := lockedStore(t, 100)
	before, _ := os.ReadFile(s.File())
	if res := s.Load(); !errors.Is(res.Err, errLocked) || res.Loaded {
		t.Fatalf("load = %+v, want the read error", res)
	}

	// Nothing that happens now may reach the disk.
	s.SetJSON(KeyTimerStats, TimerStats{Day: "2026-09-09"})
	if err := s.Flush(); err == nil {
		t.Fatal("wrote over a data file that could not be read")
	}
	if res := s.Clear(nil); res.OK {
		t.Fatal("cleared a data file that could not be read")
	}
	if res := s.ImportAll([]byte(`{"data":{"sisy-timer-stats":{"day":"2026-09-09","rounds":0,"minutes":0}}}`), "merge"); res.OK {
		t.Fatal("imported into a data file that could not be read")
	}
	if after, _ := os.ReadFile(s.File()); !bytes.Equal(before, after) {
		t.Fatal("the data file changed")
	}

	// Once the file is free, reading it again gets everything back.
	ffs.lockedReads = 0
	if res := s.Load(); !res.Loaded || res.Err != nil || rounds(s) != 8 {
		t.Fatalf("load = %+v with %d rounds, want the data file with 8", res, rounds(s))
	}
	s.SetJSON(KeyTimerStats, TimerStats{Day: "2026-09-09", Rounds: 9, Minutes: 225})
	if err := s.Flush(); err != nil {
		t.Fatal(err)
	}
}

func TestOpenBackupKeepsTheLockedFile(t *testing.T) {
	s, ffs := lockedStore(t, 100)
	before, _ := os.ReadFile(s.File())
	s.Load()

	// While the file can't be moved out of the way, nothing may replace it.
	ffs.lockedRename = true
	if res := s.OpenBackup(); res.Err == nil || res.Loaded {
		t.Fatalf("OpenBackup = %+v, want an error", res)
	}
	s.SetJSON(KeyTimerStats, TimerStats{Day: "2026-09-09"})
	if err := s.Flush(); err == nil {
		t.Fatal("wrote over a data file that could not be moved")
	}

	ffs.lockedRename, ffs.lockedReads = false, 0 // what holds the file moves away with it
	if res := s.OpenBackup(); !res.Loaded || res.Recovered != "backup" || rounds(s) != 1 {
		t.Fatalf("OpenBackup = %+v with %d rounds, want the backup with 1", res, rounds(s))
	}
	if err := s.Flush(); err != nil {
		t.Fatal(err)
	}
	kept, _ := filepath.Glob(filepath.Join(s.Dir(), "sisy-store.unreadable-*.json"))
	if len(kept) != 1 {
		t.Fatalf("kept files = %v, want one", kept)
	}
	raw, _ := os.ReadFile(kept[0])
	if !bytes.Equal(raw, before) {
		t.Fatal("the kept file differs from the data file")
	}
	// It can be imported later.
	if res := s.ImportAll(raw, "replace"); !res.OK || rounds(s) != 8 {
		t.Fatalf("import of the kept file = %+v with %d rounds, want 8", res, rounds(s))
	}
}

func TestFailedWriteIsTriedAgain(t *testing.T) {
	dir := t.TempDir()
	ffs := &faultyFS{FS: osFS{}}
	s := openTestStore(t, dir, ffs)
	_ = s.Flush()

	pending := func() bool {
		s.mu.Lock()
		defer s.mu.Unlock()
		return s.flushTimer != nil
	}
	ffs.failWrite = true
	s.SetJSON(KeyTimerStats, TimerStats{Day: "2026-09-09", Rounds: 3, Minutes: 75})
	time.Sleep(FlushDebounce + 150*time.Millisecond)
	if s.SaveError() == nil || !pending() {
		t.Fatalf("after a failed write: save error %v, another attempt planned: %v", s.SaveError(), pending())
	}
}
