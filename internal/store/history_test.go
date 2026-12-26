package store

import (
	"encoding/json"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"
)

// focusRound is a completed 25-minute round that began at hour:00, n days after 2026-07-01.
func focusRound(n, hour int) HistoryEntry {
	start := time.Date(2026, 7, 1+n, hour, 0, 0, 0, time.Local)
	return HistoryEntry{
		Day:            start.Format("2006-01-02"),
		Phase:          "focus",
		StartedAt:      start.UTC().Format(time.RFC3339Nano),
		FinishedAt:     start.Add(25 * time.Minute).UTC().Format(time.RFC3339Nano),
		PlannedMinutes: 25,
		ActualMinutes:  25,
		Result:         "done",
	}
}

// focusRounds is perDay rounds on each of days days, from 2026-07-01 on.
func focusRounds(days, perDay int) []HistoryEntry {
	var out []HistoryEntry
	for d := range days {
		for i := range perDay {
			out = append(out, focusRound(d, 9+i))
		}
	}
	return out
}

func openTestStore(t *testing.T, dir string, customFS ...FS) *Store {
	t.Helper()
	s := NewStore(dir, NewLogger(filepath.Join(dir, "logs")), customFS...)
	t.Cleanup(func() { _ = s.Flush() })
	if res := s.Load(); res.Err != nil {
		t.Fatal(res.Err)
	}
	return s
}

func wantHistory(t *testing.T, s *Store, want []HistoryEntry) {
	t.Helper()
	got := s.History()
	if !slices.Equal(got, want) {
		t.Fatalf("history has %d records, want %d (or their order differs)", len(got), len(want))
	}
}

func historyKeys(s *Store) []string {
	return slices.DeleteFunc(s.Keys(), func(k string) bool { return !isHistoryKey(k) })
}

func TestHistoryKeepsEveryRecord(t *testing.T) {
	dir := t.TempDir()
	s := openTestStore(t, dir)
	all := focusRounds(90, 8) // July to September, 720 records
	for _, h := range all {
		if r := s.AddHistory(h); !r.OK {
			t.Fatal(r.Error)
		}
	}
	wantHistory(t, s, all)

	// The key that earlier versions of the app read holds what they can handle: the newest 300.
	var newest []HistoryEntry
	if !s.GetJSON(KeyTimerHistory, &newest) || !slices.Equal(newest, all[len(all)-HistoryMax:]) {
		t.Fatalf("%s holds %d records, want the newest %d", KeyTimerHistory, len(newest), HistoryMax)
	}
	if want := []string{KeyTimerHistory, KeyTimerHistory + "-2026-07", KeyTimerHistory + "-2026-08"}; !slices.Equal(historyKeys(s), want) {
		t.Fatalf("history keys = %v, want %v", historyKeys(s), want)
	}

	if err := s.Flush(); err != nil {
		t.Fatal(err)
	}
	again := openTestStore(t, dir)
	wantHistory(t, again, all)
	if again.dirty {
		t.Fatal("a history the app wrote itself must need no repair when it is read back")
	}

	july := again.HistoryBetween("2026-07-10", "2026-07-11")
	if !slices.Equal(july, all[9*8:11*8]) {
		t.Fatalf("HistoryBetween returned %d records, want the 16 of the two days", len(july))
	}
	if got := again.HistoryBetween("2026-11-01", "2026-11-31"); len(got) != 0 {
		t.Fatalf("HistoryBetween found %d records in a month without any", len(got))
	}
}

func TestHistoryUndoAcrossArchives(t *testing.T) {
	s := openTestStore(t, t.TempDir())
	all := focusRounds(90, 8)
	s.AddHistory(all...)

	// One from a month's archive, the last archived one and the very newest.
	gone := []HistoryEntry{all[3], all[len(all)-HistoryMax-1], all[len(all)-1]}
	if removed := s.DeleteHistory(gone); !slices.Equal(removed, gone) {
		t.Fatalf("removed %+v, want %+v", removed, gone)
	}
	if n := len(s.History()); n != len(all)-3 {
		t.Fatalf("%d records left, want %d", n, len(all)-3)
	}
	if again := s.DeleteHistory(gone); again != nil {
		t.Fatalf("deleting twice removed %+v", again)
	}
	s.AddHistory(gone...)
	wantHistory(t, s, all)

	// Of two equal records, deleting one keeps the other.
	s.AddHistory(all[5])
	s.DeleteHistory([]HistoryEntry{all[5]})
	wantHistory(t, s, all)
}

