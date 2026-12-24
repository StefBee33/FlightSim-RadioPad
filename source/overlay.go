// SPDX-FileCopyrightText: 2026/2027 StefBee33
// SPDX-License-Identifier: GPL-3.0-or-later
// See LICENSE and LICENSE-NOTICE.md; for the SimConnect additional permission see SIMCONNECT-EXCEPTION.txt.

package main

import (
	"fmt"
)

type overlayRow struct {
	Label, Sub, Left, Right, Badge             string
	RX, MIC, Audio, SubOn, Selected, Threshold bool
	EditLeft, EditRight, Rejected              bool
}
type overlayButton struct {
	ID, Name                               string
	Available, Current, Connected, Chevron bool
}
type overlayFrame struct {
	Visible                                           bool
	SettingsPreview                                   bool
	Sim, Status                                       string
	Preview                                           bool
	Epoch                                             uint64
	Picker, Dim, Pending                              bool
	CaptureControl, CaptureRequested, CaptureDisabled bool
	CaptureRevision                                   uint64
	Buttons                                           [2]overlayButton
	Rows                                              [7]overlayRow
}

func overlayFrequency(v, digits int) string {
	if v <= 0 {
		return "—"
	}
	if digits == 2 {
		return fmt.Sprintf("%d.%02d", v/1000, (v%1000)/10)
	}
	return fmt.Sprintf("%d.%03d", v/1000, v%1000)
}
func overlayDistance(r dmeReading) string {
	if r.ID == "" || r.NM <= 0 {
		return "—"
	}
	return fmt.Sprintf("%s %.1f NM", r.ID, r.NM)
}

// Both displays consume the same authoritative radio snapshot and fast editor
// state. This presentation model never reads or writes an adapter.
func makeOverlay(s state, v nativeView) overlayFrame {
	return makeOverlaySelection(s, v, false, false, false, false)
}

// Force a read-only preview even with Num Lock off, without changing capture
// consent, live state, selection, or the normal overlay visibility rules.
func makeSettingsPreview(s state, v nativeView) overlayFrame {
	v.Active, v.Hold, v.Rejected = false, false, false
	v.Digits = ""
	f := makeOverlaySelection(s, v, true, false, true, false)
	f.SettingsPreview = true
	f.CaptureDisabled = true
	f.Dim = f.Picker || !s.Ready
	f.Status = "Opacity preview. Keypad capture paused."
	return f
}

func (n *nativeCapture) setSettingsPreview(on bool) {
	n.mu.Lock()
	defer n.mu.Unlock()
	n.settingsPreview = on
	n.fastView()
}

