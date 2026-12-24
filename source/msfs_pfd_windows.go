// SPDX-FileCopyrightText: 2026/2027 StefBee33
// SPDX-License-Identifier: GPL-3.0-or-later
// See LICENSE and LICENSE-NOTICE.md; for the SimConnect additional permission see SIMCONNECT-EXCEPTION.txt.

package main

import (
	"crypto/rand"
	"encoding/binary"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"time"
	"unsafe"
)

func (a *scAdapter) readPFD() pfdState {
	if a.pfdCall == nil || time.Now().Before(a.pfdRetry) {
		return pfdState{}
	}
	p, err := a.pfdExchange("read", 0, "", 140*time.Millisecond)
	if err != nil {
		a.pfdRetry = time.Now().Add(650 * time.Millisecond)
		return pfdState{}
	}
	return p
}

func (a *scAdapter) pfdExchange(op string, deadline int64, ticket string, wait time.Duration) (pfdState, error) {
	if a.pfdCall == nil {
		return pfdState{}, fmt.Errorf("MSFS PFD bridge unavailable")
	}
	var n [12]byte
	if _, e := rand.Read(n[:]); e != nil {
		return pfdState{}, e
	}
	q := pfdRequest{Op: op, Nonce: hex.EncodeToString(n[:]), Deadline: deadline, Ticket: ticket}
	data, e := json.Marshal(q)
	if e != nil {
		return pfdState{}, e
	}
	data = append(data, 0)
	if e = scCall(a.pfdCall, a.h, strptr(pfdQuery), 1, uintptr(len(data)), uintptr(unsafe.Pointer(&data[0]))); e != nil {
		return pfdState{}, e
	}
	until := time.Now().Add(wait)
	var addr *byte
	var size uint32
	for time.Now().Before(until) {
		hr, _, _ := a.next.Call(a.h, uintptr(unsafe.Pointer(&addr)), uintptr(unsafe.Pointer(&size)))
		if uint32(hr) == 0x80004005 || uint32(hr) == 1 {
			time.Sleep(8 * time.Millisecond)
			continue
		}
		if int32(hr) < 0 || addr == nil || size < 12 || size > 65536 {
			return pfdState{}, fmt.Errorf("invalid MSFS PFD bridge dispatch")
		}
		b := unsafe.Slice(addr, int(size))
		switch binary.LittleEndian.Uint32(b[8:]) {
		case 3:
			return pfdState{}, lostConnection
		case 1:
			return pfdState{}, fmt.Errorf("MSFS rejected the command or readback")
		}
		if p, ok := decodePFDReply(b, q.Nonce); ok {
			return p, nil
		}
	}
	return pfdState{}, fmt.Errorf("no fresh MSFS PFD reply")
}

func (a *scAdapter) writeBARO(target float64) error {
	return a.writeBAROGuarded(target, nil)
}

func (a *scAdapter) writeBAROGuarded(target float64, guard func() error) error {
	if !validBARO(target) || !a.baroLatest.CanWrite || a.baroLatest.STD {
		return fmt.Errorf("numeric pressure unavailable")
	}
	p, e := a.pfdExchange("read", 0, "", 180*time.Millisecond)
	if e != nil {
		return e
	}
	if p.Status != "read" || p.Mode != "numeric" || p.Text != a.pfdLatest.Text || !p.agrees(a.baroLatest.Pressure) {
		return fmt.Errorf("cockpit pressure or mode changed; numeric write not sent")
	}
	if guard != nil {
		if e = guard(); e != nil {
			return e
		}
	}
	a.pfdRetry = time.Time{}
	return scCall(a.tx, a.h, 0, 13, uintptr(msfsBAROParam(target)), 1, 0x10)
}

func (a *scAdapter) toggleSTD() error {
	return a.toggleSTDGuarded(nil)
}

func (a *scAdapter) toggleSTDGuarded(guard func() error) error {
	if !a.baroLatest.CanSTD {
		return fmt.Errorf("STD BARO requires the main PFD menu")
	}
	expires := time.Now().Add(2 * time.Second)
	p, e := a.pfdExchange("prepare", expires.UnixMilli(), "", 450*time.Millisecond)
	if e != nil {
		return e
	}
	if p.Status != "prepared" || !p.Armed || !p.menuReady() || p.Mode != a.pfdLatest.Mode || p.Text != a.pfdLatest.Text ||
		!p.agrees(a.baroLatest.Pressure) || !time.Now().Before(expires) {
		return fmt.Errorf("cockpit pressure, mode or menu changed; toggle not sent")
	}
	if guard != nil {
		if e = guard(); e != nil {
			return e
		}
	}
	after, e := a.pfdExchange("toggle", expires.UnixMilli(), p.Nonce, time.Until(expires)+100*time.Millisecond)
	if e != nil {
		return e
	}
	if !after.StockC172 || after.Status != "toggled" || after.Mode == p.Mode || after.Mode == "unknown" {
		return fmt.Errorf("PFD did not confirm STD BARO toggle (%s)", after.Stage)
	}
	a.pfdRetry = time.Time{}
	return nil
}

func (a *scAdapter) baroReadbackOK(p baroPanel, toggle, wantSTD bool, target float64) bool {
	return msfsBAROMatches(p, a.pfdLatest.Status == "read" && a.pfdLatest.agrees(p.Pressure), toggle, wantSTD, target)
}
