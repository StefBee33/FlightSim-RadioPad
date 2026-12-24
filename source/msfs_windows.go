// SPDX-FileCopyrightText: 2026/2027 StefBee33
// SPDX-License-Identifier: GPL-3.0-or-later
// See LICENSE and LICENSE-NOTICE.md; for the SimConnect additional permission see SIMCONNECT-EXCEPTION.txt.

package main

import (
	"encoding/binary"
	"fmt"
	"math"
	"os"
	"path/filepath"
	"strings"
	"syscall"
	"time"
	"unsafe"
)

type scAdapter struct {
	spacing833         [2]bool
	baroLatest         baroPanel
	pfdLatest          pfdState
	pfdCall            *syscall.Proc
	pfdRetry           time.Time
	baroMapped         bool
	dmeLatest          dmeSample
	requestState       *syscall.Proc
	d                  *syscall.DLL
	h                  uintptr
	seq                uint32
	latest             audioPanel
	transponder        xpdrPanel
	identLatest        identPanel
	identMapped        bool
	set                *syscall.Proc
	req, next, tx, end *syscall.Proc
}

//go:uintptrescapes
func scCall(p *syscall.Proc, a ...uintptr) error {
	r, _, _ := p.Call(a...)
	if int32(r) < 0 {
		return fmt.Errorf("SimConnect HRESULT 0x%08x", uint32(r))
	}
	return nil
}

var stringsForSDK = map[string]*byte{}

