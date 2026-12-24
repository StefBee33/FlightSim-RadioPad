// SPDX-FileCopyrightText: 2026/2027 StefBee33
// SPDX-License-Identifier: GPL-3.0-or-later
// See LICENSE and LICENSE-NOTICE.md; for the SimConnect additional permission see SIMCONNECT-EXCEPTION.txt.

// Portable one-pass radio test. Standard library only.
package main

import (
	"bytes"
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/url"
	"regexp"
	"strconv"
	"strings"
	"sync"
	"time"
)

var preflight = context.Background()
var root = "http://127.0.0.1:8086/api/v3/"

const prefix = "sim/cockpit2/radios/actuators/"

var names = []string{"com1_frequency_hz_833", "com1_standby_frequency_hz_833", "com2_frequency_hz_833", "com2_standby_frequency_hz_833", "nav1_frequency_hz", "nav1_standby_frequency_hz", "nav2_frequency_hz", "nav2_standby_frequency_hz", "sim/aircraft/view/acf_ICAO", "sim/aircraft/view/acf_relative_path"}
var xpDMERefs = []string{prefix + "DME_slave_source", prefix + "dme_frequency_hz", "sim/cockpit2/radios/indicators/dme_nav_id", "sim/cockpit2/radios/indicators/dme_has_dme", "sim/cockpit2/radios/indicators/dme_dme_distance_nm"}
var baroRefs = []string{
	"sim/cockpit2/gauges/actuators/barometer_setting_in_hg_pilot",
	"sim/cockpit2/gauges/actuators/barometer_setting_is_std_pilot",
}

const xpSTDCommand = "sim/instruments/barometer_std"

const xpIdentRef = "sim/cockpit2/radios/indicators/transponder_id"
const xpIdentCommand = "sim/transponder/transponder_ident"

var xpdrRefs = []string{prefix + "transponder_code", prefix + "transponder_mode"}
var audioRefs = []string{"audio_selection_com1", "audio_selection_com2", "audio_com_selection", "audio_selection_com_auto"}
var commands = []string{"sim/radios/com1_standy_flip", "sim/radios/com2_standy_flip", "sim/radios/nav1_standy_flip", "sim/radios/nav2_standy_flip"}
var httpClient = &http.Client{Transport: &http.Transport{Proxy: nil, MaxIdleConnsPerHost: 4}, Timeout: 1500 * time.Millisecond, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}

func call(method, path, body string, out any) error {
	return callContext(preflight, method, path, body, out)
}
func callContext(ctx context.Context, method, path, body string, out any) error {
	req, e := http.NewRequestWithContext(ctx, method, root+path, strings.NewReader(body))
	if e != nil {
		return e
	}
	req.Header.Set("Content-Type", "application/json")
	r, e := httpClient.Do(req)
	if e != nil {
		return e
	}
	defer r.Body.Close()
	if r.StatusCode < 200 || r.StatusCode >= 300 {
		var msg struct {
			ErrorCode string `json:"error_code"`
		}
		_ = json.NewDecoder(io.LimitReader(r.Body, 2048)).Decode(&msg)
		code := ""
		if regexp.MustCompile(`^[a-zA-Z0-9_-]{1,64}$`).MatchString(msg.ErrorCode) {
			code = " (" + msg.ErrorCode + ")"
		}
		return fmt.Errorf("%s %s: HTTP %d%s", method, strings.Split(path, "?")[0], r.StatusCode, code)
	}
	if out == nil {
		return nil
	}
	if r.ContentLength < 0 {
		// An API response is one JSON object. Do not wait for a keep-alive
		// connection to close after receiving its complete object.
		if err := json.NewDecoder(io.LimitReader(r.Body, 65536)).Decode(out); err != nil {
			return fmt.Errorf("reading %s: %w", strings.Split(path, "?")[0], err)
		}
		return nil
	}
	b, e := io.ReadAll(io.LimitReader(r.Body, 65537))
	if e != nil {
		return fmt.Errorf("reading %s: %w", strings.Split(path, "?")[0], e)
	}
	if len(b) > 65536 {
		return fmt.Errorf("unreadable response")
	}
	return json.Unmarshal(b, out)
}
func resolve(kind string, ns []string) ([]uint64, error) {
	q := url.Values{}
	for _, n := range ns {
		q.Add("filter[name]", n)
	}
	var r struct {
		Data []struct {
			ID         uint64
			Name       string
			Value_type string
		}
	}
	if e := call("GET", kind+"?"+q.Encode(), "", &r); e != nil {
		return nil, e
	}
	ids := make([]uint64, len(ns))
	seen := map[uint64]bool{}
	for i, n := range ns {
		for _, row := range r.Data {
			if row.Name != n {
				continue
			}
			if row.ID == 0 || seen[row.ID] {
				return nil, fmt.Errorf("ambiguous %s", n)
			}
			if kind == "datarefs" {
				want := "int"
				if (n == names[8] || n == names[9]) || n == xpDMERefs[2] {
					want = "data"
				}
				if n == xpDMERefs[4] || n == baroRefs[0] {
					want = "float"
				}
				if row.Value_type != want {
					return nil, fmt.Errorf("unexpected type for %s", n)
				}
			}
			ids[i] = row.ID
			seen[row.ID] = true
		}
		if ids[i] == 0 {
			return nil, fmt.Errorf("missing %s", n)
		}
	}
	return ids, nil
}

