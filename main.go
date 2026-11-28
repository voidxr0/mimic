package main

// Mimic - a small Windows macro recorder / player.
//
//   F9  start or stop recording global keyboard + mouse input
//   F10 play the macro back (repeat count next to the buttons)
//
// Built as a single self-contained .exe; see build.sh.

import (
	"fmt"
	"os"
	"runtime"
)

var hMain uintptr

func hasFlag(name string) bool {
	for _, arg := range os.Args[1:] {
		if arg == name {
			return true
		}
	}
	return false
}

func main() {
	// The low-level hooks and the window both need one steady OS thread.
	runtime.LockOSThread()

	pSetProcessDPIAware.Call() // physical pixels everywhere, so replay is exact

	if err := initMainWindow(); err != nil {
		messageBox(fmt.Sprintf("Mimic could not start:\n\n%v", err))
		return
	}

	logf("Mimic ready.")
	logf("F9 = record / stop.   F10 = play.   Set repeats in the box, then Play.")
	importLegacyMacro()
	logf("Macros are saved in: %s", macroFolder())
	refreshUI()

	// The glass interface is the point of the app; --no-ui keeps the plain
	// window for anyone who wants only the recorder.
	if !hasFlag("--no-ui") {
		startGlassUI()
	}

	runMessageLoop()

	stopRecording()
}
