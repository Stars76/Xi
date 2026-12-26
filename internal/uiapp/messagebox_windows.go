//go:build windows

package uiapp

import "golang.org/x/sys/windows"

// ShowFatal says why the app can't start, in a plain message box: none of its own windows work.
func ShowFatal(msg string) {
	title, _ := windows.UTF16PtrFromString("汐")
	body, err := windows.UTF16PtrFromString(msg)
	if err != nil {
		return
	}
	_, _ = windows.MessageBox(0, body, title, windows.MB_OK|windows.MB_ICONERROR|windows.MB_SETFOREGROUND)
}
