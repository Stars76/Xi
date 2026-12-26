package main

import (
	"encoding/json"
	"os"
	"path/filepath"
	"regexp"
	"testing"
	"time"

	"github.com/Stars76/Xi/internal/uiapp"
)

// TestVersion: the app, its package and the notes that a release shows speak of the same version.
func TestVersion(t *testing.T) {
	var pkg struct{ Version string }
	if b, err := os.ReadFile("mygo.json"); err != nil || json.Unmarshal(b, &pkg) != nil || pkg.Version != uiapp.AppVersion {
		t.Errorf("mygo.json has version %q, the app %q (%v)", pkg.Version, uiapp.AppVersion, err)
	}
	notes, err := os.ReadFile("CHANGELOG.md")
	if newest := regexp.MustCompile(`(?m)^## ([\d.]+)`).FindSubmatch(notes); newest == nil || string(newest[1]) != uiapp.AppVersion {
		t.Errorf("CHANGELOG.md begins with %s, the app is %s (%v)", newest, uiapp.AppVersion, err)
	}
}

func TestResolveUserDataDir(t *testing.T) {
	cfg := t.TempDir()
	defaultDir := filepath.Join(cfg, "Xi")

	// Fresh install: uses the Xi directory.
	if got := resolveUserDataDir("", cfg, defaultDir); got != defaultDir {
		t.Fatalf("fresh install got %q, want %q", got, defaultDir)
	}

	// Explicit override always wins.
	override := filepath.Join(cfg, "custom")
	if got := resolveUserDataDir(override, cfg, defaultDir); got != override {
		t.Fatalf("override got %q, want %q", got, override)
	}

	// Data of the app's earlier names is copied over, that of 526Hz before that of Sisyphus.
	write := func(path, text string) {
		t.Helper()
		if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, []byte(text), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	read := func(path string) string {
		raw, _ := os.ReadFile(path)
		return string(raw)
	}
	const file = "sisy-store.json"
	const backup = "backups/sisy-store-20260909.json"
	write(filepath.Join(cfg, "Sisyphus", file), "oldest")
	write(filepath.Join(cfg, "526Hz", file), "old")
	write(filepath.Join(cfg, "526Hz", backup), "backup")
	long := time.Date(2026, 9, 9, 8, 0, 0, 0, time.UTC)
	if err := os.Chtimes(filepath.Join(cfg, "526Hz", backup), long, long); err != nil {
		t.Fatal(err)
	}

	// While that doesn't work the app goes on with the old folder: here a file is where backups go.
	write(filepath.Join(defaultDir, "backups"), "")
	if got := resolveUserDataDir("", cfg, defaultDir); got != filepath.Join(cfg, "526Hz") {
		t.Fatalf("without room for a copy got %q", got)
	}
	if read(filepath.Join(defaultDir, file)) != "" {
		t.Fatal("half a copy passes for the data")
	}
	if err := os.Remove(filepath.Join(defaultDir, "backups")); err != nil {
		t.Fatal(err)
	}

	if got := resolveUserDataDir("", cfg, defaultDir); got != defaultDir {
		t.Fatalf("with data of 526Hz got %q, want %q", got, defaultDir)
	}
	if read(filepath.Join(defaultDir, file)) != "old" || read(filepath.Join(defaultDir, backup)) != "backup" {
		t.Fatal("not everything was copied")
	}
	if st, err := os.Stat(filepath.Join(defaultDir, backup)); err != nil || !st.ModTime().Equal(long) {
		t.Fatalf("the backup is from %v now", st.ModTime())
	}
	if read(filepath.Join(cfg, "526Hz", file)) != "old" {
		t.Fatal("the old data is gone")
	}

	// From then on each has its own.
	write(filepath.Join(defaultDir, file), "new")
	write(filepath.Join(cfg, "526Hz", file), "later")
	if got := resolveUserDataDir("", cfg, defaultDir); got != defaultDir || read(filepath.Join(got, file)) != "new" {
		t.Fatalf("the second start got %q with %q", got, read(filepath.Join(got, file)))
	}
}
