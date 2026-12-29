// Added to every page in the Wails windows (window_wails.go), after it loads. heatlossjs_window
// has the system (os), the address of this program's server and window.css.
//
// In the floor plan: its top bar becomes the title bar, with the window's buttons at its end
// (macOS draws its own), and the window can be moved by the bar and sized from its edges. In
// every page: other sites open in the browser, and windows the page opens are the program's.
// Wails's own script for moving windows is not here, as it comes from Wails's asset server,
// so this does the same as its drag.ts with the messages that the window takes.
(function() {
    var hl = window.heatlossjs_window;
    if (!hl || window.heatlossjs_window_done || location.origin != hl.server) return;
    window.heatlossjs_window_done = true;
    var mac = hl.os == "darwin";
    function send(message) { window._wails.invoke(message); }
    // For the page's own messages, such as whether it has changes that are not saved
    window.heatlossjs_send = send;
    // Wails's own runtime script says this, but it is not loaded in pages from this program's
    // server. Until it is said, the window queues the scripts it is given to run in the page
    // (ExecJS), such as the question before closing on unsaved changes.
    send("wails:runtime:ready");

    // ---- other sites, and the windows a page opens
    document.addEventListener("click", function(e) {
        var a = e.target.closest && e.target.closest("a[href]");
        if (!a || a.target != "_blank" || a.hasAttribute("download")) return;
        e.preventDefault();
        open_url(a.href);
    }, true);
    function open_url(url) {
        var u = new URL(url, location.href);
        if (u.origin == location.origin) send("hl-page:" + u.pathname + u.search);
        else if (/^https?:$/.test(u.protocol)) send("hl-browser:" + u.href);
    }
    window.open = function(url) {
        if (url) { open_url(url); return null; }
        // An empty window that the page writes into, as the cooling report does
        var html = "";
        return { document: { write: function(s) { html += s; }, close: function() { send("hl-html:" + html); } }, focus: function() {}, close: function() {} };
    };

    if (location.pathname != "/floorplan.html") return;

    // ---- the floor plan's top bar as the title bar
    var style = document.createElement("style");
    style.textContent = hl.css;
    document.head.appendChild(style);
    document.body.classList.add(mac ? "hl-mac" : "hl-buttons");

    if (!mac) {
        var icons = {
            minimise: '<path d="M0 5.5h10"/>',
            maximise: '<rect x="0.5" y="0.5" width="9" height="9"/>',
            close: '<path d="M0 0l10 10M10 0L0 10"/>'
        };
        var bar = document.createElement("div");
        bar.className = "hl-window-buttons";
        [["minimise", "Minimise"], ["maximise", "Maximise"], ["close", "Close"]].forEach(function(b) {
            var button = document.createElement("button");
            button.className = "hl-" + b[0];
            button.title = b[1];
            button.innerHTML = '<svg viewBox="0 0 10 10">' + icons[b[0]] + '</svg>';
            button.addEventListener("click", function() {
                // A page with unsaved changes asks first, see heatlossjs_close in floorplan.js
                if (b[0] == "close" && window.heatlossjs_close_check && window.heatlossjs_close_check()) window.heatlossjs_close();
                else send("hl-" + b[0]);
            });
            bar.appendChild(button);
        });
        document.body.appendChild(bar);
    }

    function draggable(e) {
        return getComputedStyle(e.target).getPropertyValue("--wails-draggable").trim() == "drag";
    }

    // Moving starts once the mouse moves, so that a click on the bar is still a click. The
    // window can be sized from its edges, as it has no frame (except on macOS).
    var EDGE = 5, can_drag = false, edge = "", resizing = "";
    var cursors = { "n-resize": "ns-resize", "s-resize": "ns-resize", "e-resize": "ew-resize", "w-resize": "ew-resize",
        "ne-resize": "nesw-resize", "sw-resize": "nesw-resize", "nw-resize": "nwse-resize", "se-resize": "nwse-resize" };
    function edge_at(e) {
        if (mac) return "";
        var n = e.clientY < EDGE, s = e.clientY > innerHeight - EDGE, w = e.clientX < EDGE, ea = e.clientX > innerWidth - EDGE;
        var v = n ? "n" : s ? "s" : "", h = w ? "w" : ea ? "e" : "";
        return v || h ? v + h + "-resize" : "";
    }
    window.addEventListener("mousedown", function(e) {
        can_drag = false;
        resizing = "";
        if (e.button != 0 || e.detail != 1) return;
        if (edge) {
            resizing = edge;
            e.preventDefault();
            e.stopPropagation();
            return;
        }
        can_drag = draggable(e);
    }, true);
    window.addEventListener("mouseup", function() { can_drag = false; resizing = ""; }, true);
    window.addEventListener("mousemove", function(e) {
        if (resizing) { send("wails:resize:" + resizing); resizing = ""; return; }
        if (can_drag && e.buttons == 1) { can_drag = false; send("wails:drag"); return; }
        if (e.buttons) return;
        var at = edge_at(e);
        if (at != edge) {
            document.documentElement.style.cursor = at ? cursors[at] : "";
            edge = at;
        }
    }, true);
    // Double click on the bar, as on a title bar
    document.addEventListener("dblclick", function(e) {
        if (draggable(e)) send("hl-maximise");
    });
})();
