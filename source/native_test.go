// SPDX-FileCopyrightText: 2026/2027 StefBee33
// SPDX-License-Identifier: GPL-3.0-or-later
// See LICENSE and LICENSE-NOTICE.md; for the SimConnect additional permission see SIMCONNECT-EXCEPTION.txt.

package main

import (
	"testing"
	"time"
)

func TestPhysicalPadMap(t *testing.T) {
	for _, tc := range []struct {
		scan uint32
		ext  bool
		want string
	}{
		{0x1c, false, ""}, {0x1c, true, "Enter"}, {0x35, false, ""}, {0x35, true, "/"},
		{0x37, false, "*"}, {0x37, true, ""}, {0x4a, false, "-"}, {0x4e, false, "+"},
		{0x52, false, "0"}, {0x4f, false, "1"}, {0x49, false, "9"}, {0x53, false, "."},
		{0x53, true, ""}, {0x48, true, ""}, {0x01, false, ""}, {0x02, false, ""},
		{0x0c, false, ""}, {0x0d, false, ""}, {0x0e, false, "Backspace"},
	} {
		if got := classifyPad(tc.scan, tc.ext); got != tc.want {
			t.Errorf("%02x ext=%v got %q want %q", tc.scan, tc.ext, got, tc.want)
		}
	}
}
func TestNativeOperations(t *testing.T) {
	s := state{Ready: true, Armed: true, MICSelectDelayMS: 250, DMEHoldMS: 500, Epoch: 1,
		Audio: audioPanel{Valid: true}, XPDR: xpdrPanel{Valid: true},
		DME: dmePanel{Valid: true, Mode: 1, Resume: 1}}
	n := &nativeCapture{}
	now := time.Now()
	key := func(k string) action { x, _ := n.consume(s, nativeEvent{key: k, at: now}); return x }
	release := func(ms int) action {
		x, _ := n.consume(s, nativeEvent{key: "-", up: true, at: now.Add(time.Duration(ms) * time.Millisecond)})
		return x
	}
	typeDigits := func(seq string) {
		for _, d := range seq {
			if x := key(string(d)); x.Cmd != "" {
				t.Fatal(x)
			}
		}
	}
	must := func(x action, cmd string) {
		if x.Cmd != cmd {
			t.Fatalf("%+v wanted %q", x, cmd)
		}
	}
	typeDigits("12350")
	must(key("-"), "")
	must(release(900), "")
	if n.digits != "12350" {
		t.Fatal(n.digits)
	}
	must(key("."), "")
	if x := key("+"); x.Cmd != "transfer" || x.Freq != 123500 {
		t.Fatal(x)
	}
	typeDigits("12345")
	must(key("Backspace"), "")
	if x := key("Enter"); x.Cmd != "set" || x.Freq != 123400 {
		t.Fatal(x)
	}
	typeDigits("122820")
	must(key("Enter"), "")
	typeDigits("122815")
	if x := key("+"); x.Cmd != "transfer" || x.Freq != 122815 {
		t.Fatal("valid 8.33 kHz channel not passed through:", x)
	}
	must(key("-"), "")
	n.session.Add(1)
	must(release(100), "") // Num Lock pause must not turn a short hold into an RX tap.
	must(key("-"), "")
	must(release(100), "rx")
	must(key("-"), "")
	must(release(251), "mic")
	must(key("/"), "") // Wrap to XPDR.
	typeDigits("0421")
	must(key("+"), "")
	must(key("-"), "")
	must(release(700), "")
	if x := key("Enter"); x.Cmd != "xpdr-set" || x.Code != "0421" {
		t.Fatal(x)
	}
	must(key("+"), "xpdr-mode")
	typeDigits("7")
	n.session.Add(1)
	n.sync(s)
	if n.digits != "7" || n.row != 4 {
		t.Fatal("paused edit not retained")
	}
	if x := key("Enter"); x.Code != "7000" || x.Cmd != "xpdr-set" {
		t.Fatal(x)
	}
	must(key("/"), "") // DME.
	must(key("+"), "dme-next")
	must(key("-"), "")
	must(release(499), "dme-hold")
	must(key("-"), "")
	must(release(500), "dme-hold")
	s.DME.Mode = 2
	must(key("-"), "")
	must(release(500), "dme-release")
	must(key("-"), "")
	n.session.Add(1)
	must(release(600), "")
	must(key("/"), "") // NAV2.
	typeDigits("122")
	must(key("+"), "")
	if !n.rejected {
		t.Fatal("invalid NAV not rejected")
	}
	must(key("*"), "")
	if n.digits != "" || n.row != 5 {
		t.Fatal("cannot leave invalid row")
	}
	s.DME.PairedOnly = true
	n.sync(s)
	if n.row == 5 {
		t.Fatal("selected read-only MSFS DME")
	}
	s.Armed = false
	n.sync(s)
	if n.row != 0 || n.digits != "" {
		t.Fatal("disarm did not reset input")
	}
}

func TestCaptureSafetyGates(t *testing.T) {
	now := time.Now()
	fresh := &nativeGate{pid: 42, epoch: 1, until: now.Add(time.Second)}
	stale := &nativeGate{pid: 42, epoch: 1, until: now}
	noLocalProcess := &nativeGate{epoch: 1, until: fresh.until}
	if !keypadCaptureActive(fresh, now, true, true, false) {
		t.Fatal("armed capture rejected despite fresh selected process and Num Lock")
	}
	for _, tc := range []struct {
		g                *nativeGate
		known, on, fault bool
	}{
		{nil, true, true, false}, {stale, true, true, false}, {noLocalProcess, true, true, false},
		{fresh, false, true, false}, {fresh, true, false, false}, {fresh, true, true, true},
	} {
		if keypadCaptureActive(tc.g, now, tc.known, tc.on, tc.fault) {
			t.Fatalf("capture was left on: %+v", tc)
		}
	}
}
