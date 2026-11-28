package main

// The Win32 window, its controls and the message loop.

import (
	"fmt"
	"runtime"
	"strings"
	"syscall"
	"time"
	"unsafe"
)

const (
	idRecord = 101
	idPlay   = 103
	idSave   = 104
	idLoad   = 105
	idClear  = 106
	idGlass  = 108
	idRepeat = 110
	idLog    = 111

	timerRefresh = 1
	hotkeyF9     = 1
	hotkeyF10    = 2

	wmPlayDone = 0x8001 // custom: playback goroutine finished
)

var (
	classNamePtr = mustPtr("MimicWnd")
	windowTitle  = mustPtr("Mimic")

	hInstance uintptr
	guiFont   uintptr

	hRecordBtn  uintptr
	hPlayBtn    uintptr
	hSaveBtn    uintptr
	hLoadBtn    uintptr
	hClearBtn   uintptr
	hRepeatEdit uintptr
	hLogEdit    uintptr
)

func initMainWindow() error {
	hInstance, _, _ = pGetModuleHandleW.Call(0)
	hCursor, _, _ := pLoadCursorW.Call(0, 32512) // IDC_ARROW
	guiFont, _, _ = pGetStockObject.Call(DEFAULT_GUI_FONT)

	// icon embedded by rsrc.syso (see build.sh); fall back to the stock one
	var hIcon uintptr
	for id := uintptr(1); id <= 3 && hIcon == 0; id++ {
		if h, _, _ := pLoadIconW.Call(hInstance, id); h != 0 {
			hIcon = h
		}
	}
	if hIcon == 0 {
		hIcon, _, _ = pLoadIconW.Call(0, 32512) // IDI_APPLICATION
	}

	wc := WNDCLASSEXW{
		Style:         CS_HREDRAW | CS_VREDRAW,
		LpfnWndProc:   syscall.NewCallback(wndProc),
		HInstance:     hInstance,
		HIcon:         hIcon,
		HIconSm:       hIcon,
		HCursor:       hCursor,
		HbrBackground: 16, // COLOR_BTNFACE + 1
		LpszClassName: classNamePtr,
	}
	wc.CbSize = uint32(unsafe.Sizeof(wc))

	if r, _, err := pRegisterClassExW.Call(uintptr(unsafe.Pointer(&wc))); r == 0 {
		return fmt.Errorf("RegisterClassExW failed: %v", err)
	}

	hwnd, _, err := pCreateWindowExW.Call(
		0,
		uintptr(unsafe.Pointer(classNamePtr)),
		uintptr(unsafe.Pointer(windowTitle)),
		WS_OVERLAPPED|WS_CAPTION|WS_SYSMENU|WS_MINIMIZEBOX,
		240, 160, 940, 600,
		0, 0, hInstance, 0,
	)
	if hwnd == 0 {
		return fmt.Errorf("CreateWindowExW failed: %v", err)
	}

	hMain = hwnd
	pShowWindow.Call(hwnd, SW_SHOW)
	pUpdateWindow.Call(hwnd)
	return nil
}

func newControl(class, text string, style uintptr, x, y, width, height int32, parent uintptr, id int) uintptr {
	cls := mustPtr(class)
	txt := mustPtr(text)
	hwnd, _, _ := pCreateWindowExW.Call(
		0,
		uintptr(unsafe.Pointer(cls)),
		uintptr(unsafe.Pointer(txt)),
		style|WS_CHILD|WS_VISIBLE,
		uintptr(x), uintptr(y), uintptr(width), uintptr(height),
		parent, uintptr(id), hInstance, 0,
	)
	runtime.KeepAlive(cls)
	runtime.KeepAlive(txt)
	if hwnd != 0 && guiFont != 0 {
		pSendMessageW.Call(hwnd, WM_SETFONT, guiFont, 1)
	}
	return hwnd
}

func createControls(hwnd uintptr) {
	hRecordBtn = newControl("BUTTON", "Record (F9)", BS_PUSHBUTTON|WS_TABSTOP, 12, 12, 150, 32, hwnd, idRecord)
	hPlayBtn = newControl("BUTTON", "Play (F10)", BS_PUSHBUTTON|WS_TABSTOP, 174, 12, 130, 32, hwnd, idPlay)
	hSaveBtn = newControl("BUTTON", "Save", BS_PUSHBUTTON|WS_TABSTOP, 316, 12, 90, 32, hwnd, idSave)
	hLoadBtn = newControl("BUTTON", "Load", BS_PUSHBUTTON|WS_TABSTOP, 414, 12, 90, 32, hwnd, idLoad)
	hClearBtn = newControl("BUTTON", "Clear", BS_PUSHBUTTON|WS_TABSTOP, 512, 12, 90, 32, hwnd, idClear)
	newControl("BUTTON", "Glass UI", BS_PUSHBUTTON|WS_TABSTOP, 748, 12, 152, 32, hwnd, idGlass)

	newControl("STATIC", "Repeat:", 0, 616, 20, 64, 20, hwnd, 0)
	hRepeatEdit = newControl("EDIT", "1", WS_BORDER|ES_NUMBER, 682, 14, 54, 26, hwnd, idRepeat)

	hLogEdit = newControl("EDIT", "",
		WS_BORDER|WS_VSCROLL|ES_MULTILINE|ES_READONLY|ES_AUTOVSCROLL,
		12, 56, 864, 480, hwnd, idLog)

	if r, _, err := pRegisterHotKey.Call(hwnd, hotkeyF9, MOD_NOREPEAT, VK_F9); r == 0 {
		logf("WARNING: could not register the F9 hotkey (%v) - use the Record button instead.", err)
	}
	if r, _, err := pRegisterHotKey.Call(hwnd, hotkeyF10, MOD_NOREPEAT, VK_F10); r == 0 {
		logf("WARNING: could not register the F10 hotkey (%v) - use the Play button instead.", err)
	}
	pSetTimer.Call(hwnd, timerRefresh, 200, 0)
}

