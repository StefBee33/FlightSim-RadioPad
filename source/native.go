// SPDX-FileCopyrightText: 2026/2027 StefBee33
// SPDX-License-Identifier: GPL-3.0-or-later
// See LICENSE and LICENSE-NOTICE.md; for the SimConnect additional permission see SIMCONNECT-EXCEPTION.txt.

package main

import (
	"fmt"
	"strconv"
	"sync"
	"sync/atomic"
	"time"
)

// A low-level hook produces only this fixed vocabulary. No arbitrary keys
// or characters are stored, logged, forwarded, reinjected, or sent to a browser.
type nativeEvent struct {
	key            string
	up             bool
	at             time.Time
	epoch, session uint64
	repeat         uint64 // generated navigation repeat; zero for physical events
}
type nativeGate struct {
	pid     uint32
	epoch   uint64
	until   time.Time
	editing bool
}
type nativeView struct {
	Notice          string `json:"notice"`
	Busy            bool   `json:"busy"`
	Reason          string `json:"reason"`
	Enabled         bool   `json:"enabled"`
	Preview         bool   `json:"preview"`
	Active          bool   `json:"active"`
	NeedsDigit      bool   `json:"needsDigit"`
	Fault           bool   `json:"fault"`
	Tray            bool   `json:"tray"`
	Review          uint64 `json:"review"`
	Requested       bool   `json:"requested"`
	CaptureRevision uint64 `json:"captureRevision"`
	Row             int    `json:"row"`
	Digits          string `json:"digits"`
	Rejected        bool   `json:"rejected"`
	Hold            bool   `json:"hold"`
}
type nativeCapture struct {
	stop                        chan struct{}
	preview                     bool
	tray                        *trayControl
	recovering                  bool // controller mutex, not the input worker
	gate                        atomic.Pointer[nativeGate]
	active                      atomic.Bool
	fault                       atomic.Bool
	numKnown                    atomic.Bool
	numOn                       atomic.Bool
	session                     atomic.Uint64
	repeatToken                 atomic.Uint64
	prefs                       *preferenceStore
	pendingStartUnit            atomic.Uint32 // 0 none, 1 hPa, 2 inHg
	events                      chan nativeEvent
	actions                     chan nativeCommand
	wake                        chan struct{}
	hub                         nativeHub
	overlay                     func(overlayFrame)
	overlayLast                 overlayFrame
	overlayBlocked              atomic.Bool
	settingsPreview             bool // under native.mu; presentation only
	overlayPicks                chan overlayPick
	overlayPending, overlayKeep bool      // under native.mu
	lastRefresh                 time.Time // controller mutex, never acquired by the input worker
	// Lock order: controller, then input mutex, then subscriber hub.
	mu           sync.Mutex
	snapshot     state
	notice       string
	busy         bool
	row          int
	digits       string
	rejected     bool
	pendingMinus time.Time
	basis        action
	sessionSeen  uint64
	basisSet     bool
}

