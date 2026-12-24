// SPDX-FileCopyrightText: 2026/2027 StefBee33
// SPDX-License-Identifier: GPL-3.0-or-later
// See LICENSE and LICENSE-NOTICE.md; for the SimConnect additional permission see SIMCONNECT-EXCEPTION.txt.

package main

// These requests select only the connection. They never arm or write a sim.
type overlayPick struct {
	id    string
	epoch uint64
}

func (n *nativeCapture) blockForOverlay(open bool) {
	if n.overlayBlocked.Swap(open) != open {
		n.session.Add(1)
		n.signal()
	}
}

func (n *nativeCapture) overlayClick(f overlayFrame, slot int) {
	if slot == overlayCaptureSlot {
		n.overlayCaptureClick(f)
		return
	}
	if f.SettingsPreview || n.tray != nil && n.tray.menu.Load() || slot < 0 || slot >= len(f.Buttons) {
		return
	}
	b := f.Buttons[slot]
	if b.ID == "" || !b.Available || f.Pending {
		return
	}
	n.mu.Lock()
	defer n.mu.Unlock()
	if n.snapshot.Epoch != f.Epoch || !n.numOn.Load() || n.fault.Load() || n.busy || n.overlayPending {
		return
	}
	if b.Current {
		if n.snapshot.SimID == b.ID {
			n.blockForOverlay(!f.Picker)
		}
	} else if f.Picker && n.overlayPicks != nil {
		n.blockForOverlay(true)
		select {
		case n.overlayPicks <- overlayPick{b.ID, f.Epoch}:
			n.overlayPending = true
			n.signal()
		default:
			// A previous request is still in flight; no further UI action.
		}
	}
}

// Shared deliberate consent state, never an acknowledgement gesture.
// The painted state and revision guard against stale clicks and double-clicks.
func (n *nativeCapture) overlayCaptureClick(f overlayFrame) {
	if n.tray == nil || !f.Visible || !f.CaptureControl || f.CaptureDisabled || f.SettingsPreview {
		return
	}
	n.mu.Lock()
	defer n.mu.Unlock()
	if n.fault.Load() || n.tray.menu.Load() || !n.numOn.Load() || n.overlayPending ||
		n.snapshot.Epoch != f.Epoch || n.tray.revision.Load() != f.CaptureRevision ||
		n.tray.requested.Load() != f.CaptureRequested {
		return
	}
	n.requestCapture(!f.CaptureRequested)
}
func (c *controller) applyOverlayPick(p overlayPick) {
	if c.d == nil || p.epoch != c.s.Epoch || p.id == c.s.SimID || (p.id != "msfs" && p.id != "xp") {
		return
	}
	c.d.manual = true
	c.scanChoices(true)
	if p.epoch != c.s.Epoch {
		return
	}
	for _, candidate := range c.d.choices {
		if candidate.ID == p.id && candidate.Available {
			c.selectChoice(candidate) // clears the old session and disarms before connecting
			c.refresh()
			return
		}
	}
	c.s.Status = "That simulator is not available. Nothing was sent."
}

const (
	overlayChooserTop    = 36
	overlayChooserBottom = 58
	overlayTableLine     = 65
)

func overlayButtonRect(slot int, dpi int32) overlayRect {
	left := overlayScaled(13+int32(slot)*149, dpi)
	return overlayRect{left, overlayScaled(overlayChooserTop, dpi), left + overlayScaled(141, dpi), overlayScaled(overlayChooserBottom, dpi)}
}
func overlayButtonAt(f overlayFrame, x, y, dpi int32) int {
	if !f.Visible {
		return -1
	}
	for i, b := range f.Buttons {
		r := overlayButtonRect(i, dpi)
		if b.ID != "" && x >= r.Left && x < r.Right && y >= r.Top && y < r.Bottom {
			return i
		}
	}
	return -1
}

const overlayCaptureSlot = 2

// 18 logical pixels, centred 23 pixels from the right and 19 from the top.
func overlayCaptureRect(width, dpi int32) overlayRect {
	d := overlayScaled(18, dpi)
	right := width - overlayScaled(14, dpi)
	top := overlayScaled(10, dpi)
	return overlayRect{right - d, top, right, top + d}
}
func overlayHitAt(f overlayFrame, x, y, width, dpi int32) int {
	if f.Visible && f.CaptureControl {
		r := overlayCaptureRect(width, dpi)
		if x >= r.Left && x < r.Right && y >= r.Top && y < r.Bottom {
			return overlayCaptureSlot
		}
	}
	return overlayButtonAt(f, x, y, dpi)
}
func overlayCaptureTooltip(f overlayFrame) string {
	switch {
	case f.CaptureDisabled && !f.Pending && !f.SettingsPreview:
		return "Keypad capture stopped. Restart RadioPad."
	case f.CaptureDisabled:
		return "Keypad capture temporarily unavailable"
	case f.CaptureRequested:
		return "Pause keypad capture"
	default:
		return "Resume keypad capture"
	}
}

// Fractional edge coverage for a round indicator rendered on a known backdrop.
func overlayLEDAlpha(x, y, diameter int32) uint32 {
	if diameter <= 0 {
		return 0
	}
	const samples = 8
	d := diameter * samples
	hits := uint32(0)
	for sy := int32(0); sy < samples; sy++ {
		for sx := int32(0); sx < samples; sx++ {
			dx, dy := (2*(x*samples+sx)+1)-d, (2*(y*samples+sy)+1)-d
			if dx*dx+dy*dy <= d*d {
				hits++
			}
		}
	}
	return (hits*255 + 32) / 64
}
func blendOverlayColor(fg, bg uintptr, a uint32) uintptr {
	var out uintptr
	for _, shift := range []uint{0, 8, 16} {
		f, b := (fg>>shift)&255, (bg>>shift)&255
		out |= ((f*uintptr(a) + b*uintptr(255-a) + 127) / 255) << shift
	}
	return out
}