func z(s string) *byte {
	if s == "" {
		return nil
	}
	if p := stringsForSDK[s]; p != nil {
		return p
	}
	p, _ := syscall.BytePtrFromString(s)
	stringsForSDK[s] = p
	return p
}
func strptr(s string) uintptr                    { return uintptr(unsafe.Pointer(z(s))) }
func openMSFS(p string) (adapter, error)         { return openMSFSWithGate(p, false) }
func openMSFSDetected(p string) (adapter, error) { return openMSFSWithGate(p, true) }
func openMSFSWithGate(p string, gate bool) (adapter, error) {
	if p == "" {
		dir := os.Getenv("MSFS2024_SDK")
		if dir == "" {
			dir = `C:\MSFS 2024 SDK`
		}
		p = filepath.Join(dir, "SimConnect SDK", "lib", "SimConnect.dll")
	}
	if len(p) < 4 || !filepath.IsAbs(p) || p[1] != ':' || p[2] != '\\' || !strings.EqualFold(filepath.Base(p), "SimConnect.dll") {
		return nil, fmt.Errorf("%w: use the full local path to the official library", simConnectLoadFailure)
	}
	vol, _ := syscall.UTF16PtrFromString(p[:3])
	k := syscall.NewLazyDLL("kernel32.dll")
	rd, _, _ := k.NewProc("GetDriveTypeW").Call(uintptr(unsafe.Pointer(vol)))
	if rd != 3 {
		return nil, fmt.Errorf("%w: library must be on a local fixed drive", simConnectLoadFailure)
	}
	up, err := syscall.UTF16PtrFromString(p)
	if err != nil {
		return nil, fmt.Errorf("%w (%v)", simConnectLoadFailure, err)
	}
	hd, _, loadErr := k.NewProc("LoadLibraryExW").Call(uintptr(unsafe.Pointer(up)), 0, 0x900)
	if hd == 0 {
		return nil, fmt.Errorf("%w (%v)", simConnectLoadFailure, loadErr)
	}
	d := &syscall.DLL{Name: "SimConnect.dll", Handle: syscall.Handle(hd)}
	a := &scAdapter{d: d}
	ok := false
	defer func() {
		if !ok {
			a.close()
		}
	}()
	methods := map[string]*(*syscall.Proc){"RequestDataOnSimObject": &a.req, "GetNextDispatch": &a.next, "TransmitClientEvent": &a.tx, "Close": &a.end, "SetDataOnSimObject": &a.set}
	for name, dst := range methods {
		*dst, err = d.FindProc("SimConnect_" + name)
		if err != nil {
			return nil, fmt.Errorf("%w (%v)", simConnectLoadFailure, err)
		}
	}
	op, err := d.FindProc("SimConnect_Open")
	if err != nil {
		return nil, fmt.Errorf("%w (%v)", simConnectLoadFailure, err)
	}
	def, err := d.FindProc("SimConnect_AddToDataDefinition")
	if err != nil {
		return nil, fmt.Errorf("%w (%v)", simConnectLoadFailure, err)
	}
	mp, err := d.FindProc("SimConnect_MapClientEventToSimEvent")
	if err != nil {
		return nil, fmt.Errorf("%w (%v)", simConnectLoadFailure, err)
	}
	if err = scCall(op, uintptr(unsafe.Pointer(&a.h)), strptr("RadioPad"), 0, 0, 0, 0xffffffff); err != nil {
		return nil, fmt.Errorf("Local MSFS unavailable: %w", err)
	}
	fields := []string{"TITLE", "COM ACTIVE FREQUENCY:1", "COM STANDBY FREQUENCY:1", "COM ACTIVE FREQUENCY:2", "COM STANDBY FREQUENCY:2", "NAV ACTIVE FREQUENCY:1", "NAV STANDBY FREQUENCY:1", "NAV ACTIVE FREQUENCY:2", "NAV STANDBY FREQUENCY:2", "COM RECEIVE:1", "COM RECEIVE:2", "PILOT TRANSMITTER TYPE", "COM TRANSMIT:1", "COM TRANSMIT:2", "TRANSPONDER CODE:1", "TRANSPONDER STATE:1", "NAV HAS DME:1", "NAV DME:1", "NAV HAS DME:2", "NAV DME:2", "NAV IDENT:1", "NAV IDENT:2", "KOHLSMAN SETTING MB:1", "COM SPACING MODE:1", "COM SPACING MODE:2", "TRANSPONDER IDENT:1"}
	for i, key := range fields {
		unit := "Hz"
		t := uintptr(4)
		switch i {
		case 0:
			unit = ""
			t = 9
		case 9, 10, 12, 13, 25:
			unit = "Bool"
		case 11, 15, 23, 24:
			unit = "Enum"
		case 14:
			unit = "BCO16"
		case 16, 18:
			unit = "Bool"
		case 17, 19:
			unit = "nautical miles"
		case 22:
			unit = "Millibars"
		case 20, 21:
			unit = ""
			t = 6
		}
		if err = scCall(def, a.h, 1, strptr(key), strptr(unit), t, 0, 0xffffffff); err != nil {
			return nil, err
		}
	}
	for i, key := range []string{"COM_STBY_RADIO_SET_HZ", "COM_STBY_RADIO_SWAP", "COM2_STBY_RADIO_SET_HZ", "COM2_RADIO_SWAP", "NAV1_STBY_SET_HZ", "NAV1_RADIO_SWAP", "NAV2_STBY_SET_HZ", "NAV2_RADIO_SWAP", "COM1_RECEIVE_SELECT", "COM2_RECEIVE_SELECT", "PILOT_TRANSMITTER_SET", "XPNDR_SET"} {
		if err = scCall(mp, a.h, uintptr(i+1), strptr(key)); err != nil {
			return nil, err
		}
	}
	if err = scCall(def, a.h, 2, strptr("TRANSPONDER STATE:1"), strptr("Enum"), 4, 0, 0xffffffff); err != nil {
		return nil, err
	}
	a.identMapped = scCall(mp, a.h, 14, strptr("XPNDR_IDENT_ON")) == nil
	// Optional MSFS 2024 BARO capability; COM/NAV/XPDR still work without it.
	if call, e := d.FindProc("SimConnect_CallCommBusEvent"); e == nil {
		if sub, e := d.FindProc("SimConnect_SubscribeToCommBusEvent"); e == nil {
			if e := scCall(sub, a.h, uintptr(pfdSubID), strptr(pfdReply)); e == nil {
				a.pfdCall = call
				a.baroMapped = scCall(mp, a.h, 13, strptr("KOHLSMAN_SET")) == nil
			}
		}
	}
	if gate {
		a.requestState, err = d.FindProc("SimConnect_RequestSystemState")
		if err != nil {
			return nil, fmt.Errorf("%w (%v)", simConnectLoadFailure, err)
		}
	}
	ok = true
	return a, nil
}
func (a *scAdapter) close() {
	if a.h != 0 && a.end != nil {
		_ = scCall(a.end, a.h)
		a.h = 0
	}
	if a.d != nil {
		_ = a.d.Release()
		a.d = nil
	}
}
func (a *scAdapter) read() (panel, error) {
	var p panel
	a.latest = audioPanel{}
	a.dmeLatest = dmeSample{}
	a.transponder = xpdrPanel{}
	a.identLatest = identPanel{}
	a.baroLatest = baroPanel{}
	a.pfdLatest = pfdState{}
	a.spacing833 = [2]bool{}
	a.seq++
	id := a.seq
	if a.requestState != nil {
		if e := scCall(a.requestState, a.h, uintptr(id), strptr("Sim")); e != nil {
			return p, e
		}
		if e := a.requireAircraftControl(id); e != nil {
			return p, e
		}
		a.seq++
		id = a.seq
	}
	if e := scCall(a.req, a.h, uintptr(id), 1, 0, 1, 0, 0, 0, 0); e != nil {
		return p, e
	}
	end := time.Now().Add(1500 * time.Millisecond)
	var addr *byte
	var n uint32
	for time.Now().Before(end) {
		hr, _, _ := a.next.Call(a.h, uintptr(unsafe.Pointer(&addr)), uintptr(unsafe.Pointer(&n)))
		if uint32(hr) == 0x80004005 || uint32(hr) == 1 {
			time.Sleep(10 * time.Millisecond)
			continue
		}
		if int32(hr) < 0 || addr == nil || n < 12 || n > 65536 {
			return p, fmt.Errorf("Invalid SimConnect reply")
		}
		b := unsafe.Slice(addr, int(n))
		w := func(i int) uint32 { return binary.LittleEndian.Uint32(b[i:]) }
		l, kind := w(0), w(8)
		if kind == 3 {
			return p, lostConnection
		}
		if l < 12 || l > n || kind == 1 {
			return p, fmt.Errorf("SimConnect rejected a request or disconnected")
		}
		if kind != 8 || l < 40 || w(12) != id {
			continue
		}
		if l < 544 || w(20) != 1 || w(24) != 0 || w(36) != 26 {
			return p, fmt.Errorf("Invalid SimConnect data definition")
		}
		title, _, ok := strings.Cut(string(b[40:296]), "\x00")
		if !ok || !strings.EqualFold(strings.Trim(strings.TrimSpace(title), "\""), "C172SP G1000 Passengers") {
			return p, fmt.Errorf("Stock C172SP G1000 Passengers not confirmed")
		}
		f := func(i int) float64 { return math.Float64frombits(binary.LittleEndian.Uint64(b[296+8*i:])) }
		a.spacing833 = [2]bool{f(28) == 1, f(29) == 1}
		for i := range p {
			v := f(i) / 1000
			if math.IsNaN(v) || math.IsInf(v, 0) || v < 100000 || v > 140000 {
				return p, fmt.Errorf("Invalid radio readback")
			}
			p[i] = int(math.Round(v))
			if !readable(i/2, p[i]) {
				return p, fmt.Errorf("Invalid radio readback")
			}
		}
		rx1, rx2, tx, t1, t2 := f(8), f(9), f(10), f(11), f(12)
		if (rx1 == 0 || rx1 == 1) && (rx2 == 0 || rx2 == 1) && ((tx == 0 && t1 == 1 && t2 == 0) || (tx == 1 && t1 == 0 && t2 == 1)) {
			a.latest = audioPanel{true, [2]bool{rx1 == 1, rx2 == 1}, int(tx)}
		}
		code, mode := f(13), f(14)
		if code >= 0 && code <= 65535 && math.Trunc(code) == code && mode >= 0 && mode <= 255 && math.Trunc(mode) == mode {
			a.transponder = xpdrSnapshot(int(code), int(mode), true)
			ident := f(30)
			if a.transponder.Valid && (ident == 0 || ident == 1) {
				a.identLatest = identPanel{true, ident == 1, a.identMapped}
			}
		}
		a.dmeLatest = decodeMSFSDME(b[:512], p)
		hPa := math.Float64frombits(binary.LittleEndian.Uint64(b[512:520]))
		if hPa >= 700 && hPa <= 1300 {
			a.pfdLatest = a.readPFD()
			a.baroLatest = msfsBARO(hPa, a.pfdLatest, a.baroMapped)
		}
		return p, nil
	}
	return p, fmt.Errorf("No fresh SimConnect readback (1.5 s timeout)")
}
func (a *scAdapter) com833(row int) bool { return row >= 0 && row < 2 && a.spacing833[row] }

