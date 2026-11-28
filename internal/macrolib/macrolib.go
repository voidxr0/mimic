// Package macrolib stores macros as one JSON file each, in a folder the app can
// write to. It holds no Windows code, so the library can be exercised anywhere.
package macrolib

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"sync"
	"time"
)

const (
	KindKey    = "key"
	KindMove   = "move"
	KindButton = "button"
	KindWheel  = "wheel"

	ext = ".json"
)

// Event is one recorded input event. Delay is the wait (in ms) before the event
// is replayed, which keeps playback at the speed it was recorded.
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

// Macro is the on-disk format of one macro.
type Macro struct {
	Name    string  `json:"name"`
	Created string  `json:"created"`
	Updated string  `json:"updated,omitempty"`
	Count   int     `json:"count"`
	Events  []Event `json:"events"`
}

// Meta is the one-line summary the macro menu shows.
type Meta struct {
	Name       string `json:"name"`
	Steps      int    `json:"steps"`
	DurationMs int64  `json:"durationMs"`
	Updated    string `json:"updated"`
}

var (
	dirOnce sync.Once
	dirPath string
	dirErr  error
)

// Dir returns the first writable macro folder: next to the executable when that
// works, otherwise under the user's config directory.
func Dir() (string, error) {
	dirOnce.Do(func() {
		var candidates []string
		if exe, err := os.Executable(); err == nil {
			candidates = append(candidates, filepath.Join(filepath.Dir(exe), "macros"))
		}
		if base, err := os.UserConfigDir(); err == nil {
			candidates = append(candidates, filepath.Join(base, "Mimic", "macros"))
		}
		candidates = append(candidates, "macros")

		for _, dir := range candidates {
			if !writable(dir) {
				continue
			}
			dirPath = dir
			return
		}
		dirErr = fmt.Errorf("no writable folder for macros")
	})
	return dirPath, dirErr
}

func writable(dir string) bool {
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return false
	}
	probe, err := os.CreateTemp(dir, ".probe-*")
	if err != nil {
		return false
	}
	name := probe.Name()
	probe.Close()
	os.Remove(name)
	return true
}

// CleanName turns anything the user types into a safe macro name.
func CleanName(name string) string {
	name = strings.TrimSpace(name)
	name = strings.Map(func(r rune) rune {
		switch r {
		case '<', '>', ':', '"', '/', '\\', '|', '?', '*':
			return -1
		}
		if r < 32 {
			return -1
		}
		return r
	}, name)
	name = strings.Trim(name, ". ")
	name = strings.Join(strings.Fields(name), " ")
	if len(name) > 60 {
		name = strings.TrimSpace(name[:60])
	}
	if name == "" {
		name = "Untitled macro"
	}
	return name
}

func pathFor(dir, name string) string {
	return filepath.Join(dir, CleanName(name)+ext)
}

// List returns every stored macro, most recently updated first.
func List(dir string) ([]Meta, error) {
	entries, err := os.ReadDir(dir)
	if err != nil {
		if os.IsNotExist(err) {
			return nil, nil
		}
		return nil, err
	}

	out := make([]Meta, 0, len(entries))
	for _, entry := range entries {
		if entry.IsDir() || !strings.HasSuffix(entry.Name(), ext) {
			continue
		}
		macro, err := readFile(filepath.Join(dir, entry.Name()))
		if err != nil {
			continue // a broken file shouldn't hide the rest
		}
		name := macro.Name
		if name == "" {
			name = strings.TrimSuffix(entry.Name(), ext)
		}
		updated := macro.Updated
		if updated == "" {
			updated = macro.Created
		}
		if updated == "" {
			if info, err := entry.Info(); err == nil {
				updated = info.ModTime().UTC().Format(time.RFC3339)
			}
		}
		out = append(out, Meta{
			Name:       name,
			Steps:      len(macro.Events),
			DurationMs: Duration(macro.Events),
			Updated:    updated,
		})
	}

	sort.SliceStable(out, func(i, j int) bool {
		return out[i].Updated > out[j].Updated
	})
	return out, nil
}

func readFile(path string) (Macro, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return Macro{}, err
	}
	var macro Macro
	if err := json.Unmarshal(data, &macro); err != nil {
		return Macro{}, fmt.Errorf("%s: %w", filepath.Base(path), err)
	}
	return macro, nil
}

// Load reads one macro by name.
func Load(dir, name string) (Macro, error) {
	return readFile(pathFor(dir, name))
}

// Save writes one macro, keeping the original creation time when it exists.
func Save(dir, name string, macro Macro) error {
	name = CleanName(name)
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return err
	}
	if existing, err := readFile(pathFor(dir, name)); err == nil && existing.Created != "" {
		macro.Created = existing.Created
	}
	if macro.Created == "" {
		macro.Created = time.Now().UTC().Format(time.RFC3339)
	}
	macro.Updated = time.Now().UTC().Format(time.RFC3339)
	macro.Name = name
	macro.Count = len(macro.Events)

	data, err := json.MarshalIndent(macro, "", "  ")
	if err != nil {
		return err
	}
	return os.WriteFile(pathFor(dir, name), data, 0o644)
}

// Delete removes one macro. A missing file is not an error.
func Delete(dir, name string) error {
	err := os.Remove(pathFor(dir, name))
	if os.IsNotExist(err) {
		return nil
	}
	return err
}

// Rename moves a macro to a new name, refusing to overwrite another one.
func Rename(dir, from, to string) error {
	to = CleanName(to)
	if CleanName(from) == to {
		return nil
	}
	if _, err := os.Stat(pathFor(dir, to)); err == nil {
		return fmt.Errorf("%q already exists", to)
	}
	macro, err := Load(dir, from)
	if err != nil {
		return err
	}
	macro.Name = to
	if err := Save(dir, to, macro); err != nil {
		return err
	}
	return Delete(dir, from)
}

// NextName returns the first free "Macro N".
func NextName(dir string) string {
	taken := map[string]bool{}
	if list, err := List(dir); err == nil {
		for _, meta := range list {
			taken[meta.Name] = true
		}
	}
	for i := 1; i < 1000; i++ {
		name := fmt.Sprintf("Macro %d", i)
		if !taken[name] {
			return name
		}
	}
	return "Macro"
}

// Duration is the total waiting time a macro replays over.
func Duration(events []Event) int64 {
	var total int64
	for _, event := range events {
		total += event.Delay
	}
	return total
}

// ImportLegacy moves a single-macro macro.json into the library, once.
func ImportLegacy(dir, path, name string) (bool, error) {
	// Only import into an empty library, and never count the legacy file
	// itself when it happens to sit in the macro folder.
	if entries, err := os.ReadDir(dir); err == nil {
		for _, entry := range entries {
			if entry.IsDir() || !strings.HasSuffix(entry.Name(), ext) {
				continue
			}
			if filepath.Clean(filepath.Join(dir, entry.Name())) == filepath.Clean(path) {
				continue
			}
			return false, nil
		}
	}
	macro, err := readFile(path)
	if err != nil || len(macro.Events) == 0 {
		return false, nil
	}
	return true, Save(dir, name, macro)
}