func wndProc(hwnd, msg, wparam, lparam uintptr) uintptr {
	switch msg {
	case WM_CREATE:
		createControls(hwnd)
		return 0
	case WM_COMMAND:
		if hiWord(lparam) == 0 { // BN_CLICKED and similar notifications
			onCommand(loWord(wparam))
		}
		return 0
	case WM_HOTKEY:
		switch wparam {
		case hotkeyF9:
			toggleRecording()
		case hotkeyF10:
			togglePlayback(false)
		}
		return 0
	case WM_TIMER:
		if wparam == timerRefresh {
			refreshUI()
		}
		return 0
	case wmPlayDone:
		onPlayFinished(int(wparam))
		return 0
	case wmBridge:
		handleBridgeAction()
		return 0
	case WM_CLOSE:
		stopRecording()
		stopPlay.Store(true)
		pKillTimer.Call(hwnd, timerRefresh)
		pDestroyWindow.Call(hwnd)
		return 0
	case WM_DESTROY:
		pPostQuitMessage.Call(0)
		return 0
	}
	r, _, _ := pDefWindowProcW.Call(hwnd, msg, wparam, lparam)
	return r
}

func onCommand(id uint16) {
	switch id {
	case idRecord:
		toggleRecording()
	case idPlay:
		togglePlayback(true)
	case idSave:
		if !recActive.Load() && !playActive.Load() {
			saveMacro()
		}
	case idLoad:
		if !recActive.Load() && !playActive.Load() {
			loadMacro()
			refreshUI()
		}
	case idClear:
		if !recActive.Load() && !playActive.Load() {
			clearEvents()
			logf("Cleared.")
			refreshUI()
		}
	case idGlass:
		startGlassUI()
	}
}

func toggleRecording() {
	if playActive.Load() {
		return
	}
	if recActive.Load() {
		stopRecording()
	} else {
		startRecording()
	}
}

func togglePlayback(fromButton bool) {
	if recActive.Load() {
		stopRecording()
		return
	}
	if playActive.Load() {
		stopPlay.Store(true)
		return
	}
	startPlayback(fromButton)
}

func onPlayFinished(completed int) {
	playActive.Store(false)
	stopPlay.Store(false)
	if completed == 0 {
		logf("Playback stopped.")
	} else {
		logf("Playback finished.")
	}
	refreshUI()
}

// refreshUI syncs button text and enabled state with the current mode.
func refreshUI() {
	if hRecordBtn == 0 {
		return
	}
	rec := recActive.Load()
	play := playActive.Load()

	if rec {
		setWindowText(hRecordBtn, "Stop (F9)")
	} else {
		setWindowText(hRecordBtn, "Record (F9)")
	}
	if play {
		setWindowText(hPlayBtn, "Stop playing")
	} else {
		setWindowText(hPlayBtn, "Play (F10)")
	}

	enable(hRecordBtn, !play)
	enable(hPlayBtn, !rec)
	idle := !rec && !play
	enable(hSaveBtn, idle)
	enable(hLoadBtn, idle)
	enable(hClearBtn, idle)

	state := "Ready"
	switch {
	case rec:
		state = "RECORDING"
	case play:
		state = "PLAYING"
	}
	title := fmt.Sprintf("Mimic  -  %s  -  %s", state, macroSummary(eventCount()))
	pSetWindowTextW.Call(hMain, uintptr(unsafe.Pointer(mustPtr(title))))
}

func enable(h uintptr, on bool) {
	v := uintptr(0)
	if on {
		v = 1
	}
	pEnableWindow.Call(h, v)
}

func setWindowText(h uintptr, s string) {
	pSetWindowTextW.Call(h, uintptr(unsafe.Pointer(mustPtr(s))))
}

func getWindowText(h uintptr) string {
	buf := make([]uint16, 512)
	pGetWindowTextW.Call(h, uintptr(unsafe.Pointer(&buf[0])), uintptr(len(buf)))
	return syscall.UTF16ToString(buf)
}

var logLines []string

func appendLog(line string) {
	if hLogEdit == 0 {
		return
	}
	logLines = append(logLines, line)
	if len(logLines) > 500 {
		logLines = logLines[len(logLines)-500:]
	}
	setWindowText(hLogEdit, strings.Join(logLines, "\r\n"))
	pSendMessageW.Call(hLogEdit, EM_SETSEL, ^uintptr(0), ^uintptr(0))
	pSendMessageW.Call(hLogEdit, EM_SCROLLCARET, 0, 0)
}

func logf(format string, args ...any) {
	appendLog(fmt.Sprintf("[%s] ", time.Now().Format("15:04:05")) + fmt.Sprintf(format, args...))
}

func runMessageLoop() {
	var msg MSG
	for {
		r, _, _ := pGetMessageW.Call(uintptr(unsafe.Pointer(&msg)), 0, 0, 0)
		if int32(r) <= 0 {
			return
		}
		pTranslateMessage.Call(uintptr(unsafe.Pointer(&msg)))
		pDispatchMessageW.Call(uintptr(unsafe.Pointer(&msg)))
	}
}
