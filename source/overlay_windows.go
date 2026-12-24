// SPDX-FileCopyrightText: 2026/2027 StefBee33
// SPDX-License-Identifier: GPL-3.0-or-later
// See LICENSE and LICENSE-NOTICE.md; for the SimConnect additional permission see SIMCONNECT-EXCEPTION.txt.

package main

import (
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"sync/atomic"
	"syscall"
	"time"
	"unsafe"
)

var ovUser = syscall.NewLazyDLL("user32.dll")
var ovGDI = syscall.NewLazyDLL("gdi32.dll")

func ovU(name string) *syscall.LazyProc { return ovUser.NewProc(name) }
func ovG(name string) *syscall.LazyProc { return ovGDI.NewProc(name) }

const ovNotify = 0x8001

type ovClass struct {
	Style                         uint32
	Proc                          uintptr
	ClassExtra, WindowExtra       int32
	Instance, Icon, Cursor, Brush uintptr
	Menu, Name                    *uint16
}
type ovMonitor struct {
	Size          uint32
	Monitor, Work overlayRect
	Flags         uint32
}
type ovPoint struct{ X, Y int32 }
type ovLimits struct{ Reserved, MaxSize, MaxPosition, MinTrack, MaxTrack ovPoint }
type ovPaint struct {
	DC              uintptr
	Erase           int32
	Box             overlayRect
	Restore, Update int32
	Reserved        [32]byte
}

func ovDPI(w uintptr) int32 {
	p := ovU("GetDpiForWindow")
	if p.Find() == nil {
		if n, _, _ := p.Call(w); n != 0 {
			return int32(n)
		}
	}
	return 96
}
func ovRect(w uintptr, client bool) (r overlayRect) {
	method := "GetWindowRect"
	if client {
		method = "GetClientRect"
	}
	ovU(method).Call(w, uintptr(unsafe.Pointer(&r)))
	return
}

func ovMove(w uintptr, r overlayRect) {
	ovU("SetWindowPos").Call(w, 0, uintptr(r.Left), uintptr(r.Top), uintptr(r.Right-r.Left), uintptr(r.Bottom-r.Top), 0x0014)
}
func ovColor(r, g, b uintptr) uintptr { return r | g<<8 | b<<16 }
func ovText(dc uintptr, s string, x, y, r, b int32, color uintptr, flags uintptr) {
	if s == "" || r <= x || b <= y {
		return
	}
	p, err := syscall.UTF16PtrFromString(s)
	if err != nil {
		return
	}
	box := overlayRect{x, y, r, b}
	ovG("SetTextColor").Call(dc, color)
	ovU("DrawTextW").Call(dc, uintptr(unsafe.Pointer(p)), ^uintptr(0), uintptr(unsafe.Pointer(&box)), flags|0x8824)
}

