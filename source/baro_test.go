// SPDX-FileCopyrightText: 2026/2027 StefBee33
// SPDX-License-Identifier: GPL-3.0-or-later
// See LICENSE and LICENSE-NOTICE.md; for the SimConnect additional permission see SIMCONNECT-EXCEPTION.txt.

package main

import (
	"errors"
	"math"
	"testing"
	"time"
)

func TestBAROEntry(t *testing.T) {
	for _, c := range []struct {
		digits string
		inHg   bool
		hPa    float64
	}{
		{"1", false, 1000}, {"9", false, 900}, {"99", false, 990}, {"101", false, 1010}, {"1035", false, 1035},
		{"3", true, 30 * hPaPerInHg}, {"29", true, 29 * hPaPerInHg}, {"299", true, 29.9 * hPaPerInHg}, {"2992", true, 29.92 * hPaPerInHg},
		{"9999", false, 0}, {"0000", false, 0}, {"a12", false, 0}, {"29927", true, 0},
	} {
		got, ok := baroEntry(c.digits, c.inHg)
		if ok != (c.hPa != 0) || math.Abs(got*hPaPerInHg-c.hPa) > .00001 {
			t.Errorf("%+v => %v %v", c, got, ok)
		}
	}
}
func TestNativeBAROKeys(t *testing.T) {
	s := state{Ready: true, Armed: true, Epoch: 1, BARO: baroPanel{Valid: true, Pressure: 30.56, CanWrite: true, CanSTD: true}, STDBaroToggleDelayMS: 300}
	n := &nativeCapture{}
	now := time.Now()
	get := func(key string, up bool, ms int) action {
		x, _ := n.consume(s, nativeEvent{key: key, up: up, at: now.Add(time.Duration(ms) * time.Millisecond)})
		return x
	}
	get("/", false, 0)
	if n.row != baroRow {
		t.Fatal(n.row)
	}
	get("4", false, 0)
	if get("+", false, 0).Cmd != "" || n.digits != "4" || !n.rejected {
		t.Fatal("invalid entry moved columns or cleared digits")
	}
	get("Backspace", false, 0)
	for _, k := range []string{"1", "0", "2", "4"} {
		get(k, false, 0)
	}
	get("-", false, 0)
	if get("-", true, 299).Cmd != "" || n.digits != "1024" {
		t.Fatal("short minus changed pending BARO")
	}
	get("-", false, 0)
	n.session.Add(1)
	if get("-", true, 330).Cmd != "" || n.digits != "1024" {
		t.Fatal("pause carried a hold or cleared digits")
	}
	get("-", false, 0)
	if get("-", true, 300).Cmd != "baro-std" || n.digits != "" {
		t.Fatal("long minus must discard pending BARO")
	}
	s.BARO.STD = true
	get("-", false, 0)
	if get("-", true, 299).Cmd != "" {
		t.Fatal("short minus exited STD")
	}
	get("-", false, 0)
	if get("-", true, 300).Cmd != "baro-std" {
		t.Fatal("exit uses a different duration")
	}
	s.BARO.STD = false
	if get("+", false, 0).Cmd != "baro-units" {
		t.Fatal("idle plus")
	}
	get("1", false, 0)
	if x := get("+", false, 0); x.Cmd != "baro-transfer" || x.BARORightInHg || x.Code != "1" {
		t.Fatal(x)
	}
}

type baroMock struct {
	mock
	q        baroPanel
	reject   bool
	num, std int
}

