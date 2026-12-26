//go:build windows

package uiapp

import (
	"time"
	"unsafe"

	"github.com/Stars76/Xi/internal/release"
	"golang.org/x/sys/windows"
)

const (
	// quitEvent is there while the app runs, wherever it was started from. Setting it has the app quit by
	// itself: a newer copy does so to take over (TakeOver), and the installer and the uninstaller before
	// they touch its file (installer/hooks.nsh).
	quitEvent = `Local\com.stars76.xi.quit`
	// versionMemory is shared memory with the version of the running app.
	versionMemory = `Local\com.stars76.xi.version`
	versionSize   = 32
)

func openQuitEvent() (windows.Handle, bool) {
	name, _ := windows.UTF16PtrFromString(quitEvent)
	ev, err := windows.OpenEvent(windows.SYNCHRONIZE|windows.EVENT_MODIFY_STATE, false, name)
	return ev, err == nil
}

// sharedVersion opens the shared memory, and makes it if need be. It stays while someone has it open.
func sharedVersion() (mem *[versionSize]byte, closeMem func()) {
	name, _ := windows.UTF16PtrFromString(versionMemory)
	h, _ := windows.CreateFileMapping(windows.InvalidHandle, nil, windows.PAGE_READWRITE, 0, versionSize, name)
	if h == 0 {
		return nil, func() {}
	}
	addr, err := windows.MapViewOfFile(h, windows.FILE_MAP_WRITE, 0, 0, versionSize)
	if err != nil {
		_ = windows.CloseHandle(h)
		return nil, func() {}
	}
	return *(**[versionSize]byte)(unsafe.Pointer(&addr)), func() {
		_ = windows.UnmapViewOfFile(addr)
		_ = windows.CloseHandle(h)
	}
}

// TakeOver has an older version that is still running quit, so that a download starts as what it is.
// Without it the old version would open its window instead: only one copy runs at a time.
func TakeOver(version string) {
	ev, running := openQuitEvent()
	if !running {
		return
	}
	mem, closeMem := sharedVersion()
	old := ""
	if mem != nil {
		old = windows.ByteSliceToString(mem[:])
	}
	closeMem()
	if release.Newer(version, old) {
		_ = windows.SetEvent(ev)
	}
	_ = windows.CloseHandle(ev)
	if !release.Newer(version, old) {
		return
	}
	for end := time.Now().Add(10 * time.Second); time.Now().Before(end); time.Sleep(50 * time.Millisecond) {
		ev, running := openQuitEvent()
		if !running {
			return
		}
		_ = windows.CloseHandle(ev)
	}
}

// announce lets newer copies and the installer have this one quit.
func announce(version string, quit func()) {
	if mem, _ := sharedVersion(); mem != nil {
		clear(mem[:])
		copy(mem[:versionSize-1], version)
	}
	name, _ := windows.UTF16PtrFromString(quitEvent)
	ev, _ := windows.CreateEvent(nil, 0, 0, name)
	if ev == 0 {
		return
	}
	go func() {
		if got, _ := windows.WaitForSingleObject(ev, windows.INFINITE); got == windows.WAIT_OBJECT_0 {
			quit()
		}
	}()
}
