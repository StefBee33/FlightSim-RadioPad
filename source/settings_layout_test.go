// SPDX-FileCopyrightText: 2026/2027 StefBee33
// SPDX-License-Identifier: GPL-3.0-or-later
// See LICENSE and LICENSE-NOTICE.md; for the SimConnect additional permission see SIMCONNECT-EXCEPTION.txt.

package main

import (
	"encoding/binary"
	"testing"
	"unicode/utf16"
)

// Parse the actual template as Windows' packed standard dialog structures.
// Check DWORD alignment, expected controls, and bounds.
func TestSettingsNativeDialogTemplate(t *testing.T) {
	b := settingsDialogTemplate()
	pos := 0
	word := func() uint16 {
		if pos+2 > len(b) {
			t.Fatal("truncated template")
		}
		v := binary.LittleEndian.Uint16(b[pos:])
		pos += 2
		return v
	}
	dword := func() uint32 {
		if pos+4 > len(b) {
			t.Fatal("truncated template")
		}
		v := binary.LittleEndian.Uint32(b[pos:])
		pos += 4
		return v
	}
	str := func() string {
		var x []uint16
		for v := word(); v != 0; v = word() {
			x = append(x, v)
		}
		return string(utf16.Decode(x))
	}
	style := dword()
	_ = dword()
	count := word()
	_ = word()
	_ = word()
	width, height := word(), word()
	if style&0x40 == 0 || word() != 0 || word() != 0 || str() != "RadioPad Settings" || word() != 9 || str() != "Segoe UI" {
		t.Fatal("invalid header")
	}
	ids := map[uint16]bool{}
	for i := uint16(0); i < count; i++ {
		pos = (pos + 3) &^ 3
		_ = dword()
		_ = dword()
		x, y, w, h, id := word(), word(), word(), word(), word()
		if x+w > width || y+h > height {
			t.Fatal("invalid child")
		}
		cls := word()
		if cls == 0xffff {
			cls = word()
		} else {
			pos -= 2
			if id != 106 || str() != "msctls_trackbar32" {
				t.Fatal("unexpected named control class", id)
			}
		}
		_ = str()
		if word() != 0 {
			t.Fatal("unexpected creation data")
		}
		if id != 0xffff {
			if ids[id] {
				t.Fatal("duplicate ID", id)
			}
			ids[id] = true
			if id == 109 && cls != 0x85 {
				t.Fatal("expected pressure unit combo box")
			}
			if (id >= 101 && id <= 105 || id == 110) && cls != 0x81 {
				t.Fatal("expected edit", id)
			}
		}
	}
	if pos != len(b) {
		t.Fatal("trailing data")
	}
	for _, id := range []uint16{1, 2, 101, 102, 103, 104, 105, 106, 107, 108, 109, 110} {
		if !ids[id] {
			t.Fatal("missing", id)
		}
	}
}
