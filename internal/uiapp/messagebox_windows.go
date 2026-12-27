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

// askToRetry asks the user to do something first, and reports whether to try again. It is a variable for tests.
var askToRetry = func(msg string) bool {
	const idRetry = 4
	title, _ := windows.UTF16PtrFromString("汐")
	body, _ := windows.UTF16PtrFromString(msg)
	button, _ := windows.MessageBox(0, body, title, windows.MB_RETRYCANCEL|windows.MB_ICONINFORMATION|windows.MB_SETFOREGROUND|windows.MB_TOPMOST)
	return button == idRetry
}
