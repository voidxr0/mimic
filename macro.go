package main

// The macro library: one JSON file per macro, plus the buffer the recorder
// fills. The interface's menu lists the folder, and opening a macro replaces
// the buffer with that macro's events.

import (
	"fmt"
	"os"
	"path/filepath"
	"sync"

	"mimic/internal/macrolib"
)

type Event = macrolib.Event
type MacroFile = macrolib.Macro

const (
	kindKey    = macrolib.KindKey
	kindMove   = macrolib.KindMove
	kindButton = macrolib.KindButton
	kindWheel  = macrolib.KindWheel
)

var (
	currentMu   sync.Mutex
	currentName string
)

func macroFolder() string {
	dir, err := macrolib.Dir()
	if err != nil {
		return "macros"
	}
	return dir
}

func getCurrentMacro() string {
	currentMu.Lock()
	defer currentMu.Unlock()
	return currentName
}

func setCurrentMacro(name string) {
	currentMu.Lock()
	currentName = name
	currentMu.Unlock()
}

func listMacros() ([]macrolib.Meta, error) {
	return macrolib.List(macroFolder())
}

// saveMacro writes the buffer over the open macro, starting a new one when
// nothing is open.
func saveMacro() {
	events := snapshotEvents()
	if len(events) == 0 {
		logf("Nothing to save - record something first.")
		return
	}
	name := getCurrentMacro()
	if name == "" {
		name = macrolib.NextName(macroFolder())
	}
	if err := macrolib.Save(macroFolder(), name, MacroFile{Events: events}); err != nil {
		logf("ERROR: could not save %q: %v", name, err)
		return
	}
	setCurrentMacro(name)
	logf("Saved %q with %d events", name, len(events))
}

// saveMacroAs writes the buffer as a macro with the given name.
func saveMacroAs(name string) {
	events := snapshotEvents()
	if len(events) == 0 {
		logf("Nothing to save - record something first.")
		return
	}
	clean := macrolib.CleanName(name)
	if err := macrolib.Save(macroFolder(), clean, MacroFile{Events: events}); err != nil {
		logf("ERROR: could not save %q: %v", clean, err)
		return
	}
	setCurrentMacro(clean)
	logf("Saved %q with %d events", clean, len(events))
}

// openMacro loads a stored macro into the buffer.
func openMacro(name string) {
	macro, err := macrolib.Load(macroFolder(), name)
	if err != nil {
		logf("ERROR: could not open %q: %v", name, err)
		return
	}
	setEvents(macro.Events)
	setCurrentMacro(macrolib.CleanName(name))
	logf("Opened %q with %d events", name, len(macro.Events))
}

// loadMacro backs the native Load button: reopen the current macro, or the most
// recent one when nothing is open.
func loadMacro() {
	name := getCurrentMacro()
	if name == "" {
		list, err := listMacros()
		if err != nil || len(list) == 0 {
			logf("No saved macros in %s", macroFolder())
			return
		}
		name = list[0].Name
	}
	openMacro(name)
}

func deleteMacroByName(name string) {
	if err := macrolib.Delete(macroFolder(), name); err != nil {
		logf("ERROR: could not delete %q: %v", name, err)
		return
	}
	if getCurrentMacro() == macrolib.CleanName(name) {
		setCurrentMacro("")
	}
	logf("Deleted %q", name)
}

func renameMacro(from, to string) {
	if err := macrolib.Rename(macroFolder(), from, to); err != nil {
		logf("ERROR: %v", err)
		return
	}
	if getCurrentMacro() == macrolib.CleanName(from) {
		setCurrentMacro(macrolib.CleanName(to))
	}
	logf("Renamed %q to %q", from, macrolib.CleanName(to))
}

func newMacro() {
	clearEvents()
	setCurrentMacro("")
	logf("New macro - record to fill it.")
}

// importLegacyMacro moves the old single macro.json into the library once.
func importLegacyMacro() {
	exe, err := os.Executable()
	if err != nil {
		return
	}
	legacy := filepath.Join(filepath.Dir(exe), "macro.json")
	if ok, err := macrolib.ImportLegacy(macroFolder(), legacy, "First macro"); err == nil && ok {
		logf("Imported the old macro.json as \"First macro\"")
	}
}

func macroSummary(count int) string {
	if count == 0 {
		return "no events recorded"
	}
	return fmt.Sprintf("%d events", count)
}
