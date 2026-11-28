package main

// Playback through SendInput.

import (
	"strconv"
	"strings"
	"time"
	"unsafe"
)

// startPlayback replays the buffer. When started from the button, a short head
// start is given so the user can click the window that should receive the input
// (the button click leaves keyboard focus on Macro Maker).
func startPlayback(fromButton bool) {
	if playActive.Load() {
		return
	}
	evs := snapshotEvents()
	if len(evs) == 0 {
		logf("Nothing to play - record or load a macro first.")
		return
	}
	repeats := readRepeatCount()

	stopPlay.Store(false)
	playActive.Store(true)
	refreshUI()
	if fromButton {
		logf("Playing %d events x%d in 2 seconds - switch to the target window now.", len(evs), repeats)
	} else {
		logf("Playing %d events x%d ...", len(evs), repeats)
	}

	go func() {
		if fromButton && !sleepUnlessStopped(2*time.Second) {
			pPostMessageW.Call(hMain, wmPlayDone, 0, 0)
			return
		}
		completed := 0
		for i := 0; i < repeats; i++ {
			if !playOnce(evs) {
				break
			}
			completed++
		}
		pPostMessageW.Call(hMain, wmPlayDone, uintptr(completed), 0)
	}()
}

func readRepeatCount() int {
	text := strings.TrimSpace(getWindowText(hRepeatEdit))
	n, err := strconv.Atoi(text)
	if err != nil || n < 1 {
		n = 1
	}
	if n > 999 {
		n = 999
	}
	return n
}

// sleepUnlessStopped waits in small slices so a stop request is honoured fast.
func sleepUnlessStopped(d time.Duration) bool {
	for d > 0 {
		if stopPlay.Load() {
			return false
		}
		step := 20 * time.Millisecond
		if d < step {
			step = d
		}
		time.Sleep(step)
		d -= step
	}
	return !stopPlay.Load()
}

// playOnce replays the events once. It returns false if playback was cancelled.
func playOnce(evs []Event) bool {
	for _, e := range evs {
		if e.Delay > 0 && !sleepUnlessStopped(time.Duration(e.Delay)*time.Millisecond) {
			return false
		}
		if stopPlay.Load() {
			return false
		}
		switch e.Kind {
		case kindKey:
			sendKey(e.VK, e.Ext, e.Down)
		case kindMove:
			sendMouseMove(e.X, e.Y)
		case kindButton:
			sendButton(e.Button, e.Down)
		case kindWheel:
			sendWheel(e.Delta)
		}
	}
	return true
}

func sendKey(vk uint32, extended, down bool) {
	var in INPUT
	in.Type = INPUT_KEYBOARD
	kb := (*KEYBDINPUT)(unsafe.Pointer(&in.Data[0]))
	kb.Vk = uint16(vk)
	if extended {
		kb.Flags |= KEYEVENTF_EXTENDEDKEY
	}
	if !down {
		kb.Flags |= KEYEVENTF_KEYUP
	}
	pSendInput.Call(1, uintptr(unsafe.Pointer(&in)), unsafe.Sizeof(in))
}

func mouseFlags(button int, down bool) uint32 {
	switch button {
	case 1:
		if down {
			return MOUSEEVENTF_RIGHTDOWN
		}
		return MOUSEEVENTF_RIGHTUP
	case 2:
		if down {
			return MOUSEEVENTF_MIDDLEDOWN
		}
		return MOUSEEVENTF_MIDDLEUP
	default:
		if down {
			return MOUSEEVENTF_LEFTDOWN
		}
		return MOUSEEVENTF_LEFTUP
	}
}

func sendButton(button int, down bool) {
	var in INPUT
	in.Type = INPUT_MOUSE
	mi := (*MOUSEINPUT)(unsafe.Pointer(&in.Data[0]))
	mi.Flags = mouseFlags(button, down)
	pSendInput.Call(1, uintptr(unsafe.Pointer(&in)), unsafe.Sizeof(in))
}

func sendWheel(delta int32) {
	if delta == 0 {
		delta = 120
	}
	var in INPUT
	in.Type = INPUT_MOUSE
	mi := (*MOUSEINPUT)(unsafe.Pointer(&in.Data[0]))
	mi.MouseData = uint32(delta)
	mi.Flags = MOUSEEVENTF_WHEEL
	pSendInput.Call(1, uintptr(unsafe.Pointer(&in)), unsafe.Sizeof(in))
}

// sendMouseMove maps an absolute screen position onto the whole virtual desktop
// (multi-monitor aware) so playback lands where the event was recorded.
func sendMouseMove(x, y int32) {
	vx := getSysMetric(SM_XVIRTUALSCREEN)
	vy := getSysMetric(SM_YVIRTUALSCREEN)
	vw := getSysMetric(SM_CXVIRTUALSCREEN)
	vh := getSysMetric(SM_CYVIRTUALSCREEN)
	if vw < 2 {
		vw = 2
	}
	if vh < 2 {
		vh = 2
	}
	ax := (x - vx) * 65535 / (vw - 1)
	ay := (y - vy) * 65535 / (vh - 1)

	var in INPUT
	in.Type = INPUT_MOUSE
	mi := (*MOUSEINPUT)(unsafe.Pointer(&in.Data[0]))
	mi.Dx = ax
	mi.Dy = ay
	mi.Flags = MOUSEEVENTF_MOVE | MOUSEEVENTF_ABSOLUTE | MOUSEEVENTF_VIRTUALDESK
	pSendInput.Call(1, uintptr(unsafe.Pointer(&in)), unsafe.Sizeof(in))
}
