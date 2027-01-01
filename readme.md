# HeatLossJS

An open source room by room heat loss calculator. Draw a floor plan, see the heat loss of each room and size the radiators for a heat pump.

![Floor plan builder](heatlossjs2D.webp)

- **[Floor plan builder](#floor-plan-builder)**: draw rooms, windows, doors and radiators, with the heat loss shown on the plan.
- **[Cooling](#cooling)**: summer temperatures room by room, and the cooling each room needs, hour by hour through a year of weather.
- **[Desktop version](#desktop-version)**: the same in a window of its own on Linux, macOS and Windows. It can also work on a file together with an AI agent.
- **[Install on a web server](#install-on-a-web-server)**: to use it in a browser.
- **[Table interface](#table-interface)**: the original, minimal version, where each element is typed in.

## Floor plan builder

Draw the building and its heat loss is worked out as you go. Use the [desktop version](#desktop-version), or a [web server](#install-on-a-web-server). It starts with an example house to explore. The floor plan code lives in [www/floorplan/](www/floorplan/) and uses the shared calculation in www/heatlossjs/calc.js.

- The tools (select, room, window, door, split and radiator, each with a key) and undo are in a bar over the plan.
- Drag to draw rooms on a grid, rooms that touch (or are within the wall gap) share a wall automatically.
- Rooms are drawn to their inside dimensions and walls are drawn with their thickness: the gap between two rooms is the internal wall, external and party walls are drawn outwards at a default thickness that can be changed per wall. Floor and ceiling area that sits over or under a wall on the next storey is not counted as exposed floor or roof.
- Click on walls to add windows and doors, click a wall to mark it as a party wall or change its construction.
- Add floors, the floor below is shown faintly to trace over. Floors and ceilings between rooms are worked out from the overlap, with ground below the bottom floor and roof above any area not covered.
- Wall orientations come from the north arrow.
- Heat loss is calculated as you go using the same calculation (www/heatlossjs/calc.js), and shown as a heat map on the plan.
- Radiators are picked by type (K1, P+, K2, K3), height and width from a library of typical outputs, in [www/floorplan/radiator_library.js](www/floorplan/radiator_library.js). The name and output can still be typed in for a particular make.
- *Emitters* lists the radiators and underfloor heating by room. *Auto size radiators* works out the lowest cost set of radiators for a design flow temperature: up to 4 in a room, priced with a fitting cost for each, that fit on the walls clear of doors and low windows. Sizes, outputs and prices can be edited. Windows are taken to have their head 2.1 m above the floor.
- *Design underfloor heating*, also under *Emitters*, shows the flow temperature each room needs for a pipe spacing, pipe height in the slab, slab thickness and floor covering, with the floor temperature, pipe length and a section through the slab. It compares spacings and pipe heights for a room. The calculation, in [www/heatlossjs/ufh.js](www/heatlossjs/ufh.js), is steady two-dimensional conduction in the slab. It is for pipes in concrete or screed, not for pipes between joists or in spreader plates.
- Fan coils have an output in W/K at low, medium and high fan speed: the datasheet output divided by the difference between the mean water and room temperatures it was rated at. *Auto size radiators* keeps them, and sizes radiators for the heat they do not cover.
- *Flow temperature needed* is set on the whole house: the flow temperature at which the emitters together give the building heat loss. A room whose own emitters give less than its share at that is noted as underheated, as the warmer rooms next to it make up the difference (*Solve temperatures* shows where it settles), with the flow temperature it would need on its own. With EN 12831 ventilation, each room's own (higher) room value is shown too.
- *Results > Similar systems* finds monitored systems on [heatpumpmonitor.org](https://heatpumpmonitor.org) that were measured to need about the same heat and flow temperature as the design, with their measured SPF. The browser reads the public data directly from heatpumpmonitor.org; only system ids are requested, nothing about the design is sent.

*File* has *New*, *Open*, *Save* and *Save as* (Ctrl+N where the browser allows it, Ctrl+O, Ctrl+S and Ctrl+Shift+S). Beside it are the plan's name and *Saved*, or a *Save* button when there are changes since it was last opened or saved. In a browser the plan is kept in the browser as you go, *Open* reads a file you choose and *Save* downloads one. In the [desktop version](#desktop-version) they open and save files on your computer with the system's dialogs, as other programs do.

Saved files are standard heatlossjs json with the plan stored under a `floorplan` key, so they open in both tools. *Table view* opens the generated calculation in the original [table interface](#table-interface).

## Cooling

![Cooling tab](heatlossjs_cooling.png)

The *Cooling* tab works out how warm each room gets in summer, and how much cooling it needs, from the same floor plan. It runs a heat balance of every room and surface every ten minutes through a year of weather: the sun through each window, heat stored in floors and walls, and air through open windows.

- Enter where the house is and get the weather for a year from [Open-Meteo](https://open-meteo.com/), or open an EPW weather file. The example comes with the weather of 2022 in Llanberis, North Wales, so it opens without fetching any.
- Set how the house is built, what surrounds it, the people, lights and appliances in each room, and the shades and opening of each window.
- The plan shows each room's hottest hour with no cooling and with the fan coils on the plan. The table gives the cooling each room needs, and a chart shows the warmest days.
- Overheating checks to TM59 and Approved Document O, and a report to print. These are indications, not compliance certificates.

How it works and how it was tested, against the ASHRAE Standard 140 cases: [docs/cooling-methodology.md](docs/cooling-methodology.md).

## Ventilation heat loss

The Ventilation section selects how ventilation heat loss is calculated:

- **Air change rate entered for each room** (default, and used for older files).
- **EN 12831-1:2017 from air permeability**: the standard method (6.3.3.3) from an air permeability (blower door) test result, which is required, with the envelope area of the test (see below). Each room has a minimum air change rate, air terminal devices (e.g. trickle vents), and extract, combustion and mechanical supply air flows. Supply air enters at the temperature after heat recovery (formula 37), using the recovery efficiency at the design external temperature, which is lower than rated if frost protection or defrost reduces it. A room with more air extracted than supplied gets the difference as transfer air from the other rooms, at their mean temperature, and heats it to its own temperature (the transfer term of formulas 16 and 17). The leakage envelope area is the area of the elements on the boundaries ticked (external, unheated and ground by default for new files, 6.3.3.6; files saved earlier keep their setting). EN 12831 gives a higher room value (formula 17), which is used for the room heat losses and emitter sizing by default, and a lower zone value for the whole building (formula 16), which is shown as the building heat load and used for the annual demand. This is a port of the [EN12831 ventilation tool](https://openenergymonitor.org/tools/ventilation_12831), see [air change rate calculations](https://docs.openenergymonitor.org/heatpumps/air_change_rate_calculations.html#en12831-2017).

**Enter the test envelope area with the test result.** An air permeability test measures the total leakage of the building at 50 Pa. The q50 on the report is that total divided by the envelope area the tester used, and that area often includes the party walls and the ground floor. The leakage envelope here is usually smaller (no party walls), so a q50 used as reported counts only part of the measured leakage, and the ventilation heat loss comes out too low. The tool keeps the measured total and spreads it over its own envelope:

    total leakage at 50 Pa = q50 × test envelope area
    q50 used               = total leakage / leakage envelope area here

For example, a mid terrace tested at 8.9 m³/h.m² over a 240.2 m² test envelope leaks 2138 m³/h at 50 Pa. Over the 131.7 m² leakage envelope here that is 16.2 m³/h.m². Entered as 8.9 without the test area, the building ventilation heat loss would be 420 W instead of 752 W, 44% lower. Results show the total leakage and the correction, and a warning is shown when the test area is missing. The same applies to any calculation that applies a test q50 to an envelope area: a test result without its envelope area is incomplete.

## Desktop version

[desktop/](desktop/) is a small Go program with the web app built in, about 8 MB to download. It serves the app to your own computer and shows it in a window of its own, drawn by the web view that comes with the system (with [Wails](https://wails.io)), in which the floor plan's top bar is the title bar. Where there is no web view it uses Chrome, Edge, Brave or Chromium if one is installed, and otherwise a tab in the default browser. Only the similar systems search needs the internet.

### Linux

Build it from this repository. You need git and [Go](https://go.dev/dl/) 1.26 or later (check with `go version`). It downloads the exact version that the project needs if yours is older.

The window needs GTK 4 and WebKitGTK 6.0, which recent desktops have. If yours does not, on Debian and Ubuntu: `sudo apt install libwebkitgtk-6.0-4`. Without them it opens in a browser instead.

1. Get the code:

       git clone https://github.com/TrystanLea/heatlossjs.git
       cd heatlossjs

2. Build the program and put it in `~/.local/bin`:

       mkdir -p ~/.local/bin
       CGO_ENABLED=0 go build -tags wails,purego -o ~/.local/bin/heatlossjs ./desktop

   Without `-tags wails,purego` it shows the app in a browser's window, as above.

3. Run it:

       heatlossjs

   If the command is not found, `~/.local/bin` is not on your `PATH`. Log out and back in, or run it as `~/.local/bin/heatlossjs`.

4. Optional, add it to the applications menu:

       heatlossjs -install

To update, run `git pull` in the `heatlossjs` folder and repeat step 2.

To try it without installing, or while changing the code, use `CGO_ENABLED=0 go run -tags wails,purego ./desktop` in the `heatlossjs` folder. The pages are built into the program, so stop it and run it again to see changes to them.

If you have a ready built download instead (`heatlossjs-linux-x86_64.tar.gz`, or `heatlossjs-linux-arm64.tar.gz` for ARM), it does not need Go. In the folder it is in:

    tar -xzf heatlossjs-linux-x86_64.tar.gz
    ./heatlossjs

### macOS

There are no ready built downloads for macOS for now. Build it as for Linux above, with git and Go: steps 1 and 2 give a `heatlossjs` command that opens the window with the WebKit that comes with macOS. As with other Mac apps, closing the window leaves it running, use Quit to stop it.

### Windows

Run `heatlossjs-windows.exe`. The window uses WebView2, which Windows 10 and 11 have.

### Using it

On Linux and Windows it stops when its window is closed. In a browser tab, stop it from the terminal, or the page that opens if there is none. The downloads are not from an identified developer, so macOS and Windows will ask for confirmation the first time.

*File* opens and saves plans on your computer with the system's dialogs. Beside it, the plan's name and a *Save* button (Ctrl+S) show when there are changes that are not saved, and the window asks before closing on them. *File > Save automatically* saves each change as it is made instead. A plan that has not been saved to a file yet is kept as you go, separately from those in your normal browser.

`-browser` uses the default browser instead of a window of its own. There, and in a browser's window where there is no web view, *Open* and *Save* work as on the website. Versions before the window of its own kept their autosaved plan in a browser's window: to carry on with it, open it once with the old version and *Save* it.

### Working on a file, with an AI agent or other programs

To design a house with an agent such as Claude Code, start it in a folder with your drawings and ask, for example: *Run `heatlossjs guide`, then work out the heat loss of this house from the drawings.* The guide tells it how to go about it, the file format, what to ask you and to keep a list of its assumptions.

`heatlossjs house.json` opens a window on a file, as does *File > Open*. Changes made to the file by another program show in the window straight away, so you can design by talking to an agent such as Claude Code and see and adjust the plan as it goes. Your changes in the window go to the file when you save them (Ctrl+S), so save before asking the agent for its next step. With *File > Save automatically* they go as you make them, which suits working with an agent best. If the file is changed while you have changes that are not saved, you are asked which version to keep. Undo works on changes from either side.

    heatlossjs new house.json           make a file with an empty plan
    heatlossjs house.json               open a window on it, and return
    heatlossjs calc house.json          heat loss, emitters, performance and warnings
    heatlossjs calc house.json -rooms   also what each room loses heat through
    heatlossjs calc house.json -json    all the figures, as JSON
    heatlossjs guide                    instructions for AI agents
    heatlossjs image house.json         picture of every floor, to house-plan.png

`calc` uses the same calculation as the web app. These files hold only the plan, under a `floorplan` key: a file saved from the website also has the generated calculation, which is removed at the first save. *Table view* opens the plan in the table view.

`image` needs no browser or screen. It shows the rooms with their heat loss over a grid of the coordinates in the file, so an agent can check its work against the drawings. `-floor "Ground floor"` gives one floor in more detail and `-edges` shows the edge numbers that wall settings go by.

Both point out outside walls that are closed in by the rooms around them, which the plan editor also marks, and lists under *Results*. These are usually a chimney breast, a gap wider than the plan's `wall_gap` or a room that has not been drawn, and add heat loss that is not there.

In a clone of this repository, keep your own houses in a `projects/` folder: git ignores it, so drawings and client details are not committed by accident.

On Windows the command is the full path to the program, `heatlossjs-windows.exe`.

To build the downloads for all systems into desktop/dist, with Go 1.26 or later: `desktop/build.sh`. They build without cgo, so one computer can build them all. Build the macOS ones on a Mac if they are for others, as they need signing there. On GitHub each push to master is tested, and the Linux and Windows downloads are built for the `stable` branch, and for a version tag, which adds them to a draft release. The macOS ones are left out there for now (`MACOS=no`), as GitHub's macOS runners were too busy to start. New files that the pages use have to be added to [embed.go](embed.go).

## Install on a web server

Only the [www/](www/) folder is for the web server. Clone the repository outside the web root and link to `www` from it. With Apache on Linux:

    sudo mkdir -p /opt/openenergymonitor
    sudo chown $USER /opt/openenergymonitor
    cd /opt/openenergymonitor
    git clone https://github.com/TrystanLea/heatlossjs.git
    sudo ln -s /opt/openenergymonitor/heatlossjs/www /var/www/heatlossjs

Then open `http://localhost/heatlossjs`, if `/var/www` is the web root. If it is `/var/www/html`, the default on Debian and Ubuntu, make the link there instead. Apache needs `Options FollowSymLinks` for the folder, which is also the default. To update, run `git pull` in `/opt/openenergymonitor/heatlossjs`.

### Moving an older install

Older versions were cloned straight into the web root. Move the clone out and put the link in its place, the address stays the same:

    sudo mkdir -p /opt/openenergymonitor
    sudo mv /var/www/heatlossjs /opt/openenergymonitor/heatlossjs
    cd /opt/openenergymonitor/heatlossjs
    git pull
    sudo ln -s /opt/openenergymonitor/heatlossjs/www /var/www/heatlossjs

## Table interface

The original, minimal version of the tool, where the elements of each room are typed into a table. Choose *Table view* in the floor plan builder to open the plan in it, or open `table.html` from a web server to start with an example.

![Table interface](heatlossjs.png)

### Use in your own page

In a page in `www`, load the heatloss.js tool with the following:

    <script src="lib/jquery-3.7.1.min.js"></script>
    <script src="lib/vue-3.5.47.global.prod.js"></script>
    
    <script type="text/javascript" src="examples/config_new.js"></script>
    <link rel="stylesheet" type="text/css" href="heatlossjs/style.css" />
    <div id="heatloss"></div>
    <script type="text/javascript" src="heatlossjs/ufh.js"></script>
    <script type="text/javascript" src="heatlossjs/calc.js"></script>
    <script>
    var cachev = 1;     // change to have browsers fetch a new version of the tool
    var config = null;
    $.getJSON("examples/heatlossjs_midterrace_24Jul1826.json", function(building) {
        config = building;
        // model.js starts the tool as it loads, from config
        var script = document.createElement("script");
        script.src = "heatlossjs/model.js?v="+cachev;
        document.body.appendChild(script);
    });
    </script>

The building is defined in the JSON file, here the [mid terrace example](www/examples/heatlossjs_midterrace_24Jul1826.json). Use *Save* in the tool to make one of your own.

### Examples with notes on input values

- [Mid Terrace house](https://trystanlea.org.uk/roombyroomheatloss2)
- [Bothy](https://trystanlea.org.uk/bothy)
- [Detached house](https://trystanlea.org.uk/house)

## Heatlossjs adaptations and forks

- **heatlossjsITA** An Italian adaptation of heatlossjs developed by @jumpjack. New features include taking into account different rates of heat loss from external walls depending on orientation as well as translation to Italian. https://github.com/jumpjack/heatlossjsITA
