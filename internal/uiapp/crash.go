package uiapp

import (
	"os"
	"path/filepath"
	"runtime/debug"
	"slices"
)

const (
	crashFile    = "crash.log"
	crashesKept  = 5
	crashPattern = "crash-*.log"
)

// WatchCrashes has the Go runtime write down what it prints when the app crashes: an app for Windows
// has no console, so that would be lost. It returns the file with what the last run left behind, or ""
// if that ended well.
func WatchCrashes(logDir string) (report string) {
	path := filepath.Join(logDir, crashFile)
	if st, err := os.Stat(path); err == nil && st.Size() > 0 {
		kept := filepath.Join(logDir, "crash-"+st.ModTime().Format("20060102-150405")+".log")
		if os.Rename(path, kept) == nil {
			report = kept
		}
	}
	if old, _ := filepath.Glob(filepath.Join(logDir, crashPattern)); len(old) > crashesKept {
		slices.Sort(old)
		for _, f := range old[:len(old)-crashesKept] {
			_ = os.Remove(f)
		}
	}

	if os.MkdirAll(logDir, 0o755) != nil {
		return report
	}
	f, err := os.Create(path)
	if err != nil {
		return report
	}
	defer f.Close() // the runtime has its own handle
	_ = debug.SetCrashOutput(f, debug.CrashOptions{})
	return report
}