func classifyPad(scan uint32, extended bool) string {
	if extended {
		switch scan {
		case 0x1c:
			return "Enter"
		case 0x35:
			return "/"
		}
		return ""
	}
	switch scan {
	case 0x47:
		return "7"
	case 0x48:
		return "8"
	case 0x49:
		return "9"
	case 0x4a:
		return "-"
	case 0x4b:
		return "4"
	case 0x4c:
		return "5"
	case 0x4d:
		return "6"
	case 0x4e:
		return "+"
	case 0x4f:
		return "1"
	case 0x50:
		return "2"
	case 0x51:
		return "3"
	case 0x52:
		return "0"
	case 0x53:
		return "." // Decimal/comma: consume, but no RadioPad action.
	case 0x37:
		return "*"
	case 0x0e:
		return "Backspace"
	}
	return ""
}
func (n *nativeCapture) cancel() {
	n.digits = ""
	n.rejected = false
	n.pendingMinus = time.Time{}
	n.basisSet = false
}
func nativeRoster(s state) []int {
	rows := []int{0, 1, 2, 3}
	if s.DME.Valid && !s.DME.PairedOnly {
		rows = append(rows, 5)
	}
	rows = append(rows, 4)
	if s.BARO.Valid {
		rows = append(rows, baroRow)
	}
	return rows
}
func nativeBasis(s state, row int) action {
	x := action{Epoch: s.Epoch, Row: row, Radio: s.Radio, Audio: s.Audio, XPDR: s.XPDR, Mode: s.DME.Mode, Resume: s.DME.Resume}
	if row == 4 {
		x.XPDRIdent = s.XPDRIdent
	}
	if row == baroRow {
		x.BARO = s.BARO
		x.BARORightInHg = s.BARORightInHg
	}
	return x
}
func editStillMatches(old, next action) bool {
	if old.Epoch != next.Epoch || old.Row != next.Row {
		return false
	}
	if old.Row == baroRow {
		return baroSame(old.BARO, next.BARO) && old.BARORightInHg == next.BARORightInHg
	}
	if old.Row == 4 {
		return old.XPDR == next.XPDR
	}
	if old.Row < 0 || old.Row >= 4 {
		return false
	}
	j := old.Row * 2
	return old.Radio[j] == next.Radio[j] && old.Radio[j+1] == next.Radio[j+1]
}
func (n *nativeCapture) sync(s state) {
	if session := n.session.Load(); session != n.sessionSeen {
		n.pendingMinus = time.Time{}
		if n.digits == "" {
			n.basisSet = false
		}
		n.sessionSeen = session
	}
	if n.basisSet {
		next := nativeBasis(s, n.row)
		if (n.digits != "" && !editStillMatches(n.basis, next)) || (n.digits == "" && n.basis != next) {
			if n.digits != "" {
				n.notice = "Cockpit setting changed. Entry cleared."
			}
			n.cancel()
		}
	}
	if n.row == 5 && (!s.DME.Valid || s.DME.PairedOnly) || n.row == baroRow && !s.BARO.Valid {
		n.cancel()
		n.row = 0
	}
	// A deliberately paused standalone capture retains the cursor and
	// unfinished numeric entry, just like Num Lock off. A lost connection,
	// invalid basis, changed simulator or hook fault still clears it.
	if !s.Ready || (!s.Armed && n.tray == nil) || n.fault.Load() {
		n.cancel()
		n.row = 0
	}
}
func (n *nativeCapture) threshold(s state) time.Duration {
	ms := s.MICSelectDelayMS
	if n.row == 4 {
		ms = s.XPDRIdentTriggerDelayMS
		if ms == 0 {
			ms = factoryPreferences().IDENT
		}
	}
	if n.row == 5 {
		ms = s.DMEHoldMS
	}
	if n.row == baroRow {
		ms = s.STDBaroToggleDelayMS
		if ms == 0 {
			ms = factoryPreferences().STD
		}
	}
	return time.Duration(ms) * time.Millisecond
}
func (n *nativeCapture) view(s state) nativeView {
	n.sync(s)
	ok := n.captureActive() && s.Ready && s.Armed
	return nativeView{Notice: n.notice, Busy: n.busy, Enabled: true, Preview: n.preview, Active: ok, NeedsDigit: !n.numKnown.Load(), Fault: n.fault.Load(), Row: n.row, Digits: n.digits, Rejected: n.rejected, Hold: ok && !n.pendingMinus.IsZero() && time.Since(n.pendingMinus) >= n.threshold(s)}
}
func (n *nativeCapture) consume(s state, e nativeEvent) (x action, notice string) {
	n.sync(s)
	x = nativeBasis(s, n.row)
	k := e.key
	send := func(cmd string) (action, string) { x.Cmd = cmd; n.cancel(); return x, "" }
	if e.up {
		if k != "-" || n.pendingMinus.IsZero() {
			if k == "-" && n.row == baroRow && !s.BARO.CanSTD {
				return action{}, s.BARO.stdNotice()
			}
			return action{}, ""
		}
		long := e.at.Sub(n.pendingMinus) >= n.threshold(s)
		n.pendingMinus = time.Time{}
		n.basisSet = n.digits != ""
		if n.row == baroRow {
			if !e.at.IsZero() && long && s.BARO.CanSTD {
				return send("baro-std")
			}
			return action{}, ""
		}
		if n.row == 4 {
			if !e.at.IsZero() && long && n.digits == "" {
				if msg := identNotice(s.XPDR, s.XPDRIdent); msg != "" {
					return action{}, msg
				}
				return send("xpdr-ident")
			}
			return action{}, ""
		}
		if e.at.IsZero() || (n.row != 0 && n.row != 1 && n.row != 5) {
			return action{}, ""
		}
		if n.row == 5 {
			if long && s.DME.Mode == 2 {
				return send("dme-release")
			}
			return send("dme-hold")
		}
		if long {
			return send("mic")
		}
		return send("rx")
	}
	if k == "." {
		return action{}, ""
	}
	if k != "-" && !n.pendingMinus.IsZero() {
		n.pendingMinus = time.Time{}
		if n.digits == "" {
			n.basisSet = false
		}
	}
	if k == "/" || k == "*" {
		n.cancel()
		rows := nativeRoster(s)
		delta := 1
		if k == "/" {
			delta = -1
		}
		for i, v := range rows {
			if n.row == v {
				n.row = rows[(i+delta+len(rows))%len(rows)]
				break
			}
		}
		return action{}, ""
	}
	if k == "Backspace" {
		if j := len(n.digits); j > 0 {
			n.digits = n.digits[:j-1]
			n.rejected = false
			if n.row == 4 {
				n.rejected = !xpdrDigits(n.digits)
			}
		}
		if n.digits == "" {
			n.cancel()
		}
		return action{}, ""
	}
	if n.row == 5 {
		if k == "+" {
			return send("dme-next")
		}
		if k == "-" {
			n.pendingMinus = e.at
			n.basis = x
			n.basisSet = true
		}
		return action{}, ""
	}
	if n.row == baroRow {
		if k == "+" && (n.digits == "" || n.rejected) {
			return send("baro-units")
		}
		if k == "-" {
			if s.BARO.CanSTD {
				n.pendingMinus = e.at
				n.basis = x
				n.basisSet = true
			} else {
				return action{}, s.BARO.stdNotice()
			}
			return action{}, ""
		}
		if !s.BARO.CanWrite {
			return action{}, s.BARO.writeNotice()
		}
		if len(k) == 1 && k[0] >= '0' && k[0] <= '9' {
			if n.rejected {
				n.digits = ""
			}
			if len(n.digits) < 4 {
				n.digits += k
			}
			n.basis = x
			n.basisSet = true
			n.rejected = false
			return action{}, ""
		}
		if n.digits != "" && (k == "Enter" || k == "+") {
			if _, ok := baroEntry(n.digits, s.BARORightInHg); !ok {
				n.rejected = true
				return action{}, "Pressure out of range. Type again, BACKSPACE to edit, / up or * down to discard and move."
			}
			if s.BARO.STD {
				return action{}, "Long-press minus to disengage STD BARO, then enter pressure."
			}
			x.Code = n.digits
			if k == "+" {
				return send("baro-transfer")
			}
			return send("baro-set")
		}
		return action{}, ""
	}
	if n.row == 4 && !s.XPDR.Valid {
		return action{}, "Transponder data unavailable. Nothing sent."
	}
	if len(k) == 1 && k[0] >= '0' && k[0] <= '9' {
		if n.rejected {
			n.digits = ""
		}
		limit := 6
		if n.row >= 2 {
			limit = 5
		}
		if n.row == 4 {
			limit = 4
		}
		if len(n.digits) < limit {
			n.digits += k
		}
		n.basis = x
		n.basisSet = true
		n.rejected = n.row == 4 && !xpdrDigits(n.digits)
		if n.rejected {
			return action{}, invalidSquawkEntry
		}
		return action{}, ""
	}
	if n.digits != "" {
		if k != "Enter" && (k != "+" || n.row == 4) {
			return action{}, ""
		}
		if n.row == 4 {
			if !xpdrDigits(n.digits) {
				return action{}, invalidSquawkEntry
			}
			x.Code = (n.digits + "0000")[:4]
			return send("xpdr-set")
		}
		limit, mult := 6, 1
		if n.row >= 2 {
			limit, mult = 5, 10
		}
		v, _ := strconv.Atoi((n.digits + "000000")[:limit])
		v *= mult
		if len(n.digits) < 3 || !readable(n.row, v) {
			n.rejected = true
			if n.row < 2 {
				return action{}, invalidCOMEntry
			}
			return action{}, invalidNAVEntry
		}
		x.Freq = v
		if k == "+" {
			return send("transfer")
		}
		return send("set")
	}
	if k == "+" {
		if n.row == 4 {
			return send("xpdr-mode")
		}
		return send("swap")
	}
	if k == "-" && n.row == 4 {
		if msg := identNotice(s.XPDR, s.XPDRIdent); msg != "" {
			return action{}, msg
		}
		if n.pendingMinus.IsZero() {
			n.pendingMinus = e.at
			n.basis = x
			n.basisSet = true
		}
		return action{}, ""
	}
	if k == "-" && n.row < 2 {
		if !s.Audio.Valid {
			return action{}, "Audio state unavailable. Nothing sent."
		}
		n.pendingMinus = e.at
		n.basis = x
		n.basisSet = true
	}
	return action{}, ""
}
func xpdrDigits(d string) bool {
	for _, k := range d {
		if k < '0' || k > '7' {
			return false
		}
	}
	return true
}

