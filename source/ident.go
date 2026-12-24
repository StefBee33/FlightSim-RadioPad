// SPDX-FileCopyrightText: 2026/2027 StefBee33
// SPDX-License-Identifier: GPL-3.0-or-later
// See LICENSE and LICENSE-NOTICE.md; for the SimConnect additional permission see SIMCONNECT-EXCEPTION.txt.

package main

import (
	"fmt"
	"time"
)

// IDENT is a transient simulator-owned indication, separate from the
// transponder code and mode (including when the pilot presses IDENT in-cockpit).
type identPanel struct {
	Valid      bool `json:"valid"`
	Active     bool `json:"active"`
	CanTrigger bool `json:"canTrigger"`
}

type identAdapter interface {
	ident() identPanel
	triggerIdent() error
}

func readIdent(a adapter) identPanel {
	if t, ok := a.(identAdapter); ok {
		return t.ident()
	}
	return identPanel{}
}

// Restrict initial control to the verified transmitting modes, independently
// of whether the simulator would illuminate an IDENT indication in standby.
func identModeAllowed(mode string) bool { return mode == "ON" || mode == "ALT" }

func identNotice(x xpdrPanel, i identPanel) string {
	if !x.Valid || !i.Valid || !i.CanTrigger {
		return "IDENT unavailable. Nothing sent."
	}
	if i.Active {
		return "IDENT already active. Nothing sent."
	}
	if !identModeAllowed(x.Mode) {
		return "IDENT requires XPDR ON or ALT. Nothing sent."
	}
	return ""
}

func (c *controller) performIdent(x action) {
	a, ok := c.a.(identAdapter)
	old, ident := c.s.XPDR, c.s.XPDRIdent
	if x.Row != 4 || !ok {
		c.s.Status = "IDENT unavailable. Nothing sent."
		return
	}
	if old != x.XPDR || ident != x.XPDRIdent {
		c.s.Status = "IDENT not sent: transponder changed. Review and try again."
		return
	}
	if msg := identNotice(old, ident); msg != "" {
		c.s.Status = msg
		return
	}
	if e := c.allowNativeWrite(); e != nil {
		c.s.Status = "Keypad capture ended. Nothing sent."
		return
	}
	oldRadio, oldAudio := c.s.Radio, c.s.Audio
	uncertain := func(e error) {
		c.lost(fmt.Errorf("IDENT not confirmed. Check the cockpit before resuming keypad capture: %w", e))
		c.until = time.Now().Add(4 * time.Second)
	}
	// A single command, never replayed even on timeout. No local expiry timer.
	if e := a.triggerIdent(); e != nil {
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
		i := a.ident()
		if p != oldRadio || readAudio(c.a) != oldAudio || readXPDR(c.a) != old || !i.Valid || !i.CanTrigger {
			uncertain(fmt.Errorf("unexpected simulator readback"))
			return
		}
		if i.Active {
			streak++
			if streak == 2 {
				c.s.XPDRIdent = i
				c.s.Epoch++
				c.s.Status = "IDENT confirmed by the simulator."
				return
			}
		} else {
			streak = 0
		}
		time.Sleep(100 * time.Millisecond)
	}
	uncertain(fmt.Errorf("no matching readback"))
}
