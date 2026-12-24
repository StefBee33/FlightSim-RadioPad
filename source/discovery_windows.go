// SPDX-FileCopyrightText: 2026/2027 StefBee33
// SPDX-License-Identifier: GPL-3.0-or-later
// See LICENSE and LICENSE-NOTICE.md; for the SimConnect additional permission see SIMCONNECT-EXCEPTION.txt.

package main

import (
	"fmt"
	"strings"
	"syscall"
	"unsafe"
)

type processEntry struct {
	Size, Usage, PID        uint32
	Heap                    uintptr
	Module, Threads, Parent uint32
	Priority                int32
	Flags                   uint32
	Exe                     [260]uint16
}

func simProcesses() (processInfo, error) {
	k := syscall.NewLazyDLL("kernel32.dll")
	snap := k.NewProc("CreateToolhelp32Snapshot")
	first := k.NewProc("Process32FirstW")
	next := k.NewProc("Process32NextW")
	h, _, e := snap.Call(2, 0)
	if h == ^uintptr(0) {
		return processInfo{}, fmt.Errorf("could not list local processes: %w", e)
	}
	defer syscall.CloseHandle(syscall.Handle(h))
	var p processInfo
	var row processEntry
	row.Size = uint32(unsafe.Sizeof(row))
	r, _, e := first.Call(h, uintptr(unsafe.Pointer(&row)))
	if r == 0 {
		return p, fmt.Errorf("could not read local processes: %w", e)
	}
	for r != 0 {
		switch strings.ToLower(syscall.UTF16ToString(row.Exe[:])) {
		case "flightsimulator2024.exe":
			p.msAmbiguous = p.msNew != 0
			p.msNew = row.PID
		case "flightsimulator.exe":
			p.msOld = row.PID
		case "x-plane.exe":
			p.xpAmbiguous = p.xp != 0
			p.xp = row.PID
		}
		r, _, e = next.Call(h, uintptr(unsafe.Pointer(&row)))
	}
	if e != syscall.Errno(18) {
		return processInfo{}, fmt.Errorf("could not finish checking local processes: %w", e)
	}
	return p, nil
}