// Match the dot to the text actually drawn in the selected label font.
func ovTextWidth(dc uintptr, text string) int32 {
	u, err := syscall.UTF16FromString(text)
	if err != nil || len(u) <= 1 {
		return 0
	}
	var size ovPoint // same layout as Win32 SIZE
	if ok, _, _ := ovG("GetTextExtentPoint32W").Call(dc, uintptr(unsafe.Pointer(&u[0])), uintptr(len(u)-1), uintptr(unsafe.Pointer(&size))); ok != 0 {
		return size.X
	}
	return 0
}
func ovFill(dc uintptr, r overlayRect, c uintptr) {
	if r.Right <= r.Left || r.Bottom <= r.Top {
		return
	}
	brush, _, _ := ovG("CreateSolidBrush").Call(c)
	if brush == 0 {
		return
	}
	ovU("FillRect").Call(dc, uintptr(unsafe.Pointer(&r)), brush)
	ovG("DeleteObject").Call(brush)
}
func ovFont(size int32, bold bool, face string) uintptr {
	p, _ := syscall.UTF16PtrFromString(face)
	weight := uintptr(400)
	if bold {
		weight = 600
	}
	f, _, _ := ovG("CreateFontW").Call(uintptr(-size), 0, 0, 0, weight, 0, 0, 0, 1, 0, 0, 5, 0, uintptr(unsafe.Pointer(p)))
	return f
}
func ovDraw(w, hdc uintptr, f overlayFrame) {
	rc := ovRect(w, true)
	if rc.Right < 1 || rc.Bottom < 1 {
		return
	}
	dpi := ovDPI(w)
	scale := func(n int32) int32 { return n * dpi / 96 }
	dc := hdc
	mem, _, _ := ovG("CreateCompatibleDC").Call(hdc)
	if mem != 0 {
		defer ovG("DeleteDC").Call(mem)
		bmp, _, _ := ovG("CreateCompatibleBitmap").Call(hdc, uintptr(rc.Right), uintptr(rc.Bottom))
		if bmp != 0 {
			prev, _, _ := ovG("SelectObject").Call(mem, bmp)
			if prev != 0 && prev != ^uintptr(0) {
				dc = mem
				defer func() {
					ovG("BitBlt").Call(hdc, 0, 0, uintptr(rc.Right), uintptr(rc.Bottom), mem, 0, 0, 0xCC0020)
					ovG("SelectObject").Call(mem, prev)
					ovG("DeleteObject").Call(bmp)
				}()
			} else {
				ovG("DeleteObject").Call(bmp)
			}
		}
	}
	bg := ovColor(16, 21, 28)
	fg := ovColor(235, 240, 246)
	dim := ovColor(158, 174, 189)
	line := ovColor(47, 60, 74)
	green := ovColor(193, 233, 190)
	amber := ovColor(255, 220, 148)
	dead := ovColor(105, 119, 132)
	red := ovColor(255, 132, 132)
	ovFill(dc, rc, bg)
	if !f.Visible {
		return
	}
	defer func() {
		lineWidth := (dpi + 48) / 96
		if lineWidth < 1 {
			lineWidth = 1
		}
		if rc.Right <= 2*lineWidth || rc.Bottom <= 2*lineWidth {
			return
		}
		edge := ovColor(215, 219, 224) // approved soft gray, #D7DBE0
		ovFill(dc, overlayRect{0, 0, rc.Right, lineWidth}, edge)
		ovFill(dc, overlayRect{0, rc.Bottom - lineWidth, rc.Right, rc.Bottom}, edge)
		ovFill(dc, overlayRect{0, lineWidth, lineWidth, rc.Bottom - lineWidth}, edge)
		ovFill(dc, overlayRect{rc.Right - lineWidth, lineWidth, rc.Right, rc.Bottom - lineWidth}, edge)
	}()
	ovG("SetBkMode").Call(dc, 1)
	title := ovFont(scale(18), true, "Segoe UI")
	sub := ovFont(scale(12), false, "Segoe UI")
	label := ovFont(scale(14), true, "Segoe UI")
	digits := ovFont(scale(15), false, "Consolas")
	stock, _, _ := ovG("GetStockObject").Call(17)
	original, _, _ := ovG("SelectObject").Call(dc, stock)
	defer func() {
		ovG("SelectObject").Call(dc, original)
		for _, font := range []uintptr{title, sub, label, digits} {
			if font != 0 {
				ovG("DeleteObject").Call(font)
			}
		}
	}()
	selectFont := func(font uintptr) {
		if font == 0 {
			font = stock
		}
		ovG("SelectObject").Call(dc, font)
	}
	width, height := rc.Right, rc.Bottom
	pad := scale(13)
	rowLeft := pad + scale(17)
	mid := width * 68 / 100
	yHeader := scale(overlayTableLine)
	top := scale(overlayTableLine + 23)
	// Measure two lines in the actual footer font. Fixed pixel reserves
	// can clip GDI text because the font's cell height exceeds lfHeight.
	selectFont(sub)
	measure := overlayRect{0, 0, width - 2*pad, 0}
	sample, _ := syscall.UTF16PtrFromString("M\nM")
	lines, _, _ := ovU("DrawTextW").Call(dc, uintptr(unsafe.Pointer(sample)), ^uintptr(0), uintptr(unsafe.Pointer(&measure)), 0x0C10) // DT_CALCRECT|DT_NOPREFIX|DT_WORDBREAK
	footer := overlayFooterReserve(int32(lines), dpi)
	rowH := (height - top - footer) / int32(len(f.Rows))
	if rowH < 1 {
		return
	}
	titleRight := width - pad
	if f.CaptureControl {
		titleRight = overlayCaptureRect(width, dpi).Left - scale(5)
	}
	selectFont(title)
	ovText(dc, productName, pad, scale(6), titleRight, scale(31), fg, 0)
	selectFont(sub)
	if f.Preview {
		ovText(dc, "Preview", titleRight-scale(65), scale(6), titleRight, scale(31), dim, 2)
	}
	if f.CaptureControl {
		ovCaptureButton(dc, overlayCaptureRect(width, dpi), f, bg, fg, dpi)
	}
	for i, button := range f.Buttons {
		if button.ID == "" {
			continue
		}
		box := overlayButtonRect(i, dpi)
		border, fill, fgButton := ovColor(111, 132, 150), ovColor(35, 47, 59), fg
		if !button.Available || f.Pending {
			border, fill, fgButton = ovColor(62, 74, 85), ovColor(25, 33, 42), dead
		}
		ovFill(dc, box, border)
		inner := overlayRect{box.Left + 1, box.Top + 1, box.Right - 1, box.Bottom - 1}
		ovFill(dc, inner, fill)
		if button.Connected {
			diameter := scale(8)
			ovLED(dc, box.Left+scale(8), (box.Top+box.Bottom-diameter)/2, diameter, green, fill)
		}
		ovText(dc, button.Name, box.Left+scale(22), box.Top, box.Right-scale(20), box.Bottom, fgButton, 0)
		if button.Chevron {
			ovText(dc, "⌄", box.Right-scale(18), box.Top, box.Right-scale(4), box.Bottom, fgButton, 0)
		}
	}
	ovFill(dc, overlayRect{pad, yHeader, width - pad, yHeader + 1}, line)
	ovText(dc, "RADIO", rowLeft, yHeader+1, mid, top, dim, 0)
	ovText(dc, "ACTIVE", rowLeft, yHeader+1, mid-scale(12), top, dim, 2)
	ovText(dc, "STANDBY", mid, yHeader+1, width-pad, top, dim, 2)
	for i, row := range f.Rows {
		y := top + int32(i)*rowH
		rowBG := bg
		if row.Selected {
			rowBG = ovColor(43, 60, 78)
			ovFill(dc, overlayRect{pad, y, width - pad, y + rowH}, rowBG)
			selectFont(label)
			ovText(dc, "›", pad+scale(3), y, rowLeft, y+rowH, fg, 0)
		}
		ovFill(dc, overlayRect{pad, y, width - pad, y + 1}, line)
		labelBottom := overlayLabelBottom(y, rowH, row)
		selectFont(label)
		ovText(dc, row.Label, rowLeft, y, mid, labelBottom, fg, 0)
		if row.Threshold {
			textWidth := ovTextWidth(dc, row.Label)
			diameter := scale(8)
			if textWidth > 0 {
				ovLED(dc, rowLeft+textWidth+scale(7), y+(labelBottom-y-diameter)/2, diameter, amber, rowBG)
			}
		}
		selectFont(sub)
		if row.Audio {
			rx, mic := dead, dead
			if row.RX && !f.Dim {
				rx = green
			}
			if row.MIC && !f.Dim {
				mic = amber
			}
			ovText(dc, "RX", rowLeft, labelBottom-1, width-pad, y+rowH, rx, 0)
			ovText(dc, "MIC", rowLeft+scale(21), labelBottom-1, width-pad, y+rowH, mic, 0)
		} else if row.Sub != "" {
			tone := dim
			if row.SubOn && !f.Dim {
				tone = green
			}
			ovText(dc, row.Sub, rowLeft, labelBottom-1, width-pad, y+rowH, tone, 0)
		}
		if row.Badge != "" {
			tone := dim
			if row.Badge == "STD" && !f.Dim {
				tone = green
			}
			ovText(dc, row.Badge, rowLeft, labelBottom-1, width-pad, y+rowH, tone, 0)
		}
		left, right := green, green
		if f.Dim {
			left, right = dim, dim
		}
		if row.EditLeft {
			left = amber
			if row.Rejected {
				left = red
			}
		}
		if row.EditRight {
			right = amber
			if row.Rejected {
				right = red
			}
		}
		selectFont(digits)
		ovText(dc, row.Left, width*31/100, y, mid-scale(12), y+rowH, left, 2)
		ovText(dc, row.Right, mid, y, width-pad, y+rowH, right, 2)
		if !row.Rejected {
			cy := y + rowH/2
			if row.EditLeft {
				x := mid - scale(9)
				ovFill(dc, overlayRect{x, cy - scale(7), x + 1, cy + scale(7)}, left)
			}
			if row.EditRight {
				x := width - pad + scale(3)
				ovFill(dc, overlayRect{x, cy - scale(7), x + 1, cy + scale(7)}, right)
			}
		}
	}
	bottom := top + int32(len(f.Rows))*rowH
	ovFill(dc, overlayRect{pad, bottom, width - pad, bottom + 1}, line)
	selectFont(sub)
	if f.Status != "" {
		// Reserve complete lines with bottom border padding.
		ptr, err := syscall.UTF16PtrFromString(f.Status)
		if err == nil {
			box := overlayRect{pad, bottom + scale(2), width - pad, height - scale(3)}
			ovG("SetTextColor").Call(dc, dim)
			ovU("DrawTextW").Call(dc, uintptr(unsafe.Pointer(ptr)), ^uintptr(0), uintptr(unsafe.Pointer(&box)), 0x0810) // DT_NOPREFIX | DT_WORDBREAK
		}
	}
}

