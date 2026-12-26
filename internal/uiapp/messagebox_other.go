//go:build !windows

package uiapp

import (
	"fmt"
	"os"
)

func ShowFatal(msg string) { fmt.Fprintln(os.Stderr, msg) }
