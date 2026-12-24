// SPDX-FileCopyrightText: 2026/2027 StefBee33
// SPDX-License-Identifier: GPL-3.0-or-later
// See LICENSE and LICENSE-NOTICE.md; for the SimConnect additional permission see SIMCONNECT-EXCEPTION.txt.

package main

import "testing"

func TestTitleDrag(t *testing.T) {
	r := overlayRect{Left: -1300, Top: 20, Right: -930, Bottom: 350}
	if got := dragRect(r, -200, 131); got != (overlayRect{Left: -1500, Top: 151, Right: -1130, Bottom: 481}) {
		t.Fatal(got)
	}
	if passesDragThreshold(3, -2, 4, 4) || !passesDragThreshold(-4, 0, 4, 4) || !passesDragThreshold(0, 5, 4, 5) {
		t.Fatal("drag threshold")
	}
}
