// SPDX-FileCopyrightText: 2026/2027 StefBee33
// SPDX-License-Identifier: GPL-3.0-or-later
// See LICENSE and LICENSE-NOTICE.md; for the SimConnect additional permission see SIMCONNECT-EXCEPTION.txt.

package main

import (
	"fmt"
	"runtime"
	"syscall"
	"unsafe"
)

// Win32 Common Item Dialog (IFileDialog), rather than the older OPENFILENAME
// interface. The tray's modal queue runs this on its locked GUI thread after
// the tray window procedure has returned.
var (
	fileOpenClass = syscall.GUID{Data1: 0xdc1c5a9c, Data2: 0xe88a, Data3: 0x4dde, Data4: [8]byte{0xa5, 0xa1, 0x60, 0xf8, 0x2a, 0x20, 0xae, 0xf7}}
	fileSaveClass = syscall.GUID{Data1: 0xc0b4e2f3, Data2: 0xba21, Data3: 0x4773, Data4: [8]byte{0x8d, 0xba, 0x33, 0x5e, 0xc9, 0x46, 0xeb, 0x8b}}
	fileDialogIID = syscall.GUID{Data1: 0x42f85136, Data2: 0xdb7e, Data3: 0x439c, Data4: [8]byte{0x85, 0xf1, 0xe4, 0x07, 0x5d, 0x13, 0x5f, 0xc8}}
)

type fileDialogVtbl struct {
	QueryInterface, AddRef, Release, Show                                                      uintptr
	SetFileTypes, SetFileTypeIndex, GetFileTypeIndex, Advise, Unadvise                         uintptr
	SetOptions, GetOptions, SetDefaultFolder, SetFolder, GetFolder, GetCurrentSelection        uintptr
	SetFileName, GetFileName, SetTitle, SetOkButtonLabel, SetFileNameLabel                     uintptr
	GetResult, AddPlace, SetDefaultExtension, Close, SetClientGuid, ClearClientData, SetFilter uintptr
}
type fileDialog struct{ vtbl *fileDialogVtbl }
type shellItemVtbl struct{ QueryInterface, AddRef, Release, BindToHandler, GetParent, GetDisplayName uintptr }
type shellItem struct{ vtbl *shellItemVtbl }
type dialogFilter struct{ name, pattern *uint16 }

func hrError(operation string, hr uintptr) error {
	if int32(hr) < 0 {
		return fmt.Errorf("%s failed (0x%08X). Nothing changed.", operation, uint32(hr))
	}
	return nil
}

