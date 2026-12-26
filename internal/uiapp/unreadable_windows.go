//go:build windows

package uiapp

import "golang.org/x/sys/windows"

// AskUnreadable shows the choices in a plain message box: this runs before the app has started, when
// none of its own windows and dialogs work yet.
func AskUnreadable(err error) UnreadableChoice {
	// What a message box returns for the buttons 重试 and 继续.
	const idTryAgain, idContinue = 10, 11

	title, _ := windows.UTF16PtrFromString("汐")
	body, textErr := windows.UTF16PtrFromString(unreadableMessage(err))
	if textErr != nil {
		return QuitApp
	}
	button, _ := windows.MessageBox(0, body, title,
		windows.MB_CANCELTRYCONTINUE|windows.MB_DEFBUTTON2|windows.MB_ICONWARNING|windows.MB_SETFOREGROUND)
	switch button {
	case idTryAgain:
		return RetryRead
	case idContinue:
		return OpenBackup
	}
	return QuitApp
}
