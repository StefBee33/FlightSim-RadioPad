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

func captureFixture(t *testing.T) (*controller, *nativeCapture, *mock) {
	t.Helper()
	x := choice{ID: "xp", Name: xpLabel, Available: true, pid: 7, apiRoot: "local"}
	m := &mock{p: panel{122800, 121500, 121500, 122800, 108400, 113950, 117150, 110400}}
	n := &nativeCapture{tray: newTrayControl("", false), wake: make(chan struct{}, 1)}
	n.numKnown.Store(true)
	n.numOn.Store(true)
	n.overlay = func(overlayFrame) {}
	c := &controller{native: n, d: &detection{scan: func() ([]choice, error) { return []choice{x}, nil }, open: func(choice) (adapter, error) { return m, nil }}, s: state{Auto: true}}
	if !c.refresh() {
		t.Fatal("initial readback failed")
	}
	c.applyTrayCapture(true, n.tray.revision.Load())
	c.publishNative()
	return c, n, m
}

func TestCaptureButtonStartupFreezeAndThaw(t *testing.T) {
	c, n, m := captureFixture(t)
	f := n.overlayLast
	if !f.Visible || !f.Dim || !f.CaptureControl || f.CaptureRequested || !f.Buttons[0].Connected || f.CaptureDisabled {
		t.Fatal("bad read-only startup", f)
	}
	stale := f
	stale.Epoch++
	n.overlayClick(stale, overlayCaptureSlot)
	if n.tray.requested.Load() {
		t.Fatal("stale epoch accepted")
	}
	n.overlayClick(f, overlayCaptureSlot)
	n.overlayClick(f, overlayCaptureSlot) // old painted state cannot reverse the action
	c.applyTrayCapture(false, n.tray.revision.Load())
	c.publishNative()
	if n.captureActive() || !n.tray.requested.Load() {
		t.Fatal("resume without fresh data, or stale button toggle")
	}
	c.applyTrayCapture(c.refresh(), n.tray.revision.Load())
	c.publishNative()
	if !n.captureActive() || !n.overlayLast.CaptureRequested {
		t.Fatal("resume failed")
	}
	n.consume(c.s, nativeEvent{key: "*", at: time.Now()})
	n.consume(c.s, nativeEvent{key: "1", at: time.Now()})
	n.consume(c.s, nativeEvent{key: "2", at: time.Now()})
	c.publishNative()
	oldSession := n.session.Load()
	old := n.overlayLast
	n.overlayClick(old, overlayCaptureSlot)
	n.overlayClick(old, overlayCaptureSlot)
	if n.captureActive() || c.nativeOK(c.s.Epoch, oldSession) {
		t.Fatal("stale action revived")
	}
	c.applyTrayCapture(c.refresh(), n.tray.revision.Load())
	c.publishNative()
	f = n.overlayLast
	if !f.Visible || !f.Dim || f.CaptureRequested || !f.Buttons[0].Connected || f.Rows[1].Selected || f.Rows[1].EditRight || n.digits != "12" || n.row != 1 {
		t.Fatal("pause did not freeze editor and show live readback", f, n.digits, n.row)
	}
	// A tray Resume is the same state machine as an overlay Resume.
	n.requestCapture(true)
	c.applyTrayCapture(c.refresh(), n.tray.revision.Load())
	c.publishNative()
	if !n.captureActive() || n.digits != "12" || n.row != 1 || !n.overlayLast.Rows[1].EditRight || n.overlayLast.Rows[1].Right != "12" || m.writes != 0 {
		t.Fatal("failed thaw", n.overlayLast)
	}
	// Num Lock yields the same editor preservation, while hiding the panel.
	n.numOn.Store(false)
	n.session.Add(1)
	c.publishNative()
	if n.overlayLast.Visible || n.digits != "12" || n.row != 1 {
		t.Fatal("Num Lock changed editor")
	}
	n.numOn.Store(true)
	n.session.Add(1)
	c.publishNative()
	if !n.overlayLast.Rows[1].EditRight || n.overlayLast.Rows[1].Right != "12" {
		t.Fatal("Num Lock failed thaw")
	}

	// Opening the tray menu, then deliberate Pause, cannot discard digits.
	n.tray.menu.Store(true)
	n.session.Add(1)
	c.publishNative()
	if n.captureActive() || n.digits != "12" {
		t.Fatal("tray opening lost digits")
	}
	n.requestCapture(false)
	n.tray.menu.Store(false)
	n.session.Add(1)
	c.applyTrayCapture(c.refresh(), n.tray.revision.Load())
	c.publishNative()
	// A changed target basis invalidates the paused entry.
	m.p[2] = 123450
	c.applyTrayCapture(c.refresh(), n.tray.revision.Load())
	c.publishNative()
	if n.digits != "" || n.basisSet {
		t.Fatal("changed cockpit did not cancel edit")
	}
	n.overlayClick(n.overlayLast, overlayCaptureSlot)
	c.applyTrayCapture(c.refresh(), n.tray.revision.Load())
	c.publishNative()
	if !n.captureActive() || n.overlayLast.Rows[1].EditRight || m.writes != 0 {
		t.Fatal("invalid entry replayed")
	}
}
func TestCaptureButtonCannotAcknowledgeUncertainWrite(t *testing.T) {
	c, n, m := captureFixture(t)
	n.requestCapture(true)
	c.applyTrayCapture(c.refresh(), n.tray.revision.Load())
	c.publishNative()
	c.lost(fmt.Errorf("Swap not confirmed. Check the cockpit before resuming keypad capture: timeout"))
	c.until = time.Time{}
	c.applyTrayCapture(c.refresh(), n.tray.revision.Load())
	c.publishNative()
	if n.captureActive() || n.tray.reviewPhase() != reviewNeedOff {
		t.Fatal("latch did not suspend")
	}
	n.overlayClick(n.overlayLast, overlayCaptureSlot)
	c.applyTrayCapture(c.refresh(), n.tray.revision.Load())
	c.publishNative()
	if n.tray.requested.Load() || !strings.Contains(n.overlayLast.Status, "Resume, then Num Lock off/on") {
		t.Fatal("paused review wording/state", n.overlayLast.Status)
	}
	n.overlayClick(n.overlayLast, overlayCaptureSlot)
	c.applyTrayCapture(c.refresh(), n.tray.revision.Load())
	c.publishNative()
	if !n.tray.requested.Load() || n.captureActive() || n.tray.reviewPhase() != reviewNeedOff {
		t.Fatal("button bypassed review")
	}
	n.recoveryNumLockEdge(false)
	n.requestCapture(false)
	n.requestCapture(true)
	n.recoveryNumLockEdge(true)
	if n.tray.reviewPhase() != reviewNeedOff {
		t.Fatal("half-cycle before manual request accepted")
	}
	n.recoveryNumLockEdge(false)
	n.recoveryNumLockEdge(true)
	c.applyTrayCapture(c.refresh(), n.tray.revision.Load())
	c.publishNative()
	if !n.captureActive() || m.writes != 0 {
		t.Fatal("physical recovery failed")
	}
	n.fault.Store(true)
	c.publishNative()
	if !n.overlayLast.CaptureDisabled || n.captureActive() {
		t.Fatal("fault exposed enabled capture button")
	}
}
func TestCapturePauseCancelsUnfinishedMinus(t *testing.T) {
	c, n, m := captureFixture(t)
	n.requestCapture(true)
	c.applyTrayCapture(c.refresh(), n.tray.revision.Load())
	c.publishNative()
	n.pendingMinus = time.Now().Add(-time.Second)
	n.basis = nativeBasis(c.s, n.row)
	n.basisSet = true
	n.requestCapture(false)
	c.applyTrayCapture(c.refresh(), n.tray.revision.Load())
	c.publishNative()
	if !n.pendingMinus.IsZero() || n.basisSet {
		t.Fatal("unfinished minus survived pause")
	}
	n.requestCapture(true)
	c.applyTrayCapture(c.refresh(), n.tray.revision.Load())
	c.publishNative()
	a, _ := n.consume(c.s, nativeEvent{key: "-", up: true, at: time.Now()})
	if a.Cmd != "" || m.writes != 0 {
		t.Fatal("old release replayed")
	}
}
func TestCaptureButtonHitGeometry(t *testing.T) {
	f := overlayFrame{Visible: true, CaptureControl: true}
	for _, dpi := range []int32{96, 120, 144, 192} {
		for _, w := range []int32{overlayScaled(370, dpi), overlayScaled(480, dpi)} {
			r := overlayCaptureRect(w, dpi)
			if r.Right-r.Left != overlayScaled(18, dpi) || r.Right != w-overlayScaled(14, dpi) || r.Top != overlayScaled(10, dpi) ||
				overlayHitAt(f, (r.Left+r.Right)/2, (r.Top+r.Bottom)/2, w, dpi) != overlayCaptureSlot ||
				overlayHitAt(f, r.Left-1, (r.Top+r.Bottom)/2, w, dpi) >= 0 {
				t.Fatal("bad capture hitbox", r, dpi, w)
			}
		}
	}
}
func TestSimConnectLoadFailureIsSpecificAndRecovers(t *testing.T) {
	ms := choice{ID: "msfs", Name: msLabel, Available: true, pid: 3}
	xp := choice{ID: "xp", Name: xpLabel, Available: true, pid: 7, apiRoot: "local"}
	m := &mock{p: panel{122800, 121500, 121500, 122800, 108400, 113950, 117150, 110400}}
	n := &nativeCapture{tray: newTrayControl("", false), wake: make(chan struct{}, 1), overlay: func(overlayFrame) {}}
	n.numKnown.Store(true)
	n.numOn.Store(true)
	n.requestCapture(true)
	opts := []choice{ms}
	var err error = fmt.Errorf("%w: missing DLL", simConnectLoadFailure)
	c := controller{native: n, d: &detection{scan: func() ([]choice, error) { return opts, nil }, open: func(v choice) (adapter, error) {
		if v.ID == "msfs" && err != nil {
			return nil, err
		}
		return m, nil
	}}, s: state{Auto: true}}
	if c.refresh() {
		t.Fatal("connected without library")
	}
	c.applyTrayCapture(false, n.tray.revision.Load())
	c.publishNative()
	if n.overlayLast.Status != simConnectLoadNotice || n.overlayLast.Buttons[0].Connected || n.overlayLast.Rows[0].Left != "—" ||
		n.captureActive() || n.tray.reviewPhase() != reviewNone {
		t.Fatal("bad load error", n.overlayLast)
	}
	// Ordinary initialization failure is not mislabelled.
	err = fmt.Errorf("Local MSFS unavailable")
	c.until = time.Time{}
	c.refresh()
	c.publishNative()
	if strings.Contains(n.overlayLast.Status, "SimConnect.dll") || n.captureActive() {
		t.Fatal("ordinary wait mislabelled")
	}
	// Install/fix library, then retry with fresh readback; no physical review is necessary.
	err = nil
	c.until = time.Time{}
	c.applyTrayCapture(c.refresh(), n.tray.revision.Load())
	c.publishNative()
	if !n.captureActive() || strings.Contains(n.overlayLast.Status, "SimConnect.dll") {
		t.Fatal("load recovery failed")
	}
	// X-Plane is independent of SimConnect.
	opts = []choice{ms, xp}
	err = simConnectLoadFailure
	c.applyOverlayPick(overlayPick{"xp", c.s.Epoch})
	c.applyTrayCapture(c.refresh(), n.tray.revision.Load())
	c.publishNative()
	if c.s.SimID != "xp" || !n.captureActive() || m.writes != 0 {
		t.Fatal("X-Plane affected by missing DLL", c.s)
	}
}

func TestAutoCaptureButtonShowsRequestedBeforeReadback(t *testing.T) {
	path := filepath.Join(t.TempDir(), "auto.txt")
	prior := newTrayControl(path, false)
	if err := prior.setAuto(true); err != nil {
		t.Fatal(err)
	}
	n := &nativeCapture{tray: newTrayControl(path, false), overlay: func(overlayFrame) {}}
	n.numKnown.Store(true)
	n.numOn.Store(true)
	n.snapshot = state{Auto: true, SimID: "xp", Sim: xpLabel}
	n.fastView()
	f := n.overlayLast
	if !f.Visible || !f.CaptureRequested || f.CaptureDisabled || !f.Dim ||
		overlayCaptureTooltip(f) != "Pause keypad capture" || n.captureActive() || f.Buttons[0].Connected {
		t.Fatal("automatic startup icon does not distinguish intent from readback", f)
	}
}
