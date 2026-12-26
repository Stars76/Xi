//go:build windows

package uiapp

import (
	"errors"

	"github.com/Stars76/Xi/internal/store"
	"golang.org/x/sys/windows"
)

// AskUnreadable shows the choices in a plain message box: this runs before the app has started, when
// none of its own windows and dialogs work yet.
func AskUnreadable(err error) UnreadableChoice {
	// What a message box returns for the button 重试, which is another one beside 继续, and for that.
	const idRetry, idTryAgain, idContinue = 4, 10, 11

	title, _ := windows.UTF16PtrFromString("汐")
	body, textErr := windows.UTF16PtrFromString(unreadableMessage(err))
	if textErr != nil {
		return QuitApp
	}
	buttons := uint32(windows.MB_CANCELTRYCONTINUE | windows.MB_DEFBUTTON2)
	if errors.Is(err, store.ErrAway) {
		buttons = windows.MB_RETRYCANCEL
	}
	button, _ := windows.MessageBox(0, body, title, buttons|windows.MB_ICONWARNING|windows.MB_SETFOREGROUND)
	switch button {
	case idRetry, idTryAgain:
		return RetryRead
	case idContinue:
		return OpenBackup
	}
	return QuitApp
}
