package dateutil

import (
	"testing"
	"time"
)

// TestDaysWithoutMidnight: where the clocks go forward at midnight, that day begins at one o'clock.
func TestDaysWithoutMidnight(t *testing.T) {
	was := time.Local
	defer func() { time.Local = was }()
	for zone, day := range map[string]string{"America/Santiago": "2026-09-06", "America/Havana": "2026-03-08"} {
		loc, err := time.LoadLocation(zone)
		if err != nil {
			t.Skip(err)
		}
		time.Local = loc
		if !IsValidKey(day) || NormalizeKey(day) != day {
			t.Errorf("%s is no day in %s", day, zone)
		}
		if got := ShiftDay(ShiftDay(day, -1), 1); got != day {
			t.Errorf("the day after the day before %s in %s is %s", day, zone, got)
		}
	}
	if IsValidKey("2026-02-30") {
		t.Error("30 February is a day")
	}
}

func TestTimesAsPeopleTypeThem(t *testing.T) {
	for in, want := range map[string]string{
		"8:05": "08:05", "805": "08:05", "0805": "08:05", "８：０５": "08:05", " 16：30 ": "16:30", "16∶30": "16:30",
		"24:00": "", "8": "", "80": "", "8:5": "", "99:99": "", "8:05:10": "", "十点": "",
	} {
		if got, ok := NormalizeAlarm(in); ok != (want != "") || ok && got != want {
			t.Errorf("%q is read as %q, %v, want %q", in, got, ok, want)
		}
	}
	for in, want := range map[string]string{"24:00": "24:00", "2400": "24:00", "２４：００": "24:00", "930": "09:30", "24:01": ""} {
		if got, ok := NormalizeEnd(in); ok != (want != "") || ok && got != want {
			t.Errorf("as an end %q is read as %q, %v, want %q", in, got, ok, want)
		}
	}
}

func TestCutAlarm(t *testing.T) {
	for in, want := range map[string][2]string{
		"写周报 16:30":       {"写周报", "16:30"},
		"写周报 16：30":       {"写周报", "16:30"},
		"写周报16:30":        {"写周报", "16:30"},
		"8:05 吃药":         {"吃药", "08:05"},
		"８：０５吃药":          {"吃药", "08:05"},
		"第２章（下） 9:00":     {"第２章（下）", "09:00"},
		"读 5 页 21:00":     {"读 5 页", "21:00"},
		"会议 9:30-10:30":   {"会议 9:30-10:30", ""},
		"会议 9:30 - 10:30": {"会议 9:30 - 10:30", ""},
		"会议9:30到10:30":    {"会议9:30到10:30", ""},
		"9:30–10:30 会议":   {"9:30–10:30 会议", ""},
		"16:30":           {"16:30", ""},
		"买 1630":          {"买 1630", ""},
		"比分 3:77":         {"比分 3:77", ""},
		"":                {"", ""},
	} {
		if rest, alarm := CutAlarm(in); rest != want[0] || alarm != want[1] {
			t.Errorf("%q: %q at %q, want %q at %q", in, rest, alarm, want[0], want[1])
		}
	}
}
