// SPDX-FileCopyrightText: 2026/2027 StefBee33
// SPDX-License-Identifier: GPL-3.0-or-later
// See LICENSE and LICENSE-NOTICE.md; for the SimConnect additional permission see SIMCONNECT-EXCEPTION.txt.

package main

import (
	"testing"
	"unsafe"
)

// Match the IFileDialog / IModalWindow / IUnknown and IShellItem method
// slots in the Windows SDK's COM interfaces. x64 ABI: one pointer per entry.
func TestCommonItemDialogLayout(t *testing.T) {
	var d fileDialogVtbl
	var s shellItemVtbl
	slot := uintptr(unsafe.Sizeof(uintptr(0)))
	for _, x := range []struct{ offset, want uintptr }{
		{unsafe.Offsetof(d.Release), 2},
		{unsafe.Offsetof(d.Show), 3},
		{unsafe.Offsetof(d.SetFileTypes), 4},
		{unsafe.Offsetof(d.SetOptions), 9},
		{unsafe.Offsetof(d.GetOptions), 10},
		{unsafe.Offsetof(d.SetFileName), 15},
		{unsafe.Offsetof(d.SetTitle), 17},
		{unsafe.Offsetof(d.GetResult), 20},
		{unsafe.Offsetof(d.SetDefaultExtension), 22},
		{unsafe.Offsetof(s.GetDisplayName), 5},
	} {
		if x.offset != x.want*slot {
			t.Fatal(x)
		}
	}
	if unsafe.Sizeof(fileOpenClass) != 16 || unsafe.Sizeof(dialogFilter{}) != 2*slot {
		t.Fatal("unexpected ABI")
	}
	if hrError("test", 1) != nil || hrError("test", 0x80004005) == nil {
		t.Fatal("HRESULT handling")
	}
}
