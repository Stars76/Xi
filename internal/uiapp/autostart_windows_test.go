//go:build windows

package uiapp

import (
	"os"
	"testing"

	"golang.org/x/sys/windows/registry"
)

func TestAutostartCommand(t *testing.T) {
	for _, tc := range []struct{ exe, data, want string }{
		{`C:\Xi\Xi.exe`, "", `"C:\Xi\Xi.exe" --start-hidden`},
		{`C:\My Apps\Xi.exe`, "", `"C:\My Apps\Xi.exe" --start-hidden`},
		{`C:\Xi\Xi.exe`, `D:\my data`, `"C:\Xi\Xi.exe" --start-hidden --user-data "D:\my data"`},
		{`C:\Xi\Xi.exe`, `D:\my data\`, `"C:\Xi\Xi.exe" --start-hidden --user-data "D:\my data\\"`},
	} {
		if got := autostartCommand(tc.exe, tc.data); got != tc.want {
			t.Errorf("autostartCommand(%q, %q) = %s, want %s", tc.exe, tc.data, got, tc.want)
		}
	}
	for cmd, want := range map[string]string{
		`"C:\old dir\526Hz.exe" --start-hidden`:            `"D:\Xi.exe" --start-hidden`,
		`C:\Xi.exe --start-hidden`:                         `"D:\Xi.exe" --start-hidden`,
		`"C:\Xi.exe" --start-hidden --user-data "E:\some"`: `"D:\Xi.exe" --start-hidden --user-data "E:\some"`,
		`"C:\Xi.exe"`: `"D:\Xi.exe"`,
	} {
		if got := withExe(cmd, `D:\Xi.exe`); got != want {
			t.Errorf("withExe(%s) = %s, want %s", cmd, got, want)
		}
	}
}

// TestAutostartEntry works on the registry, so it runs only where that is thrown away: in CI, or with
// XI_TEST_REGISTRY set.
func TestAutostartEntry(t *testing.T) {
	if os.Getenv("CI") == "" && os.Getenv("XI_TEST_REGISTRY") == "" {
		t.Skip("changes the registry")
	}
	run, _, err := registry.CreateKey(registry.CURRENT_USER, autostartRegPath, registry.ALL_ACCESS)
	if err != nil {
		t.Fatal(err)
	}
	defer run.Close()
	approved, _, err := registry.CreateKey(registry.CURRENT_USER, approvedRegPath, registry.ALL_ACCESS)
	if err != nil {
		t.Fatal(err)
	}
	defer approved.Close()
	t.Cleanup(func() { _ = SetAutostartEnabled(false, "") })
	exe, _ := os.Executable()

	if IsAutostartEnabled() {
		t.Fatal("on before anyone turned it on")
	}
	if err := SetAutostartEnabled(true, ""); err != nil || !IsAutostartEnabled() {
		t.Fatalf("turned on: %v, %v", IsAutostartEnabled(), err)
	}

	// Task Manager turns it off: the app has to say so, and stay off.
	if err := approved.SetBinaryValue(autostartValueName, []byte{3, 0, 0, 0, 1, 2, 3, 4, 5, 6, 7, 8}); err != nil {
		t.Fatal(err)
	}
	if IsAutostartEnabled() {
		t.Error("still on after Task Manager turned it off")
	}
	if err := SetAutostartEnabled(true, ""); err != nil || !IsAutostartEnabled() {
		t.Errorf("turned on again in the app: %v, %v", IsAutostartEnabled(), err)
	}

	// Another copy of the app takes the entry over, if it works with the same data.
	const elsewhere = `"C:\gone\Xi.exe" --start-hidden --user-data "D:\x"`
	if err := run.SetStringValue(autostartValueName, elsewhere); err != nil {
		t.Fatal(err)
	}
	if err := RefreshAutostart(""); err != nil {
		t.Fatal(err)
	}
	if got, _, _ := run.GetStringValue(autostartValueName); got != elsewhere {
		t.Errorf("an entry for other data became %s", got)
	}
	if err := RefreshAutostart(`D:\x`); err != nil {
		t.Fatal(err)
	}
	if got, _, _ := run.GetStringValue(autostartValueName); got != `"`+exe+`" --start-hidden --user-data "D:\x"` {
		t.Errorf("after a move the entry is %s", got)
	}

	// So does the app under its new name.
	_ = run.DeleteValue(autostartValueName)
	if err := run.SetStringValue("526Hz", `"C:\old\526Hz.exe" --start-hidden`); err != nil {
		t.Fatal(err)
	}
	if err := RefreshAutostart(""); err != nil {
		t.Fatal(err)
	}
	if got, _, _ := run.GetStringValue(autostartValueName); got != `"`+exe+`" --start-hidden` {
		t.Errorf("after the renaming the entry is %s", got)
	}
	if _, _, err := run.GetStringValue("526Hz"); err == nil {
		t.Error("the entry of the old name is still there")
	}
	if err := SetAutostartEnabled(false, ""); err != nil || IsAutostartEnabled() {
		t.Errorf("turned off: %v, %v", IsAutostartEnabled(), err)
	}
	if err := RefreshAutostart(""); err != nil || IsAutostartEnabled() {
		t.Errorf("refreshing turned it on: %v", err)
	}
}