func (a *scAdapter) write(row, v int, swap bool) error {
	i := row*2 + 1
	if swap {
		i++
		v = 0
	}
	return scCall(a.tx, a.h, 0, uintptr(i), uintptr(v*1000), 1, 0x10)
}

func openBrowser(url string) error {
	p, e := syscall.UTF16PtrFromString(url)
	if e != nil {
		return e
	}
	verb, _ := syscall.UTF16PtrFromString("open")
	r, _, _ := syscall.NewLazyDLL("shell32.dll").NewProc("ShellExecuteW").Call(0, uintptr(unsafe.Pointer(verb)), uintptr(unsafe.Pointer(p)), 0, 0, 1)
	if r <= 32 {
		return fmt.Errorf("browser launch failed (%d)", r)
	}
	return nil
}

func (a *scAdapter) audio() audioPanel { return a.latest }
func (a *scAdapter) setAudio(row int, mic, on bool) error {
	if row < 0 || row > 1 {
		return fmt.Errorf("invalid COM row")
	}
	id, v := 9+row, 0
	if on {
		v = 1
	}
	if mic {
		id, v = 11, row
	}
	return scCall(a.tx, a.h, 0, uintptr(id), uintptr(v), 1, 0x10)
}

func (a *scAdapter) xpdr() xpdrPanel   { return a.transponder }
func (a *scAdapter) ident() identPanel { return a.identLatest }
func (a *scAdapter) triggerIdent() error {
	if msg := identNotice(a.transponder, a.identLatest); msg != "" {
		return fmt.Errorf("%s", msg)
	}
	if !a.identMapped {
		return fmt.Errorf("IDENT command unavailable")
	}
	return scCall(a.tx, a.h, 0, 14, 0, 1, 0x10)
}
func (a *scAdapter) setXPDRCode(code string) error {
	n, e := xpdrEncode(code, true)
	if e != nil {
		return e
	}
	return scCall(a.tx, a.h, 0, 12, uintptr(n), 1, 0x10)
}
func (a *scAdapter) setXPDRMode(mode string) error {
	n, e := xpdrModeValue(mode, true)
	if e != nil {
		return e
	}
	val := float64(n)
	return scCall(a.set, a.h, 2, 0, 0, 0, 8, uintptr(unsafe.Pointer(&val)))
}

