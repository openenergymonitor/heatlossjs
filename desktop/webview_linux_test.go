//go:build wails && linux

package main

import "testing"

// Without a screen it uses a browser, instead of Wails stopping the program
func TestWebviewMissingWithoutScreen(t *testing.T) {
	t.Setenv("WAYLAND_DISPLAY", "")
	t.Setenv("DISPLAY", "")
	if webviewMissing() == nil {
		t.Error("no screen, but the window counted as possible")
	}
}
