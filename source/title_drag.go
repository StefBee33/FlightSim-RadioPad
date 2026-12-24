// SPDX-FileCopyrightText: 2026/2027 StefBee33
// SPDX-License-Identifier: GPL-3.0-or-later
// See LICENSE and LICENSE-NOTICE.md; for the SimConnect additional permission see SIMCONNECT-EXCEPTION.txt.

package main

// dragRect stays anchored to the original pointer and window. Never add
// a screen-coordinate delta to a rectangle already moved by that delta.
func dragRect(original overlayRect, dx, dy int32) overlayRect {
	return overlayRect{Left: original.Left + dx, Top: original.Top + dy, Right: original.Right + dx, Bottom: original.Bottom + dy}
}

func passesDragThreshold(dx, dy, limitX, limitY int32) bool {
	return dx >= limitX || dx <= -limitX || dy >= limitY || dy <= -limitY
}
