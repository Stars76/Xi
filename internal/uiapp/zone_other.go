//go:build !windows

package uiapp

func followZone() (zone string, changed bool) { return "", false }
