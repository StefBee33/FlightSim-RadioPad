// SPDX-FileCopyrightText: 2026/2027 StefBee33
// SPDX-License-Identifier: GPL-3.0-or-later
// See LICENSE and LICENSE-NOTICE.md; for the SimConnect additional permission see SIMCONNECT-EXCEPTION.txt.

package main

import (
	"fmt"
	"os"
	"path/filepath"
	"sync/atomic"
	"time"
)

// Capture consent is local to this run. Auto-start only supplies the initial
// consent; readback interruptions suspend capture. An uncertain write
// requires a fresh physical Num Lock off/on acknowledgement.
type trayControl struct {
	requested         atomic.Bool
	revision, applied atomic.Uint64
	auto              atomic.Bool
	menu              atomic.Bool
	review            atomic.Uint64 // generation in high bits, acknowledgement phase in low two bits
	pref              string
}

func newTrayControl(path string, preview bool) *trayControl {
	t := &trayControl{pref: path}
	b, e := os.ReadFile(path)
	enabled := !preview && e == nil && string(b) == "true\n"
	t.auto.Store(enabled)
	t.requested.Store(enabled)
	t.revision.Store(1)
	return t
}
func (t *trayControl) setAuto(enabled bool) error {
	if t.pref == "" {
		return fmt.Errorf("Settings directory unavailable.")
	}
	if e := os.MkdirAll(filepath.Dir(t.pref), 0700); e != nil {
		return e
	}
	f, e := os.CreateTemp(filepath.Dir(t.pref), "capture-*.tmp")
	if e != nil {
		return e
	}
	defer os.Remove(f.Name())
	_, e = fmt.Fprintf(f, "%t\n", enabled)
	closeErr := f.Close()
	if e != nil {
		return e
	}
	if closeErr != nil {
		return closeErr
	}
	if e = os.Rename(f.Name(), t.pref); e != nil {
		return e
	}
	t.auto.Store(enabled)
	return nil
}

const (
	reviewNone uint64 = iota
	reviewNeedOff
	reviewNeedOn
	reviewAcknowledged
)

func (t *trayControl) reviewPhase() uint64 { return t.review.Load() & 3 }

// Only a new uncertain write starts a new acknowledgement generation.
// A pre-existing OFF state, old key release, or synthetic event does not
// satisfy this latch. No simulator command is ever queued by these methods.
func (n *nativeCapture) latchReview() {
	t := n.tray
	if t == nil {
		return
	}
	for {
		old := t.review.Load()
		if t.review.CompareAndSwap(old, ((old>>2)+1)<<2|reviewNeedOff) {
			break
		}
	}
	n.gate.Store(nil)
	n.session.Add(1)
	n.signal()
}
func (n *nativeCapture) recoveryNumLockEdge(on bool) {
	t := n.tray
	if t == nil || !t.requested.Load() || n.fault.Load() || t.menu.Load() {
		return
	}
	old := t.review.Load()
	switch {
	case old&3 == reviewNeedOff && !on:
		if t.review.CompareAndSwap(old, old&^3|reviewNeedOn) {
			n.signal()
		}
	case old&3 == reviewNeedOn && on:
		// Invalidate any read started before this physical acknowledgement.
		t.revision.Add(1)
		if t.review.CompareAndSwap(old, old&^3|reviewAcknowledged) {
			n.session.Add(1)
			n.signal()
		}
	}
}

// If another program injects Num Lock, do not treat an interrupted
// acknowledgement sequence as deliberate physical consent.
func (n *nativeCapture) invalidateReviewGesture() {
	t := n.tray
	if t == nil {
		return
	}
	old := t.review.Load()
	if old&3 == reviewNeedOn || old&3 == reviewAcknowledged {
		t.revision.Add(1)
		t.review.CompareAndSwap(old, old&^3|reviewNeedOff)
		n.session.Add(1)
		n.signal()
	}
}
func (n *nativeCapture) requestCapture(on bool) {
	if n.tray == nil {
		return
	}
	t := n.tray
	t.revision.Add(1)
	t.requested.Store(on)
	// Manual intent changes do not acknowledge an uncertain write. A
	// physical cycle started before a manual Pause/Resume is invalidated.
	for {
		old := t.review.Load()
		if old&3 == reviewNone || old&3 == reviewNeedOff || t.review.CompareAndSwap(old, old&^3|reviewNeedOff) {
			break
		}
	}
	n.session.Add(1)
	n.signal()
}
func (n *nativeCapture) blocked() bool {
	return n.fault.Load() || n.overlayBlocked.Load() || n.tray != nil &&
		(!n.tray.requested.Load() || n.tray.revision.Load() != n.tray.applied.Load() || n.tray.menu.Load() || n.tray.reviewPhase() != reviewNone)
}

// Tray wording separates deliberate consent from temporary suspension.
// Num Lock OFF is an ordinary handover, not a suspension of consent.
func (n *nativeCapture) captureMenuLabel(requested bool) (string, bool) {
	if n.fault.Load() {
		return "Keypad capture stopped (restart RadioPad)", true
	}
	if !requested {
		return "Resume keypad capture", false
	}
	g := n.gate.Load()
	if n.blocked() || g == nil || !time.Now().Before(g.until) {
		return "Pause keypad capture (currently suspended)", false
	}
	return "Pause keypad capture", false
}

// Called under controller lock, after a fresh simulator read. Never writes to
// the simulator or relies on old radio frequencies or browser focus.
func (c *controller) applyTrayCapture(fresh bool, revision uint64) {
	n := c.native
	if n == nil || n.tray == nil {
		return
	}
	t := n.tray
	if revision != t.revision.Load() {
		return
	}
	if !t.requested.Load() || n.fault.Load() {
		n.recovering = false
		// Manual pause is not a new cockpit session. The changed revision
		// and session already invalidate queued commands; retain the editor's
		// basis so its unfinished entry can survive with valid readback.
		c.s.Armed = false
		t.applied.Store(revision)
		return
	}
	review := t.review.Load()
	if review&3 == reviewNeedOff || review&3 == reviewNeedOn {
		return
	}
	if c.s.Armed && t.applied.Load() == revision && review&3 == reviewNone {
		return
	}
	if !fresh || !c.s.Ready || c.d == nil || c.d.selected.pid == 0 || c.d.suspended || c.s.SimID == "" ||
		time.Since(n.lastRefresh) > 2500*time.Millisecond {
		return
	}
	// Revision is checked again after I/O: a pause cannot revive a prior request.
	if revision != t.revision.Load() || !t.requested.Load() {
		return
	}
	if review&3 == reviewAcknowledged && !t.review.CompareAndSwap(review, review&^3) {
		return
	}
	c.s.Armed = true
	// The fresh read, unchanged cockpit epoch and capture revision verify
	// the same session. Pending actions from before Pause are invalidated
	// by the input session, independently of the cockpit epoch.
	c.s.CaptureReview = ""
	if n.recovering || review&3 == reviewAcknowledged {
		c.s.Status = "Keypad capture resumed."
	} else {
		c.s.Status = "Keypad capture enabled. Num Lock on: RadioPad, off: Windows."
	}
	n.recovering = false
	n.mu.Lock()
	// Here and on each subsequent view, validate the retained entry against
	// the current readback. A changed cockpit epoch or basis clears it.
	n.sync(c.s)
	if n.digits == "" && n.notice != "Cockpit setting changed. Entry cleared." {
		n.notice = ""
	}
	n.mu.Unlock()
	t.applied.Store(revision)
}
