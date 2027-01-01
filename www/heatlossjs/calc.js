// =========================================
// HeatLoss.js calculation, operates on the global config object
// =========================================

function calculate() {
    
    // Density x specific heat capacity of air, Wh/(m3.K): EN 12831-1:2017 B.2.8
    // (moist air at 18-22 °C at sea level is 0.334-0.339)
    var air_change_factor = 0.34

    config.house = {
        heatloss: 0,
        kwh: 0,
        total_heat_output: 0,
        internal_heat_balance: 0,
        total_area: 0,
        total_volume: 0,
        total_external_area: 0,
        total_external_boundary_area: 0,
        total_unheated_boundary_area: 0,
        total_ground_boundary_area: 0,
        ventilation_heat: 0,
        ventilation_heat_room: 0,
        ventilation_heat_zone: 0,
    };
    
    config.JK = 50;

    ventilation_defaults();
    
    config.heating_MWT *=1;
    if (config.heating_MWT==null || config.heating_MWT=='') config.heating_MWT = 0;
    
    // Pre calculate elements
    for (var z in config.elements) {
        var e = config.elements[z];
        if (e == false) continue;

        if (e.orientation==undefined) e.orientation = "";

        if (e.area!=undefined) {
            e.A = e.area
            e.width = 0;
            e.height = 0;
        } else {
            e.A = e.width * e.height
        }
        
        // Subtract windows and doors from wall and floor elements
        for (var i2 in config.elements) {
            var e2 = config.elements[i2]
            if (e2 == false) continue;
            
            if (e2.subtractfrom==z) {
                if (e2.area!=undefined) {
                    e2.A = e2.area
                } else {
                    e2.A = e2.width * e2.height
                }
                e.A -= e2.A
            }
        }
        
        // Calculate: heat loss rate, deltaT and heat loss
        e.uvalue = config.element_type[e.type].uvalue
        e.wk = e.A * e.uvalue
    }
    
    
    for (var z in config.rooms) {
        var room = config.rooms[z]
        
        room.wk = 0
        room.heat = 0
        room.kwh = 0
        room.A = 0

        room.total_external_area = 0;
        room.total_external_boundary_area = 0;
        room.total_unheated_boundary_area = 0;
        room.total_ground_boundary_area = 0;
        
        for (var i in room.elements) {
            var e = room.elements[i]
            if (e == false) continue;
            
            var WK = config.elements[e.id].wk;
            
            // Boundary temperature
            if (e.boundary==undefined) e.boundary = 'external'
            if (config.T[e.boundary]!=undefined) {
                e.temperature = config.T[e.boundary]
            } else if (config.rooms[e.boundary]!=undefined) {
                e.temperature = config.rooms[e.boundary].temperature
            }
            
            e.deltaT = room.temperature - e.temperature
            e.heat = WK * e.deltaT
                        
            e.kwh = WK * config.degreedays * 0.024
            if (e.boundary!='external' && e.boundary!='ground') e.kwh = 0
            
            room.wk += WK
            room.heat += e.heat
            room.kwh += e.kwh
            room.A += config.elements[e.id].A;
            
            if (e.boundary=='external') config.house.wk += WK
            else if (e.boundary=='unheated') config.house.wk += WK
            else if (e.boundary=='ground') config.house.wk += WK
            else if (config.rooms[e.boundary]!=undefined) {
                config.house.internal_heat_balance += e.heat  
            }
            // other custom boundaries e.g heated neighbour
            else config.house.wk += WK

            // Total envelope area
            if (e.boundary=='external') {
                config.house.total_external_area += config.elements[e.id].A
                config.house.total_external_boundary_area += config.elements[e.id].A
                room.total_external_area += config.elements[e.id].A
                room.total_external_boundary_area += config.elements[e.id].A
            }
            // include unhetaed areas
            if (e.boundary=='unheated') {
                config.house.total_external_area += config.elements[e.id].A
                config.house.total_unheated_boundary_area += config.elements[e.id].A
                room.total_external_area += config.elements[e.id].A
                room.total_unheated_boundary_area += config.elements[e.id].A
            }
            // include ground areas
            if (e.boundary=='ground') {
                config.house.total_external_area += config.elements[e.id].A
                config.house.total_ground_boundary_area += config.elements[e.id].A
                room.total_external_area += config.elements[e.id].A
                room.total_ground_boundary_area += config.elements[e.id].A
            }
        }

        // Print to console total room areas
        console.log("Room: "+z+" Area: "+room.A.toFixed(1)+"  Envelope area: "+room.total_external_area.toFixed(1)+" External boundary area: "+room.total_external_boundary_area.toFixed(1)+" Unheated Area: "+room.total_unheated_boundary_area.toFixed(1)+" Ground Area: "+room.total_ground_boundary_area.toFixed(1));

        // Leakage envelope area used by the EN 12831 ventilation calculation,
        // made up of the boundaries selected in config.ventilation.envelope
        room.envelope_area = 0;
        for (var i in room.elements) {
            var e = room.elements[i]
            if (e == false) continue;
            if (config.ventilation.envelope[e.boundary]) room.envelope_area += config.elements[e.id].A;
        }

        if (room.area==undefined) room.area = 0;

        if (room.width>0 && room.length>0) {
            room.area = room.width * room.length
        }
        room.volume = room.area * room.height

        config.house.total_area += room.area
        config.house.total_volume += room.volume
    }

    // ----------------------------------------------------------------------------------------
    // Ventilation and infiltration air volume flows (m3/h) for each room
    // ----------------------------------------------------------------------------------------
    if (config.ventilation_method=="en12831") {
        ventilation_en12831();
    }

    for (var z in config.rooms) {
        var room = config.rooms[z]

        var deltaT = room.temperature - config.T.external

        // Design heat loss and annual demand use different flows for EN 12831:
        // the room value (with orientation factor) or the zone value for the design heat loss,
        // and the zone value (the building average) for the annual demand.
        var qv_heat = 0, qv_kwh = 0;
        if (config.ventilation_method=="en12831") {
            qv_heat = config.ventilation.room_heat_basis=="zone" ? room.vent.qv_zone : room.vent.qv_room;
            qv_kwh = room.vent.qv_zone;
            room.vent.heat_room = air_change_factor * room.vent.qv_room * deltaT;
            room.vent.heat_zone = air_change_factor * room.vent.qv_zone * deltaT;
            config.house.ventilation_heat_room += room.vent.heat_room;
            config.house.ventilation_heat_zone += room.vent.heat_zone;
        } else {
            qv_heat = room.air_change_an_hour * room.volume;
            qv_kwh = qv_heat;
        }

        var infiltration_wk = air_change_factor * qv_heat
        room.wk += infiltration_wk
        config.house.wk += infiltration_wk

        room.infiltration_heat = infiltration_wk * deltaT
        room.heat += room.infiltration_heat
        config.house.ventilation_heat += room.infiltration_heat

        var infiltration_kwh = air_change_factor * qv_kwh * config.degreedays * 0.024
        room.kwh += infiltration_kwh

        // ----------------------------------------------------------------------------------------
        // Radiators
        // ----------------------------------------------------------------------------------------
        room.total_radiator_output = 0;
        
        if (room.radiators==undefined) room.radiators = [];
        
        for (var i in room.radiators) {
           var rad = room.radiators[i]
           
           if (rad.model==undefined) rad.model="pow"
           if (rad.heat50k==undefined) rad.heat50k = 1000
           
           rad.heat = radiator_heat(rad, config.heating_MWT, room.temperature)
           
           room.total_radiator_output += rad.heat
        }
        
        // ----------------------------------------------------------------------------------------
        // Under floor heating, see ufh.js
        // ----------------------------------------------------------------------------------------
        room.total_ufh_output = 0;
        
        if (room.ufh==undefined) room.ufh = [];
        
        for (var i in room.ufh) {
           var ufh = room.ufh[i]
           
           for (var k in UFH_DEFAULTS) if (ufh[k]==undefined) ufh[k] = UFH_DEFAULTS[k];
           
           ufh.heat = ufh_heat(ufh, config.heating_MWT, room.temperature);

           room.total_ufh_output += ufh.heat
        }
        
        room.total_heat_output = room.total_radiator_output + room.total_ufh_output
        
        config.house.heatloss += room.heat
        config.house.kwh += room.kwh
        config.house.total_heat_output += room.total_heat_output
        
        if (room.energy==undefined) room.energy = room.temperature * config.JK;
        room.energy += ( -room.heat + room.total_heat_output) * 0.01
    }
    
    // Building heat load: the room heat losses add up to this, except for EN 12831 with
    // the room ventilation values, where the whole building uses the zone ventilation instead
    config.house.building_heatloss = config.house.heatloss;
    if (config.ventilation_method=="en12831") {
        config.house.building_heatloss += config.house.ventilation_heat_zone - config.house.ventilation_heat;
    }

    // Flow temperature needed for the mean water temperature
    var heatpump_deltaT = config.house.total_heat_output / ((config.heatpump_flow_rate / 60)*4150)
    config.heatpump_flow_temperature = config.heating_MWT + 0.5*heatpump_deltaT;
    
    // Annual performance from the manufacturer's declared SCOP
    performance_defaults();
    config.house.scop = scop_performance();
}