func TestHistoryRejectsRecordsItCouldNotReadBack(t *testing.T) {
	dir := t.TempDir()
	s := openTestStore(t, dir)
	good, bad := focusRound(0, 9), focusRound(0, 10)
	bad.Day = "2026-7-1"
	if r := s.AddHistory(good, bad); r.OK {
		t.Fatal("a record with an invalid day was accepted")
	}
	_ = s.Flush()
	wantHistory(t, openTestStore(t, dir), []HistoryEntry{good})
}

func TestHistoryLongerThanTheLimitIsNotCut(t *testing.T) {
	all := focusRounds(60, 8) // 480 records
	raw, _ := json.Marshal(all)

	file := `{"schema":1,"data":{"` + KeyTimerHistory + `":` + string(raw) + `}}`

	// Neither when it is set or imported in one go,
	s := openTestStore(t, t.TempDir())
	if r := s.SetRaw(KeyTimerHistory, raw); !r.OK {
		t.Fatal(r.Error)
	}
	wantHistory(t, s, all)
	imported := openTestStore(t, t.TempDir())
	if r := imported.ImportAll([]byte(file), "merge"); !r.OK {
		t.Fatal(r.Error)
	}
	wantHistory(t, imported, all)

	// nor when a file of the first schema is migrated.
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "sisy-store.json"), []byte(file), 0o644); err != nil {
		t.Fatal(err)
	}
	migrated := openTestStore(t, dir)
	wantHistory(t, migrated, all)
	next := focusRound(60, 9)
	migrated.AddHistory(next)
	wantHistory(t, migrated, append(slices.Clone(all), next))
	if n := len(historyKeys(migrated)); n != 2 {
		t.Fatalf("history keys = %v, want the newest and July", historyKeys(migrated))
	}
}

func TestDamagedArchiveCostsOnlyItsMonth(t *testing.T) {
	dir := t.TempDir()
	s := openTestStore(t, dir)
	all := focusRounds(90, 8)
	s.AddHistory(all...)
	_ = s.Flush()

	raw, _ := os.ReadFile(s.File())
	var env Envelope
	if err := json.Unmarshal(raw, &env); err != nil {
		t.Fatal(err)
	}
	env.Data[KeyTimerHistory+"-2026-07"] = json.RawMessage(`[{"day":"no day","phase":"focus"}]`)
	raw, _ = json.Marshal(env)
	if err := os.WriteFile(s.File(), raw, 0o644); err != nil {
		t.Fatal(err)
	}

	again := openTestStore(t, dir)
	wantHistory(t, again, all[31*8:])
	if !slices.ContainsFunc(again.Keys(), func(k string) bool { return IsCorruptKey(k) && strings.Contains(k, "2026-07") }) {
		t.Fatalf("the damaged month was not kept aside, keys: %v", again.Keys())
	}
}

func TestImportHistory(t *testing.T) {
	all := focusRounds(90, 8)
	bundle := func(entries []HistoryEntry) []byte {
		s := openTestStore(t, t.TempDir())
		s.AddHistory(entries...)
		raw, err := json.Marshal(s.ExportAll())
		if err != nil {
			t.Fatal(err)
		}
		return raw
	}

	// Merging takes over what is missing and never doubles what is there.
	s := openTestStore(t, t.TempDir())
	s.AddHistory(all[200:]...)
	for range 2 {
		if res := s.ImportAll(bundle(all[:500]), "merge"); !res.OK || res.Summary.HistoryEntries != 500 {
			t.Fatalf("merge failed: %+v", res)
		}
		wantHistory(t, s, all)
	}

	// Replacing leaves exactly what is in the file.
	if res := s.ImportAll(bundle(all[:10]), "replace"); !res.OK {
		t.Fatalf("replace failed: %+v", res)
	}
	wantHistory(t, s, all[:10])
	if keys := historyKeys(s); !slices.Equal(keys, []string{KeyTimerHistory}) {
		t.Fatalf("history keys after replacing = %v", keys)
	}
}

func TestClearHistoryIncludesArchives(t *testing.T) {
	s := openTestStore(t, t.TempDir())
	s.SetJSON(KeyDaily, DailyConfig{Tasks: []DailyTemplate{{ID: "d1", Title: "喝水"}}})
	s.AddHistory(focusRounds(90, 8)...)
	if res := s.Clear([]string{KeyTimerHistory}); !res.OK || res.Removed != 3 {
		t.Fatalf("clear = %+v, want 3 keys removed", res)
	}
	wantHistory(t, s, nil)
	if _, ok := s.GetRaw(KeyDaily); !ok {
		t.Fatal("clearing the history removed the daily tasks")
	}
}
