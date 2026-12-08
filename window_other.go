//go:build !windows

package main

const nativeWidget = false

// arrangeWidget does nothing outside Windows; the page offers Picture-in-Picture instead.
func arrangeWidget(dw, dh, cw, ch float64, pinned bool) {}