// =========================================
// Emitter output (W) at a mean water temperature and room temperature
// =========================================
function radiator_heat(rad, MWT, room_temperature) {
    if (rad.model=="linear") return rad.m * MWT + rad.c;
    if (rad.model=="fancoil") return Math.max(fan_coil_wk(rad) * (MWT - room_temperature), 0);
    return rad.heat50k * Math.pow((MWT - room_temperature) / 50, 1.3);
}

// Fan coils: the fan keeps the air flow constant, so the output is close to proportional to the mean
// water to room temperature difference. wk is the output in W/K at each fan speed, from a datasheet
// rating: e.g 1460 W with 45/40 C water and 20 C air is 1460 / (42.5 - 20) = 64.9 W/K
var FAN_SPEEDS = ["low","medium","high"];

function fan_coil_wk(rad) {
    return 1*(rad.wk || {})[rad.speed || "low"] || 0;
}

// A new fan coil. The example is an Olimpia Splendid Bi2 Smart S1 SL 600, from its 45/40 C ratings. fan: W
function default_fan_coil() {
    return { name: "Fan coil 1159x579", model: "fancoil", speed: "low", wk: { low: 64.9, medium: 95.1, high: 115.6 }, fan: { low: 7, medium: 11, high: 20 } };
}

// =========================================
// Annual performance prediction from the manufacturer's SCOP
// =========================================
// SCOP declared to MCS for the Vaillant aroTHERM plus (EN 14825, average climate) at flow
// temperatures of 35 to 55 C in 1 C steps, by nominal size in kW.
// Source: MCS product directory, via the heatpumpmonitor.org performance analysis.
var AROTHERM_SCOP = [
    { kw: 3.5, scop: [4.41,4.34,4.26,4.18,4.11,4.03,3.95,3.88,3.80,3.72,3.65,3.59,3.54,3.48,3.43,3.37,3.32,3.27,3.21,3.16,3.10] },
    { kw: 5,   scop: [4.48,4.41,4.34,4.27,4.20,4.13,4.05,3.98,3.91,3.84,3.77,3.70,3.63,3.56,3.48,3.41,3.34,3.27,3.20,3.13,3.06] },
    { kw: 7,   scop: [4.36,4.32,4.27,4.23,4.18,4.13,4.09,4.04,4.00,3.95,3.91,3.85,3.80,3.75,3.70,3.65,3.60,3.54,3.49,3.44,3.39] },
    { kw: 10,  scop: [5.03,4.94,4.85,4.76,4.67,4.58,4.49,4.40,4.31,4.22,4.13,4.07,4.02,3.96,3.91,3.85,3.80,3.74,3.69,3.63,3.58] },
    { kw: 12,  scop: [4.88,4.81,4.75,4.68,4.61,4.55,4.48,4.41,4.35,4.28,4.21,4.15,4.10,4.04,3.98,3.92,3.86,3.80,3.74,3.69,3.63] }
];
var AROTHERM_SCOP_MIN_FLOW = 35;

