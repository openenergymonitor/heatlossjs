//go:build wails

// A window of this program's own, drawn by the system's web view with Wails v3, in place of a
// browser's app window: build with -tags wails,purego and CGO_ENABLED=0, as build.sh does. The
// floor plan's top bar is the title bar.
//
// The windows load the pages from this program's own server, so live files, the commands and
// the plan saved in the window's storage work as they do in a browser.
package main

import (
	_ "embed"
	"encoding/json"
	"net/url"
	goruntime "runtime"
	"strings"
	"sync"
	"sync/atomic"

	"github.com/wailsapp/wails/v3/pkg/application"
	"github.com/wailsapp/wails/v3/pkg/events"
)

//go:embed icon.png
var iconPNG []byte

//go:embed wails_window.css
var windowCSS string

//go:embed wails_window.js
var windowJS string

func init() {
	nativeWindow = runWailsWindow
	nativeWindowMissing = webviewMissing
	nativeWindowMore = anotherWindow
	nativeDialog = fileDialog
}

// The system's file dialog, over the window in front
func fileDialog(save bool, name string) (string, error) {
	app := running.Load()
	if app == nil {
		return "", nil
	}
	window := app.Window.Current()
	if save {
		d := app.Dialog.SaveFile().SetFilename(name).CanCreateDirectories(true).
			AddFilter("Plans", "*.json").AddFilter("All files", "*")
		if window != nil {
			d.AttachToWindow(window)
		}
		return d.PromptForSingleSelection()
	}
	d := app.Dialog.OpenFile().SetTitle("Open a plan").CanChooseFiles(true).
		AddFilter("Plans", "*.json").AddFilter("All files", "*")
	if window != nil {
		d.AttachToWindow(window)
	}
	return d.PromptForSingleSelection()
}

// The windows whose pages have changes that are not saved to their file, see floorplan.js:
// closing one asks the page first
var unsaved sync.Map // window id: true

// The application while its windows are open, and the address of the pages
var running atomic.Pointer[application.App]
var runningBase string

// Another window on page, a path on this program's server, false if there is no application
func anotherWindow(page string) bool {
	app := running.Load()
	if app == nil {
		return false
	}
	openWindow(app, runningBase, page, true)
	return true
}

func runWailsWindow(base, page string, done <-chan struct{}) error {
	var app *application.App
	// What the pages ask for, see wails_window.js: only from this program's own pages
	messages := func(window application.Window, message string, origin *application.OriginInfo) {
		if !fromServer(base, origin) {
			return
		}
		kind, value, _ := strings.Cut(message, ":")
		switch kind {
		case "hl-minimise":
			window.Minimise()
		case "hl-maximise":
			window.ToggleMaximise()
		case "hl-close":
			window.Close()
		case "hl-unsaved":
			// The page says whether it has changes that are not saved
			if value == "1" {
				unsaved.Store(window.ID(), true)
			} else {
				unsaved.Delete(window.ID())
			}
		case "hl-close-now":
			// The user said to close without saving
			unsaved.Delete(window.ID())
			window.Close()
		case "hl-browser":
			// Another site, in the default browser
			if u, err := url.Parse(value); err == nil && (u.Scheme == "https" || u.Scheme == "http") {
				app.Browser.OpenURL(u.String())
			}
		case "hl-page":
			// One of this program's pages in a window of its own, such as the table view
			if strings.HasPrefix(value, "/") && !strings.HasPrefix(value, "//") {
				openWindow(app, base, value, false)
			}
		case "hl-html":
			// A page made by the floor plan, such as the cooling report
			app.Window.NewWithOptions(application.WebviewWindowOptions{
				Title: "heatlossjs", Width: 1000, Height: 900, HTML: value,
				Linux: application.LinuxWindow{Icon: iconPNG},
			})
		}
	}

	app = application.New(application.Options{
		Name:              "heatlossjs",
		Icon:              iconPNG,
		RawMessageHandler: messages,
		// The program's name is also the window's title on Linux, as Wails 3.2 gives none to a
		// window without a frame
		Linux: application.LinuxOptions{ApplicationID: appID, ProgramName: "heatlossjs"},
		Mac:   application.MacOptions{ApplicationShouldTerminateAfterLastWindowClosed: true},
	})
	openWindow(app, base, page, true)
	runningBase = base
	running.Store(app)
	defer running.Store(nil)
	if done != nil {
		go func() { <-done; app.Quit() }()
	}
	return app.Run()
}

// main: the floor plan, with its top bar as the title bar
func openWindow(app *application.App, base, page string, main bool) {
	settings, _ := json.Marshal(map[string]any{"os": goruntime.GOOS, "server": base, "css": windowCSS})
	options := application.WebviewWindowOptions{
		Title:            "heatlossjs",
		URL:              base + page,
		Width:            1100,
		Height:           900,
		BackgroundColour: application.NewRGB(244, 245, 247),
		JS:               "window.heatlossjs_window = " + string(settings) + ";\n" + windowJS,
		Linux:            application.LinuxWindow{Icon: iconPNG},
	}
	if main {
		options.Width, options.Height = 1440, 920
		options.MinWidth, options.MinHeight = 1040, 560
		if goruntime.GOOS == "darwin" {
			options.Mac.TitleBar = application.MacTitleBarHiddenInset
		} else {
			options.Frameless = true
		}
	}
	window := app.Window.NewWithOptions(options)
	// However the window is closed, a page with unsaved changes asks first, see
	// heatlossjs_close in floorplan.js
	window.RegisterHook(events.Common.WindowClosing, func(e *application.WindowEvent) {
		if _, ok := unsaved.Load(window.ID()); ok {
			e.Cancel()
			window.ExecJS("window.heatlossjs_close && window.heatlossjs_close()")
		}
	})
	window.OnWindowEvent(events.Common.WindowClosing, func(*application.WindowEvent) { unsaved.Delete(window.ID()) })
}

// Whether a message is from one of this program's pages. Origin is the page's whole address on
// Linux, and IsMainFrame is not set there, so neither is relied on.
func fromServer(base string, origin *application.OriginInfo) bool {
	if origin == nil {
		return false
	}
	u, err := url.Parse(origin.Origin)
	return err == nil && u.Scheme+"://"+u.Host == base
}
