// SPDX-FileCopyrightText: 2026/2027 StefBee33
// SPDX-License-Identifier: GPL-3.0-or-later
// See LICENSE and LICENSE-NOTICE.md; for the SimConnect additional permission see SIMCONNECT-EXCEPTION.txt.

package main

import (
	"fmt"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestTrayAutoOptInPersistsOnlyWhenExplicit(t *testing.T) {
	path := filepath.Join(t.TempDir(), "prefs", "auto-capture.txt")
	x := newTrayControl(path, false)
	if x.requested.Load() || x.auto.Load() {
		t.Fatal("default must not capture")
	}
	if err := x.setAuto(true); err != nil {
		t.Fatal(err)
	}
	if x.requested.Load() {
		t.Fatal("startup preference must not enable current capture")
	}
	if y := newTrayControl(path, false); !y.requested.Load() || !y.auto.Load() {
		t.Fatal("opt-in lost")
	}
	if y := newTrayControl(path, true); y.requested.Load() {
		t.Fatal("preview auto captured")
	}
	if err := x.setAuto(false); err != nil {
		t.Fatal(err)
	}
	if newTrayControl(path, false).requested.Load() {
		t.Fatal("opt-out lost")
	}
}
func TestTrayCaptureFreshReadAndPause(t *testing.T) {
	m := &mock{p: panel{122800, 121500, 121500, 122800, 108400, 113950, 117150, 110400}}
	n := &nativeCapture{tray: newTrayControl("", false), wake: make(chan struct{}, 1)}
	n.numKnown.Store(true)
	n.numOn.Store(true)
	n.overlay = func(overlayFrame) {}
	c := controller{native: n, a: m, open: func() (adapter, error) { return m, nil }, d: &detection{selected: choice{ID: "xp", pid: 7}, nextScan: time.Now().Add(time.Hour)}, s: state{Auto: true, SimID: "xp", Sim: xpLabel}}
	// Default startup is live readback without capture.
	if !c.refresh() {
		t.Fatal("refresh failed")
	}
	c.applyTrayCapture(true, n.tray.revision.Load())
	c.publishNative()
	if c.s.Armed || n.captureActive() || !n.overlayLast.Visible {
		t.Fatal("startup not read-only", c.s, n.overlayLast)
	}
	n.requestCapture(true)
	rev := n.tray.revision.Load()
	c.applyTrayCapture(false, rev)
	c.publishNative()
	if c.s.Armed || n.captureActive() {
		t.Fatal("armed without fresh read")
	}
	// Radio changed after the user requested enable: that does not prevent
	// capture, because enabling capture is not a simulator write.
	m.p[0] = 123450
	if !c.refresh() {
		t.Fatal("refresh failed")
	}
	c.applyTrayCapture(true, rev)
	c.publishNative()
	if !c.s.Armed || !n.captureActive() || m.writes != 0 {
		t.Fatal("failed fresh enable", c.s, m.writes)
	}
	oldSession := n.session.Load()
	n.requestCapture(false)
	if n.captureActive() || c.nativeOK(c.s.Epoch, oldSession) {
		t.Fatal("pause did not invalidate immediately")
	}
	c.applyTrayCapture(true, rev)
	c.publishNative()
	if n.captureActive() {
		t.Fatal("stale enable revived capture")
	}
	c.applyTrayCapture(true, n.tray.revision.Load())
	c.publishNative()
	if c.s.Armed || n.captureActive() || !n.overlayLast.Visible {
		t.Fatal("pause not read-only")
	}
	n.requestCapture(true)
	c.refresh()
	c.applyTrayCapture(true, n.tray.revision.Load())
	c.publishNative()
	if !n.captureActive() {
		t.Fatal("resume failed")
	}
	n.numOn.Store(false)
	if n.captureActive() {
		t.Fatal("Num Lock off captured")
	}
	n.numOn.Store(true)
	n.tray.menu.Store(true)
	if n.captureActive() {
		t.Fatal("tray menu captured")
	}
	n.tray.menu.Store(false)
	c.lost(lostConnection)
	c.publishNative()
	if n.captureActive() || !n.tray.requested.Load() || n.tray.reviewPhase() != reviewNeedOff {
		t.Fatal("uncertain write did not latch capture")
	}
	if m.writes != 0 {
		t.Fatal("capture controls wrote simulator")
	}
}
func TestTrayNoVerifiedProcessNoCapture(t *testing.T) {
	n := &nativeCapture{tray: newTrayControl("", false), lastRefresh: time.Now()}
	c := controller{native: n, s: state{Ready: true, SimID: "xp"}, d: &detection{selected: choice{ID: "xp"}}}
	n.requestCapture(true)
	c.applyTrayCapture(true, n.tray.revision.Load())
	if c.s.Armed {
		t.Fatal("armed without verified process")
	}
}

func TestTrayTransientReadbackRecoveryAndNoReplay(t *testing.T) {
	x := choice{ID: "xp", Name: xpLabel, Available: true, pid: 7, apiRoot: "local"}
	options := []choice{x}
	m := &mock{p: panel{122800, 121500, 121500, 122800, 108400, 113950, 117150, 110400}}
	n := &nativeCapture{tray: newTrayControl("", false), wake: make(chan struct{}, 1)}
	n.numKnown.Store(true)
	n.numOn.Store(true)
	n.overlay = func(overlayFrame) {}
	c := controller{native: n, d: &detection{scan: func() ([]choice, error) { return options, nil }, open: func(choice) (adapter, error) { return m, nil }}, s: state{Auto: true}}
	c.refresh()
	n.requestCapture(true)
	c.scanChoices(true)
	c.refresh()
	c.applyTrayCapture(true, n.tray.revision.Load())
	c.publishNative()
	if !n.captureActive() {
		t.Fatal("initial capture failed", c.s)
	}
	n.consume(c.s, nativeEvent{key: "1", at: time.Now()})
	oldEpoch, oldSession := c.s.Epoch, n.session.Load()
	m.readfail = true
	if c.refresh() {
		t.Fatal("unexpected success")
	}
	c.publishNative()
	if n.captureActive() || !n.tray.requested.Load() || !n.recovering || n.digits != "" || c.s.Armed ||
		c.nativeOK(oldEpoch, oldSession) {
		t.Fatal("failed to suspend, preserve consent, and clear old entry", c.s, n.digits)
	}
	// Discovery of the same running process, but temporarily missing Web API.
	options = []choice{{ID: "xp", Name: xpLabel, pid: 7}}
	c.scanChoices(true)
	if c.refresh() || c.d.selected.pid != 7 || !n.tray.requested.Load() {
		t.Fatal("transient API failure lost target")
	}
	options = []choice{x}
	m.readfail = false
	c.until = time.Time{}
	c.scanChoices(true)
	fresh := c.refresh()
	c.applyTrayCapture(fresh, n.tray.revision.Load())
	c.publishNative()
	if !n.captureActive() || c.s.Status != "Keypad capture resumed." || c.nativeOK(oldEpoch, oldSession) || m.writes != 0 {
		t.Fatal("recovery failed or stale events revived", c.s)
	}
	// User pause during a read interruption must win over recovery.
	m.readfail = true
	c.refresh()
	c.publishNative()
	n.requestCapture(false)
	m.readfail = false
	c.until = time.Time{}
	c.scanChoices(true)
	c.applyTrayCapture(c.refresh(), n.tray.revision.Load())
	c.publishNative()
	if n.captureActive() || c.s.Armed || n.tray.requested.Load() {
		t.Fatal("auto resume overrode deliberate pause")
	}
	// Cycling Num Lock on purpose must not override explicit tray Pause.
	n.recoveryNumLockEdge(false)
	n.recoveryNumLockEdge(true)
	c.applyTrayCapture(c.refresh(), n.tray.revision.Load())
	c.publishNative()
	if n.captureActive() || n.tray.requested.Load() {
		t.Fatal("cycle overrode explicit pause")
	}
	n.requestCapture(true)
	c.applyTrayCapture(c.refresh(), n.tray.revision.Load())
	c.publishNative()
	if !n.captureActive() {
		t.Fatal("tray resume failed")
	}

	// A new simulator process is not the previous selected target.
	m.readfail = true
	c.refresh()
	c.publishNative()
	options = []choice{{ID: "xp", Name: xpLabel, Available: true, pid: 8, apiRoot: "local"}}
	c.scanChoices(true)
	c.publishNative()
	if !n.tray.requested.Load() || n.captureActive() || c.s.SimID != "" {
		t.Fatal("process change carried old target or lost run-local intent")
	}
	// Deliberate new selection gets fresh readback; no extra Arm.
	m.readfail = false
	c.applyOverlayPick(overlayPick{"xp", c.s.Epoch})
	c.applyTrayCapture(c.refresh(), n.tray.revision.Load())
	c.publishNative()
	if !n.captureActive() || c.d.selected.pid != 8 {
		t.Fatal("explicit new selection failed to resume", c.s)
	}

	if m.writes != 0 {
		t.Fatal("capture controls wrote to simulator")
	}
}
func TestCaptureUncertainWriteRequiresPhysicalCycleAndFreshRead(t *testing.T) {
	n := &nativeCapture{tray: newTrayControl("", false), wake: make(chan struct{}, 1)}
	n.numKnown.Store(true)
	n.numOn.Store(true)
	n.requestCapture(true)
	n.overlay = func(overlayFrame) {}
	c := controller{native: n, s: state{Auto: true, SimID: "xp", Sim: xpLabel, Ready: true, Armed: true, Epoch: 1}, d: &detection{selected: choice{ID: "xp", pid: 7}}}
	n.snapshot = c.s
	n.consume(c.s, nativeEvent{key: "1", at: time.Now()})
	oldSession := n.session.Load()
	oldEpoch := c.s.Epoch
	c.lost(fmt.Errorf("Standby set. Swap not confirmed. Check the cockpit before resuming keypad capture: timeout"))
	if !n.tray.requested.Load() || n.tray.reviewPhase() != reviewNeedOff || n.recovering {
		t.Fatal("uncertain write not latched")
	}
	c.s.Ready = true
	c.native.lastRefresh = time.Now()
	c.applyTrayCapture(true, n.tray.revision.Load())
	c.publishNative()
	if n.captureActive() || !strings.Contains(n.overlayLast.Status, "Standby set. Swap not confirmed.") || !strings.Contains(n.overlayLast.Status, "Num Lock off/on") || n.digits != "" {
		t.Fatal("uncertain write message or editor state wrong", n.overlayLast)
	}
	// Merely changing state variables, resuming simulator readback, or seeing
	// an ON edge without a fresh OFF edge is not an acknowledgement.
	n.numOn.Store(false)
	n.numOn.Store(true)
	n.recoveryNumLockEdge(true)
	c.applyTrayCapture(true, n.tray.revision.Load())
	c.publishNative()
	if n.captureActive() || n.tray.reviewPhase() != reviewNeedOff {
		t.Fatal("premature resume")
	}
	// An injected event interrupts a half-complete physical cycle.
	n.recoveryNumLockEdge(false)
	n.invalidateReviewGesture()
	n.recoveryNumLockEdge(true)
	if n.tray.reviewPhase() != reviewNeedOff {
		t.Fatal("synthetic event acknowledged write")
	}
	// A new physical OFF then ON permits a fresh read but never a stale one.
	n.numOn.Store(false)
	n.recoveryNumLockEdge(false)
	if n.tray.reviewPhase() != reviewNeedOn || n.captureActive() {
		t.Fatal("OFF incorrect")
	}
	n.numOn.Store(true)
	revBefore := n.tray.revision.Load()
	n.recoveryNumLockEdge(true)
	c.applyTrayCapture(true, revBefore)
	c.publishNative()
	if n.captureActive() || n.tray.reviewPhase() != reviewAcknowledged {
		t.Fatal("old read bypassed acknowledgement")
	}
	c.applyTrayCapture(false, n.tray.revision.Load())
	c.publishNative()
	if n.captureActive() {
		t.Fatal("armed without fresh read")
	}
	c.applyTrayCapture(true, n.tray.revision.Load())
	c.publishNative()
	if !n.captureActive() || c.s.Status != "Keypad capture resumed." || n.tray.reviewPhase() != reviewNone || c.nativeOK(oldEpoch, oldSession) {
		t.Fatal("failed safe recovery", c.s)
	}
	// A second fault must start a new complete cycle; Pause wins.
	c.lost(fmt.Errorf("Swap not confirmed. Check the cockpit before resuming keypad capture: timeout"))
	n.recoveryNumLockEdge(false)
	n.requestCapture(false)
	n.recoveryNumLockEdge(true)
	c.s.Ready = true
	n.lastRefresh = time.Now()
	c.applyTrayCapture(true, n.tray.revision.Load())
	c.publishNative()
	if n.captureActive() || n.tray.requested.Load() {
		t.Fatal("manual pause overridden")
	}
}
func TestFooterAcrossDPI(t *testing.T) {
	for _, dpi := range []int32{96, 120, 144, 192} {
		lineHeight := overlayScaled(16, dpi)
		footer := overlayFooterReserve(2*lineHeight, dpi)
		if footer < 2*lineHeight+overlayScaled(5, dpi) {
			t.Fatal("clipped footer", dpi, footer)
		}
	}
}

func TestFailedNativeRadioCommandDoesNotReplayAfterCycle(t *testing.T) {
	x := choice{ID: "xp", Name: xpLabel, Available: true, pid: 7, apiRoot: "local"}
	m := &mock{p: panel{122800, 121500, 121500, 122800, 108400, 113950, 117150, 110400}}
	n := &nativeCapture{tray: newTrayControl("", false), wake: make(chan struct{}, 1)}
	n.numKnown.Store(true)
	n.numOn.Store(true)
	n.overlay = func(overlayFrame) {}
	c := controller{native: n, d: &detection{scan: func() ([]choice, error) { return []choice{x}, nil }, open: func(choice) (adapter, error) { return m, nil }}, s: state{Auto: true}}
	c.refresh()
	n.requestCapture(true)
	c.applyTrayCapture(c.refresh(), n.tray.revision.Load())
	c.publishNative()
	if !n.captureActive() {
		t.Fatal("setup failed")
	}
	epoch, session := c.s.Epoch, n.session.Load()
	c.nativeGuard = func() bool { return c.nativeOK(epoch, session) }
	m.fail = true
	c.perform(action{Cmd: "transfer", Epoch: epoch, Radio: c.s.Radio, Row: 0, Freq: 123450})
	c.nativeGuard = nil
	c.publishNative()
	if m.writes != 1 || n.captureActive() || n.tray.reviewPhase() != reviewNeedOff || !strings.Contains(n.overlayLast.Status, "Standby change not confirmed") {
		t.Fatal("uncertain command not latched", m.writes, c.s, n.overlayLast.Status)
	}
	m.fail = false
	c.until = time.Time{}
	c.applyTrayCapture(c.refresh(), n.tray.revision.Load())
	c.publishNative()
	if n.captureActive() || m.writes != 1 {
		t.Fatal("resumed without physical cycle")
	}
	n.numOn.Store(false)
	n.recoveryNumLockEdge(false)
	n.numOn.Store(true)
	n.recoveryNumLockEdge(true)
	c.applyTrayCapture(c.refresh(), n.tray.revision.Load())
	c.publishNative()
	if !n.captureActive() || m.writes != 1 || c.nativeOK(epoch, session) {
		t.Fatal("recovery replayed failed command", m.writes, c.s)
	}
}

func TestTrayCaptureWordingDistinguishesSuspensionAndNumLock(t *testing.T) {
	n := &nativeCapture{tray: newTrayControl("", false), wake: make(chan struct{}, 1)}
	check := func(want string, disabled bool) {
		t.Helper()
		got, off := n.captureMenuLabel(n.tray.requested.Load())
		if got != want || off != disabled {
			t.Fatalf("got %q %v, want %q %v", got, off, want, disabled)
		}
	}
	check("Resume keypad capture", false)
	n.requestCapture(true)
	check("Pause keypad capture (currently suspended)", false)
	n.tray.applied.Store(n.tray.revision.Load())
	n.gate.Store(&nativeGate{pid: 7, until: time.Now().Add(time.Minute)})
	n.numKnown.Store(true)
	n.numOn.Store(false)
	check("Pause keypad capture", false)
	n.numOn.Store(true)
	check("Pause keypad capture", false)
	n.latchReview()
	check("Pause keypad capture (currently suspended)", false)
	n.requestCapture(false)
	check("Resume keypad capture", false)
	n.fault.Store(true)
	check("Keypad capture stopped (restart RadioPad)", true)
}
