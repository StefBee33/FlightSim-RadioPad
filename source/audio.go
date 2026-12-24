// SPDX-FileCopyrightText: 2026/2027 StefBee33
// SPDX-License-Identifier: GPL-3.0-or-later
// See LICENSE and LICENSE-NOTICE.md; for the SimConnect additional permission see SIMCONNECT-EXCEPTION.txt.

package main

import (
	"fmt"
	"time"
)

// RX is selected monitoring, not signal activity. TX is mic selection, not PTT.
type audioPanel struct {
	Valid bool    `json:"valid"`
	RX    [2]bool `json:"rx"`
	TX    int     `json:"tx"`
}

type audioAdapter interface {
	audio() audioPanel
	setAudio(row int, mic, on bool) error
}

func isBit(v int) bool { return v == 0 || v == 1 }
func readAudio(a adapter) audioPanel {
	if aa, ok := a.(audioAdapter); ok {
		return aa.audio()
	}
	return audioPanel{}
}

func (c *controller) performAudio(x action) {
	if x.Row < 0 || x.Row > 1 {
		return
	}
	a, ok := c.a.(audioAdapter)
	before := c.s.Audio
	if !ok || !before.Valid {
		c.s.Status = "Audio state unavailable. Nothing sent."
		return
	}
	if before != x.Audio {
		c.s.Status = "Audio change not sent: cockpit audio changed. Try again."
		return
	}
	r := x.Row
	if x.Cmd == "rx" && before.TX == r && before.RX[r] {
		c.s.Status = "Receive stays on for the selected mic. Select the other mic first."
		return
	}
	radio := c.s.Radio
	uncertain := func(e error) {
		c.lost(fmt.Errorf("Audio change not confirmed. Check the cockpit before resuming keypad capture: %w", e))
		c.until = time.Now().Add(4 * time.Second)
	}
	// Accept only fresh, stable readback; never resend an unconfirmed command.
	wait := func(match func(audioPanel) bool, settle time.Duration) (audioPanel, error) {
		start := time.Now()
		limit := start.Add(1800 * time.Millisecond)
		prev := audioPanel{}
		count := 0
		for time.Now().Before(limit) {
			p, e := c.a.read()
			if e != nil {
				return prev, e
			}
			if p != radio {
				return prev, fmt.Errorf("frequencies changed during audio action")
			}
			s := a.audio()
			if s != prev {
				count = 0
				prev = s
			}
			if s.Valid && match(s) {
				count++
				if count >= 2 && time.Since(start) >= settle {
					return s, nil
				}
			} else {
				count = 0
			}
			time.Sleep(90 * time.Millisecond)
		}
		return prev, fmt.Errorf("no matching audio readback")
	}
	set := func(row int, mic, on bool) error {
		if e := c.allowNativeWrite(); e != nil {
			return e
		}
		return a.setAudio(row, mic, on)
	}
	current := before
	want := before
	if x.Cmd == "rx" {
		want.RX[r] = !before.RX[r]
		if e := set(r, false, want.RX[r]); e != nil {
			uncertain(e)
			return
		}
	} else {
		want.TX = r
		want.RX[r] = true
		if before.TX != r {
			want.RX[before.TX] = true
			if e := set(r, true, false); e != nil {
				uncertain(e)
				return
			}
			var e error
			current, e = wait(func(s audioPanel) bool { return s.TX == r }, 450*time.Millisecond)
			if e != nil {
				uncertain(e)
				return
			}
		}
		for i, on := range want.RX {
			if !on || current.RX[i] {
				continue
			}
			expected := current
			expected.RX[i] = true
			if e := set(i, false, true); e != nil {
				uncertain(e)
				return
			}
			var e error
			current, e = wait(func(s audioPanel) bool { return s == expected }, 150*time.Millisecond)
			if e != nil {
				uncertain(e)
				return
			}
		}
		if before == want {
			c.s.Status = "Mic already selected. Nothing sent."
			return
		}
	}
	got, e := wait(func(s audioPanel) bool { return s == want }, 180*time.Millisecond)
	if e != nil {
		uncertain(e)
		return
	}
	c.s.Audio = got
	c.s.Status = "Audio selection confirmed by the simulator."
	c.s.Epoch++
}
