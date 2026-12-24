// SPDX-FileCopyrightText: 2026/2027 StefBee33
// SPDX-License-Identifier: GPL-3.0-or-later
// See LICENSE and LICENSE-NOTICE.md; for the SimConnect additional permission see SIMCONNECT-EXCEPTION.txt.

package main

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestPreferencesRoundTripAndValidation(t *testing.T) {
	path := filepath.Join(t.TempDir(), "prefs", "settings.json")
	store, e := newPreferenceStore(path, factoryPreferences())
	if e != nil || store.get() != factoryPreferences() {
		t.Fatal(store, e)
	}
	p := preferences{settingsSchema, "inHg", 150, 500, 750, 250, 4, 0, 45}
	if e = store.save(p); e != nil {
		t.Fatal(e)
	}
	loaded, e := newPreferenceStore(path, factoryPreferences())
	if e != nil || loaded.get() != p {
		t.Fatal(loaded, e)
	}
	b, e := os.ReadFile(path)
	if e != nil {
		t.Fatal(e)
	}
	for _, bad := range []string{
		"{}", "null", string(b) + "{}", strings.Replace(string(b), "\"version\": 5", "\"version\": 4", 1),
		strings.Replace(string(b), "stdBaroToggleDelayMs", "baroStdToggleDelayMs", 1),
		strings.Replace(string(b), "\"xpdrIdentTriggerDelayMs\": 750", "\"xpdrIdentTriggerDelayMs\": 99", 1),
		strings.Replace(string(b), "\"xpdrIdentTriggerDelayMs\": 750", "\"xpdrIdentTriggerDelayMs\": 2001", 1),
		strings.Replace(string(b), "\"xpdrIdentTriggerDelayMs\": 750", "\"xpdrIdentTriggerDelayMs\": 750, \"xpdrIdentTriggerDelayMs\": 600", 1),
		strings.Replace(string(b), "micSelectDelayMs", "micDelayMs", 1),
		strings.Replace(string(b), "startPressureUnit", "pressureUnitStart", 1),
		strings.Replace(string(b), "\"startPressureUnit\": \"inHg\"", "\"startPressureUnit\": \"psi\"", 1),
		strings.Replace(string(b), "\"startPressureUnit\": \"inHg\"", "\"startPressureUnit\": null", 1),
		strings.Replace(string(b), "\"startPressureUnit\": \"inHg\"", "\"startPressureUnit\": 1", 1),
		strings.Replace(string(b), "\"startPressureUnit\": \"inHg\"", "\"startPressureUnit\": \"inHg\", \"startPressureUnit\": \"hPa\"", 1),
		strings.Replace(string(b), "\"repeatRowsPerSecond\": 4", "\"repeatRowsPerSecond\": 21", 1),
		strings.Replace(string(b), "\"micSelectDelayMs\": 150", "\"micSelectDelayMs\": null", 1),
		strings.Replace(string(b), "\"micSelectDelayMs\": 150", "\"micSelectDelayMs\": 150, \"micSelectDelayMs\": 400", 1),
		strings.Replace(string(b), "\"version\": 5", "\"version\": 5, \"autoCapture\": true", 1),
		strings.Repeat(" ", maxSettingsBytes+1) + string(b),
	} {
		if _, e := parsePreferences([]byte(bad)); e == nil {
			t.Fatalf("accepted %q", bad)
		}
	}
	invalid := p
	invalid.Opacity = 0
	if e = store.save(invalid); e == nil || store.get() != p {
		t.Fatal("invalid setting saved")
	}
	out, e := readPreferences(path)
	if e != nil || out != p {
		t.Fatal(out, e)
	}
	var fields map[string]any
	if json.Unmarshal(b, &fields) != nil || len(fields) != 9 {
		t.Fatal(string(b))
	}
}
func TestPreferencesApplyRollback(t *testing.T) {
	root := t.TempDir()
	store, _ := newPreferenceStore(filepath.Join(root, "settings.json"), factoryPreferences())
	n := &nativeCapture{prefs: store}
	actual := 100
	apply := func(v int) error { actual = v; return nil }
	p := factoryPreferences()
	p.Opacity = 50
	p.MIC = 150
	if e := applyPreferences(n, p, apply); e != nil || actual != 50 || n.prefs.get() != p {
		t.Fatal(e, actual, n.prefs.get())
	}
	// Existing path becomes a directory, so atomic replacement must fail.
	dir := filepath.Join(root, "blocked")
	if e := os.Mkdir(dir, 0700); e != nil {
		t.Fatal(e)
	}
	n.prefs.path = dir
	p.Opacity = 30
	if e := applyPreferences(n, p, apply); e == nil || actual != 50 || n.prefs.get().Opacity != 50 {
		t.Fatal("failed save not rolled back", e, actual)
	}
}
func TestNavigationRepeatNoBurstOrStale(t *testing.T) {
	p := factoryPreferences()
	p.Repeat = 4
	p.RepeatDelay = 0
	now := time.Now()
	g := &nativeGate{pid: 7, epoch: 1, until: now.Add(time.Hour)}
	var r navigationRepeat
	r.start("/", now, p, 1, 2, 3)
	if _, ok := r.due(now.Add(249*time.Millisecond), g, 2, false); ok {
		t.Fatal("early repeat")
	}
	e, ok := r.due(now.Add(250*time.Millisecond), g, 2, false)
	if !ok || e.key != "/" || e.repeat != 3 {
		t.Fatal(e, ok)
	}
	if _, ok = r.due(now.Add(2*time.Second), g, 2, false); !ok {
		t.Fatal("late tick lost")
	}
	if _, ok = r.due(now.Add(2*time.Second), g, 2, false); ok {
		t.Fatal("repeat burst")
	}
	r.stop()
	if _, ok = r.due(now.Add(4*time.Second), g, 2, false); ok {
		t.Fatal("repeated after release")
	}
	p.RepeatDelay = 600
	r.start("*", now, p, 1, 2, 4)
	if _, ok = r.due(now.Add(599*time.Millisecond), g, 2, false); ok {
		t.Fatal("start delay ignored")
	}
	if _, ok = r.due(now.Add(time.Second), g, 3, false); ok || r.key != "" {
		t.Fatal("stale session repeated")
	}
	r.start("*", now, p, 1, 2, 4)
	if _, ok = r.due(now.Add(time.Second), nil, 2, false); ok || r.key != "" {
		t.Fatal("lost capture repeated")
	}
	r.start("*", now, p, 1, 2, 4)
	if _, ok = r.due(now.Add(time.Second), g, 2, true); ok || r.key != "" {
		t.Fatal("modified key repeated")
	}
	r.start("+", now, p, 1, 2, 4)
	if r.key != "" {
		t.Fatal("non-navigation repeats")
	}
	p.Repeat = 0
	r.start("*", now, p, 1, 2, 4)
	if r.key != "" {
		t.Fatal("disabled repeat")
	}
}
func TestDialogSuspendRetainsConsentAndRequiresFreshRead(t *testing.T) {
	n := &nativeCapture{tray: newTrayControl("", false), wake: make(chan struct{}, 1)}
	n.numKnown.Store(true)
	n.numOn.Store(true)
	n.requestCapture(true)
	n.lastRefresh = time.Now()
	c := controller{native: n, d: &detection{selected: choice{pid: 7}}, s: state{Ready: true, SimID: "xp"}}
	c.applyTrayCapture(true, n.tray.revision.Load())
	c.publishNative()
	if !n.captureActive() {
		t.Fatal("setup failed")
	}
	n.tray.menu.Store(true)
	n.session.Add(1)
	if n.captureActive() {
		t.Fatal("dialog did not suspend")
	}
	old := n.tray.revision.Load()
	n.finishPreferencesDialog()
	n.tray.menu.Store(false)
	c.applyTrayCapture(true, old)
	c.publishNative()
	if n.captureActive() {
		t.Fatal("old read resumed after dialog")
	}
	c.applyTrayCapture(false, n.tray.revision.Load())
	c.publishNative()
	if n.captureActive() {
		t.Fatal("resumed without fresh read")
	}
	c.applyTrayCapture(true, n.tray.revision.Load())
	c.publishNative()
	if !n.captureActive() {
		t.Fatal("fresh read did not resume")
	}
	n.latchReview()
	n.tray.menu.Store(true)
	n.recoveryNumLockEdge(false)
	n.recoveryNumLockEdge(true)
	n.finishPreferencesDialog()
	n.tray.menu.Store(false)
	c.s.Armed = false
	c.applyTrayCapture(true, n.tray.revision.Load())
	c.publishNative()
	if n.captureActive() || n.tray.reviewPhase() != reviewNeedOff {
		t.Fatal("dialog acknowledged uncertain change")
	}
}

