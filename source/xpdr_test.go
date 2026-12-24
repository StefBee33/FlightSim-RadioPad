// SPDX-FileCopyrightText: 2026/2027 StefBee33
// SPDX-License-Identifier: GPL-3.0-or-later
// See LICENSE and LICENSE-NOTICE.md; for the SimConnect additional permission see SIMCONNECT-EXCEPTION.txt.

package main

import (
	"strings"
	"testing"
)

type xpdrMock struct {
	mock
	current         xpdrPanel
	modeChangesCode bool
	commands        []string
}

func (m *xpdrMock) xpdr() xpdrPanel { return m.current }
func (m *xpdrMock) setXPDRCode(code string) error {
	m.commands = append(m.commands, code)
	m.current.Code = code
	return nil
}
func (m *xpdrMock) setXPDRMode(mode string) error {
	m.commands = append(m.commands, mode)
	m.current.Mode = mode
	if m.modeChangesCode {
		m.current.Code = "4321"
	}
	return nil
}
func TestLiveXPDR(t *testing.T) {
	for _, sim := range []string{"MSFS 2024", "X-Plane 12"} {
		t.Run(sim, func(t *testing.T) {
			m := &xpdrMock{current: xpdrPanel{true, "1234", "STBY"}}
			c := controller{open: func() (adapter, error) { return m, nil }}
			c.s.Sim = sim
			c.refresh()
			press := func(cmd, code string) {
				c.perform(action{Cmd: cmd, Code: code, Row: 4, XPDR: c.s.XPDR, Radio: c.s.Radio, Epoch: c.s.Epoch})
			}
			press("xpdr-set", "0421")
			if len(m.commands) != 0 {
				t.Fatal("unarmed write")
			}
			press("arm", "")
			press("xpdr-set", "0890")
			press("xpdr-set", "42")
			press("xpdr-set", "")
			if len(m.commands) != 0 {
				t.Fatal("sent invalid code")
			}
			press("xpdr-set", "0421")
			if c.s.XPDR != (xpdrPanel{true, "0421", "STBY"}) {
				t.Fatal(c.s)
			}
			press("xpdr-set", "0421")
			if len(m.commands) != 1 {
				t.Fatal("same code sent unnecessarily")
			}
			modes := []string{"ON", "ALT", "STBY"}
			if sim == "X-Plane 12" {
				modes = []string{"ON", "ALT", "GND", "STBY"}
			}
			for _, mode := range modes {
				press("xpdr-mode", "")
				if c.s.XPDR != (xpdrPanel{true, "0421", mode}) {
					t.Fatal(c.s)
				}
			}
			m.current.Code = "0420"
			press("xpdr-mode", "")
			if len(m.commands) != 1+len(modes) || !strings.Contains(c.s.Status, "transponder setting changed") {
				t.Fatal(c.s, m.commands)
			}
			m.modeChangesCode = true
			press("xpdr-mode", "")
			if c.s.Armed || c.s.Ready || !strings.Contains(c.s.Status, "not confirmed") {
				t.Fatal(c.s)
			}
		})
	}
}
func TestXPDRRepresentations(t *testing.T) {
	for _, tc := range []struct {
		msfs    bool
		encoded int
		on      int
		alt     int
	}{{true, 1057, 3, 4}, {false, 421, 2, 3}} {
		n, e := xpdrEncode("0421", tc.msfs)
		if e != nil || n != tc.encoded {
			t.Fatal(n, e)
		}
		if got := xpdrSnapshot(n, tc.on, tc.msfs); got != (xpdrPanel{true, "0421", "ON"}) {
			t.Fatal(got)
		}
		if v, e := xpdrModeValue("ALT", tc.msfs); v != tc.alt || e != nil {
			t.Fatal(v, e)
		}
		if _, e := xpdrModeValue("OFF", tc.msfs); e == nil {
			t.Fatal("OFF writable")
		}
		if _, e := xpdrModeValue("GND", tc.msfs); (e != nil) != tc.msfs {
			t.Fatal(e)
		}
	}
}
