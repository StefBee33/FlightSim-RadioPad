// SPDX-FileCopyrightText: 2026/2027 StefBee33
// SPDX-License-Identifier: GPL-3.0-or-later
// See LICENSE and LICENSE-NOTICE.md; for the SimConnect additional permission see SIMCONNECT-EXCEPTION.txt.

package main

import (
	"encoding/binary"
	"unicode/utf16"
)

// Standard Win32 dialog template, with DWORD alignment for every control.
type dialogControl struct {
	style, ex             uint32
	x, y, w, h, id, class uint16
	text                  string
}

func settingsDialogTemplate() []byte {
	const label = 0x50000000
	const edit = 0x50812000 // child visible border/tabstop + ES_NUMBER
	const push = 0x50010000
	controls := []dialogControl{
		{label | 7, 0, 7, 5, 266, 124, 0xffff, 0x80, "Keypad"},
		{label, 0, 14, 18, 171, 10, 0xffff, 0x82, "MIC selection delay (ms)"},
		{edit, 0, 188, 16, 43, 13, 101, 0x81, ""},
		{label, 0, 235, 18, 36, 10, 0xffff, 0x82, "100–2000"},
		{label, 0, 14, 35, 171, 10, 0xffff, 0x82, "DME HOLD toggle delay (ms)"},
		{edit, 0, 188, 33, 43, 13, 102, 0x81, ""},
		{label, 0, 235, 35, 36, 10, 0xffff, 0x82, "100–2000"},
		{label, 0, 14, 52, 171, 10, 0xffff, 0x82, "XPDR IDENT trigger delay (ms)"},
		{edit, 0, 188, 50, 43, 13, 110, 0x81, ""},
		{label, 0, 235, 52, 36, 10, 0xffff, 0x82, "100–2000"},
		{label, 0, 14, 69, 171, 10, 0xffff, 0x82, "STD BARO toggle delay (ms)"},
		{edit, 0, 188, 67, 43, 13, 103, 0x81, ""},
		{label, 0, 235, 69, 36, 10, 0xffff, 0x82, "100–2000"},
		{label, 0, 14, 86, 171, 10, 0xffff, 0x82, "Up/down auto-repeat (rows/sec; 0 = off)"},
		{edit, 0, 188, 84, 43, 13, 104, 0x81, ""},
		{label, 0, 235, 86, 36, 10, 0xffff, 0x82, "0–20"},
		{label, 0, 14, 103, 171, 10, 0xffff, 0x82, "Auto-repeat start delay (ms)"},
		{edit, 0, 188, 101, 43, 13, 105, 0x81, ""},
		{label, 0, 235, 103, 36, 10, 0xffff, 0x82, "0–2000"},
		{label | 7, 0, 7, 134, 266, 36, 0xffff, 0x80, "BARO"},
		{label, 0, 14, 148, 171, 10, 0xffff, 0x82, "Start with pressure unit:"},
		{push | 0x200003, 0, 188, 145, 83, 55, 109, 0x85, ""}, // CBS_DROPDOWNLIST | WS_VSCROLL
		{label | 7, 0, 7, 175, 266, 36, 0xffff, 0x80, "Overlay"},
		{label, 0, 14, 189, 93, 10, 0xffff, 0x82, "Opacity (10–100%)"},
		{push | 1, 0, 104, 182, 127, 24, 106, 0, ""}, // trackbar, TBS_AUTOTICKS
		{label, 0, 235, 189, 36, 10, 108, 0x82, "100%"},
		{push, 0, 7, 221, 104, 16, 107, 0x80, "Restore factory defaults"},
		{push | 1, 0, 161, 221, 54, 16, 1, 0x80, "OK"},
		{push, 0, 219, 221, 54, 16, 2, 0x80, "Cancel"},
	}
	var b []byte
	w := func(v uint16) { b = binary.LittleEndian.AppendUint16(b, v) }
	d := func(v uint32) { b = binary.LittleEndian.AppendUint32(b, v) }
	utf := func(s string) {
		x := append(utf16.Encode([]rune(s)), 0)
		for _, v := range x {
			w(v)
		}
	}
	d(0x80c800c0 | 0x800) // WS_POPUP | WS_CAPTION | WS_SYSMENU | DS_MODALFRAME | DS_SETFONT | DS_CENTER
	d(0)
	w(uint16(len(controls)))
	w(0)
	w(0)
	w(280)
	w(245)
	w(0)
	w(0)
	utf("RadioPad Settings")
	w(9)
	utf("Segoe UI")
	for _, c := range controls {
		for len(b)%4 != 0 {
			b = append(b, 0)
		}
		d(c.style)
		d(c.ex)
		w(c.x)
		w(c.y)
		w(c.w)
		w(c.h)
		w(c.id)
		if c.class == 0 {
			utf("msctls_trackbar32")
		} else {
			w(0xffff)
			w(c.class)
		}
		utf(c.text)
		w(0)
	}
	return b
}