// Fills in missing settings on cfg (default: the global config), as ventilation_defaults
function performance_defaults(cfg) {
    if (cfg==undefined) cfg = config;
    if (cfg.heatpump_size==undefined) cfg.heatpump_size = "auto";  // nominal kW, or "auto": smallest that covers the heat loss
    if (cfg.hot_water_kwh==undefined) cfg.hot_water_kwh = "";      // kWh/yr of heat, blank: estimated from the floor area
    if (cfg.hot_water_temperature==undefined) cfg.hot_water_temperature = 50; // cylinder target, C
}

// SCOP at a flow temperature. Below 35 C the 35 C value is used, above 55 C none is declared: null
function arotherm_scop_at(scop, flow) {
    var x = Math.max(flow - AROTHERM_SCOP_MIN_FLOW, 0);
    if (!(x<=scop.length-1)) return null;
    var i = Math.min(Math.floor(x), scop.length-2);
    return scop[i] + (scop[i+1]-scop[i]) * (x-i);
}

// Hot water heat demand, kWh/yr: SAP occupancy and volume (25 l/person + 36 l a day, raised 37 K)
// plus 1.5 kWh a day of cylinder standing loss
function estimate_hot_water_kwh(floor_area) {
    if (!(floor_area>0)) return 0;
    var a = Math.max(floor_area - 13.9, 0);
    var occupancy = 1 + 1.76 * (1 - Math.exp(-0.000349*a*a)) + 0.0013*a;
    return 365 * ((25*occupancy + 36) * 4.18 * 37 / 3600 + 1.5);
}