// Foreground intentionally does not participate. Arm, a verified local
// simulator, a fresh read and Num Lock are the capture boundaries.
func keypadCaptureActive(g *nativeGate, now time.Time, numKnown, numOn, fault bool) bool {
	return !fault && numKnown && numOn && g != nil && g.pid != 0 && now.Before(g.until)
}
func (n *nativeCapture) captureActive() bool {
	return keypadCaptureActive(n.gate.Load(), time.Now(), n.numKnown.Load(), n.numOn.Load(), n.blocked())
}
func (n *nativeCapture) nativeReason(s state) string {
	switch {
	case n.fault.Load():
		return "Keypad capture stopped. Restart RadioPad."
	case n.tray != nil && !n.tray.requested.Load() && s.Ready:
		return "Read-only. Keypad capture paused. Click Resume or use tray."
	case n.tray != nil && n.tray.menu.Load():
		return "Keypad capture suspended while the tray menu or dialog is open."
	case !s.Ready:
		return "Waiting for simulator data."
	case !s.Armed:
		if n.tray != nil {
			if n.tray.requested.Load() {
				return "Waiting for verified simulator data."
			}
			return "Read-only. Keypad capture paused. Click Resume or use tray."
		}
		return "Disarmed."
	case n.gate.Load() == nil:
		return "Selected simulator process not identified."
	case !n.numKnown.Load():
		return "Num Lock state unavailable. Keypad capture off."
	case !n.numOn.Load():
		return "Num Lock is off."
	case n.overlayBlocked.Load():
		return "Keypad capture paused while selecting a simulator."
	case !n.captureActive():
		return "Waiting for current simulator data."
	default:
		return "Num Lock on: RadioPad, off: Windows."
	}
}
func (n *nativeCapture) fastView() nativeView {
	v := n.view(n.snapshot)
	if g := n.gate.Load(); g != nil && g.editing != (n.digits != "") {
		next := *g
		next.editing = n.digits != ""
		n.gate.CompareAndSwap(g, &next)
	}
	// Hide paused edits from the view, but retain them in the editor.
	if !v.Active {
		v.Digits = ""
		v.Rejected = false
	}
	v.Reason = n.nativeReason(n.snapshot)
	if n.tray != nil {
		v.Tray = true
		v.Requested = n.tray.requested.Load()
		v.CaptureRevision = n.tray.revision.Load()
		v.Review = n.tray.reviewPhase()
	}
	n.hub.set(v)
	if n.overlay != nil {
		f := makeOverlaySelection(n.snapshot, v, n.numOn.Load(), n.overlayBlocked.Load(), n.overlayKeep || n.tray != nil, n.overlayPending)
		if n.settingsPreview {
			f = makeSettingsPreview(n.snapshot, v)
		}
		if f != n.overlayLast {
			n.overlayLast = f
			n.overlay(f)
		}
	}
	return v
}
func (c *controller) publishNative() {
	n := c.native
	if n == nil {
		return
	}
	n.mu.Lock()
	defer n.mu.Unlock()
	if n.snapshot.SimID != c.s.SimID {
		n.cancel()
		n.row = 0
	}
	if n.snapshot.Epoch != c.s.Epoch && !n.overlayPending {
		n.blockForOverlay(false)
	}
	if c.s.Armed {
		n.overlayKeep = false
	} else if n.snapshot.Armed && !c.s.Ready && c.s.SimID != "" {
		// Keep the panel through reconnection, including the read-only
		// period when fresh data returns but the user has not armed again.
		n.overlayKeep = true
	}
	if n.prefs != nil {
		n.prefs.get().applyTiming(&c.s)
		n.applyPendingStartPressureUnit(&c.s)
	}
	n.snapshot = c.s
	if n.fault.Load() || n.tray != nil && (!n.tray.requested.Load() || n.tray.applied.Load() != n.tray.revision.Load()) || !c.s.Armed || !c.s.Ready || c.d == nil || c.d.selected.pid == 0 {
		n.gate.Store(nil)
	} else {
		n.gate.Store(&nativeGate{pid: c.d.selected.pid, epoch: c.s.Epoch, until: n.lastRefresh.Add(2500 * time.Millisecond), editing: n.digits != ""})
	}
	c.s.Native = n.fastView()
}
func (c *controller) nativeOK(epoch, session uint64) bool {
	n := c.native
	if n == nil || n.session.Load() != session {
		return false
	}
	g := n.gate.Load()
	return keypadCaptureActive(g, time.Now(), n.numKnown.Load(), n.numOn.Load(), n.blocked()) && g.epoch == epoch
}

