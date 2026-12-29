//go:build wails

package main

import (
	"testing"

	"github.com/wailsapp/wails/v3/pkg/application"
)

func TestFromServer(t *testing.T) {
	base := "http://127.0.0.1:8419"
	for origin, want := range map[string]bool{
		"http://127.0.0.1:8419/floorplan.html?file=abc": true, // as Linux gives it, the whole address
		"http://127.0.0.1:8419":                         true,
		"http://127.0.0.1:8420/floorplan.html":          false,
		"https://example.com/floorplan.html":            false,
		"http://127.0.0.1:8419.example.com/":            false,
		"":                                              false,
	} {
		if got := fromServer(base, &application.OriginInfo{Origin: origin}); got != want {
			t.Errorf("%q: %v, want %v", origin, got, want)
		}
	}
	if fromServer(base, nil) {
		t.Error("no origin accepted")
	}
}