// Keep the native resize hit targets but ask Windows 11 not to draw a border.
func hideOverlayBorder(w uintptr) {
	proc := syscall.NewLazyDLL("dwmapi.dll").NewProc("DwmSetWindowAttribute")
	if proc.Find() == nil {
		none := uint32(0xfffffffe) // DWMWA_COLOR_NONE
		proc.Call(w, 34, uintptr(unsafe.Pointer(&none)), unsafe.Sizeof(none))
	}
}
func ovLED(dc uintptr, x, y, d int32, color, backdrop uintptr) {
	if d < 1 || d > 64 {
		return
	}
	pixel := ovG("SetPixelV")
	for py := int32(0); py < d; py++ {
		for px := int32(0); px < d; px++ {
			if alpha := overlayLEDAlpha(px, py, d); alpha != 0 {
				pixel.Call(dc, uintptr(x+px), uintptr(y+py), blendOverlayColor(color, backdrop, alpha))
			}
		}
	}
}

// Draw the compact circular action using the same round antialiasing and
// colours as the simulator selector. The symbol is an action, not data status.
func ovCaptureButton(dc uintptr, r overlayRect, f overlayFrame, bg, fg uintptr, dpi int32) {
	d := r.Right - r.Left
	border, fill := ovColor(111, 132, 150), ovColor(35, 47, 59)
	if f.CaptureDisabled {
		border, fill, fg = ovColor(62, 74, 85), ovColor(25, 33, 42), ovColor(105, 119, 132)
	}
	ovLED(dc, r.Left, r.Top, d, border, bg)
	stroke := max(1, overlayScaled(1, dpi))
	ovLED(dc, r.Left+stroke, r.Top+stroke, d-2*stroke, fill, border)
	cx, cy := r.Left+d/2, r.Top+d/2
	h := max(3, overlayScaled(4, dpi))
	if f.CaptureRequested {
		bar := max(1, overlayScaled(2, dpi))
		gap := max(1, overlayScaled(2, dpi))
		ovFill(dc, overlayRect{cx - gap/2 - bar, cy - h, cx - gap/2, cy + h}, fg)
		ovFill(dc, overlayRect{cx + (gap+1)/2, cy - h, cx + (gap+1)/2 + bar, cy + h}, fg)
		return
	}
	triangle := [3]ovPoint{{cx - overlayScaled(3, dpi), cy - h}, {cx - overlayScaled(3, dpi), cy + h}, {cx + overlayScaled(4, dpi), cy}}
	brush, _, _ := ovG("CreateSolidBrush").Call(fg)
	if brush == 0 {
		return
	}
	pen, _, _ := ovG("GetStockObject").Call(8) // NULL_PEN
	oldBrush, _, _ := ovG("SelectObject").Call(dc, brush)
	oldPen, _, _ := ovG("SelectObject").Call(dc, pen)
	ovG("Polygon").Call(dc, uintptr(unsafe.Pointer(&triangle[0])), 3)
	ovG("SelectObject").Call(dc, oldPen)
	ovG("SelectObject").Call(dc, oldBrush)
	ovG("DeleteObject").Call(brush)
}

