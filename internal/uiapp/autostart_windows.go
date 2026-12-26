//go:build windows

package uiapp

import (
	"errors"
	"os"
	"strings"
	"syscall"

	"golang.org/x/sys/windows"
	"golang.org/x/sys/windows/registry"
)

const (
	autostartRegPath = `Software\Microsoft\Windows\CurrentVersion\Run`
	// Task Manager and Settings turn an entry off here, and leave it in the Run key.
	approvedRegPath    = `Software\Microsoft\Windows\CurrentVersion\Explorer\StartupApproved\Run`
	autostartValueName = "Xi"
)

// legacyAutostartValueNames are the registry values earlier names of the app registered.
var legacyAutostartValueNames = []string{"526Hz"}

func AutostartSupported() bool { return true }

func autostartNames() []string {
	return append([]string{autostartValueName}, legacyAutostartValueNames...)
}

// autostartCommand is what Windows runs when the user signs in. An app that was given a folder for its
// data gets the same one then, not the usual one.
func autostartCommand(exe, userData string) string {
	cmd := syscall.EscapeArg(exe)
	if !strings.HasPrefix(cmd, `"`) {
		cmd = `"` + cmd + `"`
	}
	cmd += " " + argHidden
	if userData != "" {
		cmd += " " + argUserData + " " + syscall.EscapeArg(userData)
	}
	return cmd
}

// withExe replaces the program a command runs.
func withExe(cmd, exe string) string {
	rest := ""
	if quoted, ok := strings.CutPrefix(cmd, `"`); ok {
		_, rest, _ = strings.Cut(quoted, `"`)
	} else if _, args, ok := strings.Cut(cmd, " "); ok {
		rest = " " + args
	}
	return `"` + exe + `"` + rest
}

// autostartEntry finds the app's entry, and whether it is on. cmd is "" when there is none.
func autostartEntry() (name, cmd string, on bool) {
	k, err := registry.OpenKey(registry.CURRENT_USER, autostartRegPath, registry.QUERY_VALUE)
	if err != nil {
		return "", "", false
	}
	defer k.Close()
	for _, name := range autostartNames() {
		if cmd, _, err := k.GetStringValue(name); err == nil && strings.TrimSpace(cmd) != "" {
			return name, cmd, !turnedOff(name)
		}
	}
	return "", "", false
}

func turnedOff(name string) bool {
	k, err := registry.OpenKey(registry.CURRENT_USER, approvedRegPath, registry.QUERY_VALUE)
	if err != nil {
		return false
	}
	defer k.Close()
	state, _, err := k.GetBinaryValue(name)
	return err == nil && len(state) > 0 && state[0]&1 == 1
}

func IsAutostartEnabled() bool {
	_, _, on := autostartEntry()
	return on
}

func SetAutostartEnabled(enable bool, userData string) error {
	k, _, err := registry.CreateKey(registry.CURRENT_USER, autostartRegPath, registry.SET_VALUE|registry.QUERY_VALUE)
	if err != nil {
		return err
	}
	defer k.Close()
	// An entry left by an earlier name would start a second, stale copy: always drop it.
	for _, name := range legacyAutostartValueNames {
		_ = k.DeleteValue(name)
	}
	forgetTurnedOff()
	if !enable {
		err = k.DeleteValue(autostartValueName)
		if errors.Is(err, registry.ErrNotExist) {
			return nil
		}
		return err
	}
	exe, err := os.Executable()
	if err != nil {
		return err
	}
	return k.SetStringValue(autostartValueName, autostartCommand(exe, userData))
}

// forgetTurnedOff drops what Task Manager noted about the entry: the user has decided anew.
func forgetTurnedOff() {
	k, err := registry.OpenKey(registry.CURRENT_USER, approvedRegPath, registry.SET_VALUE)
	if err != nil {
		return
	}
	defer k.Close()
	for _, name := range autostartNames() {
		_ = k.DeleteValue(name)
	}
}

// RefreshAutostart has the autostart entry run this copy of the app: the one that made it may have been
// moved, deleted for a newer download, or named 526Hz. An entry for another data folder is someone
// else's.
func RefreshAutostart(userData string) error {
	name, cmd, on := autostartEntry()
	if cmd == "" || !on {
		return nil
	}
	if args, err := windows.DecomposeCommandLine(cmd); err != nil || len(args) == 0 || ParseLaunch(args[1:]).UserData != userData {
		return err
	}
	exe, err := os.Executable()
	if err != nil {
		return err
	}
	want := withExe(cmd, exe)
	if name == autostartValueName && strings.EqualFold(cmd, want) {
		return nil
	}
	k, err := registry.OpenKey(registry.CURRENT_USER, autostartRegPath, registry.SET_VALUE)
	if err != nil {
		return err
	}
	defer k.Close()
	if err := k.SetStringValue(autostartValueName, want); err != nil {
		return err
	}
	if name != autostartValueName {
		return k.DeleteValue(name)
	}
	return nil
}
