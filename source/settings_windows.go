// SPDX-FileCopyrightText: 2026/2027 StefBee33
// SPDX-License-Identifier: GPL-3.0-or-later
// See LICENSE and LICENSE-NOTICE.md; for the SimConnect additional permission see SIMCONNECT-EXCEPTION.txt.

package main

import (
	"fmt"
	"runtime"
	"strconv"
	"strings"
	"syscall"
	"unsafe"
)

func dialogMessage(owner uintptr, title, body string, flags uintptr) uintptr {
	t, _ := syscall.UTF16PtrFromString(title)
	b, _ := syscall.UTF16PtrFromString(body)
	r, _, _ := ovU("MessageBoxW").Call(owner, uintptr(unsafe.Pointer(b)), uintptr(unsafe.Pointer(t)), flags)
	return r
}

// Only the tray GUI thread opens a settings dialog, one at a time.
var settingsDispatch func(uintptr, uintptr, uintptr, uintptr) uintptr
var settingsDialogProc = syscall.NewCallback(func(dlg, msg, w, l uintptr) uintptr {
	if settingsDispatch != nil {
		return settingsDispatch(dlg, msg, w, l)
	}
	return 0
})

func showPreferences(owner, inst uintptr, n *nativeCapture, apply func(int) error) {
	// The trackbar is a common control. Initialize its class before creating
	// the dialog, or the template cannot be instantiated.
	cc := syscall.NewLazyDLL("comctl32.dll").NewProc("InitCommonControlsEx")
	icc := [2]uint32{8, 4} // ICC_BAR_CLASSES
	if ok, _, e := cc.Call(uintptr(unsafe.Pointer(&icc[0]))); ok == 0 {
		dialogMessage(owner, "RadioPad Settings", fmt.Sprintf("Could not initialize the opacity slider: %v", e), 0x10)
		return
	}
	saved := n.prefs.get()
	preview := opacityPreview{original: saved.Opacity, current: saved.Opacity, apply: apply}
	committed := false
	n.setSettingsPreview(true)
	defer func() {
		if !committed {
			if e := preview.restore(); e != nil {
				dialogMessage(owner, "RadioPad Settings", e.Error(), 0x10)
			}
		}
		n.setSettingsPreview(false)
	}()
	slider := func(dlg uintptr) uintptr {
		h, _, _ := ovU("GetDlgItem").Call(dlg, 106)
		return h
	}
	unitSelector := func(dlg uintptr) uintptr {
		h, _, _ := ovU("GetDlgItem").Call(dlg, 109)
		return h
	}
	setUnit := func(dlg uintptr, unit string) {
		idx := uintptr(0)
		if unit == "inHg" {
			idx = 1
		}
		ovU("SendMessageW").Call(unitSelector(dlg), 0x14e, idx, 0) // CB_SETCURSEL
	}
	setSlider := func(dlg uintptr, v int) {
		ovU("SendMessageW").Call(slider(dlg), 0x405, 1, uintptr(v)) // TBM_SETPOS
		txt, _ := syscall.UTF16PtrFromString(fmt.Sprintf("%d%%", v))
		ovU("SetDlgItemTextW").Call(dlg, 108, uintptr(unsafe.Pointer(txt)))
	}
	showOpacity := func(dlg uintptr, v int) {
		if e := preview.set(v); e != nil {
			dialogMessage(dlg, "RadioPad Settings", e.Error(), 0x10)
		}
		setSlider(dlg, preview.current)
	}
	fill := func(dlg uintptr, p preferences) {
		for _, field := range []struct {
			id    uintptr
			value int
		}{{101, p.MIC}, {102, p.DME}, {103, p.STD}, {110, p.IDENT}, {104, p.Repeat}, {105, p.RepeatDelay}} {
			id, v := field.id, field.value
			txt, _ := syscall.UTF16PtrFromString(strconv.Itoa(v))
			ovU("SetDlgItemTextW").Call(dlg, id, uintptr(unsafe.Pointer(txt)))
			h, _, _ := ovU("GetDlgItem").Call(dlg, id)
			ovU("SendMessageW").Call(h, 0xc5, 4, 0) // limit edit text to 4 digits
		}
		setUnit(dlg, p.StartPressureUnit)
		showOpacity(dlg, p.Opacity)
	}
	settingsDispatch = func(dlg, msg, w, l uintptr) uintptr {
		switch msg {
		case 0x110: // WM_INITDIALOG
			for _, unit := range []string{"hPa", "inHg"} {
				txt, _ := syscall.UTF16PtrFromString(unit)
				ovU("SendMessageW").Call(unitSelector(dlg), 0x143, 0, uintptr(unsafe.Pointer(txt))) // CB_ADDSTRING
			}
			h := slider(dlg)
			ovU("SendMessageW").Call(h, 0x407, 0, 10)  // TBM_SETRANGEMIN
			ovU("SendMessageW").Call(h, 0x408, 1, 100) // TBM_SETRANGEMAX
			ovU("SendMessageW").Call(h, 0x414, 10, 0)  // TBM_SETTICFREQ
			ovU("SendMessageW").Call(h, 0x415, 0, 10)  // TBM_SETPAGESIZE
			fill(dlg, saved)
			// The overlay is always on top. Keep this explicit settings window above it.
			ovU("SetWindowPos").Call(dlg, ^uintptr(0), 0, 0, 0, 0, 3)
			return 1
		case 0x114: // WM_HSCROLL from the opacity trackbar
			if l == slider(dlg) && l != 0 {
				pos, _, _ := ovU("SendMessageW").Call(l, 0x400, 0, 0) // TBM_GETPOS
				showOpacity(dlg, int(pos))
				return 1
			}
		case 0x111:
			switch uint16(w) {
			case 107:
				fill(dlg, factoryPreferences())
				return 1
			case 2:
				ovU("EndDialog").Call(dlg, 2)
				return 1
			case 1:
				p := factoryPreferences()
				for _, field := range []struct {
					id  uintptr
					dst *int
				}{{101, &p.MIC}, {102, &p.DME}, {103, &p.STD}, {110, &p.IDENT}, {104, &p.Repeat}, {105, &p.RepeatDelay}} {
					var buf [16]uint16
					cnt, _, _ := ovU("GetDlgItemTextW").Call(dlg, field.id, uintptr(unsafe.Pointer(&buf[0])), uintptr(len(buf)))
					v, e := strconv.Atoi(syscall.UTF16ToString(buf[:]))
					if cnt == 0 || e != nil {
						dialogMessage(dlg, "RadioPad Settings", "Enter a whole number in each field.", 0x30)
						return 1
					}
					*field.dst = v
				}
				idx, _, _ := ovU("SendMessageW").Call(unitSelector(dlg), 0x147, 0, 0) // CB_GETCURSEL
				switch idx {
				case 0:
					p.StartPressureUnit = "hPa"
				case 1:
					p.StartPressureUnit = "inHg"
				default:
					dialogMessage(dlg, "RadioPad Settings", "Choose a starting pressure unit.", 0x30)
					return 1
				}
				p.Opacity = preview.current
				if e := applyPreferences(n, p, preview.set); e != nil {
					setSlider(dlg, preview.current)
					dialogMessage(dlg, "RadioPad Settings", e.Error(), 0x10)
					return 1
				}
				committed = true
				ovU("EndDialog").Call(dlg, 1)
				return 1
			}
		case 0x10:
			ovU("EndDialog").Call(dlg, 2)
			return 1
		}
		return 0
	}
	defer func() { settingsDispatch = nil }()
	tpl := settingsDialogTemplate()
	result, _, e := ovU("DialogBoxIndirectParamW").Call(inst, uintptr(unsafe.Pointer(&tpl[0])), owner, settingsDialogProc, 0)
	runtime.KeepAlive(tpl)
	if result == ^uintptr(0) {
		dialogMessage(owner, "RadioPad Settings", fmt.Sprintf("Could not open Settings: %v", e), 0x10)
	}
}

