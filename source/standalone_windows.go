// SPDX-FileCopyrightText: 2026/2027 StefBee33
// SPDX-License-Identifier: GPL-3.0-or-later
// See LICENSE and LICENSE-NOTICE.md; for the SimConnect additional permission see SIMCONNECT-EXCEPTION.txt.

package main

import (
	"fmt"
	"syscall"
	"unsafe"
)

func standaloneError(message string) {
	title, _ := syscall.UTF16PtrFromString("RadioPad")
	body, _ := syscall.UTF16PtrFromString(message)
	ovU("MessageBoxW").Call(0, uintptr(unsafe.Pointer(body)), uintptr(unsafe.Pointer(title)), 0x10)
}

type guiLog struct{}

func (guiLog) Write(p []byte) (int, error) { standaloneError(string(p)); return len(p), nil }
func standaloneLock() (func(), error) {
	k := syscall.NewLazyDLL("kernel32.dll")
	name, _ := syscall.UTF16PtrFromString("Local\\RadioPadStandalone")
	h, _, e := k.NewProc("CreateMutexW").Call(0, 0, uintptr(unsafe.Pointer(name)))
	if h == 0 {
		return nil, e
	}
	if e == syscall.ERROR_ALREADY_EXISTS {
		syscall.CloseHandle(syscall.Handle(h))
		return nil, fmt.Errorf("RadioPad is already running. Use its tray icon.")
	}
	return func() { syscall.CloseHandle(syscall.Handle(h)) }, nil
}