// Same method as the manufacturer SCOP estimate on heatpumpmonitor.org: space heating at the
// SCOP for the design flow temperature, hot water at the SCOP for the cylinder target + 5 K,
// weighted by the annual heat
function scop_performance() {
    var load_kw = config.house.building_heatloss * 0.001;

    var unit = null;
    for (var i in AROTHERM_SCOP) {
        var u = AROTHERM_SCOP[i];
        if (config.heatpump_size=="auto" ? u.kw>=load_kw : u.kw==1*config.heatpump_size) { unit = u; break; }
    }
    if (unit==null) unit = AROTHERM_SCOP[AROTHERM_SCOP.length-1];

    var r = {
        kw: unit.kw,
        undersized: unit.kw<load_kw,
        space_scop: arotherm_scop_at(unit.scop, config.heatpump_flow_temperature),
        water_scop: arotherm_scop_at(unit.scop, 1*config.hot_water_temperature + 5),
        space_kwh: Math.max(config.house.kwh, 0),
        water_estimated: config.hot_water_kwh===""
    };
    r.water_kwh = r.water_estimated ? estimate_hot_water_kwh(config.house.total_area) : Math.max(1*config.hot_water_kwh || 0, 0);
    r.space_elec = r.space_scop===null ? null : r.space_kwh / r.space_scop;
    r.water_elec = r.water_kwh==0 ? 0 : (r.water_scop===null ? null : r.water_kwh / r.water_scop);

    r.elec_kwh = r.space_elec===null || r.water_elec===null ? null : r.space_elec + r.water_elec;
    r.spf = r.elec_kwh>0 ? (r.space_kwh + r.water_kwh) / r.elec_kwh : null;
    return r;
}

