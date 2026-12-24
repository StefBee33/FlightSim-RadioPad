// SPDX-FileCopyrightText: 2026/2027 StefBee33
// SPDX-License-Identifier: GPL-3.0-or-later
// See LICENSE and LICENSE-NOTICE.md; for the SimConnect additional permission see SIMCONNECT-EXCEPTION.txt.

package main

import (
	"strings"
	"testing"
	"time"
)

func TestSTDNoticeDistinguishesPFDMenuAndBridge(t *testing.T) {
	p := pfdState{Status: "read", StockC172: true, Mode: "numeric", Text: "1003HPA", Key4: "DME", Key10: "STD BARO"}
	q := msfsBARO(1003, p, true)
	if !q.CanWrite || q.CanSTD || !strings.Contains(q.stdNotice(), "Press BACK") {
		t.Fatalf("submenu %+v", q)
	}
	missing := msfsBARO(1003, pfdState{}, true)
	if missing.CanWrite || missing.CanSTD || !strings.Contains(missing.writeNotice(), "bridge unavailable") || strings.Contains(missing.stdNotice(), "Press BACK") {
		t.Fatalf("missing %+v", missing)
	}
	p.Text = "1030HPA"
	bad := msfsBARO(1003, p, true)
	if bad.CanWrite || bad.CanSTD || !strings.Contains(bad.stdNotice(), "not verified") || strings.Contains(bad.stdNotice(), "Press BACK") {
		t.Fatalf("unverified %+v", bad)
	}
	s := state{Ready: true, Armed: true, Epoch: 1, BARO: q, STDBaroToggleDelayMS: 300}
	n := &nativeCapture{row: baroRow}
	now := time.Now()
	for _, e := range []nativeEvent{{key: "-", at: now}, {key: "-", up: true, at: now.Add(time.Second)}} {
		x, notice := n.consume(s, e)
		if x.Cmd != "" || n.pendingMinus != (time.Time{}) || !strings.Contains(notice, "Press BACK") {
			t.Fatalf("guard: %+v %q", x, notice)
		}
	}
	s.BARO = missing
	x, notice := n.consume(s, nativeEvent{key: "1", at: now})
	if x.Cmd != "" || !strings.Contains(notice, "Pressure is read-only") {
		t.Fatalf("read-only: %+v %q", x, notice)
	}
	if f := makeOverlay(s, nativeView{Active: true, Row: baroRow}); f.Rows[baroRow].Badge != "Read-only" {
		t.Fatal(f.Rows[baroRow])
	}
}
func TestInvalidEntryNotices(t *testing.T) {
	for _, tc := range []struct {
		row          int
		digits, want string
	}{{0, "122820", "Invalid COM channel"}, {2, "10842", "Invalid NAV frequency"}, {4, "8", "Squawk digits must be 0–7"}} {
		s := state{Ready: true, Armed: true, Epoch: 1, XPDR: xpdrPanel{Valid: true}}
		n := &nativeCapture{row: tc.row}
		for _, d := range tc.digits {
			n.consume(s, nativeEvent{key: string(d), at: time.Now()})
		}
		x, notice := n.consume(s, nativeEvent{key: "Enter", at: time.Now()})
		if x.Cmd != "" || !strings.Contains(notice, tc.want) || !strings.Contains(notice, "Nothing sent") || !strings.Contains(notice, "BACKSPACE") || !strings.Contains(notice, "/ up or * down") {
			t.Fatalf("row %d: %+v %q", tc.row, x, notice)
		}
	}
}
