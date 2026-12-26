//go:build windows

package uiapp

import (
	"sync/atomic"
	"time"
	"unsafe"

	"golang.org/x/sys/windows"
)

// followZone takes over the computer's time zone when it is no longer the one the app has. Go reads it
// once, as the program starts. The new one has no daylight saving of its own: when that begins or ends,
// it is another change.
func followZone() (zone string, changed bool) {
	var info windows.Timezoneinformation
	state, err := windows.GetTimeZoneInformation(&info)
	if err != nil {
		return "", false
	}
	const standard, daylight = 1, 2
	bias := info.Bias // minutes behind
	switch state {
	case standard:
		bias += info.StandardBias
	case daylight:
		bias += info.DaylightBias
	}
	offset := -int(bias) * 60
	if _, has := time.Now().Zone(); has == offset {
		return "", false
	}
	loc := time.FixedZone(windows.UTF16ToString(info.StandardName[:]), offset)
	atomic.StorePointer((*unsafe.Pointer)(unsafe.Pointer(&time.Local)), unsafe.Pointer(loc))
	return time.Now().Format("MST -07:00"), true
}