// SimConnect_RECV_SYSTEM_STATE: 12-byte header, request ID, integer value,
// float and string. "Sim" is 1 when the user is in control of the aircraft.
func (a *scAdapter) requireAircraftControl(id uint32) error {
	until := time.Now().Add(1200 * time.Millisecond)
	var addr *byte
	var n uint32
	for time.Now().Before(until) {
		hr, _, _ := a.next.Call(a.h, uintptr(unsafe.Pointer(&addr)), uintptr(unsafe.Pointer(&n)))
		if uint32(hr) == 0x80004005 || uint32(hr) == 1 {
			time.Sleep(8 * time.Millisecond)
			continue
		}
		if int32(hr) < 0 || addr == nil || n < 12 || n > 65536 {
			return fmt.Errorf("Invalid SimConnect state response")
		}
		b := unsafe.Slice(addr, int(n))
		w := func(i int) uint32 { return binary.LittleEndian.Uint32(b[i:]) }
		l, kind := w(0), w(8)
		if l < 12 || l > n {
			return fmt.Errorf("Invalid SimConnect message")
		}
		if kind == 3 {
			return lostConnection
		}
		if kind == 1 {
			return fmt.Errorf("MSFS rejected the readiness check")
		}
		if kind != 15 || l < 20 || w(12) != id {
			continue
		}
		if w(16) != 1 {
			return fmt.Errorf("MSFS is running; load a flight and take control of the stock C172 G1000")
		}
		return nil
	}
	return fmt.Errorf("No fresh MSFS flight readiness response")
}

func (a *scAdapter) dme() dmeSample { return a.dmeLatest }

func (a *scAdapter) baro() baroPanel { return a.baroLatest }
