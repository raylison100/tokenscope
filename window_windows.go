package main

import (
	"syscall"
	"unsafe"
)

var (
	user32           = syscall.NewLazyDLL("user32.dll")
	procEnumWindows  = user32.NewProc("EnumWindows")
	procGetText      = user32.NewProc("GetWindowTextW")
	procGetClassName = user32.NewProc("GetClassNameW")
	procIsVisible    = user32.NewProc("IsWindowVisible")
	procGetRect      = user32.NewProc("GetWindowRect")
	procSetPos       = user32.NewProc("SetWindowPos")
)

const nativeWidget = true

type rect struct{ left, top, right, bottom int32 }

// widgetWindows returns the browser windows that show only the widget page.
func widgetWindows() []uintptr {
	var found []uintptr
	cb := syscall.NewCallback(func(h uintptr, _ uintptr) uintptr {
		if v, _, _ := procIsVisible.Call(h); v == 0 {
			return 1
		}
		buf := make([]uint16, 64)
		procGetText.Call(h, uintptr(unsafe.Pointer(&buf[0])), 64)
		if syscall.UTF16ToString(buf) != "tokenscope" {
			return 1
		}
		cls := make([]uint16, 64)
		procGetClassName.Call(h, uintptr(unsafe.Pointer(&cls[0])), 64)
		if syscall.UTF16ToString(cls) == "Chrome_WidgetWin_1" {
			found = append(found, h)
		}
		return 1
	})
	procEnumWindows.Call(cb, 0)
	return found
}

// arrangeWidget sizes the widget windows to the given outer size in physical pixels and keeps them above other windows when pinned.
func arrangeWidget(width, height int, pinned bool) {
	const (
		swpNoMove     = 0x0002
		swpNoSize     = 0x0001
		swpNoActivate = 0x0010
	)
	after := ^uintptr(1)
	if pinned {
		after = ^uintptr(0)
	}
	for _, h := range widgetWindows() {
		flags := uintptr(swpNoMove | swpNoActivate)
		var r rect
		procGetRect.Call(h, uintptr(unsafe.Pointer(&r)))
		w, ht := int(r.right-r.left), int(r.bottom-r.top)
		if width <= 0 || height <= 0 || (abs(w-width) <= 2 && abs(ht-height) <= 2) {
			flags |= swpNoSize
			width, height = w, ht
		}
		procSetPos.Call(h, after, 0, 0, uintptr(width), uintptr(height), flags)
	}
}

func abs(v int) int {
	if v < 0 {
		return -v
	}
	return v
}