func chooseSettingsFile(owner uintptr, save bool) (string, error) {
	ole := syscall.NewLazyDLL("ole32.dll")
	hr, _, _ := ole.NewProc("CoInitializeEx").Call(0, 0x6) // STA | DISABLE_OLE1DDE
	if e := hrError("File dialog initialization", hr); e != nil {
		return "", e
	}
	defer ole.NewProc("CoUninitialize").Call()
	var pin runtime.Pinner
	defer pin.Unpin()

	cls := &fileOpenClass
	titleText := "Import RadioPad settings"
	if save {
		cls = &fileSaveClass
		titleText = "Export RadioPad settings"
	}
	var d *fileDialog
	hr, _, _ = ole.NewProc("CoCreateInstance").Call(uintptr(unsafe.Pointer(cls)), 0, 1, uintptr(unsafe.Pointer(&fileDialogIID)), uintptr(unsafe.Pointer(&d)))
	if e := hrError("File dialog creation", hr); e != nil {
		return "", e
	}
	if d == nil || d.vtbl == nil {
		return "", fmt.Errorf("File dialog unavailable. Nothing changed.")
	}
	self := uintptr(unsafe.Pointer(d))
	defer syscall.SyscallN(d.vtbl.Release, self)

	var opts uint32
	hr, _, _ = syscall.SyscallN(d.vtbl.GetOptions, self, uintptr(unsafe.Pointer(&opts)))
	if e := hrError("Reading file dialog options", hr); e != nil {
		return "", e
	}
	opts |= 0x40 | 0x800 | 0x8 | 0x02000000 // FORCEFILESYSTEM | PATHMUSTEXIST | NOCHANGEDIR | DONTADDTORECENT
	if save {
		opts |= 2
	} else {
		opts |= 0x1000
	} // overwrite prompt / existing file
	hr, _, _ = syscall.SyscallN(d.vtbl.SetOptions, self, uintptr(opts))
	if e := hrError("Configuring file dialog", hr); e != nil {
		return "", e
	}

	// Pin the caller-owned buffers throughout the modal call.
	u16 := func(s string) *uint16 { p, _ := syscall.UTF16PtrFromString(s); return p }
	name, pattern := u16("RadioPad settings (*.json)"), u16("*.json")
	all, anyPattern := u16("All files (*.*)"), u16("*.*")
	title, ext, filename := u16(titleText), u16("json"), u16("RadioPad-settings.json")
	filters := [2]dialogFilter{{name, pattern}, {all, anyPattern}}
	for _, p := range []*uint16{name, pattern, all, anyPattern, title, ext, filename} {
		pin.Pin(p)
	}
	pin.Pin(&filters[0])
	hr, _, _ = syscall.SyscallN(d.vtbl.SetFileTypes, self, uintptr(len(filters)), uintptr(unsafe.Pointer(&filters[0])))
	if e := hrError("Setting file types", hr); e != nil {
		return "", e
	}
	hr, _, _ = syscall.SyscallN(d.vtbl.SetFileTypeIndex, self, 1)
	if e := hrError("Selecting file type", hr); e != nil {
		return "", e
	}
	hr, _, _ = syscall.SyscallN(d.vtbl.SetTitle, self, uintptr(unsafe.Pointer(title)))
	if e := hrError("Setting file dialog title", hr); e != nil {
		return "", e
	}
	hr, _, _ = syscall.SyscallN(d.vtbl.SetDefaultExtension, self, uintptr(unsafe.Pointer(ext)))
	if e := hrError("Setting default extension", hr); e != nil {
		return "", e
	}
	if save {
		hr, _, _ = syscall.SyscallN(d.vtbl.SetFileName, self, uintptr(unsafe.Pointer(filename)))
		if e := hrError("Setting default filename", hr); e != nil {
			return "", e
		}
	}
	hr, _, _ = syscall.SyscallN(d.vtbl.Show, self, owner)
	if uint32(hr) == 0x800704c7 {
		return "", nil
	} // ERROR_CANCELLED
	if e := hrError("Opening file dialog", hr); e != nil {
		return "", e
	}
	var item *shellItem
	hr, _, _ = syscall.SyscallN(d.vtbl.GetResult, self, uintptr(unsafe.Pointer(&item)))
	if e := hrError("Getting selected file", hr); e != nil {
		return "", e
	}
	if item == nil || item.vtbl == nil {
		return "", fmt.Errorf("No selected file. Nothing changed.")
	}
	itemSelf := uintptr(unsafe.Pointer(item))
	defer syscall.SyscallN(item.vtbl.Release, itemSelf)
	var path *uint16
	hr, _, _ = syscall.SyscallN(item.vtbl.GetDisplayName, itemSelf, 0x80058000, uintptr(unsafe.Pointer(&path))) // SIGDN_FILESYSPATH
	if e := hrError("Getting selected file path", hr); e != nil {
		return "", e
	}
	if path == nil {
		return "", fmt.Errorf("No selected file path. Nothing changed.")
	}
	defer ole.NewProc("CoTaskMemFree").Call(uintptr(unsafe.Pointer(path)))
	// The Shell owns a null-terminated UTF-16 string. Do not retain it after
	// releasing COM memory; reject implausibly long paths.
	var text []uint16
	for i := 0; i < 32768; i++ {
		ch := *(*uint16)(unsafe.Add(unsafe.Pointer(path), i*2))
		if ch == 0 {
			return syscall.UTF16ToString(text), nil
		}
		text = append(text, ch)
	}
	return "", fmt.Errorf("Selected file path is too long. Nothing changed.")
}
