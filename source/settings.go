// SPDX-FileCopyrightText: 2026/2027 StefBee33
// SPDX-License-Identifier: GPL-3.0-or-later
// See LICENSE and LICENSE-NOTICE.md; for the SimConnect additional permission see SIMCONNECT-EXCEPTION.txt.

package main

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"sync/atomic"
	"time"
)

const appVersion = "0.17.8"
const productName = "FlightSim RadioPad"
const settingsSchema = 5
const maxSettingsBytes = 8192

// Portable application-wide preferences. No simulator state, capture consent,
// viewer listener, device paths, overlay geometry or aircraft profiles.
type preferences struct {
	Version           int    `json:"version"`
	StartPressureUnit string `json:"startPressureUnit"`
	MIC               int    `json:"micSelectDelayMs"`
	DME               int    `json:"dmeHoldToggleDelayMs"`
	IDENT             int    `json:"xpdrIdentTriggerDelayMs"`
	STD               int    `json:"stdBaroToggleDelayMs"`
	Repeat            int    `json:"repeatRowsPerSecond"`
	RepeatDelay       int    `json:"repeatStartDelayMs"`
	Opacity           int    `json:"overlayOpacityPercent"`
}

func factoryPreferences() preferences {
	return preferences{settingsSchema, "hPa", 300, 900, 600, 600, 4, 250, 100}
}
func (p preferences) validate() error {
	if p.Version != settingsSchema {
		return fmt.Errorf("Unsupported settings file version.")
	}
	if p.StartPressureUnit != "hPa" && p.StartPressureUnit != "inHg" {
		return fmt.Errorf("Start pressure unit must be hPa or inHg.")
	}
	for _, v := range []struct {
		name            string
		value, min, max int
	}{
		{"MIC selection delay", p.MIC, 100, 2000},
		{"DME HOLD toggle delay", p.DME, 100, 2000},
		{"STD BARO toggle delay", p.STD, 100, 2000},
		{"XPDR IDENT trigger delay", p.IDENT, 100, 2000},
		{"Auto-repeat speed", p.Repeat, 0, 20},
		{"Auto-repeat start delay", p.RepeatDelay, 0, 2000},
		{"Overlay opacity", p.Opacity, 10, 100},
	} {
		if v.value < v.min || v.value > v.max {
			return fmt.Errorf("%s must be between %d and %d.", v.name, v.min, v.max)
		}
	}
	return nil
}

// Strict, flat JSON: all fields required, no duplicates, unknown properties,
// nulls or extra documents. Limits apply before any preferences are installed.
func parsePreferences(b []byte) (preferences, error) {
	var p preferences
	invalid := func() (preferences, error) {
		return preferences{}, fmt.Errorf("Invalid RadioPad settings file. Nothing changed.")
	}
	if len(b) > maxSettingsBytes {
		return invalid()
	}
	d := json.NewDecoder(bytes.NewReader(b))
	start, e := d.Token()
	if e != nil || start != json.Delim('{') {
		return invalid()
	}
	fields := map[string]*int{"version": &p.Version, "micSelectDelayMs": &p.MIC, "dmeHoldToggleDelayMs": &p.DME, "stdBaroToggleDelayMs": &p.STD, "xpdrIdentTriggerDelayMs": &p.IDENT, "repeatRowsPerSecond": &p.Repeat, "repeatStartDelayMs": &p.RepeatDelay, "overlayOpacityPercent": &p.Opacity}
	unitSeen := false
	for d.More() {
		key, e := d.Token()
		if e != nil {
			return invalid()
		}
		name, ok := key.(string)
		if ok && name == "startPressureUnit" {
			var value *string
			if unitSeen || d.Decode(&value) != nil || value == nil {
				return invalid()
			}
			p.StartPressureUnit = *value
			unitSeen = true
			continue
		}
		dst, found := fields[name]
		if !ok || !found {
			return invalid()
		}
		var value *int
		if e = d.Decode(&value); e != nil || value == nil {
			return invalid()
		}
		*dst = *value
		delete(fields, name)
	}
	end, e := d.Token()
	if e != nil || end != json.Delim('}') || len(fields) != 0 || !unitSeen || d.Decode(new(any)) != io.EOF {
		return invalid()
	}
	if e = p.validate(); e != nil {
		return preferences{}, e
	}
	return p, nil
}
func readPreferences(path string) (preferences, error) {
	f, e := os.Open(path)
	if e != nil {
		return preferences{}, e
	}
	defer f.Close()
	b, e := io.ReadAll(io.LimitReader(f, maxSettingsBytes+1))
	if e != nil {
		return preferences{}, e
	}
	return parsePreferences(b)
}
func writePreferences(path string, p preferences) error {
	if e := p.validate(); e != nil {
		return e
	}
	if path == "" {
		return fmt.Errorf("Settings directory unavailable.")
	}
	b, e := json.MarshalIndent(p, "", "  ")
	if e != nil {
		return e
	}
	b = append(b, '\n')
	if e = os.MkdirAll(filepath.Dir(path), 0700); e != nil {
		return e
	}
	f, e := os.CreateTemp(filepath.Dir(path), ".radiopad-settings-*.tmp")
	if e != nil {
		return e
	}
	defer os.Remove(f.Name())
	_, e = f.Write(b)
	if e == nil {
		e = f.Sync()
	}
	c := f.Close()
	if e != nil {
		return e
	}
	if c != nil {
		return c
	}
	return os.Rename(f.Name(), path)
}

type preferenceStore struct {
	path  string
	value atomic.Pointer[preferences]
}

