package main

// Global low-level input recording and the shared event buffer.

import (
	"sync"
	"sync/atomic"
	"syscall"
	"unsafe"
)

const maxRecordedDelay = 5000 // ms; caps long idle gaps so playback stays usable

var (
	stateMu  sync.Mutex
	events   []Event
	lastTick uint32

	recActive  atomic.Bool
	playActive atomic.Bool
	stopPlay   atomic.Bool

	hookKB uintptr
	hookMS uintptr

	lastMoveX, lastMoveY int32
	moveValid            bool
)

var (
	cbKB = syscall.NewCallback(kbHook)
	cbMS = syscall.NewCallback(msHook)
)

func snapshotEvents() []Event {
	stateMu.Lock()
	defer stateMu.Unlock()
	out := make([]Event, len(events))
	copy(out, events)
	return out
}

func eventCount() int {
	stateMu.Lock()
	defer stateMu.Unlock()
	return len(events)
}

func setEvents(evs []Event) {
	stateMu.Lock()
	events = evs
	lastTick = 0
	stateMu.Unlock()
}

func clearEvents() {
	stateMu.Lock()
	events = nil
	lastTick = 0
	stateMu.Unlock()
}

// addEvent appends an event if recording is still on. Called from hook
// callbacks, which run on the UI thread.
func addEvent(e Event, tick uint32) {
	stateMu.Lock()
	if recActive.Load() {
		delay := int64(0)
		if lastTick != 0 {
			delay = int64(tick - lastTick)
			if delay < 0 {
				delay = 0
			}
			if delay > maxRecordedDelay {
				delay = maxRecordedDelay
			}
		}
		if lastTick == 0 && len(events) == 0 {
			delay = 0
		}
		e.Delay = delay
		events = append(events, e)
		lastTick = tick
	}
	stateMu.Unlock()
}

func startRecording() {
	if recActive.Load() {
		return
	}
	clearEvents()
	moveValid = false

	h, _, err := pSetWindowsHookExW.Call(WH_KEYBOARD_LL, cbKB, 0, 0)
	if h == 0 {
		logf("ERROR: could not install keyboard hook: %v", err)
		return
	}
	hookKB = h

	h2, _, err := pSetWindowsHookExW.Call(WH_MOUSE_LL, cbMS, 0, 0)
	if h2 == 0 {
		pUnhookWindowsHookEx.Call(hookKB)
		hookKB = 0
		logf("ERROR: could not install mouse hook: %v", err)
		return
	}
	hookMS = h2

	recActive.Store(true)
	logf("Recording... press F9 to stop.")
	refreshUI()
}

func stopRecording() {
	if !recActive.Load() {
		return
	}
	recActive.Store(false)
	if hookKB != 0 {
		pUnhookWindowsHookEx.Call(hookKB)
		hookKB = 0
	}
	if hookMS != 0 {
		pUnhookWindowsHookEx.Call(hookMS)
		hookMS = 0
	}
	logf("Recorded %d events.", eventCount())
	refreshUI()
}

func kbHook(nCode int32, wParam, lParam uintptr) uintptr {
	if nCode == HC_ACTION && recActive.Load() {
		ks := (*KBDLLHOOKSTRUCT)(unsafe.Pointer(lParam))
		// Skip injected input and our own hotkeys so they are not recorded.
		if ks.Flags&LLKHF_INJECTED == 0 && ks.VkCode != VK_F9 && ks.VkCode != VK_F10 {
			down := wParam == WM_KEYDOWN || wParam == WM_SYSKEYDOWN
			addEvent(Event{
				Kind: kindKey,
				Down: down,
				VK:   ks.VkCode,
				Ext:  ks.Flags&LLKHF_EXTENDED != 0,
			}, ks.Time)
		}
	}
	r, _, _ := pCallNextHookEx.Call(0, uintptr(nCode), wParam, lParam)
	return r
}

func msHook(nCode int32, wParam, lParam uintptr) uintptr {
	if nCode == HC_ACTION && recActive.Load() {
		ms := (*MSLLHOOKSTRUCT)(unsafe.Pointer(lParam))
		if ms.Flags&LLMHF_INJECTED == 0 {
			switch wParam {
			case WM_MOUSEMOVE:
				if !moveValid || ms.Pt.X != lastMoveX || ms.Pt.Y != lastMoveY {
					lastMoveX, lastMoveY = ms.Pt.X, ms.Pt.Y
					moveValid = true
					addEvent(Event{Kind: kindMove, X: ms.Pt.X, Y: ms.Pt.Y}, ms.Time)
				}
			case WM_LBUTTONDOWN:
				addEvent(Event{Kind: kindButton, Down: true, Button: 0}, ms.Time)
			case WM_LBUTTONUP:
				addEvent(Event{Kind: kindButton, Down: false, Button: 0}, ms.Time)
			case WM_RBUTTONDOWN:
				addEvent(Event{Kind: kindButton, Down: true, Button: 1}, ms.Time)
			case WM_RBUTTONUP:
				addEvent(Event{Kind: kindButton, Down: false, Button: 1}, ms.Time)
			case WM_MBUTTONDOWN:
				addEvent(Event{Kind: kindButton, Down: true, Button: 2}, ms.Time)
			case WM_MBUTTONUP:
				addEvent(Event{Kind: kindButton, Down: false, Button: 2}, ms.Time)
			case WM_MOUSEWHEEL:
				delta := int32(int16(uint16(ms.MouseData >> 16)))
				addEvent(Event{Kind: kindWheel, Delta: delta}, ms.Time)
			}
		}
	}
	r, _, _ := pCallNextHookEx.Call(0, uintptr(nCode), wParam, lParam)
	return r
}
