// SPDX-FileCopyrightText: 2026/2027 StefBee33
// SPDX-License-Identifier: GPL-3.0-or-later
// See LICENSE and LICENSE-NOTICE.md; for the SimConnect additional permission see SIMCONNECT-EXCEPTION.txt.

package main

import "unsafe"

const titleDragTimer = 2

type titleDrag struct {
	origin                  ovPoint
	original                overlayRect
	limitX, limitY          int32
	active, moved, captured bool
	button                  uintptr
}

func (d *titleDrag) begin(w, l uintptr) bool {
	if d.active {
		return false
	}
	tx, _, _ := ovU("GetSystemMetrics").Call(68) // SM_CXDRAG
	ty, _, _ := ovU("GetSystemMetrics").Call(69) // SM_CYDRAG
	if tx == 0 {
		tx = 4
	}
	if ty == 0 {
		ty = 4
	}
	swapped, _, _ := ovU("GetSystemMetrics").Call(23) // SM_SWAPBUTTON
	button := uintptr(1)                              // VK_LBUTTON, physical
	if swapped != 0 {
		button = 2
	}
	*d = titleDrag{origin: ovPoint{int32(int16(l)), int32(int16(l >> 16))}, original: ovRect(w, false),
		limitX: int32(tx), limitY: int32(ty), active: true, button: button}
	if ok, _, _ := ovU("SetTimer").Call(w, titleDragTimer, 16, 0); ok == 0 {
		*d = titleDrag{}
		return false
	}
	ovU("SetCapture").Call(w)
	owner, _, _ := ovU("GetCapture").Call()
	d.captured = owner == w
	return true
}

func (d *titleDrag) tick(w uintptr, move func(overlayRect)) bool {
	if !d.active {
		return false
	}
	// A non-foreground window may lose mouse-up outside its bounds. Poll
	// only this one physical mouse button, only during a local title press.
	down, _, _ := ovU("GetAsyncKeyState").Call(d.button)
	if down&0x8000 == 0 {
		return false
	}
	var cur ovPoint
	if ok, _, _ := ovU("GetCursorPos").Call(uintptr(unsafe.Pointer(&cur))); ok == 0 {
		return false
	}
	dx, dy := cur.X-d.origin.X, cur.Y-d.origin.Y
	if !d.moved && !passesDragThreshold(dx, dy, d.limitX, d.limitY) {
		return true
	}
	d.moved = true
	next := dragRect(d.original, dx, dy)
	if ovRect(w, false) != next {
		move(next)
	}
	return true
}
func (d *titleDrag) finish(w uintptr) bool {
	if !d.active {
		return false
	}
	moved := d.moved
	*d = titleDrag{} // ReleaseCapture can synchronously re-enter the window procedure.
	ovU("KillTimer").Call(w, titleDragTimer)
	if owner, _, _ := ovU("GetCapture").Call(); owner == w {
		ovU("ReleaseCapture").Call()
	}
	return moved
}
