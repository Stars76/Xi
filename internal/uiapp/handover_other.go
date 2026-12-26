//go:build !windows

package uiapp

func TakeOver(string) {}

func announce(string, func()) {}
