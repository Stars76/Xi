//go:build !windows

package uiapp

func TakeOver(string) {}

func OldStillRuns() bool { return false }

func Announce(string) {}

func whenAsked(func()) {}
