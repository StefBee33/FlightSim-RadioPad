// SPDX-FileCopyrightText: 2026/2027 StefBee33
// SPDX-License-Identifier: GPL-3.0-or-later
// See LICENSE and LICENSE-NOTICE.md; for the SimConnect additional permission see SIMCONNECT-EXCEPTION.txt.

package main

import (
	"fmt"
	"strings"
	"testing"
	"time"
)

type identMock struct {
	xpdrMock
	value                           identPanel
	triggers                        int
	reject, noReadback, changesCode bool
}

func (m *identMock) ident() identPanel { return m.value }
func (m *identMock) triggerIdent() error {
	m.triggers++
	if m.reject {
		return fmt.Errorf("simulator rejected")
	}
	if !m.noReadback {
		m.value.Active = true
	}
	if m.changesCode {
		m.current.Code = "1234"
	}
	return nil
}
func TestIdentOneShotAndReadback(t *testing.T) {
	for _, sim := range []string{"X-Plane 12", "MSFS 2024"} {
		t.Run(sim, func(t *testing.T) {
			m := &identMock{xpdrMock: xpdrMock{current: xpdrPanel{true, "0421", "ALT"}}, value: identPanel{true, false, true}}
			c := controller{open: func() (adapter, error) { return m, nil }}
			c.s.Sim = sim
			c.refresh()
			press := func(cmd string) { x := nativeBasis(c.s, 4); x.Cmd = cmd; c.perform(x) }
			press("xpdr-ident")
			if m.triggers != 0 {
				t.Fatal("unarmed")
			}
			press("arm")
			press("xpdr-ident")
			if m.triggers != 1 || !c.s.XPDRIdent.Active || c.s.XPDR.Code != "0421" || c.s.XPDR.Mode != "ALT" || !strings.Contains(c.s.Status, "confirmed") {
				t.Fatal(c.s, m.triggers)
			}
			press("xpdr-ident")
			if m.triggers != 1 {
				t.Fatal("active retrigger")
			}
			m.value.Active = false
			c.refresh()
			f := makeOverlay(c.s, nativeView{Active: true, Row: 4})
			if f.Rows[5].Sub != "" {
				t.Fatal("stale IDENT")
			}
			press("xpdr-ident")
			if m.triggers != 2 {
				t.Fatal("not triggered after expiry")
			}
			f = makeOverlay(c.s, nativeView{Active: true, Row: 4})
			if f.Rows[5].Sub != "IDENT" || !f.Rows[5].SubOn || f.Rows[5].Left != "0421" || f.Rows[5].Right != "ALT" {
				t.Fatal(f.Rows[5])
			}
			m.value.Active = false
			m.current.Mode = "STBY"
			c.refresh()
			press("xpdr-ident")
			if m.triggers != 2 || !strings.Contains(c.s.Status, "ON or ALT") {
				t.Fatal(c.s, m.triggers)
			}
			m.current.Mode = "ALT"
			m.value.Valid = false
			c.refresh()
			press("xpdr-ident")
			if m.triggers != 2 {
				t.Fatal("unverified state")
			}
			m.value.Valid = true
			c.refresh()
			m.current.Code = "4321"
			press("xpdr-ident")
			if m.triggers != 2 || !strings.Contains(c.s.Status, "transponder changed") {
				t.Fatal(c.s)
			}
			m.changesCode = true
			press("xpdr-ident")
			if m.triggers != 3 || c.s.Armed || c.s.Ready || !strings.Contains(c.s.Status, "IDENT not confirmed") {
				t.Fatal(c.s, m.triggers)
			}
		})
	}
}

func TestIdentGesture(t *testing.T) {
	s := state{Ready: true, Armed: true, Epoch: 1, XPDR: xpdrPanel{true, "0421", "ALT"}, XPDRIdent: identPanel{true, false, true}, XPDRIdentTriggerDelayMS: 600}
	n := nativeCapture{row: 4}
	now := time.Now()
	step := func(key string, up bool, ms int) (action, string) {
		return n.consume(s, nativeEvent{key: key, up: up, at: now.Add(time.Duration(ms) * time.Millisecond)})
	}
	if x, _ := step("-", false, 0); x.Cmd != "" {
		t.Fatal(x)
	}
	if x, _ := step("-", true, 599); x.Cmd != "" {
		t.Fatal(x)
	}
	step("-", false, 1000)
	if x, _ := step("-", true, 1600); x.Cmd != "xpdr-ident" || x.Row != 4 {
		t.Fatal(x)
	}
	if x, _ := step("-", true, 1800); x.Cmd != "" {
		t.Fatal(x)
	}
	// Starting to edit, changing rows or losing a capture session cancels the gesture.
	step("-", false, 2000)
	step("1", false, 2100)
	if x, _ := step("-", true, 2800); x.Cmd != "" || n.digits != "1" {
		t.Fatal(x, n.digits)
	}
	step("Backspace", false, 2900)
	step("-", false, 3000)
	s.XPDRIdent.Active = true
	if x, _ := step("-", true, 3700); x.Cmd != "" {
		t.Fatal(x)
	}
	s.XPDRIdent.Active = false
	step("-", false, 4000)
	n.session.Add(1)
	if x, _ := step("-", true, 4700); x.Cmd != "" {
		t.Fatal(x)
	}
	step("-", false, 5000)
	step("/", false, 5100)
	if x, _ := step("-", true, 5700); x.Cmd != "" {
		t.Fatal(x)
	}
}

func TestIdentNoRetryWhenUnconfirmed(t *testing.T) {
	for _, reject := range []bool{false, true} {
		t.Run(fmt.Sprintf("rejected=%v", reject), func(t *testing.T) {
			m := &identMock{xpdrMock: xpdrMock{current: xpdrPanel{true, "0421", "ALT"}}, value: identPanel{true, false, true}, reject: reject, noReadback: true}
			c := controller{open: func() (adapter, error) { return m, nil }}
			c.refresh()
			press := func(cmd string) { x := nativeBasis(c.s, 4); x.Cmd = cmd; c.perform(x) }
			press("arm")
			press("xpdr-ident")
			if m.triggers != 1 || c.s.Armed || c.s.Ready || !strings.Contains(c.s.Status, "IDENT not confirmed") {
				t.Fatal(c.s, m.triggers)
			}
			press("xpdr-ident")
			if m.triggers != 1 {
				t.Fatal("retried uncertain IDENT")
			}
		})
	}
}
