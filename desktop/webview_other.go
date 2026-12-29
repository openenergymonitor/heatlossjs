//go:build wails && !linux

package main

// macOS has WebKit, and Windows 10 and 11 have WebView2, see window_wails.go
func webviewMissing() error { return nil }