func (m *baroMock) baro() baroPanel { return m.q }
func (m *baroMock) writeBARO(p float64) error {
	m.num++
	if m.reject {
		return errors.New("test rejected")
	}
	m.q.Pressure = p
	return nil
}
func (m *baroMock) toggleSTD() error {
	m.std++
	m.q.STD = !m.q.STD
	m.q.Pressure = 30.61 // deliberately different: simulator owns the preset
	if m.q.STD {
		m.q.Pressure = standardInHg
	}
	return nil
}
func TestBAROController(t *testing.T) {
	m := &baroMock{q: baroPanel{Valid: true, Pressure: 30.56, CanWrite: true, CanSTD: true}}
	c := controller{open: func() (adapter, error) { return m, nil }}
	c.refresh()
	makeAction := func(cmd, code string) action { x := nativeBasis(c.s, baroRow); x.Cmd = cmd; x.Code = code; return x }
	c.perform(makeAction("baro-set", "1013"))
	if m.num != 0 {
		t.Fatal("unarmed write")
	}
	c.perform(makeAction("arm", ""))
	c.perform(makeAction("baro-transfer", "5555"))
	if m.num != 0 || c.s.BARORightInHg {
		t.Fatal("invalid transfer")
	}
	x := makeAction("baro-transfer", "1013")
	m.q.Pressure = 30.20
	c.perform(x)
	if m.num != 0 || c.s.BARORightInHg {
		t.Fatal("stale pressure wrote")
	}
	c.perform(makeAction("baro-transfer", "1013"))
	if m.num != 1 || !c.s.BARORightInHg || math.Abs(m.q.Pressure*hPaPerInHg-1013) > .000001 || c.s.BARO.STD {
		t.Fatal("numeric commit or confirmed swap failed")
	}
	c.perform(makeAction("baro-units", ""))
	if c.s.BARORightInHg || m.num != 1 {
		t.Fatal("presentation-only unit exchange failed")
	}
	c.perform(makeAction("baro-std", ""))
	if m.std != 1 || !c.s.BARO.STD {
		t.Fatal("STD not entered")
	}
	c.perform(makeAction("baro-set", "1024"))
	if m.num != 1 {
		t.Fatal("numeric write during STD")
	}
	stale := makeAction("baro-std", "")
	c.perform(stale)
	if m.std != 2 || c.s.BARO.STD || c.s.BARO.Pressure != 30.61 || m.num != 1 {
		t.Fatal("failed exit or ignored simulator-owned pressure")
	}
	c.perform(stale)
	if m.std != 2 {
		t.Fatal("stale toggle repeated")
	}
	m.reject = true
	c.perform(makeAction("baro-transfer", "1024"))
	if c.s.BARORightInHg || c.s.Armed {
		t.Fatal("unconfirmed write swapped units or left armed")
	}
}
func TestBAROOverlay(t *testing.T) {
	s := state{Ready: true, Armed: true, BARO: baroPanel{Valid: true, Pressure: standardInHg, CanWrite: true}}
	f := makeOverlay(s, nativeView{Active: true, Row: baroRow})
	if f.Rows[baroRow].Badge != "" || f.Rows[baroRow].Left != "29.92 inHg" || f.Rows[baroRow].Right != "1013 hPa" {
		t.Fatal(f.Rows[baroRow])
	}
	s.BARO.STD = true
	f = makeOverlay(s, nativeView{Active: true, Row: baroRow, Hold: true})
	if f.Rows[baroRow].Badge != "STD" || !f.Rows[baroRow].Threshold {
		t.Fatal(f.Rows[baroRow])
	}
}

func TestNativeRejectedBARORestartAndEdit(t *testing.T) {
	s := state{Ready: true, Armed: true, Epoch: 1, BARORightInHg: true, BARO: baroPanel{Valid: true, Pressure: 1004 / hPaPerInHg, CanWrite: true, CanSTD: true}}
	n := &nativeCapture{row: baroRow}
	key := func(k string) action {
		x, _ := n.consume(s, nativeEvent{key: k, at: time.Now()})
		return x
	}
	reject := func(trigger string) {
		t.Helper()
		for _, k := range []string{"9", "2", "2", "9"} {
			if key(k).Cmd != "" {
				t.Fatal("write during edit")
			}
		}
		if key(trigger).Cmd != "" || n.digits != "9229" || !n.rejected {
			t.Fatal("rejected entry must remain visible and not send")
		}
	}
	reject("Enter")
	if key("2").Cmd != "" || n.digits != "2" || n.rejected {
		t.Fatalf("restart: %q, rejected=%t", n.digits, n.rejected)
	}
	for _, k := range []string{"9", "2", "2"} {
		key(k)
	}
	if a := key("Enter"); a.Cmd != "baro-set" || a.Code != "2922" {
		t.Fatalf("correction not committable: %+v", a)
	}
	reject("+")
	if key("Backspace").Cmd != "" || n.digits != "922" || n.rejected {
		t.Fatalf("Backspace: %q, rejected=%t", n.digits, n.rejected)
	}
}

func TestBARORejectedPlusDiscardsAndOnlySwaps(t *testing.T) {
	m := &baroMock{q: baroPanel{Valid: true, Pressure: 30.56, CanWrite: true, CanSTD: true}}
	c := controller{open: func() (adapter, error) { return m, nil }}
	c.refresh()
	c.s.Armed = true
	c.s.BARORightInHg = true
	n := &nativeCapture{row: baroRow}
	key := func(k string) action { x, _ := n.consume(c.s, nativeEvent{key: k, at: time.Now()}); return x }
	for _, k := range []string{"1", "0", "2", "0"} {
		key(k)
	}
	if a := key("Enter"); a.Cmd != "" || n.digits != "1020" || !n.rejected {
		t.Fatal("wrong unit should reject and retain the draft")
	}
	x := key("+")
	if x.Cmd != "baro-units" || x.Code != "" || n.digits != "" || n.rejected {
		t.Fatalf("plus did not clear and switch: %+v", x)
	}
	c.perform(x)
	if c.s.BARORightInHg || m.num != 0 || m.std != 0 {
		t.Fatal("unit swap sent something to simulator")
	}
	if a := key("Enter"); a.Cmd != "" {
		t.Fatal("Enter with no draft resulted in command")
	}
	for _, k := range []string{"1", "0", "2", "0"} {
		key(k)
	}
	if a := key("Enter"); a.Cmd != "baro-set" || a.Code != "1020" || a.BARORightInHg {
		t.Fatalf("explicit Enter wrong: %+v", a)
	} else {
		c.perform(a)
	}
	if m.num != 1 || math.Abs(m.q.Pressure*hPaPerInHg-1020) > 0.001 {
		t.Fatal("explicit Enter did not write")
	}
}
