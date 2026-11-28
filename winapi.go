package main

// Minimal Win32 bindings (pure stdlib syscall, no cgo) so the whole program
// cross-compiles to a single self-contained .exe.

import (
	"syscall"
	"unsafe"
)

var (
	user32   = syscall.NewLazyDLL("user32.dll")
	kernel32 = syscall.NewLazyDLL("kernel32.dll")
	gdi32    = syscall.NewLazyDLL("gdi32.dll")
)

var (
	pSetProcessDPIAware  = user32.NewProc("SetProcessDPIAware")
	pRegisterClassExW    = user32.NewProc("RegisterClassExW")
	pCreateWindowExW     = user32.NewProc("CreateWindowExW")
	pDefWindowProcW      = user32.NewProc("DefWindowProcW")
	pDestroyWindow       = user32.NewProc("DestroyWindow")
	pGetMessageW         = user32.NewProc("GetMessageW")
	pTranslateMessage    = user32.NewProc("TranslateMessage")
	pDispatchMessageW    = user32.NewProc("DispatchMessageW")
	pPostQuitMessage     = user32.NewProc("PostQuitMessage")
	pPostMessageW        = user32.NewProc("PostMessageW")
	pSendMessageW        = user32.NewProc("SendMessageW")
	pSetWindowTextW      = user32.NewProc("SetWindowTextW")
	pGetWindowTextW      = user32.NewProc("GetWindowTextW")
	pRegisterHotKey      = user32.NewProc("RegisterHotKey")
	pSetWindowsHookExW   = user32.NewProc("SetWindowsHookExW")
	pCallNextHookEx      = user32.NewProc("CallNextHookEx")
	pUnhookWindowsHookEx = user32.NewProc("UnhookWindowsHookEx")
	pSendInput           = user32.NewProc("SendInput")
	pMessageBoxW         = user32.NewProc("MessageBoxW")
	pShowWindow          = user32.NewProc("ShowWindow")
	pUpdateWindow        = user32.NewProc("UpdateWindow")
	pEnableWindow        = user32.NewProc("EnableWindow")
	pGetSystemMetrics    = user32.NewProc("GetSystemMetrics")
	pLoadCursorW         = user32.NewProc("LoadCursorW")
	pLoadIconW           = user32.NewProc("LoadIconW")
	pSetTimer            = user32.NewProc("SetTimer")
	pKillTimer           = user32.NewProc("KillTimer")
)

var pGetModuleHandleW = kernel32.NewProc("GetModuleHandleW")
var pGetStockObject = gdi32.NewProc("GetStockObject")

const (
	// window styles
	WS_OVERLAPPED    = 0x00000000
	WS_CAPTION       = 0x00C00000
	WS_SYSMENU       = 0x00080000
	WS_MINIMIZEBOX   = 0x00020000
	WS_CHILD         = 0x40000000
	WS_VISIBLE       = 0x10000000
	WS_BORDER        = 0x00800000
	WS_VSCROLL       = 0x00200000
	WS_TABSTOP       = 0x00010000
	BS_PUSHBUTTON    = 0x00000000
	ES_MULTILINE     = 0x0004
	ES_AUTOVSCROLL   = 0x0040
	ES_READONLY      = 0x0800
	ES_NUMBER        = 0x2000
	CS_HREDRAW       = 0x0002
	CS_VREDRAW       = 0x0001
	SW_SHOW          = 5
	DEFAULT_GUI_FONT = 17

	// messages
	WM_CREATE      = 0x0001
	WM_DESTROY     = 0x0002
	WM_CLOSE       = 0x0010
	WM_SETFONT     = 0x0030
	WM_COMMAND     = 0x0111
	WM_TIMER       = 0x0113
	WM_HOTKEY      = 0x0312
	WM_KEYDOWN     = 0x0100
	WM_KEYUP       = 0x0101
	WM_SYSKEYDOWN  = 0x0104
	WM_SYSKEYUP    = 0x0105
	WM_MOUSEMOVE   = 0x0200
	WM_LBUTTONDOWN = 0x0201
	WM_LBUTTONUP   = 0x0202
	WM_RBUTTONDOWN = 0x0204
	WM_RBUTTONUP   = 0x0205
	WM_MBUTTONDOWN = 0x0207
	WM_MBUTTONUP   = 0x0208
	WM_MOUSEWHEEL  = 0x020A

	// edit control messages
	EM_SETSEL      = 0x00B1
	EM_REPLACESEL  = 0x00C2
	EM_SCROLLCARET = 0x00B7

	// hooks
	WH_KEYBOARD_LL = 13
	WH_MOUSE_LL    = 14
	HC_ACTION      = 0
	LLKHF_EXTENDED = 0x01
	LLKHF_INJECTED = 0x10
	LLMHF_INJECTED = 0x01

	// hotkeys / keys
	VK_F9        = 0x78
	VK_F10       = 0x79
	MOD_NOREPEAT = 0x4000

	// SendInput
	INPUT_MOUSE             = 0
	INPUT_KEYBOARD          = 1
	MOUSEEVENTF_MOVE        = 0x0001
	MOUSEEVENTF_LEFTDOWN    = 0x0002
	MOUSEEVENTF_LEFTUP      = 0x0004
	MOUSEEVENTF_RIGHTDOWN   = 0x0008
	MOUSEEVENTF_RIGHTUP     = 0x0010
	MOUSEEVENTF_MIDDLEDOWN  = 0x0020
	MOUSEEVENTF_MIDDLEUP    = 0x0040
	MOUSEEVENTF_WHEEL       = 0x0800
	MOUSEEVENTF_ABSOLUTE    = 0x8000
	MOUSEEVENTF_VIRTUALDESK = 0x4000
	KEYEVENTF_EXTENDEDKEY   = 0x0001
	KEYEVENTF_KEYUP         = 0x0002

	// virtual screen metrics (multi-monitor aware)
	SM_XVIRTUALSCREEN  = 76
	SM_YVIRTUALSCREEN  = 77
	SM_CXVIRTUALSCREEN = 78
	SM_CYVIRTUALSCREEN = 79

	MB_OKICON = 0x00000040
)

