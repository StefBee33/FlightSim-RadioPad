// SPDX-FileCopyrightText: 2026/2027 StefBee33
// SPDX-License-Identifier: GPL-3.0-or-later
// See LICENSE and LICENSE-NOTICE.md; for the SimConnect additional permission see SIMCONNECT-EXCEPTION.txt.

package main

import (
	"testing"
	"time"
)

func TestOverlayDisplaysOnlyLiveCapture(t *testing.T) {
	s := state{Ready: true, Armed: true, Sim: "X-Plane 12", Radio: panel{122800, 118100, 121500, 118200, 108400, 113950, 117150, 110400},
		Audio: audioPanel{Valid: true, RX: [2]bool{true, false}, TX: 0}, XPDR: xpdrPanel{true, "0123", "STBY"},
		DME: dmePanel{Valid: true, Mode: 2, RF: [2]dmeReading{{113950, "AMS", 2.9}, {}}}}
	v := nativeView{Active: true, Preview: true, Row: 5, Hold: true}
	f := makeOverlay(s, v)
	if !f.Visible || !f.Preview || !f.Rows[0].MIC || f.Rows[0].Left != "122.800" || f.Rows[2].Left != "108.40" ||
		f.Rows[4].Sub != "HOLD" || !f.Rows[4].Threshold || f.Rows[4].Left != "AMS 2.9 NM" || !f.Rows[4].Selected || f.Rows[5].Left != "0123" {
		t.Fatal(f)
	}
	v.Active = false
	if f := makeOverlay(s, v); f.Visible || f.Rows[4].Threshold {
		t.Fatal(f)
	}
	v.Active = true
	s.Armed = false
	if f := makeOverlay(s, v); f.Visible {
		t.Fatal(f)
	}
}
func TestOverlayRetainsEditAcrossCapturePause(t *testing.T) {
	s := state{Ready: true, Armed: true, Epoch: 1, Radio: panel{122800, 118100}}
	n := nativeCapture{snapshot: s}
	n.gate.Store(&nativeGate{pid: 1, epoch: 1, until: time.Now().Add(time.Minute)})
	n.numKnown.Store(true)
	n.numOn.Store(true)
	n.consume(s, nativeEvent{key: "1", at: time.Now()})
	n.consume(s, nativeEvent{key: "2", at: time.Now()})
	var output []overlayFrame
	n.overlay = func(f overlayFrame) { output = append(output, f) }
	n.fastView()
	n.numOn.Store(false)
	n.session.Add(1)
	n.fastView()
	n.numOn.Store(true)
	n.session.Add(1)
	n.fastView()
	if len(output) != 3 || !output[0].Visible || output[1].Visible || !output[2].Visible ||
		output[0].Rows[0].Right != "12" || output[2].Rows[0].Right != "12" || !output[2].Rows[0].EditRight {
		t.Fatal(output)
	}
}
func TestOverlayGeometryAcrossMonitors(t *testing.T) {
	cases := []struct{ r, w, want overlayRect }{
		{overlayRect{-1850, 90, -1370, 460}, overlayRect{-1920, 0, 0, 1040}, overlayRect{-1850, 90, -1370, 460}},
		{overlayRect{-1850, 90, -1370, 460}, overlayRect{0, 0, 1920, 1040}, overlayRect{0, 90, 480, 460}},
		{overlayRect{1900, 900, 2380, 1270}, overlayRect{0, 0, 1920, 1040}, overlayRect{1440, 670, 1920, 1040}},
		{overlayRect{0, 0, 2200, 1400}, overlayRect{0, 0, 1920, 1040}, overlayRect{0, 0, 1920, 1040}},
	}
	for _, c := range cases {
		if r := constrainOverlay(c.r, c.w); r != c.want {
			t.Fatalf("%+v => %+v, want %+v", c.r, r, c.want)
		}
	}
}

func TestOverlayRemainsVisibleThroughReadbackLoss(t *testing.T) {
	s := state{Auto: true, Sim: xpLabel, SimID: "xp", Ready: true, Armed: true, Epoch: 1, Radio: panel{122800, 118100}}
	n := &nativeCapture{snapshot: s}
	n.numKnown.Store(true)
	n.numOn.Store(true)
	n.lastRefresh = time.Now().Add(-3 * time.Second)
	n.overlay = func(overlayFrame) {}
	c := controller{native: n, d: &detection{selected: choice{ID: "xp", pid: 7}}, s: s}
	c.publishNative()
	if f := n.overlayLast; n.captureActive() || !f.Visible || !f.Dim || f.Rows[0].Selected || f.Buttons[0].Connected {
		t.Fatal("aged readback should be visible but cannot capture", f)
	}
	c.lost(lostConnection)
	c.publishNative()
	if f := n.overlayLast; n.captureActive() || !f.Visible || !f.Dim || f.Rows[0].Left != "—" {
		t.Fatal("failed read must not leave the old values looking live", f)
	}
	n.numOn.Store(false)
	n.fastView()
	if n.overlayLast.Visible {
		t.Fatal("Num Lock off should still hide the overlay")
	}
	n.numOn.Store(true)
	n.fastView()
	if !n.overlayLast.Visible {
		t.Fatal("Num Lock on should restore the waiting overlay")
	}
	c.s.Ready = true
	c.s.Radio = s.Radio
	c.publishNative()
	if f := n.overlayLast; n.captureActive() || !f.Visible || !f.Buttons[0].Connected || f.Rows[0].Selected {
		t.Fatal("recovery should be visible, but must not auto-arm", f)
	}
	c.perform(action{Cmd: "disarm"})
	c.publishNative()
	if n.overlayLast.Visible {
		t.Fatal("explicit disarm should hide the panel")
	}

	c.clearChoice("Simulator disconnected.")
	c.publishNative()
	if f := n.overlayLast; n.captureActive() || !f.Visible || !f.Picker {
		t.Fatal("true disconnect should show the chooser without keypad capture", f)
	}
}

func TestOverlayDimsRecoveredReadbackWhileReviewPending(t *testing.T) {
	s := state{Auto: true, Sim: xpLabel, SimID: "xp", Ready: true, Radio: panel{122800, 118100}, CaptureReview: "DME change not confirmed"}
	v := nativeView{Tray: true, Requested: true, Review: reviewNeedOff}
	for _, phase := range []uint64{reviewNeedOff, reviewNeedOn, reviewAcknowledged} {
		v.Review = phase
		f := makeOverlaySelection(s, v, true, false, true, false)
		if !f.Visible || !f.Dim || !f.Buttons[0].Connected || f.Rows[0].Selected || f.Rows[0].Left != "122.800" {
			t.Fatalf("recovered readback must stay dim and connected until acknowledgement: %+v", f)
		}
	}
	v.Review = reviewNone
	v.Active = true
	s.Armed = true
	s.CaptureReview = ""
	f := makeOverlaySelection(s, v, true, false, true, false)
	if !f.Visible || f.Dim || !f.Rows[0].Selected {
		t.Fatalf("resumed capture looks suspended: %+v", f)
	}
}
