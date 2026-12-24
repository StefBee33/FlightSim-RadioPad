// SPDX-FileCopyrightText: 2026/2027 StefBee33
// SPDX-License-Identifier: GPL-3.0-or-later
// See LICENSE and LICENSE-NOTICE.md; for the SimConnect additional permission see SIMCONNECT-EXCEPTION.txt.

package main

import (
	"encoding/binary"
	"encoding/json"
	"strings"
	"testing"
)

func TestMSFSNumericAndNativeSTDAreDistinct(t *testing.T) {
	numeric := pfdState{Status: "read", StockC172: true, Mode: "numeric", Text: "1013HPA", Key4: "PFD OPT", Key10: "TMR/REF"}
	std := pfdState{Status: "read", StockC172: true, Mode: "std", Text: "STD BARO", Key4: "PFD OPT", Key10: "TMR/REF"}
	n := msfsBARO(1013.25, numeric, true)
	s := msfsBARO(1013.1875, std, true)
	if !n.Valid || !n.CanWrite || !n.CanSTD || n.STD || !s.Valid || !s.STD || !s.CanSTD {
		t.Fatalf("numeric=%+v std=%+v", n, s)
	}
	if !msfsBAROMatches(s, true, true, true, standardInHg) || msfsBAROMatches(n, true, true, true, standardInHg) {
		t.Fatal("mode must come from the PFD")
	}
	restore := msfsBARO(1034.5625, pfdState{Status: "read", StockC172: true, Mode: "numeric", Text: "1035HPA"}, true)
	if !restore.CanWrite || restore.CanSTD || !msfsBAROMatches(restore, true, true, false, 0) {
		t.Fatalf("restore=%+v", restore)
	}
	if msfsBAROMatches(n, false, false, false, 1013.25/hPaPerInHg) {
		t.Fatal("raw pressure alone must not confirm numeric mode")
	}
	for _, p := range []pfdState{{}, {Status: "read", Mode: "numeric", Text: "1035HPA", StockC172: false}, {Status: "read", Mode: "numeric", Text: "1030HPA", StockC172: true}} {
		q := msfsBARO(1034.5625, p, true)
		if !q.Valid || q.CanWrite || q.CanSTD || q.STD {
			t.Fatalf("missing or inconsistent bridge must be read only: %+v", q)
		}
	}
}

func TestMSFSNumericBAROQuantizedReadback(t *testing.T) {
	target := 29.92
	raw := float64(msfsBAROParam(target)) / 16
	if raw != 1013.1875 {
		t.Fatal(raw)
	}
	q := msfsBARO(raw, pfdState{Status: "read", StockC172: true, Mode: "numeric", Text: "29.92IN"}, true)
	if !q.CanWrite || !msfsBAROMatches(q, true, false, false, target) {
		t.Fatalf("readback rejected: %+v", q)
	}
	if msfsBAROMatches(q, true, false, false, target+.01) {
		t.Fatal("incorrect pressure was accepted")
	}
}

func TestMSFSPFDReplyPacket(t *testing.T) {
	p := pfdState{Nonce: "expected", Kind: pfdProtocol, Mode: "numeric", Status: "read", Text: "1035HPA"}
	data, e := json.Marshal(p)
	if e != nil {
		t.Fatal(e)
	}
	b := make([]byte, 33+len(data))
	copy(b[32:], data)
	w := func(i int, v uint32) { binary.LittleEndian.PutUint32(b[i:], v) }
	w(0, uint32(len(b)))
	w(8, 43)
	w(24, 1)
	w(28, pfdSubID)
	if got, ok := decodePFDReply(b, p.Nonce); !ok || got.Text != p.Text {
		t.Fatalf("valid actual-format packet rejected: %+v", got)
	}
	if _, ok := decodePFDReply(b, "older"); ok {
		t.Fatal("stale packet accepted")
	}
	w(28, pfdSubID+1)
	if _, ok := decodePFDReply(b, p.Nonce); ok {
		t.Fatal("unrelated packet accepted")
	}
	w(28, pfdSubID)
	w(8, 1)
	if _, ok := decodePFDReply(b, p.Nonce); ok {
		t.Fatal("non-CommBus message accepted")
	}
}

type msfsBAROFixture struct {
	mock
	raw, preset     float64
	pfd             pfdState
	writes, toggles int
}

func (m *msfsBAROFixture) baro() baroPanel { return msfsBARO(m.raw, m.pfd, true) }
func (m *msfsBAROFixture) baroReadbackOK(p baroPanel, toggle, wantSTD bool, target float64) bool {
	return msfsBAROMatches(p, m.pfd.agrees(p.Pressure), toggle, wantSTD, target)
}
func (m *msfsBAROFixture) writeBARO(v float64) error {
	m.writes++
	m.raw = float64(msfsBAROParam(v)) / 16
	m.pfd.Text = strings.ToUpper(baroFormat(m.raw/hPaPerInHg, false))
	return nil
}
func (m *msfsBAROFixture) toggleSTD() error {
	m.toggles++
	if m.pfd.Mode == "numeric" {
		m.preset = m.raw
		m.raw = 1013.1875
		m.pfd.Mode = "std"
		m.pfd.Text = "STD BARO"
	} else {
		m.raw = m.preset
		m.pfd.Mode = "numeric"
		m.pfd.Text = strings.ToUpper(baroFormat(m.raw/hPaPerInHg, false))
	}
	return nil
}

func TestMSFSIntegratedControllerBARO(t *testing.T) {
	m := &msfsBAROFixture{raw: 1034.5625, pfd: pfdState{Status: "read", StockC172: true, Mode: "numeric", Text: "1035HPA", Key4: "PFD OPT", Key10: "TMR/REF"}}
	c := controller{open: func() (adapter, error) { return m, nil }}
	c.refresh()
	cmd := func(key, code string) { a := nativeBasis(c.s, baroRow); a.Cmd = key; a.Code = code; c.perform(a) }
	cmd("arm", "")
	cmd("baro-units", "")
	cmd("baro-set", "2992")
	if m.writes != 1 || c.s.BARO.STD || !c.s.Armed || m.raw != 1013.1875 {
		t.Fatalf("numeric 29.92 must not select STD: %+v", c.s.BARO)
	}
	cmd("baro-units", "")
	cmd("baro-set", "1002")
	if m.raw != 1002 || m.writes != 2 {
		t.Fatal("numeric hPa command failed")
	}
	cmd("baro-std", "")
	if !c.s.BARO.STD || m.toggles != 1 {
		t.Fatal("STD not confirmed")
	}
	cmd("baro-set", "1035")
	if m.writes != 2 {
		t.Fatal("must not write numeric pressure in STD")
	}
	cmd("baro-std", "")
	if c.s.BARO.STD || m.raw != 1002 || m.writes != 2 || m.toggles != 2 {
		t.Fatalf("sim's restore not accepted: %+v", c.s.BARO)
	}
	m.pfd = pfdState{}
	c.refresh()
	cmd("baro-set", "1035")
	cmd("baro-std", "")
	if m.writes != 2 || m.toggles != 2 || !c.s.Armed {
		t.Fatal("without bridge neither action may write")
	}
}