// =========================================
// Ventilation settings
// =========================================
// config.ventilation_method:
//   "ach"      air change rate entered for each room (original method)
//   "en12831"  EN 12831-1:2017 ventilation heat loss from the building air permeability
//
// Old files without these settings keep using the per room air change rates.
// Fills in missing settings on cfg (default: the global config). Also used by the
// floor plan builder on its plan, where rooms is an array rather than an object.
function ventilation_defaults(cfg) {
    if (cfg==undefined) cfg = config;
    if (cfg.ventilation_method==undefined) cfg.ventilation_method = "ach";
    if (cfg.ventilation==undefined) cfg.ventilation = {};
    var v = cfg.ventilation;

    // The MCS air permeability estimate has been removed, a test result is required.
    // Files saved with it never had a test result entered, the q50 saved with them was an unused default.
    if (v.air_permeability_method!==undefined) {
        if (v.air_permeability_method=="mcs") v.q50 = null;
        delete v.air_permeability_method;
        delete v.bedrooms;
    }

    var defaults = {
        q50: null,                 // m3/h.m2 @ 50 Pa, air permeability test result (required)
        test_envelope_area: 0,     // m2, envelope area used in the test (0: same as the envelope area here, no correction)
        small_openings_area: 0,    // cm2, small openings sealed during the test, e.g. letterbox, cat flap (formula 32)
        fqv_table: true,           // fqv from Table B.8 (shielding, zone height, exposed facades), false: fqv entered
        shielding: "normal",       // Table B.8: "intensive", "normal" or "none"
        zone_height: "10",         // Table B.8 zone height band: "5" up to 5 m, "10" 5-10 m, "20" 10-20 m, "more" over 20 m
        above_50m: false,          // Table B.8: zone more than 50 m above ground level
        fqv: 0.05,                 // volume flow ratio, Table B.8
        atd_method: "B1",          // trickle vent (ATD) design flows, B.2.12: "B1" entered for each room (qv_ATD),
                                   // "B2" zone total (atd_total_z) shared by volume between the rooms with ATDs (has_ATD),
                                   // "B3" zone total not known, estimated as 0.3 /h x zone volume and shared the same way
        atd_total_z: 0,            // m3/h, zone total design flow of the ATDs for "B2"
        ffac: 8,                   // adjustment for the number of exposed facades: 12 for 1, 8 for more than 1
        fdir: 2,                   // orientation factor, B.2.14
        room_heat_basis: "room",   // room heat loss from the "room" (formula 17) or "zone" (formula 16) flow
        heat_recovery: 0,          // %, heat recovery efficiency of mechanical supply air (e.g MVHR) at the design external temperature
                                   // (formula 37), 0 for none. Lower than rated if frost protection or defrost reduces or bypasses it
        envelope: { external: true, ground: true, unheated: true }  // boundaries that make up the leakage envelope
    };
    // Files from before the Table B.8 lookup: a saved fqv other than 0.05 was entered, keep it.
    // 0.05 is the table value for the default shielding and zone height, with 1 or more exposed facades.
    if (v.fqv_table===undefined) v.fqv_table = v.fqv===undefined || v.fqv===null || 1*v.fqv==0.05;
    for (var z in defaults) {
        if (v[z]==undefined) v[z] = JSON.parse(JSON.stringify(defaults[z]));
    }
    if (v.fqv_table) v.fqv = ventilation_fqv_table_B8(v);
    // Leakage envelope (6.3.3.6): surfaces to external air and to unheated spaces, and floors to the ground
    // when the air test included them. Not surfaces to neighbouring heated buildings.
    // Only new files get unheated by default: older files often entered party walls as unheated,
    // from before the neighbour boundary, so a saved envelope setting is kept as it is.
    if (v.envelope==null || typeof v.envelope!="object") v.envelope = { external: true, ground: true, unheated: true };
    for (var z in cfg.rooms) {
        var room = cfg.rooms[z];
        if (room.n_min==undefined) room.n_min = 0.5;   // minimum air change rate (1/h)
        if (room.qv_ATD==undefined) room.qv_ATD = 0;   // design air flow of air terminal devices, e.g trickle vents (m3/h)
        if (room.has_ATD==undefined) room.has_ATD = 1*room.qv_ATD>0;  // room has ATDs, for the B.2 and B.3 estimates
        if (room.qv_exh==undefined) room.qv_exh = 0;   // mechanical extract air flow (m3/h)
        if (room.qv_comb==undefined) room.qv_comb = 0; // combustion air flow, e.g open fire (m3/h)
        if (room.qv_sup==undefined) room.qv_sup = 0;   // mechanical supply air flow, e.g MVHR (m3/h)
    }
}

// =========================================
// EN 12831-1:2017 Table B.8: volume flow ratio fqv,z, default values
// From the number of exposed facades (ffac 12: one, Table B.9), the height of the zone above
// ground level (over 50 m), the shielding and the zone height band.
// =========================================
function ventilation_fqv_table_B8(v) {
    var band = { "5": 0, "10": 1, "20": 2, "more": 3 }[v.zone_height];
    if (band===undefined) band = 1;
    var row;
    if (1*v.ffac==12) {
        row = [0.03, 0.05, 0.08, 0.11];
    } else if (v.above_50m) {
        row = [0.09, 0.09, 0.09, 0.11];
    } else {
        row = {
            intensive: [0.03, 0.05, 0.08, 0.11],
            normal:    [0.05, 0.05, 0.08, 0.11],
            none:      [0.07, 0.07, 0.08, 0.11]
        }[v.shielding] || [0.05, 0.05, 0.08, 0.11];
    }
    return row[band];
}

