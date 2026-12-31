package main

import (
	"encoding/json"
	"image/png"
	"io"
	"math"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

const smallHouse = `{"floorplan": {
	"project_name": "Small",
	"levels": [{"id": "L1", "name": "Ground floor", "height": 2.4}],
	"rooms": [
		{"name": "Living", "level": "L1", "points": [[0,0],[5,0],[5,4],[0,4]],
		 "radiators": [{"name": "K2 1200x600", "heat50k": 2051}]},
		{"name": "Hall", "level": "L1", "points": [[5.1,4],[5.1,0],[7,0],[7,4]], "temperature": 18}
	],
	"openings": [{"level": "L1", "kind": "window", "x": 2, "y": 0, "axis": "h", "width": 1.2, "height": 1.2}]
}}`

func writeTemp(t *testing.T, text string) string {
	t.Helper()
	path := filepath.Join(t.TempDir(), "house.json")
	if err := os.WriteFile(path, []byte(text), 0o640); err != nil {
		t.Fatal(err)
	}
	return path
}

// A hand written plan with only the essentials, checked against a sum by hand
func TestCalc(t *testing.T) {
	var out strings.Builder
	if err := calcCommand(&out, []string{writeTemp(t, smallHouse), "-json"}); err != nil {
		t.Fatal(err)
	}
	var r struct {
		Building struct {
			HeatLoss    float64 `json:"heat_loss_W"`
			Ventilation float64 `json:"ventilation_W"`
			Elements    []struct {
				Type     string
				HeatLoss float64 `json:"heat_loss_W"`
			}
		}
		Rooms []struct {
			Name     string
			HeatLoss float64 `json:"heat_loss_W"`
		}
		Warnings []string
	}
	if err := json.Unmarshal([]byte(out.String()), &r); err != nil {
		t.Fatal(err)
	}
	// Living, defaults, 20 C inside, -3 C outside, 10 C ground, 18 C hall:
	//   external walls (5+4+5)*2.4 - 1.44 = 32.16 m2 * 0.3 * 23 = 221.9
	//   window 1.44*1.6*23 = 53.0, roof 20*0.15*23 = 69, floor 20*0.6*10 = 120
	//   wall to hall 4*2.4*1.7*2 = 32.6, air 0.33*0.5*48*23 = 182.2. Total 678.7
	if len(r.Rooms) != 2 || r.Rooms[0].Name != "Living" || r.Rooms[0].HeatLoss != 679 {
		t.Errorf("got %+v", r.Rooms)
	}
	sum := r.Building.Ventilation
	for _, e := range r.Building.Elements {
		sum += e.HeatLoss
	}
	if math.Abs(sum-r.Building.HeatLoss) > 3 {
		t.Errorf("the breakdown adds up to %v of %v", sum, r.Building.HeatLoss)
	}
}

func TestBreakdown(t *testing.T) {
	var out strings.Builder
	if err := calcCommand(&out, []string{writeTemp(t, smallHouse), "-rooms"}); err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{"\nBuilding ", "\nLiving ", "\nHall "} {
		if !strings.Contains(out.String(), want) {
			t.Errorf("no %q in\n%s", want, out.String())
		}
	}
}

func TestCalcErrors(t *testing.T) {
	change := func(old, new string) string {
		if !strings.Contains(smallHouse, old) {
			t.Fatal("no " + old)
		}
		return strings.Replace(smallHouse, old, new, 1)
	}
	for name, c := range map[string]struct{ text, want string }{
		"syntax":       {change(`"heat50k": 2051`, `"heat50k": `), "line 6"},
		"no plan":      {`{}`, "does not contain a floor plan"},
		"floor":        {change(`"Hall", "level": "L1"`, `"Hall", "level": "L2"`), `Room "Hall" is on the floor "L2"`},
		"points":       {change(`[5,4]`, `["5",4]`), `Room "Living" needs "points"`},
		"crossed":      {change(`[5,4],[0,4]`, `[0,4],[5,4]`), "cross each other"},
		"same id":      {strings.ReplaceAll(smallHouse, `{"name"`, `{"id": "r1", "name"`), "already used"},
		"opening size": {change(`"width": 1.2, `, ``), `needs a "width"`},
	} {
		err := calcCommand(io.Discard, []string{writeTemp(t, c.text)})
		if err == nil || !strings.Contains(err.Error(), c.want) {
			t.Errorf("%s: got %v", name, err)
		}
	}
}

// Mistakes that still give a result are in the warnings
func TestCalcWarnings(t *testing.T) {
	text := smallHouse
	for old, new := range map[string]string{
		`"temperature": 18`: `"temperature": 18, "edges": {"7": {}, "1": {"boundary": "garden"}}`,
		`"heat50k": 2051`:   `"heat50k": 2051, "place": {"x": 2, "y": 2, "axis": "h"}}, {"name": "K1", "heat50k": 500, "place": {"x": 5, "y": 2.5, "axis": "v"}`,
		`"openings": [`: `"openings": [
			{"id": "wide", "level": "L1", "kind": "window", "x": 6, "y": 0, "axis": "h", "width": 3, "height": 1},
			{"id": "twice", "level": "L1", "kind": "window", "x": 2, "y": 0, "axis": "h", "width": 1, "height": 1},
			{"id": "inside", "level": "L1", "kind": "door", "x": 5.1, "y": 2, "axis": "v", "width": 0.8, "height": 2},
			{"id": "loose", "level": "L1", "kind": "window", "x": 2, "y": -0.15, "axis": "h", "width": 1, "height": 1},`,
	} {
		text = strings.Replace(text, old, new, 1)
	}
	var out strings.Builder
	if err := calcCommand(&out, []string{writeTemp(t, text)}); err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{"settings for edge 7", `boundary "garden"`, "is not on the inside face", "window wide (Hall edge",
		"overlaps twice", "across the door inside", "(loose, Ground floor at 2, -0.15) is not on a wall"} {
		if !strings.Contains(out.String(), want) {
			t.Errorf("no %q in\n%s", want, out.String())
		}
	}
}

func TestNew(t *testing.T) {
	path := filepath.Join(t.TempDir(), "my house.json")
	if err := newCommand(io.Discard, []string{path}); err != nil {
		t.Fatal(err)
	}
	var out strings.Builder
	if err := calcCommand(&out, []string{path}); err != nil || !strings.Contains(out.String(), "my house") {
		t.Errorf("%v %s", err, out.String())
	}
	if err := newCommand(io.Discard, []string{path}); err == nil {
		t.Error("made a file over an existing one")
	}
}

func TestLiveFile(t *testing.T) {
	path := writeTemp(t, smallHouse)
	live := newLiveFiles()
	id := live.add(path)
	s := newServer(live)
	defer s.Close()

	call := func(method, id, known, body string) (int, fileReply) {
		t.Helper()
		r, _ := http.NewRequest(method, s.URL+filePath+"?id="+id+"&known="+url.QueryEscape(known), strings.NewReader(body))
		res, err := http.DefaultClient.Do(r)
		if err != nil {
			t.Fatal(err)
		}
		defer res.Body.Close()
		var f fileReply
		json.NewDecoder(res.Body).Decode(&f)
		return res.StatusCode, f
	}

	_, first := call("GET", id, "", "")
	if first.Text != smallHouse || first.Name != "house.json" {
		t.Fatalf("got %+v", first)
	}
	if _, f := call("GET", id, first.Version, ""); f.Text != "" {
		t.Error("sent the text again")
	}
	status, saved := call("PUT", id, first.Version, `{"a": 1}`)
	if data, _ := os.ReadFile(path); status != 200 || string(data) != `{"a": 1}` {
		t.Errorf("save: %d %s", status, data)
	}
	if info, _ := os.Stat(path); info.Mode().Perm()&0o007 != 0 && os.PathSeparator == '/' {
		t.Errorf("permissions changed to %v", info.Mode())
	}

	// Changed by another program since: neither version is lost
	os.WriteFile(path, []byte(`{"theirs": 1}`), 0o640)
	status, f := call("PUT", id, saved.Version, `{"mine": 1}`)
	if data, _ := os.ReadFile(path); status != 409 || f.Text != `{"theirs": 1}` || string(data) != `{"theirs": 1}` {
		t.Errorf("conflict: %d %+v %s", status, f, data)
	}
	if status, _ := call("PUT", id, f.Version, `{"cut off": `); status == 200 {
		t.Error("saved invalid JSON")
	}
	if status, _ := call("GET", "wrong", "", ""); status != 404 {
		t.Errorf("wrong id: %d", status)
	}
	if list, _ := os.ReadDir(filepath.Dir(path)); len(list) != 1 {
		t.Errorf("files left behind: %v", list)
	}
}

func TestAccess(t *testing.T) {
	live := newLiveFiles()
	s := newServer(live)
	defer s.Close()
	path := writeTemp(t, smallHouse)
	open := func(token, host string) int {
		r, _ := http.NewRequest("POST", s.URL+openPath, strings.NewReader(path))
		r.Header.Set("X-Heatlossjs-Token", token)
		if host != "" {
			r.Host = host
		}
		res, err := http.DefaultClient.Do(r)
		if err != nil {
			t.Fatal(err)
		}
		res.Body.Close()
		return res.StatusCode
	}
	if c := open("", ""); c != 403 {
		t.Errorf("no token: %d", c)
	}
	if c := open(live.token, "example.com"); c != 403 {
		t.Errorf("other host name: %d", c)
	}
	if c := open(live.token, ""); c != 200 {
		t.Errorf("with token: %d", c)
	}
}

// The file menu's dialogs, with the user's answers made up
func TestDialog(t *testing.T) {
	live := newLiveFiles()
	s := newServer(live)
	defer s.Close()
	existing := writeTemp(t, smallHouse)
	answer, asked := "", ""
	call := func(kind, name, body, origin string) (int, fileReply) {
		t.Helper()
		r, _ := http.NewRequest("POST", s.URL+dialogPath+"?kind="+kind+"&name="+url.QueryEscape(name), strings.NewReader(body))
		r.Header.Set("Origin", origin)
		res, err := http.DefaultClient.Do(r)
		if err != nil {
			t.Fatal(err)
		}
		defer res.Body.Close()
		var f fileReply
		json.NewDecoder(res.Body).Decode(&f)
		return res.StatusCode, f
	}
	has := func() string { _, body := get(t, s.URL+dialogPath); return body }

	if body := has(); body != `{"dialogs":false}` {
		t.Errorf("without dialogs: %s", body)
	}
	if status, _ := call("open", "", "", s.URL); status != 501 {
		t.Errorf("open without dialogs: %d", status)
	}
	live.dialog = func(save bool, name string) (string, error) {
		asked = name
		return answer, nil
	}
	if body := has(); body != `{"dialogs":true}` {
		t.Errorf("with dialogs: %s", body)
	}
	if status, _ := call("open", "", "", "http://example.com"); status != 403 {
		t.Errorf("from another site: %d", status)
	}
	if status, f := call("open", "", "", s.URL); status != 200 || f.ID != "" {
		t.Errorf("cancelled: %d %+v", status, f)
	}
	answer = existing
	status, opened := call("open", "", "", s.URL)
	if status != 200 || opened.Name != "house.json" || opened.ID != live.add(existing) {
		t.Errorf("open: %d %+v", status, opened)
	}

	// Save as: a new file, given .json
	answer = filepath.Join(filepath.Dir(existing), "copy")
	status, saved := call("save", "../My house.json", `{"a": 1}`, s.URL)
	data, _ := os.ReadFile(answer + ".json")
	if status != 200 || saved.Name != "copy.json" || saved.Version != hash([]byte(`{"a": 1}`)) || string(data) != `{"a": 1}` || asked != "My house.json" {
		t.Errorf("save as: %d %+v %q, suggested %q", status, saved, data, asked)
	}
	// Over a file, which a window then has
	answer = existing
	if status, f := call("save", "", `{"b": 2}`, s.URL); status != 200 || f.ID != opened.ID {
		t.Errorf("save over: %d %+v", status, f)
	}
	if data, _ := os.ReadFile(existing); string(data) != `{"b": 2}` {
		t.Errorf("saved over: %s", data)
	}
	if status, _ := call("save", "", `{"cut off": `, s.URL); status != 400 {
		t.Errorf("invalid JSON: %d", status)
	}
}

// Four rooms around a chimney breast, in an L shaped building so that it also has a corner outdoors
const chimneyHouse = `{"floorplan": {
	"levels": [{"id": "L1", "name": "Ground floor", "height": 2.4}],
	"rooms": [
		{"name": "North", "level": "L1", "points": [[0,0],[8,0],[8,3],[0,3]]},
		{"name": "West", "level": "L1", "points": [[0,3.1],[3,3.1],[3,6],[0,6]]},
		{"name": "East", "level": "L1", "points": [[4,3.1],[8,3.1],[8,6],[4,6]]},
		{"name": "South", "level": "L1", "points": [[0,6.1],[5,6.1],[5,9],[0,9]]}
	]
}}`

func TestWallCheck(t *testing.T) {
	calc := func(text string) string {
		var out strings.Builder
		if err := calcCommand(&out, []string{writeTemp(t, text)}); err != nil {
			t.Fatal(err)
		}
		return out.String()
	}
	out := calc(chimneyHouse)
	for _, want := range []string{"North: 1.0 m of wall (edge 2)", "West: 2.9 m of wall (edge 1)", "East: 2.9 m of wall (edge 3)", "South: 1.0 m of wall (edge 0)"} {
		if !strings.Contains(out, want) {
			t.Errorf("no %q in\n%s", want, out)
		}
	}
	// Open to the outside without the room to the south
	south := strings.Index(chimneyHouse, ",\n\t\t{\"name\": \"South\"")
	if out := calc(chimneyHouse[:south] + "]}}"); strings.Contains(out, "closed in") {
		t.Errorf("a gap open to the outside: %s", out)
	}
	if out := calc(smallHouse); strings.Contains(out, "closed in") {
		t.Errorf("a plain house: %s", out)
	}
}

func TestImage(t *testing.T) {
	path := writeTemp(t, smallHouse)
	if err := imageCommand(io.Discard, []string{path, "-edges", "-floor", "ground floor"}); err != nil {
		t.Fatal(err)
	}
	file, err := os.Open(strings.TrimSuffix(path, ".json") + "-plan.png")
	if err != nil {
		t.Fatal(err)
	}
	defer file.Close()
	img, err := png.Decode(file)
	if err != nil {
		t.Fatal(err)
	}
	// The window
	blue := 0
	for y := range img.Bounds().Dy() {
		for x := range img.Bounds().Dx() {
			if r, g, b, _ := img.At(x, y).RGBA(); r>>8 == 63 && g>>8 == 167 && b>>8 == 224 {
				blue++
			}
		}
	}
	if blue < 1000 {
		t.Errorf("%d pixels of window in %v", blue, img.Bounds())
	}
	if err := imageCommand(io.Discard, []string{path, "-floor", "Loft"}); err == nil || !strings.Contains(err.Error(), "Ground floor") {
		t.Errorf("no such floor: %v", err)
	}
	if err := imageCommand(io.Discard, []string{path, path}); err == nil {
		t.Error("made a picture over the plan")
	}
}

// The example in the guide is a plan that works, with only radiators missing upstairs and in the hall
func TestGuide(t *testing.T) {
	var out strings.Builder
	if err := guideCommand(&out, nil); err != nil {
		t.Fatal(err)
	}
	_, rest, _ := strings.Cut(out.String(), "```json\n")
	example, _, ok := strings.Cut(rest, "```")
	if !ok {
		t.Fatal("no example")
	}
	out.Reset()
	if err := calcCommand(&out, []string{writeTemp(t, example), "-json"}); err != nil {
		t.Fatal(err)
	}
	var r struct{ Warnings []string }
	if err := json.Unmarshal([]byte(out.String()), &r); err != nil {
		t.Fatal(err)
	}
	for _, w := range r.Warnings {
		if !strings.Contains(w, "emitters") {
			t.Error(w)
		}
	}
}

// Underfloor heating output, against a finite difference solution of the same slab (W/m2 at 35 C
// mean water, 20 C in the room, 10 C below, 10 mm tiles, 16 mm pipe, grid refined until it settled)
func TestUnderfloorHeating(t *testing.T) {
	e, err := newEngine()
	if err != nil {
		t.Fatal(err)
	}
	for build, want := range map[string]float64{
		"spacing: 300, slab: 225, slab_conductivity: 1.6, pipe_height: 90":  54.7,
		"spacing: 300, slab: 225, slab_conductivity: 1.6, pipe_height: 179": 68.1,
		"spacing: 150, slab: 100, slab_conductivity: 1.6, pipe_height: 27":  83.9,
		"spacing: 100, slab: 65, slab_conductivity: 1.2, pipe_height: 0":    84.2,
	} {
		v, err := e.vm.RunString("ufh_state({ flooring: 0.01, insulation: 7.27, " + build + " }, 35, 20, 10).up")
		if err != nil {
			t.Fatal(err)
		}
		if got := v.ToFloat(); math.Abs(got/want-1) > 0.01 {
			t.Errorf("%s: got %.1f, want %.1f", build, got, want)
		}
	}
	// No output until the water is warmer than the room, and then in proportion
	v, err := e.vm.RunString("[20, 25, 30].map(function(w) { return ufh_heat({ area: 10 }, w, 20); })")
	if err != nil {
		t.Fatal(err)
	}
	var heat []float64
	if err := e.vm.ExportTo(v, &heat); err != nil {
		t.Fatal(err)
	}
	if heat[0] != 0 || heat[1] <= 0 || math.Abs(heat[2]-2*heat[1]) > 0.01 {
		t.Errorf("got %v W at 0, 5 and 10 K", heat)
	}
}

// An air permeability test result needs its test envelope area: without it the result is used
// uncorrected, with a warning; with it the measured total leakage is kept
func TestAirPermeabilityTestEnvelope(t *testing.T) {
	plan := func(ventilation string) string {
		return strings.Replace(smallHouse, `"project_name": "Small",`,
			`"project_name": "Small", "ventilation_method": "en12831", "ventilation": `+ventilation+`,`, 1)
	}
	var out strings.Builder
	if err := calcCommand(&out, []string{writeTemp(t, plan(`{"q50": 5}`))}); err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{"without its test envelope area", "used uncorrected"} {
		if !strings.Contains(out.String(), want) {
			t.Errorf("no %q in\n%s", want, out.String())
		}
	}

	out.Reset()
	if err := calcCommand(&out, []string{writeTemp(t, plan(`{"q50": 5, "test_envelope_area": 200}`)), "-json"}); err != nil {
		t.Fatal(err)
	}
	var r struct {
		Conditions struct {
			AirPermeability struct {
				Leakage   float64 `json:"leakage_50Pa_m3h"`
				Envelope  float64 `json:"envelope_m2"`
				Used      float64 `json:"q50_used"`
				Corrected bool
			} `json:"air_permeability"`
		}
		Warnings []string
	}
	if err := json.Unmarshal([]byte(out.String()), &r); err != nil {
		t.Fatal(err)
	}
	ap := r.Conditions.AirPermeability
	if !ap.Corrected || ap.Leakage != 1000 || math.Abs(ap.Used*ap.Envelope-1000) > 1 {
		t.Errorf("got %+v, want 5 x 200 = 1000 m3/h kept over the envelope", ap)
	}
	for _, w := range r.Warnings {
		if strings.Contains(w, "test envelope") {
			t.Error(w)
		}
	}
}

// The flow temperature needed is set on the whole house, not the room that needs most: a room
// whose own emitters are too small for it is noted as underheated at that flow temperature
func TestFlowNeededWholeHouse(t *testing.T) {
	// a small radiator in the hall: the living room's large one covers most of the house
	text := strings.Replace(smallHouse, `"temperature": 18}`, `"temperature": 18, "radiators": [{"name": "K1 400x300", "heat50k": 200}]}`, 1)
	var out strings.Builder
	if err := calcCommand(&out, []string{writeTemp(t, text), "-json"}); err != nil {
		t.Fatal(err)
	}
	var r struct {
		Building struct {
			HeatLoss float64 `json:"heat_loss_W"`
		}
		Heating struct {
			FlowNeeded  *float64 `json:"flow_needed_C"`
			Underheated []struct {
				Name      string
				Output    float64 `json:"output_W"`
				Needed    float64 `json:"needed_W"`
				OnItsOwnC *float64 `json:"flow_on_its_own_C"`
			} `json:"underheated_at_flow_needed"`
		}
		Rooms []struct {
			Name string
			Flow *float64 `json:"flow_temperature_needed_C"`
		}
	}
	if err := json.Unmarshal([]byte(out.String()), &r); err != nil {
		t.Fatal(err)
	}
	h := r.Heating
	if h.FlowNeeded == nil || len(h.Underheated) != 1 || h.Underheated[0].Name != "Hall" {
		t.Fatalf("got %+v", h)
	}
	u := h.Underheated[0]
	if u.Output >= u.Needed || u.OnItsOwnC == nil || *u.OnItsOwnC <= *h.FlowNeeded {
		t.Errorf("the hall should be short at %v C and need more on its own: %+v", *h.FlowNeeded, u)
	}
	// the whole house figure is below the room that needs most
	highest := 0.0
	for _, room := range r.Rooms {
		if room.Flow != nil && *room.Flow > highest {
			highest = *room.Flow
		}
	}
	if *h.FlowNeeded >= highest {
		t.Errorf("flow needed %v C is not below the highest room, %v C", *h.FlowNeeded, highest)
	}

	out.Reset()
	if err := calcCommand(&out, []string{writeTemp(t, text)}); err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{"for the building heat loss, all rooms together", "underheated     Hall", "Hall: underheated"} {
		if !strings.Contains(out.String(), want) {
			t.Errorf("no %q in\n%s", want, out.String())
		}
	}
}