func TestQueuedRepeatCannotMoveAfterRelease(t *testing.T) {
	c := &controller{s: state{Ready: true, Armed: true, Epoch: 1}, d: &detection{selected: choice{pid: 42}}}
	n := &nativeCapture{events: make(chan nativeEvent, 64), actions: make(chan nativeCommand, 1), wake: make(chan struct{}, 1), stop: make(chan struct{}), preview: true, lastRefresh: time.Now()}
	c.native = n
	n.numKnown.Store(true)
	n.numOn.Store(true)
	c.publishNative()
	sub, _ := n.hub.subscribe()
	n.repeatToken.Store(2)
	// A generated tick was queued before physical release incremented token.
	n.events <- nativeEvent{key: "*", at: time.Now(), epoch: 1, session: n.session.Load(), repeat: 1}
	n.events <- nativeEvent{key: "1", at: time.Now(), epoch: 1, session: n.session.Load()}
	go c.nativeEditor()
	defer close(n.stop)
	v := waitNative(t, sub, func(v nativeView) bool { return v.Digits == "1" })
	if v.Row != 0 {
		t.Fatal("old repeat moved row after release", v.Row)
	}
	n.events <- nativeEvent{key: "*", at: time.Now(), epoch: 1, session: n.session.Load(), repeat: 2}
	waitNative(t, sub, func(v nativeView) bool { return v.Row == 1 && v.Digits == "" })
	if len(n.actions) != 0 {
		t.Fatal("navigation sent simulator command")
	}
}