type api struct {
	baroIDs               []uint64
	baroLatest            baroPanel
	stdCommand            uint64
	dmeIDs                []uint64
	dmeLatest             dmeSample
	refs, cmd             []uint64
	latest                audioPanel
	xpdrIDs               []uint64
	transponder           xpdrPanel
	identLatest           identPanel
	identID, identCommand uint64
}

func valuePath(id uint64) string { return fmt.Sprintf("datarefs/%d/value", id) }
func valid(i, n int) bool {
	if i >= 4 {
		return n >= 10800 && n <= 11795 && n%5 == 0
	}
	r := n % 25
	return n >= 118000 && n <= 136990 && (r == 0 || r == 5 || r == 10 || r == 15)
}

// Read at most four local GETs at once. All writes still use guarded,
// serial operations; no command is issued by the snapshot reader.
func readXPValues(ctx context.Context, refs []uint64) ([]json.RawMessage, []error) {
	values := make([]json.RawMessage, len(refs))
	errs := make([]error, len(refs))
	var wg sync.WaitGroup
	for worker := 0; worker < 4 && worker < len(refs); worker++ {
		wg.Add(1)
		go func(offset int) {
			defer wg.Done()
			for i := offset; i < len(refs); i += 4 {
				var v struct{ Data json.RawMessage }
				errs[i] = callContext(ctx, "GET", valuePath(refs[i]), "", &v)
				values[i] = v.Data
			}
		}(worker)
	}
	wg.Wait()
	return values, errs
}

func (a *api) read() (panel, error) {
	var p panel
	var av [4]int
	a.latest = audioPanel{}
	a.dmeLatest = dmeSample{}
	a.transponder = xpdrPanel{}
	a.identLatest = identPanel{}
	a.baroLatest = baroPanel{}
	start := time.Now()
	ctx, cancel := context.WithTimeout(preflight, 2*time.Second)
	defer cancel()
	values, errs := readXPValues(ctx, a.refs)
	for i, data := range values {
		if errs[i] != nil {
			return p, errs[i]
		}
		switch {
		case i < 8:
			n, e := strconv.Atoi(string(data))
			if e != nil || !valid(i, n) {
				return p, fmt.Errorf("invalid %s", names[i])
			}
			if i >= 4 {
				n *= 10
			}
			p[i] = n
		case i == 8 || i == 9:
			var s string
			if json.Unmarshal(data, &s) != nil {
				return p, fmt.Errorf("missing identity")
			}
			b, e := base64.StdEncoding.DecodeString(s)
			if e != nil {
				return p, fmt.Errorf("invalid identity encoding")
			}
			if k := bytes.IndexByte(b, 0); k >= 0 {
				b = b[:k]
			}
			s = strings.ToLower(strings.ReplaceAll(string(b), "\\", "/"))
			if i == 8 && s != "c172" || i == 9 && s != "aircraft/laminar research/cessna 172 sp/cessna_172sp_g1000.acf" {
				return p, fmt.Errorf("stock C172 G1000 identity unconfirmed")
			}
		case i >= 10:
			v, e := strconv.Atoi(string(data))
			if e != nil {
				v = -1
			}
			av[i-10] = v
		}
	}
	if time.Since(start) > 2*time.Second {
		return p, fmt.Errorf("snapshot too slow")
	}
	if isBit(av[0]) && isBit(av[1]) && (av[2] == 6 || av[2] == 7) && av[3] == 0 {
		a.latest = audioPanel{true, [2]bool{av[0] == 1, av[1] == 1}, av[2] - 6}
	}
	if len(a.xpdrIDs) == 2 {
		optional, done := context.WithTimeout(ctx, 500*time.Millisecond)
		defer done()
		xpIDs := append([]uint64(nil), a.xpdrIDs...)
		if a.identID != 0 {
			xpIDs = append(xpIDs, a.identID)
		}
		values, errs := readXPValues(optional, xpIDs)
		if errs[0] == nil && errs[1] == nil {
			code, e1 := strconv.Atoi(string(values[0]))
			mode, e2 := strconv.Atoi(string(values[1]))
			if e1 == nil && e2 == nil {
				a.transponder = xpdrSnapshot(code, mode, false)
				if a.transponder.Valid && len(values) == 3 && errs[2] == nil {
					if v, e := strconv.Atoi(string(values[2])); e == nil && isBit(v) {
						a.identLatest = identPanel{true, v == 1, a.identCommand != 0}
					}
				}
			}
		}
	}

	if len(a.dmeIDs) == 5 {
		optional, done := context.WithTimeout(ctx, 450*time.Millisecond)
		defer done()
		vals, errs := readXPValues(optional, a.dmeIDs)
		a.dmeLatest = decodeXPDME(vals, errs)
	}
	if len(a.baroIDs) == 2 {
		optional, done := context.WithTimeout(ctx, 350*time.Millisecond)
		vals, errs := readXPValues(optional, a.baroIDs)
		done()
		if errs[0] == nil && errs[1] == nil {
			p, e := strconv.ParseFloat(string(vals[0]), 64)
			mode, e2 := strconv.Atoi(string(vals[1]))
			if e == nil && e2 == nil && p >= 20 && p <= 40 && isBit(mode) {
				a.baroLatest = baroPanel{Valid: true, Pressure: p, STD: mode == 1, CanWrite: true, CanSTD: a.stdCommand != 0}
			}
		}
	}
	return p, nil
}

