// SPDX-FileCopyrightText: 2026/2027 StefBee33
// SPDX-License-Identifier: GPL-3.0-or-later
// See LICENSE and LICENSE-NOTICE.md; for the SimConnect additional permission see SIMCONNECT-EXCEPTION.txt.

package main

import (
	"fmt"
	"runtime"
	"syscall"
	"time"
	"unsafe"
)

var (
	nativeUser     = syscall.NewLazyDLL("user32.dll")
	asyncKeyState  = nativeUser.NewProc("GetAsyncKeyState")
	toggleKeyState = nativeUser.NewProc("GetKeyState")
)

func keyDown(v uintptr) bool {
	state, _, _ := asyncKeyState.Call(v)
	return state&0x8000 != 0
}

func nativeModifiers(flags uint32) bool {
	return keyDown(0x10) || keyDown(0x11) || keyDown(0x12) || keyDown(0x5b) || keyDown(0x5c) || flags&0x20 != 0
}

type hookedKey struct {
	vk, scan, flags, tick uint32
	extra                 uintptr
}
type winMessage struct {
	hwnd           uintptr
	msg            uint32
	wparam, lparam uintptr
	tick           uint32
	x, y           int32
	priv           uint32
}
type padStroke struct {
	session, epoch uint64
	key            string
}

