// SPDX-FileCopyrightText: 2026/2027 StefBee33
// SPDX-License-Identifier: GPL-3.0-or-later
// See LICENSE and LICENSE-NOTICE.md; for the SimConnect additional permission see SIMCONNECT-EXCEPTION.txt.

package main

import (
	"testing"
	"time"
)

func TestOverlayChooserLayoutStates(t *testing.T) {
	s := state{Auto: true, SimID: "xp", Sim: xpLabel, Ready: true, Armed: true, Epoch: 8,
		Radio: panel{122800, 118100}, Choices: []choice{{ID: "msfs", Available: false}, {ID: "xp", Available: true}}}
	f := makeOverlaySelection(s, nativeView{Active: true, Digits: "123"}, true, false, false, false)
	if !f.Visible || f.Picker || !f.Buttons[0].Connected || !f.Buttons[0].Chevron || f.Buttons[1].ID != "" || !f.Rows[0].Selected || !f.Rows[0].EditRight {
		t.Fatal(f)
	}
	opened := makeOverlaySelection(s, nativeView{Digits: "123"}, true, true, false, false)
	if !opened.Visible || !opened.Picker || !opened.Dim || opened.Buttons[0].ID != "xp" || !opened.Buttons[0].Connected ||
		opened.Buttons[0].Chevron || opened.Buttons[1].Available || opened.Buttons[1].ID != "msfs" ||
		opened.Rows[0].Selected || opened.Rows[0].Right != "118.100" {
		t.Fatal(opened)
	}
	for _, dpi := range []int32{96, 120, 144} {
		box := overlayButtonRect(0, dpi)
		x, y := box.Left+3, box.Top+3
		if overlayButtonAt(f, x, y, dpi) != 0 || overlayButtonAt(opened, x, y, dpi) != 0 ||
			overlayButtonRect(1, dpi).Left <= box.Right {
			t.Fatal(dpi)
		}
	}
	if f := makeOverlaySelection(s, nativeView{}, false, true, false, false); f.Visible {
		t.Fatal(f)
	}
	s.SimID = ""
	s.Sim = ""
	s.Armed = false
	s.Ready = false
	s.Choices[0].Available = true
	s.Status = "Detected"
	start := makeOverlaySelection(s, nativeView{}, true, false, false, false)
	if !start.Visible || !start.Picker || !start.Buttons[0].Available || !start.Buttons[1].Available ||
		start.Buttons[0].Connected || start.Buttons[1].Connected || start.Rows[0].Right != "—" {
		t.Fatal(start)
	}
}
func TestOverlayChooserRejectsUnavailableAndPausesCapture(t *testing.T) {
	s := state{Auto: true, SimID: "xp", Sim: xpLabel, Ready: true, Armed: true, Epoch: 8, Choices: []choice{{ID: "xp", Available: true}, {ID: "msfs"}}}
	n := nativeCapture{snapshot: s, overlayPicks: make(chan overlayPick, 1)}
	n.numKnown.Store(true)
	n.numOn.Store(true)
	n.gate.Store(&nativeGate{pid: 2, epoch: 8, until: time.Now().Add(time.Minute)})
	closed := makeOverlaySelection(s, nativeView{Active: true}, true, false, false, false)
	n.overlayClick(closed, 0)
	if n.captureActive() || n.session.Load() == 0 {
		t.Fatal("opening chooser did not pause capture")
	}
	f := makeOverlaySelection(s, nativeView{}, true, true, false, false)
	n.overlayClick(f, 1)
	if len(n.overlayPicks) != 0 {
		t.Fatal("unavailable sim selected")
	}
	n.overlayClick(f, 0)
	if !n.captureActive() {
		t.Fatal("closing chooser did not resume capture")
	}
	s.Choices[1].Available = true
	f = makeOverlaySelection(s, nativeView{}, true, true, false, false)
	n.overlayClick(f, 1)
	if n.captureActive() || len(n.overlayPicks) != 1 || (<-n.overlayPicks).id != "msfs" {
		t.Fatal("no safe selection request")
	}
}
func TestOverlaySwitchRequiresFreshTargetAndDoesNotArmOrWrite(t *testing.T) {
	ms := choice{ID: "msfs", Name: msLabel, Available: true, pid: 1}
	xp := choice{ID: "xp", Name: xpLabel, Available: true, pid: 2, apiRoot: "local"}
	options := []choice{ms, xp}
	a, b := &mock{}, &mock{}
	c := controller{d: &detection{scan: func() ([]choice, error) { return options, nil }, open: func(v choice) (adapter, error) {
		if v.ID == "msfs" {
			return a, nil
		}
		return b, nil
	}}}
	c.s.Auto = true
	c.refresh()
	c.applyOverlayPick(overlayPick{"xp", c.s.Epoch})
	if c.s.SimID != "xp" || c.s.Armed || !c.s.Ready {
		t.Fatal(c.s)
	}
	c.perform(action{Cmd: "arm", Epoch: c.s.Epoch, Radio: c.s.Radio})
	if !c.s.Armed {
		t.Fatal(c.s)
	}
	old := c.s.Epoch
	options = []choice{{ID: "msfs", Name: msLabel}, xp}
	c.applyOverlayPick(overlayPick{"msfs", old})
	if c.s.SimID != "xp" || !c.s.Armed {
		t.Fatal("unavailable target changed the current session", c.s)
	}
	options = []choice{ms, xp}
	c.applyOverlayPick(overlayPick{"msfs", old})
	if c.s.SimID != "msfs" || c.s.Armed || !c.s.Ready || c.s.Epoch == old || a.writes != 0 || b.writes != 0 {
		t.Fatal(c.s, a, b)
	}
	c.applyOverlayPick(overlayPick{"xp", old})
	if c.s.SimID != "msfs" {
		t.Fatal("stale click switched the simulator")
	}
}
func TestLEDRoundCoverage(t *testing.T) {
	if a := overlayLEDAlpha(0, 0, 8); a != 0 {
		t.Fatal(a)
	}
	if a := overlayLEDAlpha(3, 3, 8); a != 255 {
		t.Fatal(a)
	}
	a := overlayLEDAlpha(1, 1, 8)
	if a == 0 || a == 255 || a != overlayLEDAlpha(6, 1, 8) || a != overlayLEDAlpha(1, 6, 8) {
		t.Fatal(a)
	}
	if blendOverlayColor(0xFFFFFF, 0, 0) != 0 || blendOverlayColor(0xFFFFFF, 0, 255) != 0xFFFFFF {
		t.Fatal("bad endpoints")
	}
}
