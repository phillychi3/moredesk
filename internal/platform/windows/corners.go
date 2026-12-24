package windows

import (
	"unsafe"

	"golang.org/x/sys/windows"
)

const cornerDoNotRound = 1

func SquareCorners(hwnd uintptr) {
	pref := uint32(cornerDoNotRound)
	_ = windows.DwmSetWindowAttribute(windows.HWND(hwnd), windows.DWMWA_WINDOW_CORNER_PREFERENCE, unsafe.Pointer(&pref), uint32(unsafe.Sizeof(pref)))
}