func startNative(n *nativeCapture) error {
	ready := make(chan error, 1)
	go func() {
		runtime.LockOSThread()
		defer runtime.UnlockOSThread()
		for _, p := range []*syscall.LazyProc{asyncKeyState, toggleKeyState} {
			if e := p.Find(); e != nil {
				ready <- e
				return
			}
		}
		next := nativeUser.NewProc("CallNextHookEx")
		set := nativeUser.NewProc("SetWindowsHookExW")
		unset := nativeUser.NewProc("UnhookWindowsHookEx")
		get := nativeUser.NewProc("GetMessageW")
		timer := nativeUser.NewProc("SetTimer")
		kill := nativeUser.NewProc("KillTimer")
		mod := syscall.NewLazyDLL("kernel32.dll").NewProc("GetModuleHandleW")
		m, _, _ := mod.Call(0)
		// Seed the toggle bits once on the Windows message thread. Track
		// physical Num Lock edges thereafter; digits only reconcile if
		// Windows reports a different keypad mapping.
		var prime winMessage
		nativeUser.NewProc("PeekMessageW").Call(uintptr(unsafe.Pointer(&prime)), 0, 0, 0, 0)
		initial, _, _ := toggleKeyState.Call(0x90)
		num, numKnown := initial&1 != 0, true
		var numDown bool
		var ok bool
		var repeat navigationRepeat
		stopRepeat := func() {
			if repeat.key != "" {
				n.repeatToken.Add(1)
				repeat.stop()
			}
		}
		starts := map[uint32]padStroke{}
		passed := map[uint32]bool{}
		syncCapture := func(now time.Time) *nativeGate {
			changedKnown := n.numKnown.Swap(numKnown) != numKnown
			changedNum := n.numOn.Swap(numKnown && num) != (numKnown && num)
			g := n.gate.Load()
			on := keypadCaptureActive(g, now, numKnown, num, n.blocked())
			changedCapture := ok != on
			if changedCapture {
				n.session.Add(1)
				ok = on
			}
			n.active.Store(on)
			if changedKnown || changedNum || changedCapture {
				n.signal()
			}
			if !on {
				stopRepeat()
				return nil
			}
			return g
		}
		offer := func(e nativeEvent) bool {
			select {
			case n.events <- e:
				return true
			default:
				n.fault.Store(true)
				n.active.Store(false)
				n.session.Add(1)
				n.signal()
				return false
			}
		}
		callback := syscall.NewCallback(func(code, w, l uintptr) uintptr {
			pass := func() uintptr { r, _, _ := next.Call(0, code, w, l); return r }
			if int32(code) < 0 || l == 0 {
				return pass()
			}
			k := (*hookedKey)(unsafe.Pointer(l))
			if k.flags&0x12 != 0 {
				if k.vk == 0x90 {
					numKnown = false
					n.invalidateReviewGesture()
					numDown = false
					syncCapture(time.Now())
				}
				return pass()
			} // Ignore all synthetic/injected input.
			up := k.flags&0x80 != 0
			if k.vk == 0x90 {
				if !up && !numDown {
					num = !num
					// Acknowledgement is driven solely by new physical Num Lock
					// down edges; neither repeated down nor injected input arrives here.
					if numKnown && !nativeModifiers(k.flags) {
						n.recoveryNumLockEdge(num)
					}
				}
				numDown = !up
				syncCapture(time.Now())
				return pass()
			}
			ext := k.flags&1 != 0
			key := classifyPad(k.scan, ext)
			if key == "" {
				return pass()
			}
			id := k.scan
			if ext {
				id |= 0x100
			}
			now := time.Now()
			g := syncCapture(now)
			if old, exists := starts[id]; exists {
				if up {
					if old.key == repeat.key {
						stopRepeat()
					}
					delete(starts, id)
					if g != nil && old.session == n.session.Load() && old.epoch == g.epoch && old.key == "-" {
						if nativeModifiers(k.flags) {
							n.session.Add(1)
						} else {
							offer(nativeEvent{key: old.key, up: true, at: now, epoch: old.epoch, session: old.session})
						}
					}
				} else if old.key == "Backspace" && g != nil && g.editing && g.epoch == old.epoch && old.session == n.session.Load() {
					offer(nativeEvent{key: old.key, at: now, epoch: g.epoch, session: old.session})
				}
				return 1 // Match a swallowed down, even when Num Lock or Arm changes.
			}
			if up {
				delete(passed, id)
				return pass()
			}
			if passed[id] {
				return pass()
			} // Never steal the up/repeats of a key that began outside capture.
			// VK_NUMPADn is a second check against numpad navigation with Num Lock off.
			digit := len(key) == 1 && key[0] >= '0' && key[0] <= '9'
			if digit && !keyDown(0x10) {
				actual := k.vk == 0x60+uint32(key[0]-'0')
				// Only a physical VK_NUMPAD digit confirms the initial toggle; fail open otherwise.
				if !numKnown || num != actual {
					numKnown = true
					num = actual
					g = syncCapture(now)
				}
			}
			if g == nil || nativeModifiers(k.flags) {
				passed[id] = true
				return pass()
			}
			session := n.session.Load()
			stopRepeat()
			if !offer(nativeEvent{key: key, at: now, epoch: g.epoch, session: session}) {
				passed[id] = true
				return pass()
			}
			starts[id] = padStroke{session, g.epoch, key}
			if n.prefs != nil {
				token := n.repeatToken.Add(1)
				repeat.start(key, now, n.prefs.get(), g.epoch, session, token)
			}
			return 1
		})
		h, _, e := set.Call(13, callback, m, 0)
		if h == 0 {
			ready <- fmt.Errorf("could not start Windows keypad capture: %w", e)
			return
		}
		defer unset.Call(h)
		id, _, e := timer.Call(0, 0, 25, 0)
		if id == 0 {
			ready <- fmt.Errorf("could not start keypad safety timer: %w", e)
			return
		}
		defer kill.Call(0, id)
		syncCapture(time.Now())
		ready <- nil
		var msg winMessage
		for {
			r, _, _ := get.Call(uintptr(unsafe.Pointer(&msg)), 0, 0, 0)
			if int32(r) <= 0 {
				n.fault.Store(true)
				n.active.Store(false)
				return
			}
			now := time.Now()
			g := syncCapture(now)
			had := repeat.key != ""
			if e, due := repeat.due(now, g, n.session.Load(), nativeModifiers(0)); due {
				if !offer(e) {
					stopRepeat()
				}
			} else if had && repeat.key == "" {
				n.repeatToken.Add(1)
			}
		}
	}()
	select {
	case err := <-ready:
		return err
	case <-time.After(2 * time.Second):
		n.fault.Store(true)
		return fmt.Errorf("Windows keypad capture did not start in time")
	}
}