func TestCalibratedFactoryPreferences(t *testing.T) {
	want := preferences{settingsSchema, "hPa", 300, 900, 600, 600, 4, 250, 100}
	if got := factoryPreferences(); got != want {
		t.Fatal(got)
	}
	if got := defaultLaunchOptions(); got.prefs != want || got.sim != "auto" || got.xpPort != 8086 {
		t.Fatal(got)
	}
}

func TestOpacityPreviewCancelAndSaveFailure(t *testing.T) {
	root := t.TempDir()
	store, _ := newPreferenceStore(filepath.Join(root, "prefs.json"), factoryPreferences())
	n := &nativeCapture{prefs: store}
	actual := 100
	p := opacityPreview{original: 100, current: 100, apply: func(v int) error { actual = v; return nil }}
	if e := p.set(70); e != nil || actual != 70 || store.get().Opacity != 100 {
		t.Fatal("preview was persisted", e, actual)
	}
	if e := p.set(9); e == nil || actual != 70 {
		t.Fatal("accepted out-of-range opacity")
	}
	if e := p.restore(); e != nil || actual != 100 {
		t.Fatal("cancel failed", e, actual)
	}
	if e := p.set(70); e != nil {
		t.Fatal(e)
	}
	chosen := factoryPreferences()
	chosen.Opacity = 70
	if e := applyPreferences(n, chosen, p.set); e != nil || store.get().Opacity != 70 || actual != 70 {
		t.Fatal("commit failed", e)
	}
	p.original = 70
	if e := p.set(20); e != nil {
		t.Fatal(e)
	}
	store.path = root
	chosen.Opacity = 20
	if e := applyPreferences(n, chosen, p.set); e == nil || actual != 70 || store.get().Opacity != 70 {
		t.Fatal("failed commit should restore original", e, actual)
	}
}

func TestSettingsPreviewReadOnlyWhenNumLockOff(t *testing.T) {
	s := state{Auto: true, SimID: "xp", Sim: xpLabel, Ready: true, Armed: true, Radio: panel{118205, 122800}}
	v := nativeView{Active: false, Hold: true, Digits: "123", Requested: true, Tray: true}
	if f := makeOverlaySelection(s, v, false, false, true, false); f.Visible {
		t.Fatal("ordinary overlay visible with Num Lock off")
	}
	f := makeSettingsPreview(s, v)
	if !f.Visible || !f.SettingsPreview || f.Rows[0].Selected || f.Rows[0].Threshold || f.Rows[0].EditRight || f.Rows[0].Left != "118.205" || f.Status != "Opacity preview. Keypad capture paused." {
		t.Fatal(f)
	}
	n := &nativeCapture{tray: newTrayControl("", false), snapshot: s, overlayPicks: make(chan overlayPick, 1)}
	n.numOn.Store(true)
	n.tray.menu.Store(true)
	n.overlayClick(f, 0)
	if n.overlayBlocked.Load() || len(n.overlayPicks) != 0 {
		t.Fatal("preview changed simulator")
	}
}

