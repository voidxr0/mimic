package main

// Event model and persistence of recorded macros.

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"time"
)

const (
	kindKey    = "key"
	kindMove   = "move"
	kindButton = "button"
	kindWheel  = "wheel"
)

// Event is one recorded input event. Delay is the wait (in ms) before the
// event is replayed, which keeps playback at the speed it was recorded.
type Event struct {
	Kind   string `json:"kind"`
	Delay  int64  `json:"delay_ms,omitempty"`
	Down   bool   `json:"down,omitempty"`
	VK     uint32 `json:"vk,omitempty"`
	Ext    bool   `json:"extended,omitempty"`
	X      int32  `json:"x,omitempty"`
	Y      int32  `json:"y,omitempty"`
	Button int    `json:"button,omitempty"` // 0 left, 1 right, 2 middle
	Delta  int32  `json:"wheel,omitempty"`
}

// MacroFile is the on-disk format.
type MacroFile struct {
	Created string  `json:"created"`
	Count   int     `json:"count"`
	Events  []Event `json:"events"`
}

// macroFilePath returns a writable path for the macro file: next to the exe if
// that folder is writable, otherwise under %AppData%.
func macroFilePath() string {
	if exe, err := os.Executable(); err == nil {
		p := filepath.Join(filepath.Dir(exe), "macro.json")
		if f, err := os.OpenFile(p, os.O_CREATE|os.O_WRONLY, 0o644); err == nil {
			f.Close()
			return p
		}
	}
	if dir, err := os.UserConfigDir(); err == nil {
		d := filepath.Join(dir, "MacroMaker")
		if os.MkdirAll(d, 0o755) == nil {
			return filepath.Join(d, "macro.json")
		}
	}
	return "macro.json"
}

func saveMacro() {
	evs := snapshotEvents()
	if len(evs) == 0 {
		logf("Nothing to save - record something first.")
		return
	}
	mf := MacroFile{
		Created: time.Now().Format(time.RFC3339),
		Count:   len(evs),
		Events:  evs,
	}
	data, err := json.MarshalIndent(mf, "", "  ")
	if err != nil {
		logf("ERROR: could not encode macro: %v", err)
		return
	}
	path := macroFilePath()
	if err := os.WriteFile(path, data, 0o644); err != nil {
		logf("ERROR: could not write %s: %v", path, err)
		return
	}
	logf("Saved %d events to %s", len(evs), path)
}

func loadMacro() {
	path := macroFilePath()
	info, err := os.Stat(path)
	if err != nil || info.Size() == 0 {
		logf("No saved macro found at %s", path)
		return
	}
	data, err := os.ReadFile(path)
	if err != nil {
		logf("ERROR: could not read %s: %v", path, err)
		return
	}
	var mf MacroFile
	if err := json.Unmarshal(data, &mf); err != nil {
		logf("ERROR: %s is not a valid macro file: %v", path, err)
		return
	}
	setEvents(mf.Events)
	logf("Loaded %d events from %s", len(mf.Events), path)
}

func macroSummary(count int) string {
	if count == 0 {
		return "no events recorded"
	}
	return fmt.Sprintf("%d events", count)
}