type nativeCommand struct {
	x       action
	session uint64
	at      time.Time
}

func (n *nativeCapture) signal() {
	select {
	case n.wake <- struct{}{}:
	default:
	}
}

// The hold timer and cursor/editor use cached cockpit state and do not wait
// on the simulator mutex, the adapter, or the next browser readback poll.
func (c *controller) nativeEditor() {
	n := c.native
	timer := time.NewTimer(time.Hour)
	defer timer.Stop()
	for {
		select {
		case <-n.stop:
			return
		case e := <-n.events:
			n.mu.Lock()
			if (e.repeat == 0 || e.repeat == n.repeatToken.Load()) && time.Since(e.at) < time.Second && c.nativeOK(e.epoch, e.session) && n.snapshot.Armed && n.snapshot.Epoch == e.epoch && !n.busy {
				x, notice := n.consume(n.snapshot, e)
				n.notice = notice
				if x.Cmd != "" {
					if n.preview && x.Cmd != "baro-units" {
						n.notice = fmt.Sprintf("Preview only: %s %s. Nothing sent.", []string{"COM1", "COM2", "NAV1", "NAV2", "XPDR", "DME", "BARO"}[x.Row], x.Cmd)
					} else {
						n.busy = true
						n.actions <- nativeCommand{x, e.session, e.at}
					}
				}
			}
			n.mu.Unlock()
		case <-n.wake:
		case <-timer.C:
		}
		n.mu.Lock()
		v := n.fastView()
		var next time.Duration
		if !n.pendingMinus.IsZero() && v.Active && !v.Hold {
			next = time.Until(n.pendingMinus.Add(n.threshold(n.snapshot)))
		} else {
			next = 125 * time.Millisecond // catches a stale gate; does not read simulator.
		}
		n.mu.Unlock()
		if next < time.Millisecond {
			next = time.Millisecond
		}
		timer.Reset(next)
	}
}
func (c *controller) nativeLoop() {
	n := c.native
	go c.nativeEditor()
	tick := time.NewTicker(400 * time.Millisecond)
	defer tick.Stop()
	var nextIdleScan time.Time
	for {
		select {
		case <-n.stop:
			return
		case e := <-n.actions:
			c.mu.Lock()
			if time.Since(e.at) < time.Second && c.nativeOK(e.x.Epoch, e.session) && c.s.Armed && c.s.Epoch == e.x.Epoch {
				c.nativeGuard = func() bool { return c.nativeOK(e.x.Epoch, e.session) }
				c.perform(e.x)
				c.nativeGuard = nil
			} else {
				c.s.Status = "Keypad capture ended or cockpit changed. Nothing sent."
			}
			n.mu.Lock()
			n.busy = false
			n.mu.Unlock()
			c.publishNative()
			c.mu.Unlock()
		case p := <-n.overlayPicks:
			c.mu.Lock()
			old := c.s.SimID
			c.applyOverlayPick(p)
			n.mu.Lock()
			n.overlayPending = false
			if c.s.SimID != "" && c.s.SimID != old {
				n.overlayKeep = true
				n.blockForOverlay(false)
			} else if c.s.Epoch != p.epoch {
				n.blockForOverlay(false)
			}
			n.mu.Unlock()
			c.publishNative()
			c.mu.Unlock()
		case <-tick.C:
			c.mu.Lock()
			if n.tray != nil {
				rev := n.tray.revision.Load()
				fresh := false
				if n.tray.requested.Load() && (!c.s.Armed || n.tray.applied.Load() != rev) {
					if time.Now().After(nextIdleScan) {
						nextIdleScan = time.Now().Add(time.Second)
						c.scanChoices(true)
						fresh = c.refresh()
					}
				} else if time.Since(n.lastRefresh) > 600*time.Millisecond && (c.s.Armed || time.Now().After(nextIdleScan)) {
					nextIdleScan = time.Now().Add(time.Second)
					fresh = c.refresh()
				}
				c.applyTrayCapture(fresh, rev)
			} else if c.s.Armed && time.Since(n.lastRefresh) > 600*time.Millisecond {
				c.refresh()
			} else if !c.s.Armed && n.overlay != nil && time.Now().After(nextIdleScan) {
				nextIdleScan = time.Now().Add(time.Second)
				if time.Since(n.lastRefresh) > 800*time.Millisecond {
					c.refresh()
				}
			}
			c.publishNative()
			c.mu.Unlock()
		}
	}
}
func (c *controller) allowNativeWrite() error {
	if c.nativeGuard != nil && !c.nativeGuard() {
		return fmt.Errorf("keypad capture ended before the write")
	}
	return nil
}
