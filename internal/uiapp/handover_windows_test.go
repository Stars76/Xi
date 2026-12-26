//go:build windows

package uiapp

import (
	"os"
	"os/exec"
	"testing"
	"time"

	"golang.org/x/sys/windows"
)

// TestTakeOver has a second process announce a version, and asks it to make way.
func TestTakeOver(t *testing.T) {
	for _, tc := range []struct {
		running, starts string
		quits           bool
	}{
		{"3.1.0", "3.2.0", true},
		{"3.2.0", "3.2.0", false},
		{"3.3.0", "3.2.0", false},
	} {
		cmd := exec.Command(os.Args[0], "-test.run=^$")
		cmd.Env = append(os.Environ(), "XI_TEST_ANNOUNCE="+tc.running)
		if err := cmd.Start(); err != nil {
			t.Fatal(err)
		}
		gone := make(chan error, 1)
		go func() { gone <- cmd.Wait() }()
		for start := time.Now(); ; time.Sleep(20 * time.Millisecond) {
			if ev, ok := openQuitEvent(); ok {
				_ = windows.CloseHandle(ev)
				break
			}
			if time.Since(start) > 10*time.Second {
				t.Fatal("the running app has not announced itself")
			}
		}
		time.Sleep(100 * time.Millisecond)
		TakeOver(tc.starts)
		quit := false
		select {
		case <-gone:
			quit = true
		case <-time.After(300 * time.Millisecond):
			_ = cmd.Process.Kill()
			<-gone
		}
		if quit != tc.quits {
			t.Errorf("%s starts while %s runs: that one quit = %v", tc.starts, tc.running, quit)
		}
	}
}
