//go:build wails && linux

package main

import (
	"errors"
	"os"

	"github.com/ebitengine/purego"
)

// Whether this computer can show the window, see window_wails.go. Wails loads GTK 4 and
// WebKitGTK 6.0 when it starts and stops the program if they are not there, so they are
// looked for first, to use a browser instead.
func webviewMissing() error {
	if os.Getenv("WAYLAND_DISPLAY") == "" && os.Getenv("DISPLAY") == "" {
		return errors.New("there is no screen to show it on")
	}
	for _, lib := range []string{"libgtk-4.so.1", "libwebkitgtk-6.0.so.4"} {
		h, err := purego.Dlopen(lib, purego.RTLD_LAZY|purego.RTLD_GLOBAL)
		if err != nil {
			return errors.New("it needs GTK 4 and WebKitGTK 6.0, on Debian and Ubuntu: sudo apt install libwebkitgtk-6.0-4")
		}
		purego.Dlclose(h)
	}
	return nil
}
