package dateutil

import (
	"fmt"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"
)

var (
	alarmRe = regexp.MustCompile(`^([01]\d|2[0-3]):[0-5]\d$`)
	looseRe = regexp.MustCompile(`^(\d{4})-(\d{1,2})-(\d{1,2})$`)
	strictRe = regexp.MustCompile(`^\d{4}-\d{2}-\d{2}$`)
	looseAlarmRe = regexp.MustCompile(`^(\d{1,2}):?(\d{2})$`)
)

// MinuteLayout is how a local day and time are written as one.
const MinuteLayout = "2006-01-02 15:04"

// TodayKey returns local YYYY-MM-DD for t.
func TodayKey(t time.Time) string {
	return t.Local().Format("2006-01-02")
}

// ParseKey strictly validates a zero-padded YYYY-MM-DD key in local calendar.
func ParseKey(s string) (time.Time, bool) {
	if !strictRe.MatchString(s) {
		return time.Time{}, false
	}
	// Not in the local time zone: some have days without a midnight, when the clocks change then.
	t, err := time.Parse("2006-01-02", s)
	if err != nil || t.Format("2006-01-02") != s {
		return time.Time{}, false
	}
	return time.Date(t.Year(), t.Month(), t.Day(), 12, 0, 0, 0, time.Local), true
}

// NormalizeKey converts loose YYYY-M-D or YYYY-MM-DD into zero-padded YYYY-MM-DD.
// Invalid calendar dates (such as 2026-02-30) return "".
func NormalizeKey(s string) string {
	s = strings.TrimSpace(s)
	m := looseRe.FindStringSubmatch(s)
	if m == nil {
		return ""
	}
	y, _ := strconv.Atoi(m[1])
	mo, _ := strconv.Atoi(m[2])
	d, _ := strconv.Atoi(m[3])
	if y < 1 || mo < 1 || mo > 12 || d < 1 || d > 31 {
		return ""
	}
	cand := fmt.Sprintf("%04d-%02d-%02d", y, mo, d)
	if _, ok := ParseKey(cand); !ok {
		return ""
	}
	return cand
}

// IsValidKey returns true iff s is a valid zero-padded YYYY-MM-DD date key.
func IsValidKey(s string) bool {
	_, ok := ParseKey(s)
	return ok
}

// ShiftDay returns a date key shifted by delta days from key.
func ShiftDay(key string, delta int) string {
	t, ok := ParseKey(key)
	if !ok {
		if nk := NormalizeKey(key); nk != "" {
			t, _ = ParseKey(nk)
		} else {
			t = time.Now()
		}
	}
	return t.AddDate(0, 0, delta).Format("2006-01-02")
}

// DayLabel formats a Chinese display label for key (e.g. "9月22日" or "2025年9月22日").
func DayLabel(key string, nowYear int) string {
	t, ok := ParseKey(key)
	if !ok {
		return key
	}
	if nowYear <= 0 {
		nowYear = time.Now().Year()
	}
	if t.Year() != nowYear {
		return fmt.Sprintf("%d年%d月%d日", t.Year(), int(t.Month()), t.Day())
	}
	return fmt.Sprintf("%d月%d日", int(t.Month()), t.Day())
}

// WeekdayLabel returns Chinese weekday label (e.g. "星期二").
func WeekdayLabel(key string) string {
	t, ok := ParseKey(key)
	if !ok {
		return ""
	}
	names := [...]string{"星期日", "星期一", "星期二", "星期三", "星期四", "星期五", "星期六"}
	return names[int(t.Weekday())]
}

// Weekday returns the day of the week of key, 1 for Monday to 7 for Sunday, or 0 when key is not valid.
func Weekday(key string) int {
	t, ok := ParseKey(key)
	if !ok {
		return 0
	}
	return (int(t.Weekday())+6)%7 + 1
}

// NormalizeAlarm reads a time of day as people type it, "8:05", "805" or "8：05", and returns it as 08:05.
func NormalizeAlarm(s string) (string, bool) {
	m := looseAlarmRe.FindStringSubmatch(halfWidth.Replace(strings.TrimSpace(s)))
	if m == nil {
		return "", false
	}
	h := m[1]
	if len(h) == 1 {
		h = "0" + h
	}
	s = h + ":" + m[2]
	return s, alarmRe.MatchString(s)
}

// halfWidth turns the digits and colons that a Chinese input method may type into the usual ones.
var halfWidth = strings.NewReplacer("０", "0", "１", "1", "２", "2", "３", "3", "４", "4", "５", "5", "６", "6",
	"７", "7", "８", "8", "９", "9", "：", ":", "∶", ":", "﹕", ":")

// NormalizeEnd is NormalizeAlarm for the end of a span of time, which can be 24:00.
func NormalizeEnd(s string) (string, bool) {
	if t := halfWidth.Replace(strings.TrimSpace(s)); t == "24:00" || t == "2400" {
		return "24:00", true
	}
	return NormalizeAlarm(s)
}

// CutAlarm takes the time of day off the beginning or the end of a task as it was typed: "写周报 16:30",
// "16：30写周报". It is empty when there is none; one end of a span, as in "9:30-10:30", isn't one.
func CutAlarm(s string) (rest, alarm string) {
	s = strings.TrimSpace(s)
	runes, half := []rune(s), []rune(halfWidth.Replace(s)) // rune for rune the same
	n := len(runes)
	part := func(r rune) bool { return r == ':' || r >= '0' && r <= '9' }
	cut := func(from, to int, rest string, next func(string) rune) (string, bool) {
		at, ok := NormalizeAlarm(string(half[from:to]))
		rest = strings.TrimSpace(rest)
		return at, ok && rest != "" && slices.Contains(half[from:to], ':') && !strings.ContainsRune("-–—~～至到/:：", next(rest))
	}

	i := n
	for i > 0 && part(half[i-1]) {
		i--
	}
	if at, ok := cut(i, n, string(runes[:i]), func(s string) rune { r, _ := utf8.DecodeLastRuneInString(s); return r }); ok {
		return strings.TrimSpace(string(runes[:i])), at
	}
	i = 0
	for i < n && part(half[i]) {
		i++
	}
	if at, ok := cut(0, i, string(runes[i:]), func(s string) rune { r, _ := utf8.DecodeRuneInString(s); return r }); ok {
		return strings.TrimSpace(string(runes[i:])), at
	}
	return s, ""
}

// IsValidAlarm returns true iff s strictly matches HH:MM (00:00..23:59).
func IsValidAlarm(s string) bool {
	return alarmRe.MatchString(s)
}

// IsValidEnd is IsValidAlarm for the end of a span of time, which can be 24:00.
func IsValidEnd(s string) bool {
	return s == "24:00" || IsValidAlarm(s)
}

// FmtDuration formats seconds as MM:SS or MMm.
func FmtDuration(sec int, showSeconds bool) string {
	if sec < 0 {
		sec = 0
	}
	if !showSeconds {
		m := (sec + 59) / 60
		return fmt.Sprintf("%02d:00", m)
	}
	m := sec / 60
	s := sec % 60
	return fmt.Sprintf("%02d:%02d", m, s)
}

// FmtClock formats seconds into M:SS (no leading zero on single-digit minute, matching tray).
func FmtClock(sec int) string {
	if sec < 0 {
		sec = 0
	}
	return fmt.Sprintf("%d:%02d", sec/60, sec%60)
}
