//go:build windows

package uiapp

import (
	"os"
	"os/exec"
	"strings"
	"testing"
	"time"
)

// The app runs on while its user travels, or sets the zone of the computer right.
func TestFollowZone(t *testing.T) {
	if zone, changed := followZone(); changed {
		t.Fatalf("it takes over %s although nothing has changed", zone)
	}
	if os.Getenv("CI") == "" {
		t.Skip("the rest changes the time zone of the computer: it is for build machines")
	}
	was, err := exec.Command("tzutil", "/g").Output()
	if err != nil {
		t.Fatal(err)
	}
	set := func(name string) {
		t.Helper()
		if out, err := exec.Command("tzutil", "/s", name).CombinedOutput(); err != nil {
			t.Fatalf("%v: %s", err, out)
		}
	}
	local := time.Local
	t.Cleanup(func() {
		set(strings.TrimSpace(string(was)))
		time.Local = local
	})
	for name, want := range map[string]string{"China Standard Time": "+08:00", "Nepal Standard Time": "+05:45"} {
		set(name)
		zone, changed := followZone()
		if got := time.Now().Format("-07:00"); !changed || got != want || !strings.HasSuffix(zone, want) {
			t.Errorf("in %s, it takes over %q (%v), and has %s", name, zone, changed, got)
		}
		if zone, changed := followZone(); changed {
			t.Errorf("in %s, it takes over %s once more", name, zone)
		}
	}
}
