//go:build !windows

package uiapp

import (
	"fmt"
	"os"
)

// AskUnreadable has no dialog to show here before the app has started, so it says what is wrong and quits.
func AskUnreadable(err error) UnreadableChoice {
	fmt.Fprintln(os.Stderr, "汐：数据文件读不出来，数据没有被改动。", err)
	return QuitApp
}
