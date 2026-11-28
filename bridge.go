package main

// The liquid-glass interface, served from inside the exe.
//
// ui/ is embedded in the binary, served on a loopback port, and opened in an
// Edge or Chrome "app" window — a frameless Chromium window with no tabs and no
// address bar. The interface's buttons post to /api/action, which queues the
// work for the window thread, so everything runs on the one thread the hooks
// and the window already use.

import (
	"embed"
	"fmt"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"sync/atomic"

	"mimic/internal/uiweb"
)

//go:embed ui
var uiEmbed embed.FS

// defaultStoreOrigin is the deployment that answers /api/store and
// /api/redeem. The loopback server forwards those two paths to it, so a buyer
// can pay from inside the app and land back unlocked. MIMIC_STORE overrides it.
const defaultStoreOrigin = "https://mimic-wqw0d3-preview.freebuff.site"

const wmBridge = 0x8002

func storeOrigin() string {
	if override := strings.TrimSpace(os.Getenv("MIMIC_STORE")); override != "" {
		return override
	}
	return defaultStoreOrigin
}

var (
	bridgeURL     string
	bridgePending atomic.Value // string: the action waiting for the window thread
	bridgeRepeat  atomic.Int32
)

// startGlassUI serves the interface once and opens its window.
func startGlassUI() {
	if bridgeURL != "" {
		openGlassWindow()
		return
	}
	assets, err := fs.Sub(uiEmbed, "ui")
	if err != nil {
		logf("ERROR: could not read the embedded interface: %v", err)
		return
	}
	url, err := uiweb.Start(assets, uiweb.Hooks{
		State:  bridgeState,
		List:   listMacros,
		Action: queueBridgeAction,
		Store:  storeOrigin(),
		Version: func() (any, error) {
			return checkForUpdate()
		},
		Update: applyUpdate,
	})
	if err != nil {
		logf("ERROR: could not start the interface server: %v", err)
		return
	}
	bridgeURL = url
	logf("Glass interface: %s", url)
	logf("License store: %s", storeOrigin())
	logf("Version: %s", version)
	openGlassWindow()
}

// queueBridgeAction runs on an HTTP goroutine: it only records the request and
// wakes the window thread, which owns every Win32 call.
func queueBridgeAction(action uiweb.Action) string {
	switch action.Do {
	case "record", "stop", "play", "clear", "new", "load", "save", "saveas", "open", "delete", "rename", "repeats":
	default:
		return "unknown action"
	}
	if (action.Do == "open" || action.Do == "delete" || action.Do == "rename") && strings.TrimSpace(action.Name) == "" {
		return "name the macro first"
	}
	if action.Do == "repeats" {
		value := action.Value
		if value < 1 {
			value = 1
		}
		if value > 999 {
			value = 999
		}
		bridgeRepeat.Store(int32(value))
	}
	bridgePending.Store(action)
	pPostMessageW.Call(hMain, wmBridge, 0, 0)
	return ""
}

// handleBridgeAction runs on the window thread.
func handleBridgeAction() {
	action, _ := bridgePending.Swap(uiweb.Action{}).(uiweb.Action)
	busy := recActive.Load() || playActive.Load()

	switch action.Do {
	case "record":
		toggleRecording()
	case "stop":
		if playActive.Load() {
			stopPlay.Store(true)
		} else if recActive.Load() {
			stopRecording()
		}
	case "play":
		if !busy {
			togglePlayback(true) // same two-second head start as the Play button
		}
	case "clear":
		if !busy {
			clearEvents()
			logf("Cleared.")
		}
	case "new":
		if !busy {
			newMacro()
		}
	case "save":
		if !busy {
			if strings.TrimSpace(action.Name) != "" {
				saveMacroAs(action.Name)
			} else {
				saveMacro()
			}
		}
	case "saveas":
		if !busy {
			saveMacroAs(action.Name)
		}
	case "open":
		if !busy {
			openMacro(action.Name)
		}
	case "delete":
		if !busy {
			deleteMacroByName(action.Name)
		}
	case "rename":
		if !busy {
			renameMacro(action.Name, action.To)
		}
	case "load":
		if !busy {
			loadMacro()
		}
	}

	if v := bridgeRepeat.Load(); v > 0 {
		setWindowText(hRepeatEdit, strconv.Itoa(int(v)))
		bridgeRepeat.Store(0)
	}
	refreshUI()
}

