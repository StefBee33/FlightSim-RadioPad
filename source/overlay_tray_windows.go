// SPDX-FileCopyrightText: 2026/2027 StefBee33
// SPDX-License-Identifier: GPL-3.0-or-later
// See LICENSE and LICENSE-NOTICE.md; for the SimConnect additional permission see SIMCONNECT-EXCEPTION.txt.

package main

import (
	_ "embed"
	"encoding/binary"
	"fmt"
	"os"
	"path/filepath"
	"syscall"
	"unsafe"
)

const (
	trayCallback = 0x8002
	trayBring    = 101
	trayReset    = 102
	trayCapture  = 103
	trayAuto     = 104
	trayQuit     = 105
	traySettings = 106
	trayImport   = 107
	trayExport   = 108
	trayAbout    = 109
)

//go:embed tray.ico
var trayICO []byte

func embeddedTrayIcon() uintptr {
	if len(trayICO) < 22 {
		return 0
	}
	size := int(binary.LittleEndian.Uint32(trayICO[14:18]))
	offset := int(binary.LittleEndian.Uint32(trayICO[18:22]))
	if offset < 0 || size <= 0 || offset > len(trayICO)-size {
		return 0
	}
	x, _, _ := ovU("GetSystemMetrics").Call(49)
	y, _, _ := ovU("GetSystemMetrics").Call(50)
	h, _, _ := ovU("CreateIconFromResourceEx").Call(uintptr(unsafe.Pointer(&trayICO[offset])), uintptr(size), 1, 0x00030000, x, y, 0)
	return h
}

type notifyIcon struct {
	size               uint32
	owner              uintptr
	id, flags, message uint32
	icon               uintptr
	tip                [128]uint16
	state, stateMask   uint32
	info               [256]uint16
	version            uint32
	infoTitle          [64]uint16
	infoFlags          uint32
	guid               [16]byte
	balloonIcon        uintptr
}

func trayWorkArea(p ovPoint) (overlayRect, bool) {
	at := overlayRect{p.X, p.Y, p.X + 1, p.Y + 1}
	mon, _, _ := ovU("MonitorFromRect").Call(uintptr(unsafe.Pointer(&at)), 2)
	var info ovMonitor
	info.Size = uint32(unsafe.Sizeof(info))
	ok, _, _ := ovU("GetMonitorInfoW").Call(mon, uintptr(unsafe.Pointer(&info)))
	return info.Work, ok != 0
}