// Native nonactivating tooltip for the capture button. Register only its
// small hit rectangle with the standard Windows tooltip control.
type ovToolInfo struct {
	Size, Flags     uint32
	Owner, ID       uintptr
	Rect            overlayRect
	Instance        uintptr
	Text            *uint16
	Param, Reserved uintptr
}

func createCaptureTooltip(w, inst uintptr) (func(overlayFrame), func()) {
	common := syscall.NewLazyDLL("comctl32.dll").NewProc("InitCommonControlsEx")
	icc := [2]uint32{8, 0xff} // ICC_WIN95_CLASSES
	if common.Find() != nil {
		return func(overlayFrame) {}, func() {}
	}
	common.Call(uintptr(unsafe.Pointer(&icc[0])))
	name, _ := syscall.UTF16PtrFromString("tooltips_class32")
	// WS_EX_NOACTIVATE | TOPMOST, WS_POPUP | TTS_ALWAYSTIP | TTS_NOPREFIX.
	tip, _, _ := ovU("CreateWindowExW").Call(0x08000008, uintptr(unsafe.Pointer(name)), 0, 0x80000003, 0, 0, 0, 0, w, 0, inst, 0)
	if tip == 0 {
		return func(overlayFrame) {}, func() {}
	}
	ovU("SetWindowPos").Call(tip, ^uintptr(0), 0, 0, 0, 0, 0x0013)
	text, _ := syscall.UTF16PtrFromString("Pause keypad capture")
	info := ovToolInfo{Size: uint32(unsafe.Sizeof(ovToolInfo{})), Flags: 0x10, Owner: w, ID: 1, Text: text} // TTF_SUBCLASS
	send := ovU("SendMessageW")
	call := func(msg uintptr) uintptr {
		ans, _, _ := send.Call(tip, msg, 0, uintptr(unsafe.Pointer(&info)))
		runtime.KeepAlive(info.Text)
		return ans
	}
	if call(0x432) == 0 {
		ovU("DestroyWindow").Call(tip)
		return func(overlayFrame) {}, func() {}
	} // TTM_ADDTOOLW
	var lastText string
	update := func(f overlayFrame) {
		rc := ovRect(w, true)
		info.Rect = overlayCaptureRect(rc.Right, ovDPI(w))
		call(0x434) // TTM_NEWTOOLRECTW
		next := overlayCaptureTooltip(f)
		if next != lastText {
			info.Text, _ = syscall.UTF16PtrFromString(next)
			lastText = next
			call(0x439) // TTM_UPDATETIPTEXTW
		}
		var enabled uintptr
		if f.Visible && f.CaptureControl && !f.SettingsPreview {
			enabled = 1
		}
		send.Call(tip, 0x401, enabled, 0) // TTM_ACTIVATE
	}
	return update, func() {
		call(0x433) // TTM_DELTOOLW
		ovU("DestroyWindow").Call(tip)
	}
}

