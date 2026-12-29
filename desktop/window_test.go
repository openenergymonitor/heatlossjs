package main

import (
	"encoding/json"
	"net/http"
	"path/filepath"
	"strings"
	"testing"
)

// Another heatlossjs command asks the running one for a window, see serveWindow
func TestWindowFromRunning(t *testing.T) {
	live := newLiveFiles()
	s := newServer(live)
	defer s.Close()
	// Absolute on every system, which "/tmp/house.json" is not on Windows
	file := filepath.Join(t.TempDir(), "house.json")
	ask := func(token, path string) (int, windowReply) {
		r, err := http.NewRequest("POST", s.URL+windowPath, strings.NewReader(path))
		if err != nil {
			t.Fatal(err)
		}
		r.Header.Set("X-Heatlossjs-Token", token)
		res, err := http.DefaultClient.Do(r)
		if err != nil {
			t.Fatal(err)
		}
		defer res.Body.Close()
		var reply windowReply
		if res.StatusCode == http.StatusOK {
			if err := json.NewDecoder(res.Body).Decode(&reply); err != nil {
				t.Fatal(err)
			}
		}
		return res.StatusCode, reply
	}

	if code, _ := ask("wrong", file); code != http.StatusForbidden {
		t.Errorf("without the token: %d", code)
	}
	if code, _ := ask(live.token, "house.json"); code != http.StatusBadRequest {
		t.Errorf("relative path: %d", code)
	}

	// Showing pages in a browser: the command opens one itself
	code, reply := ask(live.token, file)
	if code != http.StatusOK || reply.Shown || reply.ID == "" {
		t.Errorf("in a browser: %d %+v", code, reply)
	}

	var shown []string
	live.show = func(page string) bool { shown = append(shown, page); return true }
	_, reply = ask(live.token, file)
	if !reply.Shown || len(shown) != 1 || shown[0] != "/floorplan.html?file="+reply.ID {
		t.Errorf("with a window of its own: %+v, shown %v", reply, shown)
	}
	_, reply = ask(live.token, "")
	if !reply.Shown || reply.ID != "" || shown[len(shown)-1] != "/floorplan.html" {
		t.Errorf("no file: %+v, shown %v", reply, shown)
	}
}
