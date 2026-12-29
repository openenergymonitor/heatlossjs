package main

import (
	"crypto/rand"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"time"
)

const filePath = "/desktop-file"
const openPath = "/desktop-open"
const windowPath = "/desktop-window"
const dialogPath = "/desktop-dialog"
const maxFileSize = 50 << 20

// The files that windows are open on, see floorplan/live_file.js. A window knows its file by a
// random id, so other pages and programs can't reach one by guessing.
type liveFiles struct {
	mu    sync.Mutex
	byID  map[string]string // id: path
	token string            // of the user who started heatlossjs, to open more files
	// Opens a window of this program's own on a page, false if it can't: nil, or false, where
	// this program shows its pages in a browser
	show func(page string) bool
	// Asks for a file to open, or (save) where to save one, suggesting name. "" if the user
	// cancelled. nil where this program has no dialogs, and the pages upload and download instead.
	dialog func(save bool, name string) (string, error)
}

func newID() string {
	b := make([]byte, 16)
	if _, err := rand.Read(b); err != nil {
		panic(err)
	}
	return hex.EncodeToString(b)
}

func newLiveFiles() *liveFiles {
	return &liveFiles{byID: map[string]string{}, token: newID()}
}

func (l *liveFiles) add(path string) string {
	l.mu.Lock()
	defer l.mu.Unlock()
	for id, p := range l.byID {
		if p == path {
			return id
		}
	}
	id := newID()
	l.byID[id] = path
	return id
}

type fileReply struct {
	ID      string `json:"id,omitempty"`
	Name    string `json:"name,omitempty"`
	Version string `json:"version,omitempty"`
	Text    string `json:"text,omitempty"`
	Error   string `json:"error,omitempty"`
}

func reply(w http.ResponseWriter, status int, r fileReply) {
	w.Header().Set("Content-Type", "application/json")
	w.Header().Set("Cache-Control", "no-store")
	w.WriteHeader(status)
	json.NewEncoder(w).Encode(r)
}

func hash(data []byte) string {
	sum := sha256.Sum256(data)
	return hex.EncodeToString(sum[:])
}

// GET: the file, without its text if the window already has that version
// PUT: saves it, unless it is no longer the version that the window's changes were made to
func (l *liveFiles) serveFile(w http.ResponseWriter, r *http.Request) {
	l.mu.Lock()
	defer l.mu.Unlock()
	path, ok := l.byID[r.URL.Query().Get("id")]
	if !ok {
		reply(w, http.StatusNotFound, fileReply{Error: "This file is not open"})
		return
	}
	known := r.URL.Query().Get("known")
	data, err := os.ReadFile(path)
	if err != nil {
		reply(w, http.StatusInternalServerError, fileReply{Error: "Could not read the file: " + err.Error()})
		return
	}
	current := fileReply{Name: filepath.Base(path), Version: hash(data)}
	if current.Version != known {
		current.Text = string(data)
	}

	switch r.Method {
	case http.MethodGet:
		reply(w, http.StatusOK, current)
	case http.MethodPut:
		if current.Version != known {
			reply(w, http.StatusConflict, current)
			return
		}
		text, err := io.ReadAll(http.MaxBytesReader(w, r.Body, maxFileSize))
		if err == nil && !json.Valid(text) {
			err = errors.New("not valid JSON")
		}
		if err == nil {
			err = replaceFile(path, text)
		}
		if err != nil {
			reply(w, http.StatusInternalServerError, fileReply{Error: err.Error()})
			return
		}
		reply(w, http.StatusOK, fileReply{Name: current.Name, Version: hash(text)})
	default:
		reply(w, http.StatusMethodNotAllowed, fileReply{Error: "Not allowed"})
	}
}

// In one step, so that another program never reads half a file. A new file is made if there
// is none.
func replaceFile(path string, data []byte) error {
	mode := os.FileMode(0o644)
	info, err := os.Stat(path)
	if err == nil {
		mode = info.Mode().Perm()
	} else if !errors.Is(err, os.ErrNotExist) {
		return err
	}
	tmp, err := os.CreateTemp(filepath.Dir(path), ".heatlossjs-*")
	if err != nil {
		return err
	}
	defer os.Remove(tmp.Name())
	_, err = tmp.Write(data)
	if cerr := tmp.Close(); err == nil {
		err = cerr
	}
	if err == nil {
		err = os.Chmod(tmp.Name(), mode)
	}
	if err != nil {
		return err
	}
	// Windows refuses for as long as another program has the file open
	for i := 0; ; i++ {
		if err = os.Rename(tmp.Name(), path); err == nil || i == 5 {
			return err
		}
		time.Sleep(50 * time.Millisecond)
	}
}

