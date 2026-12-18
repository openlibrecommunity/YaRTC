//go:build !windows

package main

import "os"

// setupConsole has nothing to prepare: Unix terminals understand escape
// sequences and UTF-8. The Linux virtual console lacks braille and arrows.
func setupConsole() (restore func(), fancy, ok bool) {
	return func() {}, os.Getenv("TERM") != "linux", true
}
