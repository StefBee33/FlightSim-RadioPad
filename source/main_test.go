// SPDX-FileCopyrightText: 2026/2027 StefBee33
// SPDX-License-Identifier: GPL-3.0-or-later
// See LICENSE and LICENSE-NOTICE.md; for the SimConnect additional permission see SIMCONNECT-EXCEPTION.txt.

package main

import (
	"errors"
	"strings"
	"testing"
)

type mock struct {
	p        panel
	writes   int
	fail     bool
	readfail bool
}

func (m *mock) read() (panel, error) {
	if m.readfail {
		return panel{}, errors.New("mock read failure")
	}
	return m.p, nil
}
func (m *mock) write(r, v int, swap bool) error {
	m.writes++
	if m.fail {
		return errors.New("mock write rejected")
	}
	i := r * 2
	if swap {
		m.p[i], m.p[i+1] = m.p[i+1], m.p[i]
	} else {
		m.p[i+1] = v
	}
	return nil
}
func (m *mock) close() {}
func TestLiveGuard(t *testing.T) {
	m := &mock{p: panel{122800, 121500, 121500, 122800, 108400, 108100, 113950, 108200}}
	c := controller{open: func() (adapter, error) { return m, nil }}
	if !c.refresh() || c.s.Armed {
		t.Fatal(c.s)
	}
	set := func(cmd string, r, v int) {
		c.perform(action{Cmd: cmd, Row: r, Freq: v, Epoch: c.s.Epoch, Radio: c.s.Radio})
	}
	set("set", 1, 123450)
	if m.writes != 0 {
		t.Fatal("unarmed write")
	}
	set("arm", 0, 0)
	set("set", 1, 123445)
	if m.writes != 0 {
		t.Fatal("unverified spacing sent")
	}
	set("set", 1, 123450)
	set("swap", 1, 0)
	if m.p[2] != 123450 || m.p[3] != 121500 || m.writes != 2 {
		t.Fatal(m)
	}
	set("set", 3, 114500)
	set("swap", 3, 0)
	if m.p[6] != 114500 || m.p[7] != 113950 || m.writes != 4 {
		t.Fatal(m)
	}
	m.p[1] = 123000
	set("swap", 1, 0)
	if m.writes != 4 {
		t.Fatal("stale write")
	}
	m.fail = true
	set("swap", 3, 0)
	if m.writes != 5 || c.s.Armed || c.s.Ready {
		t.Fatal("write error should disarm")
	}
}

func TestTransferPartialAndStale(t *testing.T) {
	init := panel{122800, 121500, 121500, 122800, 108400, 108100, 113950, 108200}
	for _, failAt := range []int{0, 1, 2} {
		m := &transferMock{p: init, failAt: failAt}
		c := controller{open: func() (adapter, error) { return m, nil }}
		c.refresh()
		c.perform(action{Cmd: "arm", Radio: c.s.Radio, Epoch: c.s.Epoch})
		call := func(cmd string, v int) {
			c.perform(action{Cmd: cmd, Row: 0, Freq: v, Radio: c.s.Radio, Epoch: c.s.Epoch})
		}
		call("transfer", 123445)
		if len(m.calls) != 0 || !strings.Contains(c.s.Status, "Nothing sent") {
			t.Fatal("invalid transfer status or write", c.s.Status)
		}
		call("transfer", 123450)
		if failAt == 1 && !strings.Contains(c.s.Status, "Standby change not confirmed; swap not attempted") {
			t.Fatal(c.s.Status)
		}
		if failAt == 2 && !strings.Contains(c.s.Status, "Standby set. Swap not confirmed") {
			t.Fatal(c.s.Status)
		}
		if failAt == 1 && (len(m.calls) != 1 || c.s.Armed || m.p != init) {
			t.Fatal(m, c.s)
		}
		if failAt == 2 && (len(m.calls) != 2 || c.s.Armed || m.p[0] != init[0] || m.p[1] != 123450) {
			t.Fatal(m, c.s)
		}
		if failAt == 0 && (len(m.calls) != 2 || m.calls[0] || !m.calls[1] || m.p[0] != 123450 || m.p[1] != init[0]) {
			t.Fatal(m, c.s)
		}
	}
}

type transferMock struct {
	p      panel
	calls  []bool
	failAt int
}

func (m *transferMock) read() (panel, error) { return m.p, nil }
func (m *transferMock) write(row, v int, swap bool) error {
	m.calls = append(m.calls, swap)
	if len(m.calls) == m.failAt {
		return errors.New("test rejected")
	}
	i := row * 2
	if swap {
		m.p[i], m.p[i+1] = m.p[i+1], m.p[i]
	} else {
		m.p[i+1] = v
	}
	return nil
}
func (m *transferMock) close() {}

type spacingMock struct {
	*mock
	mode [2]bool
}

func (m *spacingMock) com833(row int) bool { return m.mode[row] }

func TestCOMChannelSpacing(t *testing.T) {
	m := &spacingMock{mock: &mock{p: panel{122800, 121500, 121500, 122800, 108400, 108100, 113950, 108200}}}
	c := controller{open: func() (adapter, error) { return m, nil }}
	if !c.refresh() {
		t.Fatal(c.s)
	}
	act := func(cmd string, row, freq int) {
		c.perform(action{Cmd: cmd, Row: row, Freq: freq, Radio: c.s.Radio, Epoch: c.s.Epoch})
	}
	act("arm", 0, 0)
	act("transfer", 0, 122815)
	if m.writes != 0 || !c.s.Armed {
		t.Fatal("25 kHz-only radio should not receive a narrow channel")
	}
	m.mode[0] = true
	for _, bad := range []int{117995, 122820, 136995, 137000} {
		act("set", 0, bad)
	}
	if m.writes != 0 {
		t.Fatal("invalid COM request was sent")
	}
	act("transfer", 0, 122815)
	if m.writes != 2 || m.p[0] != 122815 || m.p[1] != 122800 {
		t.Fatal(m, c.s)
	}
	act("set", 1, 136990)
	if m.writes != 2 {
		t.Fatal("COM1 spacing leaked to COM2")
	}
	m.mode[1] = true
	act("set", 1, 136990)
	if m.writes != 3 || m.p[3] != 136990 {
		t.Fatal(m, c.s)
	}
}
