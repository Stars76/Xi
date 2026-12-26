package store

import (
	"encoding/json"
	"fmt"
	"regexp"
	"slices"
	"sort"
	"strings"

	"github.com/Stars76/Xi/internal/dateutil"
)

// The focus history is one list spread over several keys. Its newest HistoryMax records are in
// KeyTimerHistory, the key every version of the app has used; versions up to 3.1 keep no more than
// that, so they can still open the file. Older records are in one key per month, for example
// sisy-timer-history-2026-09. Read and change the list through the methods below, never through a
// single key.

var historyArchiveRe = regexp.MustCompile(`^` + regexp.QuoteMeta(KeyTimerHistory) + `-\d{4}-\d{2}$`)

// isHistoryKey reports whether key holds focus records: the newest ones or a month of older ones.
func isHistoryKey(key string) bool {
	return key == KeyTimerHistory || historyArchiveRe.MatchString(key)
}

// compareHistory orders records by the day they count for, then by when they ended.
func compareHistory(a, b HistoryEntry) int {
	if c := strings.Compare(a.Day, b.Day); c != 0 {
		return c
	}
	at := func(h HistoryEntry) string {
		if h.FinishedAt != "" {
			return h.FinishedAt
		}
		return h.StartedAt
	}
	return strings.Compare(at(a), at(b))
}

// storable reports whether h can be read back later: a record without a valid day, phase or result
// would make its whole key invalid on the next start.
func (h HistoryEntry) storable() bool {
	return dateutil.IsValidKey(h.Day) && slices.Contains(PhaseSet, h.Phase) && slices.Contains(ResultSet, h.Result)
}

// splitHistory divides the sorted list all into the keys it is stored under.
func splitHistory(all []HistoryEntry) map[string][]HistoryEntry {
	cut := max(0, len(all)-HistoryMax)
	parts := map[string][]HistoryEntry{KeyTimerHistory: all[cut:len(all):len(all)]}
	for i := 0; i < cut; {
		month := all[i].Day[:len("2006-01")]
		j := i + 1
		for j < cut && strings.HasPrefix(all[j].Day, month) {
			j++
		}
		parts[KeyTimerHistory+"-"+month] = all[i:j:j]
		i = j
	}
	return parts
}

// mergeHistory returns cur with the records of add it does not have yet.
func mergeHistory(cur, add []HistoryEntry) []HistoryEntry {
	have := make(map[HistoryEntry]int, len(cur))
	for _, h := range cur {
		have[h]++
	}
	out := slices.Clone(cur)
	for _, h := range add {
		if have[h] > 0 {
			have[h]--
			continue
		}
		out = append(out, h)
	}
	slices.SortStableFunc(out, compareHistory)
	return out
}

// decodeHistory reads the records of every history key in data, oldest first. Next to the list it
// returns what each key holds, leaving that out when the keys were not in order.
func decodeHistory(data map[string]json.RawMessage) ([]HistoryEntry, map[string][]HistoryEntry) {
	var keys []string
	for k := range data {
		if isHistoryKey(k) {
			keys = append(keys, k)
		}
	}
	// Months in order, then the newest records.
	slices.SortFunc(keys, func(a, b string) int {
		if (a == KeyTimerHistory) != (b == KeyTimerHistory) {
			if a == KeyTimerHistory {
				return 1
			}
			return -1
		}
		return strings.Compare(a, b)
	})
	all := []HistoryEntry{}
	ends := make([]int, len(keys))
	for i, k := range keys {
		var part []HistoryEntry
		if json.Unmarshal(data[k], &part) == nil {
			all = append(all, part...)
		}
		ends[i] = len(all)
	}
	if !slices.IsSortedFunc(all, compareHistory) {
		slices.SortStableFunc(all, compareHistory)
		return all, map[string][]HistoryEntry{}
	}
	parts := make(map[string][]HistoryEntry, len(keys))
	start := 0
	for i, k := range keys {
		parts[k] = all[start:ends[i]:ends[i]]
		start = ends[i]
	}
	return all, parts
}

func (s *Store) historyLocked() []HistoryEntry {
	if all := s.hist.Load(); all != nil {
		return *all
	}
	all, parts := decodeHistory(s.data)
	s.histParts = parts
	s.hist.Store(&all)
	return all
}

// setHistoryLocked stores the sorted list all, writing only the keys whose records changed.
func (s *Store) setHistoryLocked(all []HistoryEntry) {
	s.historyLocked() // histParts now says what is stored
	parts := splitHistory(all)
	for k, part := range parts {
		if old, stored := s.histParts[k]; slices.Equal(old, part) && (stored || len(part) == 0) {
			continue
		}
		if len(part) == 0 {
			s.data[k] = json.RawMessage("[]")
		} else {
			s.data[k] = mustMarshal(part)
		}
	}
	for k := range s.data {
		if _, keep := parts[k]; !keep && isHistoryKey(k) {
			delete(s.data, k)
		}
	}
	s.histParts = parts
	s.hist.Store(&all)
	s.dirty = true
	s.scheduleFlushLocked(FlushDebounce)
}

// History returns every focus record, oldest first. The slice is shared: don't change it.
func (s *Store) History() []HistoryEntry {
	if all := s.hist.Load(); all != nil {
		return *all
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.historyLocked()
}

// HistoryBetween returns the part of History that counts for the days from through to.
func (s *Store) HistoryBetween(from, to string) []HistoryEntry {
	all := s.History()
	lo := sort.Search(len(all), func(i int) bool { return all[i].Day >= from })
	hi := sort.Search(len(all), func(i int) bool { return all[i].Day > to })
	return all[lo:max(lo, hi)]
}

// AddHistory puts records into the history, each where its time belongs.
func (s *Store) AddHistory(entries ...HistoryEntry) SetResult {
	s.mu.Lock()
	defer s.mu.Unlock()
	all := s.historyLocked()
	add := make([]HistoryEntry, 0, len(entries))
	for _, h := range entries {
		if h.storable() {
			add = append(add, h)
		}
	}
	if len(add) > 0 {
		if slices.IsSortedFunc(add, compareHistory) && (len(all) == 0 || compareHistory(all[len(all)-1], add[0]) <= 0) {
			all = append(all, add...) // the usual case: a round that just ended
		} else {
			all = slices.Concat(all, add)
			slices.SortStableFunc(all, compareHistory)
		}
		s.setHistoryLocked(all)
	}
	if bad := len(entries) - len(add); bad > 0 {
		return SetResult{Error: fmt.Sprintf("%d 条专注记录缺少有效的日期、阶段或结果", bad)}
	}
	return SetResult{OK: true}
}

// DeleteHistory removes the given records, matching each by its content, and returns those it removed.
func (s *Store) DeleteHistory(entries []HistoryEntry) []HistoryEntry {
	s.mu.Lock()
	defer s.mu.Unlock()
	want := make(map[HistoryEntry]int, len(entries))
	for _, h := range entries {
		want[h]++
	}
	all := s.historyLocked()
	kept := make([]HistoryEntry, 0, len(all))
	var removed []HistoryEntry
	for _, h := range all {
		if want[h] > 0 {
			want[h]--
			removed = append(removed, h)
		} else {
			kept = append(kept, h)
		}
	}
	if len(removed) > 0 {
		s.setHistoryLocked(kept)
	}
	return removed
}