// Dedicated GUI thread; the hook and simulator threads never render or wait for it.
func startOverlay(opacity int, reset bool, click func(overlayFrame, int), native *nativeCapture, fault func()) (func(overlayFrame), error) {
	path := ""
	if base := os.Getenv("LOCALAPPDATA"); base != "" {
		path = filepath.Join(base, "RadioPad", "overlay-v1.json")
	}
	ready := make(chan error, 1)
	var latest atomic.Pointer[overlayFrame]
	var scheduled atomic.Bool
	var hwnd atomic.Uintptr
	post := ovU("PostMessageW")
	go func() {
		runtime.LockOSThread()
		defer runtime.UnlockOSThread()
		defer fault()
		dpi := ovU("SetThreadDpiAwarenessContext")
		if dpi.Find() == nil {
			dpi.Call(^uintptr(3))
		}
		var frame overlayFrame
		shown := false
		restoring := true
		layout := defaultOverlayLayout()
		pressedSlot := -1
		var pressedEpoch, pressedRevision uint64
		updateTooltip := func(overlayFrame) {}
		var drag titleDrag
		finishDrag := func(w uintptr) {
			if !drag.active {
				return
			}
			moved := drag.finish(w)
			if moved {
				layout.keepSize(ovRect(w, false), ovDPI(w))
				saveOverlayLayout(path, layout)
			}
		}
		tickDrag := func(w uintptr) {
			if drag.active && !drag.tick(w, func(next overlayRect) {
				// Move without resizing or activating; let WM_DPICHANGED continue
				// through the existing overlay handler.
				ovU("SetWindowPos").Call(w, 0, uintptr(next.Left), uintptr(next.Top), 0, 0, 0x0015)
			}) {
				finishDrag(w)
			}
		}
		apply := func(w uintptr) {
			scheduled.Store(false)
			next := latest.Load()
			if next == nil || *next == frame {
				return
			}
			frame = *next

			if frame.Visible != shown {
				shown = frame.Visible
				if !shown {
					finishDrag(w)
				}
				if shown {
					if frame.SettingsPreview {
						ovU("SetWindowPos").Call(w, 0, 0, 0, 0, 0, 0x0057) // show without activating or raising above Settings
					} else {
						ovU("SetWindowPos").Call(w, ^uintptr(0), 0, 0, 0, 0, 0x0053) // TOPMOST, SHOWWINDOW, NOACTIVATE
					}
				} else {
					ovU("SetWindowPos").Call(w, 0, 0, 0, 0, 0, 0x0097) // HIDEWINDOW, NOACTIVATE, keep z-order
				}
			}
			updateTooltip(frame)
			if shown {
				ovU("InvalidateRect").Call(w, 0, 0)
			}
		}
		cb := syscall.NewCallback(func(w, m, p, l uintptr) uintptr {
			switch m {
			case ovNotify:
				apply(w)
				return 0
			case 0x113:
				if p == titleDragTimer {
					tickDrag(w)
				} else {
					apply(w)
				}
				return 0
			case 0x00a1:
				if p == 2 {
					pressedSlot = -1
					drag.begin(w, l)
					return 0
				}
			case 0x00a2:
				if drag.active {
					finishDrag(w)
					return 0
				}
			case 0x0215:
				if drag.active && drag.captured && l != w {
					finishDrag(w)
				}
			case 0x001f:
				if drag.active {
					finishDrag(w)
				}
			case 0x0200:
				if drag.active {
					tickDrag(w)
					return 0
				}
			case 0x0083:
				return 0 // keep a frameless client area
			case 0x0021:
				return 3 // MA_NOACTIVATE
			case 0x0014:
				return 1 // paint fills the entire surface
			case 0x0005:
				updateTooltip(frame)
				ovU("InvalidateRect").Call(w, 0, 0)
			case 0x0201: // WM_LBUTTONDOWN, no activation
				pressedSlot = overlayHitAt(frame, int32(int16(l)), int32(int16(l>>16)), ovRect(w, true).Right, ovDPI(w))
				pressedEpoch, pressedRevision = frame.Epoch, frame.CaptureRevision
				return 0
			case 0x0202: // click commits only if down/up were on the same button
				if drag.active {
					finishDrag(w)
					return 0
				}
				slot := overlayHitAt(frame, int32(int16(l)), int32(int16(l>>16)), ovRect(w, true).Right, ovDPI(w))
				if click != nil && slot >= 0 && slot == pressedSlot && frame.Epoch == pressedEpoch &&
					(slot != overlayCaptureSlot || frame.CaptureRevision == pressedRevision) {
					click(frame, slot)
				}
				pressedSlot = -1
				return 0
			case 0x0084:
				r := ovRect(w, false)
				x, y := int32(int16(l)), int32(int16(l>>16))
				edge := int32(6) * ovDPI(w) / 96
				left, right, top, bottom := x < r.Left+edge, x >= r.Right-edge, y < r.Top+edge, y >= r.Bottom-edge
				switch {
				case top && left:
					return 13
				case top && right:
					return 14
				case bottom && left:
					return 16
				case bottom && right:
					return 17
				case left:
					return 10
				case right:
					return 11
				case top:
					return 12
				case bottom:
					return 15
				case overlayHitAt(frame, x-r.Left, y-r.Top, r.Right-r.Left, ovDPI(w)) >= 0:
					return 1 // client click, not a title drag
				case y < r.Top+overlayScaled(overlayTableLine, ovDPI(w)):
					return 2 // HTCAPTION for dragging
				default:
					return 1
				}
			case 0x0024:
				if l != 0 {
					limits := (*ovLimits)(unsafe.Pointer(l))
					d := ovDPI(w)
					limits.MinTrack = ovPoint{overlayScaled(compactW, d), overlayScaled(compactH, d)}
				}
				return 0
			case 0x02e0:
				if l != 0 && !restoring {
					ovMove(w, *(*overlayRect)(unsafe.Pointer(l)))
				}
				return 0
			case 0x00a3: // WM_NCLBUTTONDBLCLK
				if drag.active {
					finishDrag(w)
				}
				if p == 2 { // HTCAPTION
					r := ovRect(w, false)
					d := ovDPI(w)
					y := int32(int16(l >> 16))
					if y < r.Top+overlayScaled(32, d) {
						next := layout.toggle(r, d)
						ovMove(w, next)
						layout.overlayRect = ovRect(w, false)
						saveOverlayLayout(path, layout)
					}
					return 0 // never invoke the default maximize gesture
				}
			case 0x0232:
				layout.keepSize(ovRect(w, false), ovDPI(w))
				saveOverlayLayout(path, layout)
				hideOverlayBorder(w)
				ovU("RedrawWindow").Call(w, 0, 0, 0x0501)
				return 0
			case 0x000f:
				var paint ovPaint
				dc, _, _ := ovU("BeginPaint").Call(w, uintptr(unsafe.Pointer(&paint)))
				if dc != 0 {
					ovDraw(w, dc, frame)
				}
				ovU("EndPaint").Call(w, uintptr(unsafe.Pointer(&paint)))
				return 0
			case 0x0010:
				return 0 // close with RadioPad, not from the overlay
			case 2:
				ovU("PostQuitMessage").Call(0)
				return 0
			}
			r, _, _ := ovU("DefWindowProcW").Call(w, m, p, l)
			return r
		})
		k := syscall.NewLazyDLL("kernel32.dll")
		inst, _, _ := k.NewProc("GetModuleHandleW").Call(0)
		cursor, _, _ := ovU("LoadCursorW").Call(0, 32512)
		name, _ := syscall.UTF16PtrFromString("RadioPadLocalOverlay")
		title, _ := syscall.UTF16PtrFromString(productName + " Overlay")
		cls := ovClass{Style: 0x0008, Proc: cb, Instance: inst, Cursor: cursor, Name: name}
		if a, _, e := ovU("RegisterClassW").Call(uintptr(unsafe.Pointer(&cls))); a == 0 {
			ready <- fmt.Errorf("overlay window class: %w", e)
			return
		}
		// NOACTIVATE | TOOLWINDOW | LAYERED | TOPMOST. Start hidden.
		w, _, e := ovU("CreateWindowExW").Call(0x08080088, uintptr(unsafe.Pointer(name)), uintptr(unsafe.Pointer(title)), 0x80040000,
			80, 80, uintptr(compactW), uintptr(compactH), 0, 0, inst, 0)
		if w == 0 {
			ready <- fmt.Errorf("could not create overlay: %w", e)
			return
		}
		defer ovU("DestroyWindow").Call(w)
		tipUpdate, tipClose := createCaptureTooltip(w, inst)
		updateTooltip = tipUpdate
		defer tipClose()
		updateTooltip(frame)
		d := ovDPI(w)
		r := panelRect(overlayRect{Left: 80, Top: 80}, compactW, compactH, d)
		if !reset && path != "" {
			if saved, ok := loadOverlayLayout(path); ok {
				layout = saved
				r = saved.overlayRect
			}
		}
		ovMove(w, r)
		layout.overlayRect = ovRect(w, false)
		if layout.Version < 2 {
			layout.keepSize(layout.overlayRect, ovDPI(w))
		}
		restoring = false
		hideOverlayBorder(w)
		if ok, _, e := ovU("SetLayeredWindowAttributes").Call(w, 0, uintptr((opacity*255+50)/100), 2); ok == 0 {
			ready <- fmt.Errorf("could not set overlay opacity: %w", e)
			return
		}
		var pendingFileDialog func()
		closeTray, err := startOverlayTray(inst, native, func(work overlayRect, reset bool) {
			current := ovRect(w, false)
			beforeDPI := ovDPI(w)
			// Reach the target first so Windows can report its actual DPI.
			// Suppress its suggested rect here; the explicit tray placement
			// determines the saved position and preserves the user's sizes.
			restoring = true
			ovMove(w, trayOverlayRect(current, work, beforeDPI, beforeDPI, reset))
			afterDPI := ovDPI(w)
			if afterDPI != beforeDPI {
				ovMove(w, trayOverlayRect(current, work, beforeDPI, afterDPI, reset))
			}
			restoring = false
			if reset {
				layout = defaultOverlayLayout()
			}
			layout.overlayRect = ovRect(w, false)
			saveOverlayLayout(path, layout)
			ovU("InvalidateRect").Call(w, 0, 0)
		}, func(percent int) error {
			if percent < 10 || percent > 100 {
				return fmt.Errorf("Invalid overlay opacity.")
			}
			if ok, _, e := ovU("SetLayeredWindowAttributes").Call(w, 0, uintptr((percent*255+50)/100), 2); ok == 0 {
				return fmt.Errorf("Could not set overlay opacity: %w", e)
			}
			return nil
		}, func(action func()) { pendingFileDialog = action })
		if err != nil {
			ready <- err
			return
		}
		defer closeTray()
		if ok, _, e := ovU("SetTimer").Call(w, 1, 200, 0); ok == 0 {
			ready <- fmt.Errorf("could not start overlay: %w", e)
			return
		}
		hwnd.Store(w)
		ready <- nil
		var msg winMessage
		get := ovU("GetMessageW")
		dispatch := ovU("DispatchMessageW")
		for {
			v, _, _ := get.Call(uintptr(unsafe.Pointer(&msg)), 0, 0, 0)
			if int32(v) <= 0 {
				break
			}
			dispatch.Call(uintptr(unsafe.Pointer(&msg)))
			if pendingFileDialog != nil {
				action := pendingFileDialog
				pendingFileDialog = nil
				action()
			}
		}
		hwnd.Store(0)
	}()
	select {
	case err := <-ready:
		if err != nil {
			return nil, err
		}
	case <-time.After(4 * time.Second):
		return nil, fmt.Errorf("the overlay did not start")
	}
	return func(v overlayFrame) {
		latest.Store(&v)
		if scheduled.CompareAndSwap(false, true) {
			if w := hwnd.Load(); w != 0 {
				if ok, _, _ := post.Call(w, ovNotify, 0, 0); ok != 0 {
					return
				}
			}
			scheduled.Store(false)
		}
	}, nil
}