func makeOverlaySelection(s state, v nativeView, numOn, open, keep, pending bool) overlayFrame {
	picker := s.Auto && (open || s.SimID == "" && s.Status != "")
	waiting := s.Auto && s.SimID != "" && (!s.Ready || !picker && s.Armed && !v.Active)
	visible := s.Ready && s.Armed && v.Active || numOn && (picker || keep || pending || waiting)
	if !visible {
		return overlayFrame{}
	}
	f := overlayFrame{Visible: true, Sim: s.Sim, Preview: v.Preview, Epoch: s.Epoch, Status: s.Status,
		Picker: picker, Dim: picker || waiting || !s.Ready || v.Tray && !v.Active, Pending: pending,
		CaptureControl: v.Tray, CaptureRequested: v.Requested, CaptureDisabled: v.Fault || pending, CaptureRevision: v.CaptureRevision}
	order := [2]string{"msfs", "xp"}
	if s.SimID == "xp" {
		order = [2]string{"xp", "msfs"}
	}
	for i, id := range order {
		if i == 1 && !picker {
			break
		}
		label := msLabel
		if id == "xp" {
			label = xpLabel
		}
		current := s.SimID == id
		if i == 0 && !picker && !current {
			break
		}
		btn := overlayButton{ID: id, Name: label, Current: current, Connected: current && s.Ready && !waiting, Chevron: current && !picker}
		for _, o := range s.Choices {
			if o.ID == id && o.Available {
				btn.Available = true
			}
		}
		if current {
			btn.Available = true
		}
		f.Buttons[i] = btn
	}
	if pending {
		f.Status = "Checking simulator availability…"
	} else if picker {
		switch {
		case s.Ready && s.Sim != "":
			f.Status = "Connected to " + s.Sim
		case s.Status == "That simulator is not available. Nothing was sent.":
			f.Status = s.Status
		case f.Buttons[0].Available || f.Buttons[1].Available:
			if v.Requested {
				f.Status = "Select a simulator to resume keypad capture."
			} else {
				f.Status = "RadioPad will connect read-only."
			}
		default:
			f.Status = "Waiting for MSFS 2024 or X-Plane 12."
		}
	} else if v.Fault {
		f.Status = v.Reason
	} else if s.SimID == "msfs" && !s.Ready && s.Status == simConnectLoadNotice {
		f.Status = simConnectLoadNotice
	} else if v.Tray && v.Review != reviewNone && s.CaptureReview != "" {
		if !v.Requested {
			f.Status = s.CaptureReview + ". Check cockpit. Resume, then Num Lock off/on."
		} else if v.Review == reviewAcknowledged {
			f.Status = s.CaptureReview + ". Waiting for verified readback."
		} else {
			f.Status = s.CaptureReview + ". Check cockpit. Num Lock off/on to resume."
		}
	} else if waiting {
		if s.Ready {
			f.Status = v.Reason
		} else {
			f.Status = "Waiting for simulator data. Keypad capture paused."
			if v.Requested {
				f.Status = "Keypad capture suspended. Waiting for simulator data."
			}
			if s.CaptureReview != "" {
				f.Status = s.CaptureReview + ". Check the cockpit."
			}
		}
	} else if !s.Armed && s.Ready {
		f.Status = "Read-only. Arm in the browser to use the keypad."
		if v.Reason != "" {
			f.Status = v.Reason
		}
	} else if v.Notice != "" {
		f.Status = v.Notice
	}
	for i, label := range []string{"COM1", "COM2", "NAV1", "NAV2", "DME", "XPDR", "BARO"} {
		idx := i
		if i == 4 {
			idx = 5
		}
		if i == 5 {
			idx = 4
		}
		r := overlayRow{Label: label, Left: "—", Right: "—", Selected: v.Active && !f.Dim && v.Row == idx, Threshold: v.Active && !f.Dim && v.Row == idx && v.Hold}
		switch i {
		case 0, 1, 2, 3:
			d := 3
			if i >= 2 {
				d = 2
			}
			r.Left = overlayFrequency(s.Radio[2*i], d)
			r.Right = overlayFrequency(s.Radio[2*i+1], d)
			if i < 2 && s.Audio.Valid {
				r.Audio = true
				r.RX = s.Audio.RX[i]
				r.MIC = s.Audio.TX == i
			}
			if r.Selected && v.Digits != "" {
				r.Right = v.Digits
				r.EditRight = true
			}
		case 4:
			if s.DME.Valid {
				if s.DME.PairedOnly {
					r.Sub = "Read-only"
					r.Left = "1 " + overlayDistance(s.DME.RF[0])
					r.Right = "2 " + overlayDistance(s.DME.RF[1])
				} else {
					m := s.DME.Mode
					if m >= 0 && m < 3 {
						r.Sub = [3]string{"NAV1", "NAV2", "HOLD"}[m]
						r.SubOn = true
					}
					r.Left = overlayDistance(s.DME.RF[0])
					r.Right = overlayFrequency(s.DME.RF[0].Freq, 2)
				}
			} else {
				r.Sub = "Unavailable"
			}
		case 5:
			if s.XPDR.Valid {
				r.Left = s.XPDR.Code
				r.Right = s.XPDR.Mode
				if s.XPDRIdent.Valid && s.XPDRIdent.Active {
					r.Sub = "IDENT"
					r.SubOn = true
				}
			}
			if r.Selected && v.Digits != "" {
				r.Left = v.Digits
				r.EditLeft = true
			}
		}
		if i == baroRow && s.Ready && s.BARO.Valid {
			r.Left = baroFormat(s.BARO.Pressure, !s.BARORightInHg)
			r.Right = baroFormat(s.BARO.Pressure, s.BARORightInHg)
			if s.BARO.STD {
				r.Badge = "STD"
			}
			if !s.BARO.CanWrite {
				r.Badge = "Read-only"
			}
			if r.Selected && v.Digits != "" {
				unit := " hPa"
				if s.BARORightInHg {
					unit = " inHg"
				}
				r.Right = v.Digits + unit
				r.EditRight = true
			}
		}
		r.Rejected = v.Rejected && (r.EditLeft || r.EditRight)
		if !s.Ready {
			r.Left, r.Right, r.Sub = "—", "—", ""
			r.Audio = false
		}
		f.Rows[i] = r
	}
	return f
}

type overlayRect struct{ Left, Top, Right, Bottom int32 }

func constrainOverlay(r, w overlayRect) overlayRect {
	width, height := r.Right-r.Left, r.Bottom-r.Top
	if width < 1 || height < 1 || w.Right <= w.Left || w.Bottom <= w.Top {
		return w
	}
	if width > w.Right-w.Left {
		width = w.Right - w.Left
	}
	if height > w.Bottom-w.Top {
		height = w.Bottom - w.Top
	}
	x := min(max(r.Left, w.Left), w.Right-width)
	y := min(max(r.Top, w.Top), w.Bottom-height)
	return overlayRect{x, y, x + width, y + height}
}
