// SPDX-FileCopyrightText: 2026/2027 StefBee33
// SPDX-License-Identifier: GPL-3.0-or-later
// See LICENSE and LICENSE-NOTICE.md; for the SimConnect additional permission see SIMCONNECT-EXCEPTION.txt.

package main

import (
	"errors"
	"testing"
)

type fakeAudio struct {
	mock
	s     audioPanel
	model string
	ops   []int
}

func (m *fakeAudio) audio() audioPanel { return m.s }
func (m *fakeAudio) setAudio(i int, mic, on bool) error {
	if mic {
		m.ops = append(m.ops, 20+i)
		if m.model == "reject" {
			return errors.New("rejected")
		}
		if m.model == "ignore" {
			return nil
		}
		old := m.s.TX
		m.s.TX = i
		m.s.RX[i] = true
		if m.model == "MSFS" || i == 0 {
			m.s.RX[old] = false
		}
	} else {
		n := 0
		if on {
			n = 1
		}
		m.ops = append(m.ops, 10+2*i+n)
		m.s.RX[i] = on
	}
	return nil
}
func TestAudio(t *testing.T) {
	for _, model := range []string{"MSFS", "XP", "reject", "ignore"} {
		t.Run(model, func(t *testing.T) {
			m := &fakeAudio{s: audioPanel{true, [2]bool{true, false}, 0}, model: model}
			m.p = panel{122800, 121500, 121500, 122800, 108400, 108100, 113950, 108200}
			c := controller{open: func() (adapter, error) { return m, nil }}
			c.refresh()
			input := func(cmd string, row int) action {
				return action{Cmd: cmd, Row: row, Epoch: c.s.Epoch, Radio: c.s.Radio, Audio: c.s.Audio}
			}
			send := func(cmd string, row int) { c.perform(input(cmd, row)) }
			send("rx", 1)
			if len(m.ops) != 0 {
				t.Fatal("unarmed write")
			}
			send("arm", 0)
			send("rx", 0)
			send("mic", 0)
			send("rx", 3)
			if len(m.ops) != 0 {
				t.Fatal("invalid or redundant writes", m.ops)
			}
			stale := input("mic", 1)
			m.s.RX[1] = true
			c.perform(stale)
			if len(m.ops) != 0 {
				t.Fatal("stale audio written")
			}
			send("rx", 1)
			if len(m.ops) != 1 || m.s.RX[1] {
				t.Fatal(m.ops, m.s)
			}
			send("mic", 1)
			if model == "reject" || model == "ignore" {
				if len(m.ops) != 2 || c.s.Armed || c.s.Ready {
					t.Fatal("failed selection not fenced", m.ops, c.s)
				}
				return
			}
			if m.s != (audioPanel{true, [2]bool{true, true}, 1}) || c.s.Audio != m.s {
				t.Fatal(m.ops, m.s, c.s)
			}
			if model == "XP" && len(m.ops) != 2 || model == "MSFS" && (len(m.ops) != 3 || m.ops[2] != 11) {
				t.Fatal(m.ops)
			}
			send("mic", 0)
			if m.s != (audioPanel{true, [2]bool{true, true}, 0}) || m.ops[len(m.ops)-1] != 13 || m.writes != 0 {
				t.Fatal(m.ops, m.s)
			}
		})
	}
}