// The file menu of the floor plan, see floorplan.js. Only for this program's own pages.
// GET: whether there are dialogs, {"dialogs": true}
// POST ?kind=open: asks for a file, the reply has its id and name
// POST ?kind=save&name=<suggested>: asks where to save the body, the reply has the new file's
// id, name and version
// A reply with none of these is a cancelled dialog.
func (l *liveFiles) serveDialog(base string) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if r.Method == http.MethodGet {
			w.Header().Set("Content-Type", "application/json")
			w.Header().Set("Cache-Control", "no-store")
			fmt.Fprintf(w, `{"dialogs":%t}`, l.dialog != nil)
			return
		}
		if r.Method != http.MethodPost || r.Header.Get("Origin") != base {
			reply(w, http.StatusForbidden, fileReply{Error: "Not allowed"})
			return
		}
		if l.dialog == nil {
			reply(w, http.StatusNotImplemented, fileReply{Error: "There are no file dialogs here"})
			return
		}
		save := r.URL.Query().Get("kind") == "save"
		var text []byte
		if save {
			var err error
			text, err = io.ReadAll(http.MaxBytesReader(w, r.Body, maxFileSize))
			if err == nil && !json.Valid(text) {
				err = errors.New("not valid JSON")
			}
			if err != nil {
				reply(w, http.StatusBadRequest, fileReply{Error: err.Error()})
				return
			}
		}
		path, err := l.dialog(save, filepath.Base(r.URL.Query().Get("name")))
		if err != nil {
			reply(w, http.StatusInternalServerError, fileReply{Error: err.Error()})
			return
		}
		if path == "" {
			reply(w, http.StatusOK, fileReply{})
			return
		}
		if path, err = filepath.Abs(path); err != nil {
			reply(w, http.StatusInternalServerError, fileReply{Error: err.Error()})
			return
		}
		if !save {
			reply(w, http.StatusOK, fileReply{ID: l.add(path), Name: filepath.Base(path)})
			return
		}
		if filepath.Ext(path) == "" {
			path += ".json"
		}
		// Not while a window on the same file saves to it
		l.mu.Lock()
		err = replaceFile(path, text)
		l.mu.Unlock()
		if err != nil {
			reply(w, http.StatusInternalServerError, fileReply{Error: "Could not save the file: " + err.Error()})
			return
		}
		reply(w, http.StatusOK, fileReply{ID: l.add(path), Name: filepath.Base(path), Version: hash(text)})
	}
}

// Opens another file, for a second heatlossjs started by the same user
// Whether a request is from another heatlossjs command of the user who started this one
func (l *liveFiles) fromUser(w http.ResponseWriter, r *http.Request) bool {
	token := []byte(r.Header.Get("X-Heatlossjs-Token"))
	if r.Method != http.MethodPost || subtle.ConstantTimeCompare(token, []byte(l.token)) != 1 {
		http.Error(w, "Not allowed", http.StatusForbidden)
		return false
	}
	return true
}

type windowReply struct {
	ID    string `json:"id"`    // of the file, "" for none
	Shown bool   `json:"shown"` // false if this program shows pages in a browser
}

// A window on a file, or on the floor plan if no file is given, for another heatlossjs
// command: so that it can return straight away, rather than keep a window of its own open
func (l *liveFiles) serveWindow(w http.ResponseWriter, r *http.Request) {
	if !l.fromUser(w, r) {
		return
	}
	path, err := io.ReadAll(io.LimitReader(r.Body, 1<<16))
	if err != nil || len(path) > 0 && !filepath.IsAbs(string(path)) {
		http.Error(w, "Not a path", http.StatusBadRequest)
		return
	}
	var reply windowReply
	if len(path) > 0 {
		reply.ID = l.add(string(path))
	}
	reply.Shown = l.show != nil && l.show(floorplanURL("", reply.ID))
	json.NewEncoder(w).Encode(reply)
}

func (l *liveFiles) serveOpen(w http.ResponseWriter, r *http.Request) {
	if !l.fromUser(w, r) {
		return
	}
	path, err := io.ReadAll(io.LimitReader(r.Body, 1<<16))
	if err != nil || !filepath.IsAbs(string(path)) {
		http.Error(w, "Not a path", http.StatusBadRequest)
		return
	}
	io.WriteString(w, l.add(string(path)))
}

func tokenFile(port int) (string, error) {
	dir, err := settingsDir()
	return filepath.Join(dir, "token-"+strconv.Itoa(port)), err
}

// For second copies to read, which only this user can
func (l *liveFiles) saveToken(port int) error {
	path, err := tokenFile(port)
	if err != nil {
		return err
	}
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		return err
	}
	os.Remove(path)
	return os.WriteFile(path, []byte(l.token), 0o600)
}

// The id for a file in the heatlossjs that is already running
func openInRunning(base string, port int, path string) (string, error) {
	body, err := askRunning(base, port, openPath, path)
	return string(body), err
}

// Asks the heatlossjs that is already running for a window on a file, or on the floor plan if
// path is ""
func showInRunning(base string, port int, path string) (windowReply, error) {
	var reply windowReply
	body, err := askRunning(base, port, windowPath, path)
	if err == nil {
		err = json.Unmarshal(body, &reply)
	}
	return reply, err
}

func askRunning(base string, port int, endpoint, path string) ([]byte, error) {
	name, err := tokenFile(port)
	if err != nil {
		return nil, err
	}
	token, err := os.ReadFile(name)
	if err != nil {
		return nil, fmt.Errorf("heatlossjs is already running, but not for this user: %w", err)
	}
	request, err := http.NewRequest(http.MethodPost, base+endpoint, strings.NewReader(path))
	if err != nil {
		return nil, err
	}
	request.Header.Set("X-Heatlossjs-Token", string(token))
	client := http.Client{Timeout: 5 * time.Second}
	r, err := client.Do(request)
	if err != nil {
		return nil, err
	}
	defer r.Body.Close()
	body, err := io.ReadAll(io.LimitReader(r.Body, 200))
	if err == nil && r.StatusCode != http.StatusOK {
		err = fmt.Errorf("could not open the file in the heatlossjs that is already running: %s", body)
	}
	return body, err
}

func floorplanURL(base, id string) string {
	if id == "" {
		return base + "/floorplan.html"
	}
	return base + "/floorplan.html?file=" + url.QueryEscape(id)
}