func openXP() (adapter, error) { return openXPAt("") }
func openXPAt(address string) (adapter, error) {
	ns := append([]string(nil), names...)
	for i := 0; i < 8; i++ {
		ns[i] = prefix + ns[i]
	}
	for _, n := range audioRefs {
		ns = append(ns, prefix+n)
	}
	root = address
	if root == "" {
		root = "http://127.0.0.1:8086/api/v3/"
	}
	ctx, cancel := context.WithTimeout(context.Background(), 6*time.Second)
	preflight = ctx
	defer func() { cancel(); preflight = context.Background() }()
	refs, e := resolve("datarefs", ns)
	var dial *net.OpError
	if address == "" && errors.As(e, &dial) && dial.Op == "dial" && ctx.Err() == nil {
		root = "http://[::1]:8086/api/v3/"
		refs, e = resolve("datarefs", ns)
	}
	if e != nil {
		return nil, e
	}
	cs, e := resolve("commands", commands)
	if e != nil {
		return nil, e
	}

	xpdrIDs, _ := resolve("datarefs", xpdrRefs)
	for _, x := range xpdrIDs {
		for _, id := range refs {
			if x == id {
				xpdrIDs = nil
				break
			}
		}
	}
	dmeIDs, _ := resolve("datarefs", xpDMERefs)
	for _, x := range dmeIDs {
		for _, id := range append(append([]uint64(nil), refs...), xpdrIDs...) {
			if x == id {
				dmeIDs = nil
				break
			}
		}
	}
	baroIDs, _ := resolve("datarefs", baroRefs)
	for _, id := range baroIDs {
		for _, other := range append(append(append([]uint64(nil), refs...), xpdrIDs...), dmeIDs...) {
			if id == other {
				baroIDs = nil
			}
		}
	}
	var std uint64
	if len(baroIDs) == 2 {
		if ids, e := resolve("commands", []string{xpSTDCommand}); e == nil {
			std = ids[0]
			for _, id := range cs {
				if std == id {
					std = 0
				}
			}
		}
	}
	var identID, identCommand uint64
	if len(xpdrIDs) == 2 {
		if ids, e := resolve("datarefs", []string{xpIdentRef}); e == nil {
			identID = ids[0]
			for _, id := range append(append(append(append([]uint64(nil), refs...), xpdrIDs...), dmeIDs...), baroIDs...) {
				if identID == id {
					identID = 0
				}
			}
		}
		if identID != 0 {
			if ids, e := resolve("commands", []string{xpIdentCommand}); e == nil {
				identCommand = ids[0]
				for _, id := range append(append([]uint64(nil), cs...), std) {
					if identCommand == id {
						identCommand = 0
					}
				}
			}
		}
	}
	return &api{refs: refs, cmd: cs, xpdrIDs: xpdrIDs, dmeIDs: dmeIDs, baroIDs: baroIDs, stdCommand: std, identID: identID, identCommand: identCommand}, nil
}
func (a api) write(row int, v int, swap bool) error {
	if swap {
		return call("POST", fmt.Sprintf("command/%d/activate", a.cmd[row]), "{\"duration\":0}", nil)
	}
	if row >= 2 {
		v /= 10
	}
	return call("PATCH", valuePath(a.refs[row*2+1]), fmt.Sprintf("{\"data\":%d}", v), nil)
}
func (a api) close() {}

