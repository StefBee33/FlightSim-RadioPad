// SPDX-FileCopyrightText: 2026/2027 StefBee33
// SPDX-License-Identifier: GPL-3.0-or-later
// See LICENSE and LICENSE-NOTICE.md; for the SimConnect additional permission see SIMCONNECT-EXCEPTION.txt.

package main

import (
	"encoding/binary"
	"math"
	"testing"
	"time"
)

func TestDMETransient(t *testing.T) {
	i := time.Now()
	tracker := settleDME{}
	a, b := dmeReading{108400, "SPL", 1.7}, dmeReading{113950, "AMS", 2.9}
	if tracker.update(i, a).ID != "" || tracker.update(i.Add(1300*time.Millisecond), a).ID != "SPL" {
		t.Fatal("initial")
	}
	stale := a
	stale.Freq = b.Freq
	if tracker.update(i.Add(2*time.Second), stale).ID != "" || tracker.update(i.Add(4*time.Second), stale).ID != "" {
		t.Fatal("stale ID shown")
	}
	if tracker.update(i.Add(5*time.Second), b).ID != "AMS" {
		t.Fatal("new station missing")
	}
}
func TestMSFSPassiveReading(t *testing.T) {
	b := make([]byte, 512)
	f := func(i int, v float64) { binary.LittleEndian.PutUint64(b[i:i+8], math.Float64bits(v)) }
	f(416, 1)
	f(424, 1.69)
	f(432, 1)
	f(440, math.Copysign(0, -1))
	copy(b[448:], "SPL")
	copy(b[480:], "RTM")
	p := panel{0, 0, 0, 0, 108400, 113950, 110400, 117150}
	got := decodeMSFSDME(b, p)
	if !got.valid || !got.pairedOnly || got.rf[0].ID != "SPL" || got.rf[0].NM != 1.7 || got.rf[1].ID != "" {
		t.Fatal(got)
	}
	if decodeMSFSDME(b[:511], p).valid {
		t.Fatal("truncation accepted")
	}
}
