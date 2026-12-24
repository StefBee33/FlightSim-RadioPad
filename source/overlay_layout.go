// SPDX-FileCopyrightText: 2026/2027 StefBee33
// SPDX-License-Identifier: GPL-3.0-or-later
// See LICENSE and LICENSE-NOTICE.md; for the SimConnect additional permission see SIMCONNECT-EXCEPTION.txt.

package main

import (
	"encoding/json"
	"os"
	"path/filepath"
)

const (
	compactW         int32 = 370
	compactH         int32 = 330
	defaultExpandedW int32 = 480
	defaultExpandedH int32 = 370
)

type overlayLayout struct {
	overlayRect
	Version          int
	Compact          bool
	LargerW, LargerH int32 // logical pixels, independent of the current monitor
}

func overlayScaled(size, dpi int32) int32 {
	if dpi < 1 {
		dpi = 96
	}
	return (size*dpi + 48) / 96
}
func overlayLogical(size, dpi int32) int32 {
	if dpi < 1 {
		dpi = 96
	}
	return (size*96 + dpi/2) / dpi
}
func panelRect(r overlayRect, w, h, dpi int32) overlayRect {
	return overlayRect{r.Left, r.Top, r.Left + overlayScaled(w, dpi), r.Top + overlayScaled(h, dpi)}
}
func defaultOverlayLayout() overlayLayout {
	return overlayLayout{Version: 2, Compact: true, LargerW: defaultExpandedW, LargerH: defaultExpandedH}
}
func (g *overlayLayout) keepSize(r overlayRect, dpi int32) {
	g.overlayRect = r
	g.Version = 2
	w, h := overlayLogical(r.Right-r.Left, dpi), overlayLogical(r.Bottom-r.Top, dpi)
	g.Compact = w <= compactW+1 && h <= compactH+1
	if !g.Compact && w <= 8000 && h <= 8000 {
		g.LargerW = max(w, compactW)
		g.LargerH = max(h, compactH)
	}
}
func (g *overlayLayout) toggle(r overlayRect, dpi int32) overlayRect {
	if g.Compact {
		g.Compact = false
		if !validExpanded(g.LargerW, g.LargerH) {
			g.LargerW, g.LargerH = defaultExpandedW, defaultExpandedH
		}
		g.overlayRect = panelRect(r, g.LargerW, g.LargerH, dpi)
	} else {
		g.keepSize(r, dpi)
		g.Compact = true
		g.overlayRect = panelRect(r, compactW, compactH, dpi)
	}
	return g.overlayRect
}
func validExpanded(w, h int32) bool {
	return w >= compactW && h >= compactH && w <= 8000 && h <= 8000 && (w > compactW+1 || h > compactH+1)
}
func loadOverlayLayout(path string) (g overlayLayout, ok bool) {
	info, e := os.Stat(path)
	if e != nil || info.Size() > 2048 {
		return
	}
	b, e := os.ReadFile(path)
	if e != nil || len(b) > 2048 || json.Unmarshal(b, &g) != nil {
		return g, false
	}
	for _, x := range []int32{g.Left, g.Top, g.Right, g.Bottom} {
		if x < -100000 || x > 100000 {
			return g, false
		}
	}
	if g.Right-g.Left < 200 || g.Bottom-g.Top < 200 || g.Right-g.Left > 8000 || g.Bottom-g.Top > 8000 {
		return g, false
	}
	if !validExpanded(g.LargerW, g.LargerH) {
		g.LargerW, g.LargerH = defaultExpandedW, defaultExpandedH
	}
	return g, true
}
func saveOverlayLayout(path string, g overlayLayout) {
	if path == "" || os.MkdirAll(filepath.Dir(path), 0700) != nil {
		return
	}
	f, e := os.CreateTemp(filepath.Dir(path), "overlay-*.tmp")
	if e != nil {
		return
	}
	defer os.Remove(f.Name())
	e = json.NewEncoder(f).Encode(g)
	c := f.Close()
	if e == nil && c == nil {
		_ = os.Rename(f.Name(), path)
	}
}

// Used only by explicit tray actions. Preserve exact pixels on same-DPI
// screens and keep the same logical dimensions when crossing DPI settings.
func trayOverlayRect(current, work overlayRect, fromDPI, toDPI int32, reset bool) overlayRect {
	width, height := current.Right-current.Left, current.Bottom-current.Top
	margin := int32(36)
	if reset {
		width, height = overlayScaled(compactW, toDPI), overlayScaled(compactH, toDPI)
		margin = 80
	} else if fromDPI != toDPI {
		width = overlayScaled(overlayLogical(width, fromDPI), toDPI)
		height = overlayScaled(overlayLogical(height, fromDPI), toDPI)
	}
	x, y := work.Left+overlayScaled(margin, toDPI), work.Top+overlayScaled(margin, toDPI)
	return constrainOverlay(overlayRect{x, y, x + width, y + height}, work)
}

// The footer is always tall enough for two measured text lines, the
// separator and the bottom border, independent of row rounding.
func overlayFooterReserve(twoLineHeight, dpi int32) int32 {
	return max(twoLineHeight, overlayScaled(32, dpi)) + overlayScaled(6, dpi)
}

// A two-line instrument label must not move when its optional status appears.
// Reserve the XPDR and BARO status line even while it is empty.
func overlayLabelBottom(y, rowH int32, row overlayRow) int32 {
	if row.Audio || row.Sub != "" || row.Label == "XPDR" || row.Label == "BARO" {
		return y + rowH*61/100
	}
	return y + rowH
}