func newPreferenceStore(path string, initial preferences) (*preferenceStore, error) {
	s := &preferenceStore{path: path}
	p, e := readPreferences(path)
	if e == nil {
		initial = p
	} else if os.IsNotExist(e) || path == "" {
		e = nil
	}
	s.value.Store(&initial)
	return s, e
}
func (s *preferenceStore) get() preferences {
	if s != nil {
		if p := s.value.Load(); p != nil {
			return *p
		}
	}
	return factoryPreferences()
}
func (s *preferenceStore) save(p preferences) error {
	if e := writePreferences(s.path, p); e != nil {
		return e
	}
	s.value.Store(&p)
	return nil
}
func (p preferences) applyTiming(s *state) {
	s.MICSelectDelayMS = p.MIC
	s.DMEHoldMS = p.DME
	s.STDBaroToggleDelayMS = p.STD
	s.XPDRIdentTriggerDelayMS = p.IDENT
}

// This controls only the presentation/entry unit, not the simulator's pressure.
func (p preferences) applyStartPressureUnit(s *state) {
	s.BARORightInHg = p.StartPressureUnit == "inHg"
}

// Only a successfully committed Settings change or import may queue this.
// The controller consumes it once before publishing the next overlay frame.
func (n *nativeCapture) requestStartPressureUnit(unit string) {
	switch unit {
	case "hPa":
		n.pendingStartUnit.Store(1)
	case "inHg":
		n.pendingStartUnit.Store(2)
	}
}
func (n *nativeCapture) applyPendingStartPressureUnit(s *state) {
	switch n.pendingStartUnit.Swap(0) {
	case 1:
		s.BARORightInHg = false
	case 2:
		s.BARORightInHg = true
	}
}

// A held navigation key repeats only on our timer, never on OS autorepeat.
// First tap is immediate, first repeat waits at least one full repeat interval.
// Missed ticks are skipped rather than queued in a burst.
type navigationRepeat struct {
	key                   string
	next                  time.Time
	period                time.Duration
	epoch, session, token uint64
}

func (r *navigationRepeat) start(key string, at time.Time, p preferences, epoch, session, token uint64) {
	*r = navigationRepeat{}
	if (key != "/" && key != "*") || p.Repeat <= 0 || p.Repeat > 20 {
		return
	}
	interval := time.Second / time.Duration(p.Repeat)
	delay := max(interval, time.Duration(p.RepeatDelay)*time.Millisecond)
	*r = navigationRepeat{key, at.Add(delay), interval, epoch, session, token}
}
func (r *navigationRepeat) stop() { *r = navigationRepeat{} }
func (r *navigationRepeat) due(now time.Time, g *nativeGate, session uint64, modifiers bool) (nativeEvent, bool) {
	if r.key == "" {
		return nativeEvent{}, false
	}
	if g == nil || g.epoch != r.epoch || session != r.session || modifiers {
		r.stop()
		return nativeEvent{}, false
	}
	if now.Before(r.next) {
		return nativeEvent{}, false
	}
	r.next = now.Add(r.period)
	return nativeEvent{key: r.key, at: now, epoch: r.epoch, session: r.session, repeat: r.token}, true
}

// Opening a settings-related dialog does not change run-local consent or
// acknowledge an uncertain write. Closing requires a new read before capture.
func (n *nativeCapture) finishPreferencesDialog() {
	n.tray.revision.Add(1)
	n.gate.Store(nil)
	n.session.Add(1)
	n.signal()
}

// A dialog preview changes only the rendered opacity; timing and persisted
// preferences remain untouched until OK. Restore is idempotent.
type opacityPreview struct {
	original, current int
	apply             func(int) error
}

func (p *opacityPreview) set(v int) error {
	if v < 10 || v > 100 {
		return fmt.Errorf("Invalid overlay opacity.")
	}
	if v == p.current {
		return nil
	}
	if e := p.apply(v); e != nil {
		return e
	}
	p.current = v
	return nil
}
func (p *opacityPreview) restore() error { return p.set(p.original) }

func applyPreferences(n *nativeCapture, p preferences, apply func(int) error) error {
	if e := p.validate(); e != nil {
		return e
	}
	old := n.prefs.get()
	if p.Opacity != old.Opacity {
		if e := apply(p.Opacity); e != nil {
			return e
		}
	}
	if e := n.prefs.save(p); e != nil {
		if p.Opacity != old.Opacity {
			_ = apply(old.Opacity)
		}
		return fmt.Errorf("Could not save settings. Nothing changed: %w", e)
	}
	if p.StartPressureUnit != old.StartPressureUnit {
		n.requestStartPressureUnit(p.StartPressureUnit)
	}
	return nil
}

// Complete a confirmed file selection with no Windows-specific dialog logic.
// This is shared by the GUI and automated round-trip/cancel/error tests.
func transferPreferences(n *nativeCapture, path string, export bool, confirm func(preferences) bool, apply func(int) error) (string, error) {
	if path == "" {
		return "", nil
	}
	if export {
		if e := writePreferences(path, n.prefs.get()); e != nil {
			return "", e
		}
		return "Settings exported.", nil
	}
	p, e := readPreferences(path)
	if e != nil {
		return "", e
	}
	if !confirm(p) {
		return "", nil
	}
	if e = applyPreferences(n, p, apply); e != nil {
		return "", e
	}
	n.requestStartPressureUnit(p.StartPressureUnit) // imports explicitly reapply the saved unit, even if unchanged
	return "Settings imported.", nil
}