// A separate hidden owner handles intentional tray interactions. The visible
// overlay never becomes the keyboard-focus owner when opening the menu.
func startOverlayTray(inst uintptr, n *nativeCapture, apply func(overlayRect, bool), opacity func(int) error, queueFileDialog func(func())) (func(), error) {
	shell := syscall.NewLazyDLL("shell32.dll").NewProc("Shell_NotifyIconW")
	if err := shell.Find(); err != nil {
		return nil, err
	}
	taskbarName, _ := syscall.UTF16PtrFromString("TaskbarCreated")
	taskbar, _, _ := ovU("RegisterWindowMessageW").Call(uintptr(unsafe.Pointer(taskbarName)))
	ico := embeddedTrayIcon()
	if exe, err := os.Executable(); ico == 0 && err == nil {
		if path, err := syscall.UTF16PtrFromString(filepath.Join(filepath.Dir(exe), "RadioPad-Tray.ico")); err == nil {
			x, _, _ := ovU("GetSystemMetrics").Call(49)                                         // SM_CXSMICON
			y, _, _ := ovU("GetSystemMetrics").Call(50)                                         // SM_CYSMICON
			ico, _, _ = ovU("LoadImageW").Call(0, uintptr(unsafe.Pointer(path)), 1, x, y, 0x10) // IMAGE_ICON | LR_LOADFROMFILE
		}
	}
	owned := ico != 0
	if !owned {
		ico, _, _ = ovU("LoadIconW").Call(0, 32512)
	}
	destroyIcon := func() {
		if owned {
			ovU("DestroyIcon").Call(ico)
		}
	}
	if ico == 0 {
		return nil, fmt.Errorf("could not load the RadioPad tray icon")
	}
	var data notifyIcon
	data.size = uint32(unsafe.Sizeof(data))
	data.id, data.flags, data.message, data.icon = 1, 7, trayCallback, ico // MESSAGE | ICON | TIP
	tip, _ := syscall.UTF16FromString("RadioPad v" + appVersion)
	copy(data.tip[:], tip)
	notify := func(action uintptr) bool {
		ok, _, _ := shell.Call(action, uintptr(unsafe.Pointer(&data)))
		return ok != 0
	}
	def := ovU("DefWindowProcW")
	inMenu := false
	cb := syscall.NewCallback(func(w, m, p, l uintptr) uintptr {
		if taskbar != 0 && m == taskbar && data.owner != 0 {
			notify(0) // re-add if Explorer has restarted
			return 0
		}
		if m == trayCallback {
			if p != 1 || inMenu || (l != 0x0202 && l != 0x0205 && l != 0x007b && l != 0x0400 && l != 0x0401) {
				return 0
			}
			menu, _, _ := ovU("CreatePopupMenu").Call()
			if menu == 0 {
				return 0
			}
			defer ovU("DestroyMenu").Call(menu)
			var pt ovPoint
			if ok, _, _ := ovU("GetCursorPos").Call(uintptr(unsafe.Pointer(&pt))); ok == 0 {
				return 0
			}
			work, haveWork := trayWorkArea(pt)
			var geometryFlags uintptr
			if !haveWork {
				geometryFlags = 1
			}
			type item struct {
				id    uintptr
				label string
				flags uintptr
			}
			entries := []item{{trayBring, "Bring RadioPad Overlay to this screen", geometryFlags}, {trayReset, "Reset RadioPad Overlay layout", geometryFlags}}
			var menuRequested bool
			var menuRevision uint64
			if n != nil && n.tray != nil {
				menuRequested = n.tray.requested.Load()
				menuRevision = n.tray.revision.Load()
				label, stopped := n.captureMenuLabel(menuRequested)
				var disabled uintptr
				if stopped {
					disabled = 1
				}
				var checked uintptr
				if n.tray.auto.Load() {
					checked = 8
				}
				entries = append([]item{{trayCapture, label, disabled}, {trayAuto, "Start keypad capture automatically", checked}, {0, "", 0x800}}, entries...)
				if n.prefs != nil {
					entries = append([]item{{traySettings, "Settings…", 0}, {trayImport, "Import settings…", 0}, {trayExport, "Export settings…", 0}, {0, "", 0x800}}, entries...)
				}
				entries = append(entries, item{0, "", 0x800}, item{trayAbout, "About RadioPad (v" + appVersion + ")…", 0}, item{trayQuit, "Quit", 0})
			}
			for _, entry := range entries {
				txt, _ := syscall.UTF16PtrFromString(entry.label)
				if a, _, _ := ovU("AppendMenuW").Call(menu, entry.flags, entry.id, uintptr(unsafe.Pointer(txt))); a == 0 {
					return 0
				}
			}
			handOff := false
			if n != nil && n.tray != nil {
				n.tray.menu.Store(true)
				n.session.Add(1)
				n.signal()
				defer func() {
					if !handOff {
						n.tray.menu.Store(false)
						n.session.Add(1)
						n.signal()
					}
				}()
			}
			inMenu = true
			ovU("SetForegroundWindow").Call(w) // required by Windows for tray menu dismissal
			cmd, _, _ := ovU("TrackPopupMenu").Call(menu, 0x182, uintptr(pt.X), uintptr(pt.Y), 0, w, 0)
			ovU("PostMessageW").Call(w, 0, 0, 0)
			inMenu = false
			if (cmd == trayBring || cmd == trayReset) && haveWork {
				apply(work, cmd == trayReset)
			} else if n != nil && n.tray != nil {
				switch cmd {
				case trayImport, trayExport:
					if n.prefs != nil {
						// Keep the capture gate closed until the queued modal
						// action finishes, including confirmation and persistence.
						handOff = true
						inMenu = true
						n.invalidateReviewGesture()
						n.mu.Lock()
						n.cancel()
						n.mu.Unlock()
						queueFileDialog(func() {
							defer func() {
								n.finishPreferencesDialog()
								n.tray.menu.Store(false)
								n.session.Add(1)
								n.signal()
								inMenu = false
							}()
							settingsFileAction(w, n, cmd == trayExport, opacity)
						})
					}
				case traySettings, trayAbout:
					inMenu = true
					defer func() { inMenu = false }()
					n.invalidateReviewGesture()
					defer n.finishPreferencesDialog()
					n.mu.Lock()
					n.cancel()
					n.mu.Unlock()
					if cmd == trayAbout {
						showAbout(w)
					} else if n.prefs != nil {
						showPreferences(w, inst, n, opacity)
					}
				case trayCapture:
					if !n.fault.Load() {
						if menuRequested {
							n.requestCapture(false)
						} else if n.tray.revision.Load() == menuRevision && !n.tray.requested.Load() {
							n.requestCapture(true)
						}
					}
				case trayAuto:
					if err := n.tray.setAuto(!n.tray.auto.Load()); err != nil {
						standaloneError("Could not save automatic capture setting: " + err.Error())
					}
				case trayQuit:
					n.requestCapture(false)
					ovU("PostQuitMessage").Call(0)
				}
			}
			return 0
		}
		r, _, _ := def.Call(w, m, p, l)
		return r
	})
	cname, _ := syscall.UTF16PtrFromString("RadioPadTrayMenuHost")
	cls := ovClass{Proc: cb, Instance: inst, Name: cname}
	if a, _, e := ovU("RegisterClassW").Call(uintptr(unsafe.Pointer(&cls))); a == 0 {
		destroyIcon()
		return nil, fmt.Errorf("could not register tray menu host: %w", e)
	}
	w, _, e := ovU("CreateWindowExW").Call(0x80, uintptr(unsafe.Pointer(cname)), 0, 0x80000000, 0, 0, 0, 0, 0, 0, inst, 0)
	if w == 0 {
		destroyIcon()
		return nil, fmt.Errorf("could not create tray menu host: %w", e)
	}
	data.owner = w
	if !notify(0) {
		ovU("DestroyWindow").Call(w)
		destroyIcon()
		return nil, fmt.Errorf("could not add RadioPad to the Windows tray")
	}
	return func() { notify(2); ovU("DestroyWindow").Call(w); destroyIcon() }, nil
}
