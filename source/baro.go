// SPDX-FileCopyrightText: 2026/2027 StefBee33
// SPDX-License-Identifier: GPL-3.0-or-later
// See LICENSE and LICENSE-NOTICE.md; for the SimConnect additional permission see SIMCONNECT-EXCEPTION.txt.

package main

import (
	"fmt"
	"math"
	"strconv"
	"time"
)

const baroRow = 6
const hPaPerInHg = 33.863886667
const standardInHg = 29.92125
const baroMinHPa, baroMaxHPa = 850, 1100 // trial input limits, not advertised instrument limits
const baroReadTolerance = 0.00015        // inHg; enough for X-Plane float serialization

type baroPanel struct {
	Valid       bool    `json:"valid"`
	Pressure    float64 `json:"pressure"` // authoritative inHg, never derived from a displayed string
	STD         bool    `json:"std"`      // only true with a verified separate mode flag
	CanWrite    bool    `json:"canWrite"`
	CanSTD      bool    `json:"canStd"`
	STDNotice   string  `json:"stdNotice,omitempty"`
	WriteNotice string  `json:"writeNotice,omitempty"`
}
type baroReader interface{ baro() baroPanel }
type baroWriter interface {
	baroReader
	writeBARO(float64) error
	toggleSTD() error
}

func (p baroPanel) stdNotice() string {
	if p.STDNotice != "" {
		return p.STDNotice
	}
	return "STD BARO control unavailable."
}
func (p baroPanel) writeNotice() string {
	if p.WriteNotice != "" {
		return p.WriteNotice
	}
	return "Pressure is read-only."
}
func readBARO(a adapter) baroPanel {
	if r, ok := a.(baroReader); ok {
		return r.baro()
	}
	return baroPanel{}
}
func validBARO(p float64) bool { return p >= baroMinHPa/hPaPerInHg && p <= baroMaxHPa/hPaPerInHg }
func baroEntry(d string, rightInHg bool) (float64, bool) {
	if len(d) < 1 || len(d) > 4 {
		return 0, false
	}
	for _, c := range d {
		if c < '0' || c > '9' {
			return 0, false
		}
	}
	v, _ := strconv.Atoi(d)
	for i := len(d); i <= 4; i++ {
		p := float64(v) / hPaPerInHg
		if rightInHg {
			p = float64(v) / 100
		}
		if validBARO(p) {
			return p, true
		}
		if p > baroMaxHPa/hPaPerInHg {
			break
		}
		v *= 10
	}
	return 0, false
}
func baroFormat(p float64, inHg bool) string {
	if inHg {
		return fmt.Sprintf("%.2f inHg", p)
	}
	return fmt.Sprintf("%.0f hPa", p*hPaPerInHg)
}
func baroSame(a, b baroPanel) bool {
	return a.Valid == b.Valid && a.STD == b.STD && a.CanWrite == b.CanWrite && a.CanSTD == b.CanSTD && math.Abs(a.Pressure-b.Pressure) <= baroReadTolerance
}

// A unit exchange is a temporary presentation change for this session.
// Startup preferences are controlled only through Settings.
func (c *controller) swapBARO() {
	c.s.BARORightInHg = !c.s.BARORightInHg
	c.s.Status = "Pressure units exchanged."
}
func (c *controller) performBARO(x action) {
	before := c.s.BARO
	if x.Row != baroRow || !before.Valid || !baroSame(before, x.BARO) || x.BARORightInHg != c.s.BARORightInHg {
		c.s.Status = "Pressure or units changed. Review the display; nothing sent."
		return
	}
	if e := c.allowNativeWrite(); e != nil {
		c.s.Status = e.Error()
		return
	}
	if x.Cmd == "baro-units" {
		c.swapBARO()
		return
	}
	a, ok := c.a.(baroWriter)
	if !ok || (x.Cmd != "baro-std" && !before.CanWrite) {
		c.s.Status = before.writeNotice()
		return
	}
	toggle := x.Cmd == "baro-std"
	wantSTD := toggle && !before.STD
	var target float64
	if toggle {
		if !before.CanSTD {
			c.s.Status = before.stdNotice()
			return
		}
		target = standardInHg
	} else {
		if before.STD {
			c.s.Status = "Long-press minus to disengage STD BARO, then enter pressure."
			return
		}
		target, ok = baroEntry(x.Code, x.BARORightInHg)
		if !ok {
			c.s.Status = "Pressure out of range. Nothing sent."
			return
		}
	}
	var err error
	if guarded, ok := a.(interface {
		writeBAROGuarded(float64, func() error) error
		toggleSTDGuarded(func() error) error
	}); ok {
		if toggle {
			err = guarded.toggleSTDGuarded(c.allowNativeWrite)
		} else {
			err = guarded.writeBAROGuarded(target, c.allowNativeWrite)
		}
	} else if toggle {
		err = a.toggleSTD()
	} else {
		err = a.writeBARO(target)
	}
	if err != nil {
		c.frequencyFailure("Pressure change not confirmed", err)
		return
	}
	until := time.Now().Add(1500 * time.Millisecond)
	for time.Now().Before(until) {
		radio, e := c.a.read()
		if e != nil {
			err = e
			break
		}
		p := a.baro()
		if radio != x.Radio {
			err = fmt.Errorf("radio readback changed")
			break
		}
		// When leaving STD, the simulator is authoritative for the restored
		// pressure. Do not compare it to, or overwrite it with, a cache.
		pressureOK := toggle && before.STD || math.Abs(p.Pressure-target) <= baroReadTolerance
		confirmed := p.Valid && p.STD == wantSTD && pressureOK
		if match, ok := a.(interface {
			baroReadbackOK(baroPanel, bool, bool, float64) bool
		}); ok {
			confirmed = match.baroReadbackOK(p, toggle, wantSTD, target)
		}
		if confirmed {
			c.s.BARO = p
			c.s.Status = "Pressure confirmed by the simulator."
			if toggle {
				if wantSTD {
					c.s.Status = "STD BARO on. Confirmed by the simulator."
				} else {
					c.s.Status = "STD BARO off. Pressure confirmed by the simulator."
				}
			}
			if x.Cmd == "baro-transfer" {
				c.swapBARO()
				c.s.Status = "Pressure confirmed. " + c.s.Status
			}
			c.s.Epoch++
			return
		}
		time.Sleep(80 * time.Millisecond)
	}
	if err == nil {
		err = fmt.Errorf("no matching pressure and mode readback")
	}
	msg := "Pressure change not confirmed"
	if toggle && before.STD {
		msg = "STD BARO disengagement not confirmed"
	} else if toggle {
		msg = "STD BARO engagement not confirmed"
	}
	c.frequencyFailure(msg, err)
}