func TestSettingsTransferRoundTripAndRejection(t *testing.T) {
	root := t.TempDir()
	store, e := newPreferenceStore(filepath.Join(root, "persistent.json"), factoryPreferences())
	if e != nil {
		t.Fatal(e)
	}
	n := &nativeCapture{prefs: store}
	old := factoryPreferences()
	old.MIC = 300
	old.IDENT = 750
	old.Repeat = 8
	old.RepeatDelay = 125
	old.Opacity = 70
	if e = store.save(old); e != nil {
		t.Fatal(e)
	}
	path := filepath.Join(root, "export.json")
	actual := old.Opacity
	apply := func(v int) error { actual = v; return nil }
	if msg, e := transferPreferences(n, path, true, func(preferences) bool { t.Fatal("export requested confirmation"); return false }, apply); e != nil || msg != "Settings exported." {
		t.Fatal(msg, e)
	}
	changed := old
	changed.Opacity = 100
	changed.MIC = 400
	changed.IDENT = 400
	if e = applyPreferences(n, changed, apply); e != nil {
		t.Fatal(e)
	}
	confirmCount := 0
	deny := func(p preferences) bool {
		confirmCount++
		if p != old {
			t.Fatal(p)
		}
		return false
	}
	if msg, e := transferPreferences(n, path, false, deny, apply); e != nil || msg != "" || n.prefs.get() != changed || actual != 100 || confirmCount != 1 {
		t.Fatal(msg, e, actual)
	}
	if msg, e := transferPreferences(n, path, false, func(p preferences) bool { return p == old }, apply); e != nil || msg != "Settings imported." || n.prefs.get() != old || actual != 70 {
		t.Fatal(msg, e, actual)
	}
	if got, e := readPreferences(store.path); e != nil || got != old {
		t.Fatal(got, e)
	}
	if msg, e := transferPreferences(n, "", false, deny, apply); e != nil || msg != "" || confirmCount != 1 {
		t.Fatal(msg, e)
	}
	bad := filepath.Join(root, "invalid.json")
	if e = os.WriteFile(bad, []byte("{"), 0600); e != nil {
		t.Fatal(e)
	}
	if msg, e := transferPreferences(n, bad, false, deny, apply); e == nil || msg != "" || confirmCount != 1 || n.prefs.get() != old || actual != 70 {
		t.Fatal(msg, e)
	}
}

func TestStartupUnitPreferenceAndTemporarySessionSwap(t *testing.T) {
	root := t.TempDir()
	store, e := newPreferenceStore(filepath.Join(root, "settings-v5.json"), factoryPreferences())
	if e != nil {
		t.Fatal(e)
	}
	n := &nativeCapture{prefs: store}
	c := controller{native: n}
	c.s.BARO = baroPanel{Valid: true, Pressure: 30.2, CanWrite: true}
	start := store.get()
	start.StartPressureUnit = "inHg"
	if e := applyPreferences(n, start, func(int) error { return nil }); e != nil {
		t.Fatal(e)
	}
	c.publishNative()
	if !c.s.BARORightInHg || c.s.BARO.Pressure != 30.2 {
		t.Fatal("starting unit not applied or pressure changed")
	}
	c.swapBARO()
	c.publishNative()
	if c.s.BARORightInHg || n.prefs.get().StartPressureUnit != "inHg" {
		t.Fatal("session swap changed persistence")
	}
	path := filepath.Join(root, "export.json")
	if _, e := transferPreferences(n, path, true, func(preferences) bool { return false }, func(int) error { return nil }); e != nil {
		t.Fatal(e)
	}
	p, e := readPreferences(path)
	if e != nil || p.StartPressureUnit != "inHg" {
		t.Fatal(p, e)
	}
	// Cancel does not reset a temporary swap. Successful import does, even
	// when the imported startup setting matches the saved setting.
	if _, e = transferPreferences(n, path, false, func(preferences) bool { return false }, func(int) error { return nil }); e != nil {
		t.Fatal(e)
	}
	c.publishNative()
	if c.s.BARORightInHg {
		t.Fatal("cancel reset unit")
	}
	if _, e = transferPreferences(n, path, false, func(preferences) bool { return true }, func(int) error { return nil }); e != nil {
		t.Fatal(e)
	}
	c.publishNative()
	if !c.s.BARORightInHg || c.s.BARO.Pressure != 30.2 {
		t.Fatal("import failed to apply unit")
	}
	reloaded, e := newPreferenceStore(store.path, factoryPreferences())
	if e != nil {
		t.Fatal(e)
	}
	s := state{}
	reloaded.get().applyStartPressureUnit(&s)
	if !s.BARORightInHg {
		t.Fatal("restart did not use configured unit")
	}
}