// =========================================
// EN 12831-1:2017 ventilation calculation (6.3.3.3, standard method)
// Port of https://openenergymonitor.org/tools/ventilation_12831
// The whole building is treated as one ventilation zone with no open windows.
// Mechanical supply air enters at the temperature after heat recovery, which is set from the
// extract air temperature (the extract-flow weighted mean of the room temperatures), formulas 37 and 38.
// Transfer air: a room that has more air extracted (or burnt) than supplied to it is taken to get the
// difference from other rooms. Which rooms is not known here, so it arrives at a mean temperature:
// of the rooms with more air supplied than extracted, weighted by that surplus, and for any part the
// supply does not cover, of the rooms the outside air comes into, weighted by their leakage and ATD flow.
// Sets room.vent.qv_room (formula 17) and room.vent.qv_zone (formula 16) in m3/h, as equivalent
// external air flows: the supply air term qv_sup.(T_int - T_sup) is added as qv_sup.(T_int - T_sup)/(T_int - T_e),
// and the transfer air term the same way.
// =========================================
function ventilation_en12831() {
    var v = config.ventilation;
    var house = config.house;

    var V_z = 0;           // zone volume (m3)
    var A_env_z = 0;       // zone envelope area (m2)
    var qv_exh_z = 0;      // formula 25
    var qv_comb_z = 0;     // formula 26
    var qv_sup_z = 0;      // formula 27
    var qv_ATD_design_z = 0; // formula B.1
    var n_rooms = 0;

    for (var z in config.rooms) {
        var room = config.rooms[z];
        V_z += room.volume;
        A_env_z += room.envelope_area;
        qv_exh_z += 1*room.qv_exh || 0;
        qv_comb_z += 1*room.qv_comb || 0;
        qv_sup_z += 1*room.qv_sup || 0;
        n_rooms++;
    }

    // ------------------------------------------------------------------------------------
    // B.2.12 Design air flows of the external ATDs (e.g trickle vents)
    // ------------------------------------------------------------------------------------
    // B.1: entered for each room, the zone total is their sum.
    // B.2: a zone total, shared between the rooms with ATDs in proportion to their volume.
    // B.3: the zone total not known, taken as 0.3 /h x the zone volume (all rooms), shared as in B.2.
    var atd_method = v.atd_method=="B2" || v.atd_method=="B3" ? v.atd_method : "B1";
    var ATD = {};
    var atd_total_estimated = null, V_ATD = 0;
    if (atd_method=="B1") {
        for (var z in config.rooms) ATD[z] = Math.max(1*config.rooms[z].qv_ATD || 0, 0);
    } else {
        atd_total_estimated = atd_method=="B3" ? 0.3 * V_z : Math.max(1*v.atd_total_z || 0, 0);
        for (var z in config.rooms) if (config.rooms[z].has_ATD) V_ATD += config.rooms[z].volume;
        for (var z in config.rooms) {
            var room = config.rooms[z];
            ATD[z] = room.has_ATD && V_ATD>0 ? (room.volume / V_ATD) * atd_total_estimated : 0;
        }
    }
    for (var z in ATD) qv_ATD_design_z += ATD[z];

    // ------------------------------------------------------------------------------------
    // Air permeability at 50 Pa, m3/h per m2 of envelope area
    // ------------------------------------------------------------------------------------
    // A test measures the building's total leakage at 50 Pa. Its q50 is that total divided by the
    // envelope area the tester used, often with party walls and the ground floor included, which can
    // be much larger than the leakage envelope here. The total is kept: q50 x test envelope area,
    // spread over the envelope here. Used unchanged, the q50 counts only part of the measured leakage.
    // Without a test result there is no infiltration, only the minimum air flows: flagged as missing_q50.
    // A test result without the test envelope area is used unchanged and flagged as uncorrected.
    // Formula 32: small openings sealed during the test add 2 m3/h at 50 Pa for each cm2 of opening,
    // added to the measured total leakage before it is spread over the envelope here (formula 31).
    var missing_q50 = !(1*v.q50>0);
    var q_env50 = missing_q50 ? 0 : 1*v.q50;
    var test_area = 1*v.test_envelope_area>0 ? 1*v.test_envelope_area : 0;
    var corrected = !missing_q50 && test_area>0 && A_env_z>0;
    if (corrected) q_env50 = q_env50 * test_area / A_env_z;
    var small_open_50 = missing_q50 ? 0 : 2 * Math.max(1*v.small_openings_area || 0, 0);
    if (small_open_50>0 && A_env_z>0) q_env50 += small_open_50 / A_env_z;

    var fqv_z = v.fqv_table ? ventilation_fqv_table_B8(v) : 1*v.fqv;
    var ffac_z = 1*v.ffac;
    var fdir_z = 1*v.fdir;

    // ratio between the minimum air flows of the single rooms and the resulting air flow of the zone
    // 1 for a single room, 0.5 for more than one room (B.2.9, Table B.5)
    var fi_z = n_rooms>1 ? 0.5 : 1.0;

    // Pressure exponent for leakages (B.2.13)
    var v_leak_z = 0.67;

    // Formula 30: ATD air flow at 50 Pa, design pressure difference of the ATDs taken as 4 Pa (B.2.12)
    var qv_ATD_50_z = qv_ATD_design_z * Math.pow(50 / 4, v_leak_z);

    // Formula 22: ATD authority
    var a_ATD_z = (qv_ATD_50_z + q_env50 * A_env_z)>0 ? qv_ATD_50_z / (qv_ATD_50_z + q_env50 * A_env_z) : 0;

    // Formula 29: adjustment for the additional pressure difference due to unbalanced ventilation
    var fe_z = 1;
    var leak_50_z = q_env50 * A_env_z + qv_ATD_50_z;
    if (leak_50_z>0 && fqv_z>0) {
        var fe_z_part = (qv_exh_z + qv_comb_z - qv_sup_z) / leak_50_z;
        fe_z = 1 / (1 + (ffac_z / fqv_z) * Math.pow(fe_z_part, 2));
    }

    // 6.3.3.3.5 Air flow through additional infiltration into the zone
    var qv_inf_add_z = leak_50_z * fqv_z * fe_z;

    // 6.3.3.3.4 External air flow into the zone through the building envelope
    var qv_env_z = Math.max(qv_exh_z + qv_comb_z - qv_sup_z, 0) + qv_inf_add_z;

    // Formula 21: external air flow into the zone through ATDs
    var qv_ATD_z = a_ATD_z * qv_env_z;

    // Formula 20: external air flow into the zone through leakages
    var qv_leak_z = (1 - a_ATD_z) * qv_env_z;

    // Supply air temperature after heat recovery
    // Formula 38: extract air temperature, the extract-flow weighted mean room temperature.
    // Without extract air there is no heat to recover: taken as T_e, so supply air enters at T_e
    var T_e = config.T.external;
    var sum_wT = 0;
    for (var z in config.rooms) {
        var room = config.rooms[z];
        sum_wT += (1*room.qv_exh || 0) * room.temperature;
    }
    var T_extract = qv_exh_z>0 ? sum_wT / qv_exh_z : T_e;
    var eta_rec = Math.min(Math.max((1*v.heat_recovery || 0) / 100, 0), 1);
    var T_sup = T_e + eta_rec * (T_extract - T_e);

    // External air flow into each room through leakages and ATDs (formula 19), and its mechanical air flows
    var R = {};
    for (var z in config.rooms) {
        var room = config.rooms[z];
        var r = R[z] = {
            exh: 1*room.qv_exh || 0,
            comb: 1*room.qv_comb || 0,
            sup: 1*room.qv_sup || 0
        };
        var leak_i = A_env_z>0 ? qv_leak_z * (room.envelope_area / A_env_z) : 0;
        var ATD_i = qv_ATD_design_z>0 ? qv_ATD_z * (ATD[z] / qv_ATD_design_z) : 0;
        r.leak_ATD = leak_i + ATD_i;
        // air taken from the room that is not supplied to it comes in as transfer air,
        // air supplied to it that is not taken out moves on to other rooms
        r.transfer = Math.max(r.exh + r.comb - r.sup, 0);
        r.surplus = Math.max(r.sup - r.exh - r.comb, 0);
    }

    // Temperature of the transfer air
    var S = 0, S_T = 0, D = 0, L = 0, L_T = 0;
    for (var z in config.rooms) {
        var T_i = config.rooms[z].temperature;
        S += R[z].surplus; S_T += R[z].surplus * T_i;
        D += R[z].transfer;
        if (R[z].transfer==0) { L += R[z].leak_ATD; L_T += R[z].leak_ATD * T_i; }
    }
    var T_transfer = T_extract;
    if (D>0) {
        var from_supply = Math.min(S, D), from_outside = D - from_supply;
        var T_S = S>0 ? S_T / S : T_extract;
        var T_L = L>0 ? L_T / L : T_extract;
        T_transfer = (from_supply * T_S + from_outside * T_L) / D;
    }

    for (var z in config.rooms) {
        var room = config.rooms[z];
        var qv_exh_i = R[z].exh;
        var qv_comb_i = R[z].comb;
        var qv_sup_i = R[z].sup;
        var qv_transfer_ij = R[z].transfer;
        var qv_leak_ATD_i = R[z].leak_ATD;

        // 6.3.3.3.2 External air flow into the room through the building envelope (with orientation factor)
        var qv_env_i = 0;
        if (qv_env_z>0) {
            qv_env_i = (qv_inf_add_z / qv_env_z) * Math.min(qv_env_z, qv_leak_ATD_i * fdir_z)
                     + ((qv_env_z - qv_inf_add_z) / qv_env_z) * qv_leak_ATD_i;
        }

        // Minimum air flow
        var qv_min_i = (1*room.n_min || 0) * room.volume;

        // 6.3.3.3.3 Technical air flow into the room
        var qv_techn_i = Math.max(qv_sup_i + qv_transfer_ij, qv_exh_i + qv_comb_i);

        // Supply and transfer air terms as equivalent external air flows.
        // Transfer air warmer than the room lowers its heat loss, as in formula 17
        var dT_i = room.temperature - T_e;
        var qv_sup_eq_i = dT_i>0 ? qv_sup_i * (room.temperature - T_sup) / dT_i : 0;
        var qv_transfer_eq_i = dT_i>0 ? qv_transfer_ij * (room.temperature - T_transfer) / dT_i : 0;

        // Formula 17 (room) and 16 (zone)
        var qv_room_base = Math.max(qv_env_i, qv_min_i - qv_techn_i);
        var qv_zone_base = Math.max(qv_leak_ATD_i, fi_z * qv_min_i - qv_techn_i);
        var qv_room = qv_room_base + qv_sup_eq_i + qv_transfer_eq_i;
        var qv_zone = qv_zone_base + qv_sup_eq_i + qv_transfer_eq_i;

        room.vent = {
            qv_ATD_design: ATD[z],
            qv_leak_ATD: qv_leak_ATD_i,
            qv_env: qv_env_i,
            qv_min: qv_min_i,
            qv_sup: qv_sup_i,
            qv_sup_eq: qv_sup_eq_i,
            qv_transfer: qv_transfer_ij,
            qv_transfer_eq: qv_transfer_eq_i,
            qv_room: qv_room,
            qv_zone: qv_zone,
            ach_room: room.volume>0 ? qv_room / room.volume : 0,
            ach_zone: room.volume>0 ? qv_zone / room.volume : 0,
            min_room: qv_min_i - qv_techn_i > qv_env_i,
            min_zone: fi_z * qv_min_i - qv_techn_i > qv_leak_ATD_i,
            heat_room: 0,
            heat_zone: 0
        };
    }

    house.vent = {
        missing_q50: missing_q50,
        uncorrected: !missing_q50 && !corrected,   // test result used without the test envelope correction
        q50_test: missing_q50 ? null : 1*v.q50,     // as on the test report
        test_envelope_area: test_area>0 ? test_area : null,
        leak50: q_env50 * A_env_z,                  // total leakage through the envelope at 50 Pa (m3/h), small openings included
        small_openings_50: small_open_50,           // small openings sealed during the test, at 50 Pa (m3/h), formula 32
        correction: corrected ? q_env50 / v.q50 : null,
        envelope_area: A_env_z,
        q_env50: q_env50,
        n50: V_z>0 ? q_env50 * A_env_z / V_z : 0,
        fi_z: fi_z,
        fqv: fqv_z,
        fe_z: fe_z,
        qv_ATD_design_z: qv_ATD_design_z,
        atd_method: atd_method,
        atd_total_estimated: atd_total_estimated,   // zone total for B.2 or B.3, null for B.1
        atd_no_rooms: atd_method!="B1" && atd_total_estimated>0 && !(V_ATD>0),  // a zone total with no rooms ticked for it
        qv_env_z: qv_env_z,
        qv_sup_z: qv_sup_z,
        qv_exh_z: qv_exh_z,
        T_extract: T_extract,
        T_sup: T_sup,
        qv_transfer_z: D,
        T_transfer: T_transfer,
        ach_z: V_z>0 ? qv_env_z / V_z : 0
    };
}
