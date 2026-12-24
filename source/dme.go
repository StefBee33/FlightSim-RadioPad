// SPDX-FileCopyrightText: 2026/2027 StefBee33
// SPDX-License-Identifier: GPL-3.0-or-later
// See LICENSE and LICENSE-NOTICE.md; for the SimConnect additional permission see SIMCONNECT-EXCEPTION.txt.

package main

import (
	"encoding/binary"
	"fmt"
	"math"
	"strings"
	"time"
)

type dmeReading struct {
	Freq int     `json:"freq"`
	ID   string  `json:"id"`
	NM   float64 `json:"nm"`
}
type dmeSample struct {
	valid, pairedOnly bool
	mode              int
	rf                [2]dmeReading
}
type dmePanel struct {
	Valid      bool          `json:"valid"`
	PairedOnly bool          `json:"pairedOnly"`
	Mode       int           `json:"mode"`
	Resume     int           `json:"resume"`
	RF         [2]dmeReading `json:"rf"`
}
type dmeReader interface{ dme() dmeSample }
type dmeWriter interface{ setDME(int) error }

func dmeSignal(freq int, id string, nm float64, flag bool) dmeReading {
	r := dmeReading{Freq: freq}
	id = strings.TrimSpace(id)
	if !flag || !readable(2, freq) || len(id) < 1 || len(id) > 8 || !(nm > 0 && nm <= 399) {
		return r
	}
	for _, ch := range id {
		if !(ch >= 'A' && ch <= 'Z' || ch >= '0' && ch <= '9') {
			return r
		}
	}
	r.ID = id
	r.NM = math.Round(nm*10) / 10
	return r
}

type settleDME struct {
	last        dmeReading
	staleID     string
	until       time.Time
	initialized bool
}
type dmeTracker [2]settleDME

func (t *settleDME) update(now time.Time, r dmeReading) dmeReading {
	if !t.initialized || t.last.Freq != r.Freq {
		if t.initialized {
			t.staleID = t.last.ID
		}
		t.until = now.Add(1200 * time.Millisecond)
		t.initialized = true
	}
	t.last = r
	if r.ID != t.staleID {
		t.staleID = ""
	}
	if now.Before(t.until) || (t.staleID != "" && t.staleID == r.ID) {
		return dmeReading{Freq: r.Freq}
	}
	return r
}

func (c *controller) clearDME() {
	c.s.DME = dmePanel{Resume: -1}
	c.dmeTrack = dmeTracker{}
	c.pairKnown = false
}
func (c *controller) refreshDME() {
	a, ok := c.a.(dmeReader)
	if !ok {
		c.clearDME()
		return
	}
	p := a.dme()
	if !p.valid {
		c.clearDME()
		return
	}
	c.s.DME = dmePanel{Valid: true, PairedOnly: p.pairedOnly, Mode: p.mode, Resume: -1}
	if !p.pairedOnly {
		if p.mode == 0 || p.mode == 1 {
			c.lastPair = p.mode
			c.pairKnown = true
		}
		if c.pairKnown {
			c.s.DME.Resume = c.lastPair
		}
	}
	now := time.Now()
	for i, r := range p.rf {
		if !p.pairedOnly && p.mode != 2 && r.Freq != c.s.Radio[4+2*p.mode] {
			r.ID = ""
			r.NM = 0
		}
		c.s.DME.RF[i] = c.dmeTrack[i].update(now, r)
	}
}
func (c *controller) performDME(x action) {
	a, ok := c.a.(dmeWriter)
	r, has := c.a.(dmeReader)
	p := c.s.DME
	if !ok || !has || !p.Valid || p.PairedOnly || x.Mode != p.Mode || x.Resume != p.Resume {
		c.s.Status = "DME mode unavailable or changed. Nothing sent."
		return
	}
	to := p.Mode
	switch x.Cmd {
	case "dme-next":
		if p.Mode == 2 {
			c.s.Status = "Long-press minus to disengage DME HOLD."
			return
		}
		to = 1 - p.Mode
	case "dme-hold":
		if p.Mode != 2 {
			to = 2
		}
	case "dme-release":
		if p.Mode == 2 {
			if p.Resume < 0 {
				c.s.Status = "Previous NAV source unknown. Disengage DME HOLD in the cockpit."
				return
			}
			to = p.Resume
		}
	}
	if to == p.Mode {
		c.s.Status = "DME mode unchanged. Nothing sent."
		return
	}
	old := c.s.Radio
	before := r.dme()
	if p.Mode != 2 && before.rf[0].Freq != old[4+2*p.Mode] {
		c.s.Status = "DME receiver still retuning. Nothing sent."
		return
	}
	expectFreq := before.rf[0].Freq
	if to != 2 {
		expectFreq = old[4+2*to]
	}
	if e := c.allowNativeWrite(); e != nil {
		c.s.Status = "Keypad capture ended. Nothing sent."
		return
	}
	if e := a.setDME(to); e != nil {
		c.frequencyFailure("DME change not confirmed", e)
		return
	}
	until := time.Now().Add(2500 * time.Millisecond)
	for time.Now().Before(until) {
		current, e := c.a.read()
		if e != nil {
			c.frequencyFailure("DME change not confirmed", e)
			return
		}
		if current != old {
			c.frequencyFailure("DME change not confirmed", fmt.Errorf("NAV or COM changed"))
			return
		}
		d := r.dme()
		if d.valid && d.mode == to && d.rf[0].Freq == expectFreq {
			c.refreshDME()
			c.s.Audio = readAudio(c.a)
			c.s.XPDR = readXPDR(c.a)
			c.s.XPDRIdent = readIdent(c.a)
			c.s.Status = "DME mode confirmed by the simulator."
			c.s.Epoch++
			return
		}
		if d.valid && d.mode != to && d.mode != p.Mode {
			break
		}
		time.Sleep(90 * time.Millisecond)
	}
	c.frequencyFailure("DME change not confirmed", fmt.Errorf("no matching DME readback"))
}

func decodeMSFSDME(b []byte, base panel) dmeSample {
	if len(b) < 512 {
		return dmeSample{}
	}
	f := func(i int) float64 { return math.Float64frombits(binary.LittleEndian.Uint64(b[i : i+8])) }
	id1, _, _ := strings.Cut(string(b[448:480]), "\x00")
	id2, _, _ := strings.Cut(string(b[480:512]), "\x00")
	return dmeSample{valid: true, pairedOnly: true, rf: [2]dmeReading{dmeSignal(base[4], id1, f(424), f(416) == 1), dmeSignal(base[6], id2, f(440), f(432) == 1)}}
}
