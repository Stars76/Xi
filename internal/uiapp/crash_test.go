package uiapp

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"runtime/debug"
	"strings"
	"testing"
	"time"
)

// Some tests need a second process: one that crashes, or one that is the running app.
func TestMain(m *testing.M) {
	if dir := os.Getenv("XI_TEST_CRASH"); dir != "" {
		WatchCrashes(dir)
		var nothing map[string]int
		nothing["boom"]++
	}
	if version := os.Getenv("XI_TEST_ANNOUNCE"); version != "" {
		Announce(version)
		whenAsked(func() { os.Exit(0) })
		time.Sleep(time.Minute)
	}
	os.Exit(m.Run())
}

// watchCrashes is WatchCrashes in a run that ends well: the runtime lets go of the file, which nobody
// could rename or delete on Windows otherwise.
func watchCrashes(dir string) string {
	report := WatchCrashes(dir)
	_ = debug.SetCrashOutput(nil, debug.CrashOptions{})
	return report
}

func TestACrashIsReportedOnce(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "logs")
	if got := watchCrashes(dir); got != "" {
		t.Fatalf("the first run ever reports %q", got)
	}

	crash := exec.Command(os.Args[0])
	crash.Env = append(os.Environ(), "XI_TEST_CRASH="+dir)
	if err := crash.Run(); err == nil {
		t.Fatal("the other process didn't crash")
	}
	report := watchCrashes(dir)
	raw, err := os.ReadFile(report)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(raw), "assignment to entry in nil map") || !strings.Contains(string(raw), "crash_test.go") {
		t.Errorf("the report doesn't say what crashed:\n%s", raw)
	}
	if got := watchCrashes(dir); got != "" {
		t.Errorf("the same crash is reported again: %q", got)
	}
}

func TestOldCrashReportsGo(t *testing.T) {
	dir := t.TempDir()
	for i := range 9 {
		if err := os.WriteFile(filepath.Join(dir, fmt.Sprintf("crash-2026010%d-120000.log", i+1)), []byte("x"), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	watchCrashes(dir)
	left, _ := filepath.Glob(filepath.Join(dir, crashPattern))
	if len(left) != crashesKept || filepath.Base(left[0]) != "crash-20260105-120000.log" {
		t.Errorf("left: %v", left)
	}
}
