// SPDX-FileCopyrightText: 2026/2027 StefBee33
// SPDX-License-Identifier: GPL-3.0-or-later
// See LICENSE and LICENSE-NOTICE.md; for the SimConnect additional permission see SIMCONNECT-EXCEPTION.txt.

package main

import (
	"os"
	"path/filepath"
	"testing"
)

func TestCompactToggleKeepsAnchorAndCustomSizeAcrossRelaunch(t *testing.T) {
	g := defaultOverlayLayout()
	if !g.Compact {
		t.Fatal(g)
	}
	corner := overlayRect{Left: -1600, Top: 250}
	dpi := int32(144)
	custom := panelRect(corner, 555, 399, dpi)
	g.keepSize(custom, dpi)
	small := g.toggle(custom, dpi)
	if small != panelRect(corner, compactW, compactH, dpi) || !g.Compact {
		t.Fatal(g)
	}
	// Reposition while compact. The previous custom size should survive.
	small.Left += 10
	small.Right += 10
	g.keepSize(small, dpi)
	p := filepath.Join(t.TempDir(), "layout.json")
	saveOverlayLayout(p, g)
	g, ok := loadOverlayLayout(p)
	if !ok || !g.Compact || g.overlayRect != small {
		t.Fatal(g, ok)
	}
	big := g.toggle(small, dpi)
	if big != panelRect(small, 555, 399, dpi) || g.Compact {
		t.Fatal(g, big)
	}
	// Persist a second time to exercise replacement of the prior layout.
	saveOverlayLayout(p, g)
	g, ok = loadOverlayLayout(p)
	if !ok || g.Compact || g.overlayRect != big {
		t.Fatal(g, ok)
	}
}
func TestLegacyRectangleAndDefaultExpansion(t *testing.T) {
	p := filepath.Join(t.TempDir(), "overlay-v1.json")
	if e := os.WriteFile(p, []byte(`{"Left":3,"Top":340,"Right":483,"Bottom":710}`), 0600); e != nil {
		t.Fatal(e)
	}
	g, ok := loadOverlayLayout(p)
	if !ok || g.Version != 0 {
		t.Fatal(g, ok)
	}
	r := g.overlayRect
	g.keepSize(r, 96)
	if g.Compact || g.LargerW != 480 || g.LargerH != 370 {
		t.Fatal(g)
	}
	fresh := defaultOverlayLayout()
	if got := fresh.toggle(panelRect(r, compactW, compactH, 96), 96); got != r {
		t.Fatal(got, r)
	}
}

func TestTrayPlacementKeepsSizeOrResetsOnlyOnRequest(t *testing.T) {
	saved := overlayRect{Left: 3190, Top: 41, Right: 3745, Bottom: 440}
	work := overlayRect{0, 0, 2560, 1390}
	if got := trayOverlayRect(saved, work, 96, 96, false); got != (overlayRect{36, 36, 591, 435}) {
		t.Fatal(got)
	}
	left := overlayRect{-2560, 0, 0, 1390}
	if got := trayOverlayRect(saved, left, 96, 144, false); got != (overlayRect{-2506, 54, -1673, 653}) {
		t.Fatal(got)
	}
	if got := trayOverlayRect(saved, work, 96, 96, true); got != (overlayRect{80, 80, 450, 410}) {
		t.Fatal(got)
	}
	if got := trayOverlayRect(saved, overlayRect{0, 0, 520, 380}, 96, 96, false); got != (overlayRect{0, 0, 520, 380}) {
		t.Fatal(got)
	}
}

func TestXPDRAndBAROLabelPositionDoesNotShift(t *testing.T) {
	for _, height := range []int32{29, 34, 43, 62} {
		y := int32(88)
		for _, name := range []string{"XPDR", "BARO"} {
			row := overlayRow{Label: name}
			before := overlayLabelBottom(y, height, row)
			if name == "XPDR" {
				row.Sub = "IDENT"
			} else {
				row.Badge = "STD"
			}
			after := overlayLabelBottom(y, height, row)
			if before != y+height*61/100 || after != before {
				t.Fatal(name, height, before, after)
			}
		}
		if got := overlayLabelBottom(y, height, overlayRow{Label: "NAV1"}); got != y+height {
			t.Fatal(got)
		}
	}
}
