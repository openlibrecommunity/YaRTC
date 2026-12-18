package main

import (
	"os"

	"golang.org/x/sys/windows"
)

// setupConsole prepares the Windows console for the full-screen interface and
// returns a function that undoes it:
//
//   - escape sequences are turned on, without them there is no interface (ok);
//   - input and output switch to UTF-8, so Cyrillic and box drawing survive
//     the legacy code page of the console (866 or 1251);
//   - the classic console (conhost) gets the embedded JetBrains Mono, because
//     its default fonts have no braille spinner, arrows or check marks.
//
// Windows Terminal and other emulators keep their own fonts, which have these
// glyphs. When the font cannot be loaded, fancy is false and the interface
// draws with ASCII.
func setupConsole() (restore func(), fancy, ok bool) {
	var mode uint32
	if windows.GetConsoleMode(windows.Stdout, &mode) != nil {
		return func() {}, false, false
	}
	if windows.SetConsoleMode(windows.Stdout, mode|windows.ENABLE_VIRTUAL_TERMINAL_PROCESSING|windows.ENABLE_PROCESSED_OUTPUT) != nil {
		return func() {}, false, false
	}
	inCP, inErr := windows.GetConsoleCP()
	outCP, outErr := windows.GetConsoleOutputCP()
	windows.SetConsoleCP(65001)
	windows.SetConsoleOutputCP(65001)

	emulator := os.Getenv("WT_SESSION") != "" || os.Getenv("TERM_PROGRAM") != ""
	restoreFont, loaded := func() {}, false
	if !emulator {
		restoreFont, loaded = loadFont()
	}
	restore = func() {
		restoreFont()
		if inErr == nil {
			windows.SetConsoleCP(inCP)
		}
		if outErr == nil {
			windows.SetConsoleOutputCP(outCP)
		}
		windows.SetConsoleMode(windows.Stdout, mode)
	}
	return restore, emulator || loaded, true
}
