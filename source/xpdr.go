// SPDX-FileCopyrightText: 2026/2027 StefBee33
// SPDX-License-Identifier: GPL-3.0-or-later
// See LICENSE and LICENSE-NOTICE.md; for the SimConnect additional permission see SIMCONNECT-EXCEPTION.txt.

package main

import (
	"fmt"
	"strconv"
	"time"
)

// Mode strings are normalized for the UI, not used as raw simulator values.
type xpdrPanel struct {
	Valid bool   `json:"valid"`
	Code  string `json:"code"`
	Mode  string `json:"mode"`
}
type xpdrAdapter interface {
	xpdr() xpdrPanel
	setXPDRCode(string) error
	setXPDRMode(string) error
}

func readXPDR(a adapter) xpdrPanel {
	if t, ok := a.(xpdrAdapter); ok {
		return t.xpdr()
	}
	return xpdrPanel{}
}
func validXPDRCode(code string) bool {
	if len(code) != 4 {
		return false
	}
	for i := range code {
		if code[i] < '0' || code[i] > '7' {
			return false
		}
	}
	return true
}
func xpdrSnapshot(rawCode, rawMode int, msfs bool) xpdrPanel {
	code := fmt.Sprintf("%04d", rawCode)
	modes := []string{"OFF", "STBY", "ON", "ALT", "TEST", "GND", "TA ONLY", "TA/RA"}
	if msfs {
		code = fmt.Sprintf("%04X", rawCode)
		modes = []string{"OFF", "STBY", "TEST", "ON", "ALT", "GND"}
	}
	if !validXPDRCode(code) || rawMode < 0 || rawMode >= len(modes) {
		return xpdrPanel{}
	}
	return xpdrPanel{true, code, modes[rawMode]}
}
func xpdrEncode(code string, msfs bool) (int, error) {
	if !validXPDRCode(code) {
		return 0, fmt.Errorf("invalid transponder code")
	}
	base := 10
	if msfs {
		base = 16
	}
	n, e := strconv.ParseInt(code, base, 32)
	return int(n), e
}
func xpdrModeValue(mode string, msfs bool) (int, error) {
	switch mode {
	case "STBY":
		return 1, nil
	case "ON":
		if msfs {
			return 3, nil
		}
		return 2, nil
	case "ALT":
		if msfs {
			return 4, nil
		}
		return 3, nil
	case "GND":
		if !msfs {
			return 5, nil
		}
	}
	return 0, fmt.Errorf("mode not verified for this simulator")
}
func nextXPDRMode(mode string, msfs bool) string {
	switch mode {
	case "STBY":
		return "ON"
	case "ON":
		return "ALT"
	case "ALT":
		if !msfs {
			return "GND"
		}
	}
	return "STBY"
}
func (c *controller) performXPDR(x action) {
	a, ok := c.a.(xpdrAdapter)
	old := c.s.XPDR
	if x.Row != 4 || !ok || !old.Valid {
		c.s.Status = "Transponder data unavailable. Nothing sent."
		return
	}
	if old != x.XPDR {
		c.s.Status = "Change not sent: transponder setting changed. Review and try again."
		return
	}
	want := old
	var write func() error
	if x.Cmd == "xpdr-set" {
		if !validXPDRCode(x.Code) {
			c.s.Status = "Squawk digits must be 0–7. Nothing sent."
			return
		}
		want.Code = x.Code
		write = func() error { return a.setXPDRCode(want.Code) }
	} else {
		want.Mode = nextXPDRMode(old.Mode, c.s.Sim == "MSFS 2024")
		write = func() error { return a.setXPDRMode(want.Mode) }
	}
	if want == old {
		c.s.Status = "Already at that value. Nothing sent."
		return
	}
	oldRadio, oldAudio := c.s.Radio, c.s.Audio
	uncertain := func(e error) {
		c.lost(fmt.Errorf("XPDR change not confirmed. Check the cockpit before resuming keypad capture: %w", e))
		c.until = time.Now().Add(4 * time.Second)
	}
	if e := c.allowNativeWrite(); e != nil {
		c.s.Status = "Keypad capture ended. Nothing sent."
		return
	}
	if e := write(); e != nil {
		uncertain(e)
		return
	}
	until := time.Now().Add(2400 * time.Millisecond)
	streak := 0
	for time.Now().Before(until) {
		p, e := c.a.read()
		if e != nil {
			uncertain(e)
			return
		}
		current, audio := a.xpdr(), readAudio(c.a)
		if p != oldRadio || audio != oldAudio || (current != old && current != want) {
			uncertain(fmt.Errorf("unexpected simulator readback"))
			return
		}
		if current == want {
			streak++
			if streak == 2 {
				c.s.XPDR = current
				c.s.XPDRIdent = readIdent(c.a)
				c.s.Epoch++
				c.s.Status = "XPDR confirmed by the simulator."
				return
			}
		} else {
			streak = 0
		}
		time.Sleep(100 * time.Millisecond)
	}
	uncertain(fmt.Errorf("no matching readback"))
}