func bridgeState() uiweb.State {
	evs := snapshotEvents()

	out := uiweb.State{
		Recording: recActive.Load(),
		Playing:   playActive.Load(),
		Macro:     getCurrentMacro(),
		Steps:     len(evs),
		File:      macroFolder(),
		Version:   version,
		Events:    make([]uiweb.Event, 0, len(evs)),
	}
	if hRepeatEdit != 0 {
		if n, err := strconv.Atoi(strings.TrimSpace(getWindowText(hRepeatEdit))); err == nil {
			out.Repeats = n
		}
	}

	var total int64
	for _, ev := range evs {
		total += ev.Delay
	}
	out.DurationMs = total

	var at int64
	for i, ev := range evs {
		at += ev.Delay
		if i >= 250 { // the panel only ever shows the tail of a long macro
			break
		}
		out.Events = append(out.Events, uiweb.Event{
			Kind: ev.Kind,
			Text: describeEvent(ev),
			AtMs: at,
		})
	}
	return out
}

// describeEvent turns one recorded event into the line the panel shows.
func describeEvent(ev Event) string {
	switch ev.Kind {
	case kindKey:
		return keyName(ev.VK)
	case kindMove:
		return fmt.Sprintf("%d, %d", ev.X, ev.Y)
	case kindButton:
		names := []string{"Left click", "Right click", "Middle click"}
		if ev.Button >= 0 && ev.Button < len(names) {
			if ev.Down {
				return names[ev.Button] + " down"
			}
			return names[ev.Button] + " up"
		}
		return "Click"
	case kindWheel:
		return fmt.Sprintf("Wheel %+d", ev.Delta)
	}
	return ev.Kind
}

// keyName covers the keys a macro actually contains; anything else shows its
// virtual-key code so nothing is silently wrong.
func keyName(vk uint32) string {
	if vk >= 'A' && vk <= 'Z' {
		return string(rune(vk))
	}
	if vk >= '0' && vk <= '9' {
		return string(rune(vk))
	}
	if vk >= 0x70 && vk <= 0x87 { // F1..F24
		return fmt.Sprintf("F%d", vk-0x6F)
	}
	names := map[uint32]string{
		0x08: "Backspace", 0x09: "Tab", 0x0D: "Enter", 0x13: "Pause",
		0x14: "Caps Lock", 0x1B: "Escape", 0x20: "Space", 0x21: "Page Up",
		0x22: "Page Down", 0x23: "End", 0x24: "Home", 0x25: "Left",
		0x26: "Up", 0x27: "Right", 0x28: "Down", 0x2C: "Print Screen",
		0x2D: "Insert", 0x2E: "Delete", 0x5B: "Win", 0x5C: "Win",
		0x5D: "Menu", 0x90: "Num Lock", 0x91: "Scroll Lock",
		0xA0: "Shift", 0xA1: "Shift", 0xA2: "Ctrl", 0xA3: "Ctrl",
		0xA4: "Alt", 0xA5: "Alt", 0xBB: "+", 0xBC: ",", 0xBD: "-",
		0xBE: ".", 0xBF: "/", 0xC0: "`", 0xDB: "[", 0xDC: "\\",
		0xDD: "]", 0xDE: "'", 0xBA: ";",
	}
	if name, ok := names[vk]; ok {
		return name
	}
	return fmt.Sprintf("Key %d", vk)
}

// openGlassWindow shows the interface in a chromium app window, falling back to
// the default browser when neither Edge nor Chrome is installed.
func openGlassWindow() {
	if bridgeURL == "" {
		return
	}
	// ?shell=1 makes the panel fill the window instead of floating as a card.
	shell := bridgeURL + "?shell=1"
	for _, exe := range browserCandidates() {
		cmd := exec.Command(exe,
			"--app="+shell,
			"--window-size=960,820",
			"--window-position=180,80",
		)
		if err := cmd.Start(); err == nil {
			return
		}
	}
	if err := exec.Command("rundll32", "url.dll,FileProtocolHandler", shell).Start(); err != nil {
		logf("Could not open a browser: %v", err)
		logf("Open %s manually to use the glass interface.", bridgeURL)
	}
}

func browserCandidates() []string {
	var out []string
	seen := map[string]bool{}
	add := func(base string, parts ...string) {
		if base == "" {
			return
		}
		path := filepath.Join(append([]string{base}, parts...)...)
		if _, err := os.Stat(path); err == nil && !seen[path] {
			seen[path] = true
			out = append(out, path)
		}
	}
	programFiles := os.Getenv("ProgramFiles")
	programFilesX86 := os.Getenv("ProgramFiles(x86)")
	localAppData := os.Getenv("LOCALAPPDATA")

	add(programFilesX86, "Microsoft", "Edge", "Application", "msedge.exe")
	add(programFiles, "Microsoft", "Edge", "Application", "msedge.exe")
	add(localAppData, "Microsoft", "Edge", "Application", "msedge.exe")
	add(programFiles, "Google", "Chrome", "Application", "chrome.exe")
	add(programFilesX86, "Google", "Chrome", "Application", "chrome.exe")
	add(localAppData, "Google", "Chrome", "Application", "chrome.exe")
	return out
}
