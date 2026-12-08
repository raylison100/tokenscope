package main

import (
	"runtime"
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
	procSetThreadDpi = user32.NewProc("SetThreadDpiAwarenessContext")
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

// arrangeWidget resizes the widget windows from the current outer size the page sees (cw, ch) to the one it wants (dw, dh), in CSS pixels, and keeps them above other windows when pinned.
func arrangeWidget(dw, dh, cw, ch float64, pinned bool) {
	const (
		swpNoMove     = 0x0002
		swpNoSize     = 0x0001
		swpNoActivate = 0x0010
	)
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	if procSetThreadDpi.Find() == nil {
		old, _, _ := procSetThreadDpi.Call(^uintptr(3))
		defer procSetThreadDpi.Call(old)
	}
	after := ^uintptr(1)
	if pinned {
		after = ^uintptr(0)
	}
	for _, h := range widgetWindows() {
		flags := uintptr(swpNoMove | swpNoActivate)
		var r rect
		procGetRect.Call(h, uintptr(unsafe.Pointer(&r)))
		w, ht := int(r.right-r.left), int(r.bottom-r.top)
		width, height := w, ht
		if dw > 0 && dh > 0 && cw > 0 && ch > 0 {
			width = int(dw*float64(w)/cw + 0.5)
			height = int(dh*float64(ht)/ch + 0.5)
		}
		if abs(w-width) <= 2 && abs(ht-height) <= 2 {
			flags |= swpNoSize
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