func changeSummary(p preferences) string {
	return fmt.Sprintf("MIC selection: %d ms\nDME HOLD toggle: %d ms\nXPDR IDENT trigger: %d ms\nSTD BARO toggle: %d ms\nAuto-repeat: %d rows/sec\nRepeat start delay: %d ms\nStart with pressure unit: %s\nOverlay opacity: %d%%", p.MIC, p.DME, p.IDENT, p.STD, p.Repeat, p.RepeatDelay, p.StartPressureUnit, p.Opacity)
}
func settingsFileAction(owner uintptr, n *nativeCapture, export bool, apply func(int) error) {
	path, e := chooseSettingsFile(owner, export)
	var message string
	if e == nil {
		message, e = transferPreferences(n, path, export, func(p preferences) bool {
			return dialogMessage(owner, "Import RadioPad settings", "Apply these settings?\n\n"+changeSummary(p), 0x24|0x100) == 6
		}, apply)
	}
	if e != nil {
		dialogMessage(owner, "RadioPad Settings", e.Error(), 0x10)
	} else if message != "" {
		dialogMessage(owner, "RadioPad", message, 0x40)
	}
}
func showAbout(owner uintptr) {
	dialogMessage(owner, "About "+productName, strings.Join([]string{
		productName + " v" + appVersion + " (Windows x64)",
		"For flight simulation only.",
		"",
		"Design & Research: Albert",
		"Development & Research: Djinni",
		"Design & Testing: StefBee33",
		"",
		"Copyright 2026/2027 by StefBee33",
		"Alpha build. Free software under GNU GPLv3 or later.",
		"Without warranty. See LICENSE and LICENSE-NOTICE.md.",
	}, "\n"), 0x40)
}