type POINT struct {
	X int32
	Y int32
}

type WNDCLASSEXW struct {
	CbSize        uint32
	Style         uint32
	LpfnWndProc   uintptr
	CbClsExtra    int32
	CbWndExtra    int32
	HInstance     uintptr
	HIcon         uintptr
	HCursor       uintptr
	HbrBackground uintptr
	LpszMenuName  *uint16
	LpszClassName *uint16
	HIconSm       uintptr
}

type MSG struct {
	Hwnd    uintptr
	Message uint32
	Pad1    uint32
	WParam  uintptr
	LParam  uintptr
	Time    uint32
	Pt      POINT
	Pad2    uint32
}

type KBDLLHOOKSTRUCT struct {
	VkCode      uint32
	ScanCode    uint32
	Flags       uint32
	Time        uint32
	DwExtraInfo uintptr
}

type MSLLHOOKSTRUCT struct {
	Pt          POINT
	MouseData   uint32
	Flags       uint32
	Time        uint32
	Pad         uint32
	DwExtraInfo uintptr
}

// INPUT is a tagged union: 4-byte type, 4 bytes padding, then a 32-byte union.
// The payload is written through the Data field via an unsafe cast.
type INPUT struct {
	Type uint32
	Pad  uint32
	Data [4]uintptr
}

type MOUSEINPUT struct {
	Dx        int32
	Dy        int32
	MouseData uint32
	Flags     uint32
	Time      uint32
	Pad       uint32
	ExtraInfo uintptr
}

type KEYBDINPUT struct {
	Vk        uint16
	Scan      uint16
	Flags     uint32
	Time      uint32
	Pad       uint32
	ExtraInfo uintptr
}

func mustPtr(s string) *uint16 {
	p, err := syscall.UTF16PtrFromString(s)
	if err != nil {
		panic(err)
	}
	return p
}

func utf16(s string) []uint16 {
	u, err := syscall.UTF16FromString(s)
	if err != nil {
		return []uint16{0}
	}
	return u
}

func loWord(v uintptr) uint16 { return uint16(v & 0xFFFF) }
func hiWord(v uintptr) uint16 { return uint16((v >> 16) & 0xFFFF) }

func getSysMetric(idx int32) int32 {
	r, _, _ := pGetSystemMetrics.Call(uintptr(idx))
	return int32(r)
}

func messageBox(text string) {
	pMessageBoxW.Call(0,
		uintptr(unsafe.Pointer(mustPtr(text))),
		uintptr(unsafe.Pointer(mustPtr("Mimic"))),
		MB_OKICON)
}