func (a *api) audio() audioPanel { return a.latest }
func (a *api) setAudio(row int, mic, on bool) error {
	if row < 0 || row > 1 {
		return errors.New("invalid COM row")
	}
	i, n := 10+row, 0
	if on {
		n = 1
	}
	if mic {
		i, n = 12, row+6
	}
	return call("PATCH", valuePath(a.refs[i]), fmt.Sprintf("{\"data\":%d}", n), nil)
}

func (a *api) xpdr() xpdrPanel   { return a.transponder }
func (a *api) ident() identPanel { return a.identLatest }
func (a *api) triggerIdent() error {
	if msg := identNotice(a.transponder, a.identLatest); msg != "" {
		return errors.New(msg)
	}
	if a.identCommand == 0 {
		return errors.New("IDENT command unavailable")
	}
	return call("POST", fmt.Sprintf("command/%d/activate", a.identCommand), "{\"duration\":0}", nil)
}
func (a *api) setXPDRCode(code string) error {
	n, e := xpdrEncode(code, false)
	if e != nil {
		return e
	}
	return a.writeXPDR(0, n)
}
func (a *api) setXPDRMode(mode string) error {
	n, e := xpdrModeValue(mode, false)
	if e != nil {
		return e
	}
	return a.writeXPDR(1, n)
}
func (a *api) writeXPDR(i, n int) error {
	if len(a.xpdrIDs) != 2 || !a.transponder.Valid {
		return errors.New("XPDR unavailable")
	}
	return call("PATCH", valuePath(a.xpdrIDs[i]), fmt.Sprintf("{\"data\":%d}", n), nil)
}

func decodeXPDME(v []json.RawMessage, errs []error) dmeSample {
	for _, e := range errs {
		if e != nil {
			return dmeSample{}
		}
	}
	mode, e1 := strconv.Atoi(string(v[0]))
	freq, e2 := strconv.Atoi(string(v[1]))
	var id64 string
	e3 := json.Unmarshal(v[2], &id64)
	b, e4 := base64.StdEncoding.DecodeString(id64)
	id, _, _ := strings.Cut(string(b), "\x00")
	n, e5 := strconv.ParseFloat(string(v[4]), 64)
	if e1 != nil || e2 != nil || e3 != nil || e4 != nil || e5 != nil || mode < 0 || mode > 2 || !readable(2, freq*10) || (string(v[3]) != "1" && string(v[3]) != "0") {
		return dmeSample{}
	}
	return dmeSample{valid: true, mode: mode, rf: [2]dmeReading{dmeSignal(freq*10, id, n, string(v[3]) == "1")}}
}
func (a *api) dme() dmeSample { return a.dmeLatest }
func (a *api) setDME(mode int) error {
	if len(a.dmeIDs) != 5 || !a.dmeLatest.valid || mode < 0 || mode > 2 {
		return fmt.Errorf("DME mode unavailable")
	}
	return call("PATCH", valuePath(a.dmeIDs[0]), fmt.Sprintf("{\"data\":%d}", mode), nil)
}

func (a *api) baro() baroPanel { return a.baroLatest }
func (a *api) writeBARO(p float64) error {
	if !a.baroLatest.Valid || !a.baroLatest.CanWrite || a.baroLatest.STD || len(a.baroIDs) != 2 || !validBARO(p) {
		return fmt.Errorf("numeric pressure unavailable")
	}
	return call("PATCH", valuePath(a.baroIDs[0]), fmt.Sprintf("{\"data\":%.9f}", p), nil)
}
func (a *api) toggleSTD() error {
	if !a.baroLatest.Valid || !a.baroLatest.CanSTD || a.stdCommand == 0 {
		return fmt.Errorf("STD BARO unavailable")
	}
	return call("POST", fmt.Sprintf("command/%d/activate", a.stdCommand), "{\"duration\":0}", nil)
}
