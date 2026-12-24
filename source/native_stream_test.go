// SPDX-FileCopyrightText: 2026/2027 StefBee33
// SPDX-License-Identifier: GPL-3.0-or-later
// See LICENSE and LICENSE-NOTICE.md; for the SimConnect additional permission see SIMCONNECT-EXCEPTION.txt.

package main

import (
	"bufio"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

func waitNative(t *testing.T, sub <-chan nativeView, f func(nativeView) bool) nativeView {
	t.Helper()
	timer := time.NewTimer(1200 * time.Millisecond)
	defer timer.Stop()
	for {
		select {
		case v, ok := <-sub:
			if !ok {
				t.Fatal("stream dropped")
			}
			if f(v) {
				return v
			}
		case <-timer.C:
			t.Fatal("expected view was not pushed")
		}
	}
}
func leftKey(n *nativeCapture, key string, up bool) {
	g := n.gate.Load()
	n.events <- nativeEvent{key: key, up: up, at: time.Now(), epoch: g.epoch, session: n.session.Load()}
}
func TestNativePushAndPauseDoNotWaitForSimulator(t *testing.T) {
	c := &controller{s: state{Ready: true, Armed: true, Epoch: 1, MICSelectDelayMS: 150, DMEHoldMS: 500, Audio: audioPanel{Valid: true}, DME: dmePanel{Valid: true, Mode: 2, Resume: 0}}, d: &detection{selected: choice{pid: 42}}}
	n := &nativeCapture{events: make(chan nativeEvent, 64), actions: make(chan nativeCommand, 1), wake: make(chan struct{}, 1), stop: make(chan struct{}), preview: true, lastRefresh: time.Now()}
	c.native = n
	n.numKnown.Store(true)
	n.numOn.Store(true)
	c.publishNative()
	sub, _ := n.hub.subscribe()
	// Holds and edits must still render if a simulator request has the lock.
	c.mu.Lock()
	defer c.mu.Unlock()
	go c.nativeEditor()
	defer close(n.stop)
	waitNative(t, sub, func(v nativeView) bool { return v.Active })
	leftKey(n, "*", false)
	waitNative(t, sub, func(v nativeView) bool { return v.Row == 1 })
	leftKey(n, "1", false)
	waitNative(t, sub, func(v nativeView) bool { return v.Digits == "1" })
	n.numOn.Store(false)
	n.session.Add(1)
	n.signal()
	waitNative(t, sub, func(v nativeView) bool { return !v.Active && v.Digits == "" })
	n.numOn.Store(true)
	n.session.Add(1)
	n.signal()
	waitNative(t, sub, func(v nativeView) bool { return v.Active && v.Row == 1 && v.Digits == "1" })
	leftKey(n, "Backspace", false)
	waitNative(t, sub, func(v nativeView) bool { return v.Digits == "" })
	leftKey(n, "-", false)
	waitNative(t, sub, func(v nativeView) bool { return v.Hold })
	// An old release, even from a qualifying hold, may not survive a pause.
	old := n.session.Load()
	n.numOn.Store(false)
	n.session.Add(1)
	n.signal()
	waitNative(t, sub, func(v nativeView) bool { return !v.Active && !v.Hold })
	n.numOn.Store(true)
	n.session.Add(1)
	n.signal()
	n.events <- nativeEvent{key: "-", up: true, at: time.Now(), epoch: 1, session: old}
	waitNative(t, sub, func(v nativeView) bool { return v.Active && !v.Hold && v.Notice == "" })
	leftKey(n, "-", false)
	waitNative(t, sub, func(v nativeView) bool { return v.Hold })
	leftKey(n, "-", true)
	waitNative(t, sub, func(v nativeView) bool { return !v.Hold && strings.Contains(v.Notice, "COM2 mic") })
	// DME: select from COM2, wait for the separately timed LED, then release.
	for _, k := range []string{"*", "*", "*"} {
		leftKey(n, k, false)
	}
	waitNative(t, sub, func(v nativeView) bool { return v.Row == 5 })
	leftKey(n, "-", false)
	waitNative(t, sub, func(v nativeView) bool { return v.Hold })
	leftKey(n, "-", true)
	waitNative(t, sub, func(v nativeView) bool { return !v.Hold && strings.Contains(v.Notice, "DME dme-release") })
}
func TestNativeStreamRequiresSessionKey(t *testing.T) {
	c := &controller{native: &nativeCapture{}}
	c.native.hub.set(nativeView{Enabled: true, Row: 2})
	// Bind the ordinary handler so Host/Origin/key checks are exercised too.
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { handler(c, r.Host, "test").ServeHTTP(w, r) }))
	defer srv.Close()
	res, err := srv.Client().Get(srv.URL + "/native-view")
	if err != nil {
		t.Fatal(err)
	}
	res.Body.Close()
	if res.StatusCode != 403 {
		t.Fatalf("unauthenticated stream status %d", res.StatusCode)
	}
	req, _ := http.NewRequest("GET", srv.URL+"/native-view", nil)
	req.Header.Set("X-RadioPad-Key", "test")
	res, err = srv.Client().Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer res.Body.Close()
	if res.StatusCode != 200 {
		t.Fatal(res.Status)
	}
	d := json.NewDecoder(bufio.NewReader(res.Body))
	var got nativeView
	if d.Decode(&got) != nil || !got.Enabled || got.Row != 2 {
		t.Fatal(got)
	}
	c.native.hub.set(nativeView{Enabled: true, Row: 5, Hold: true})
	if d.Decode(&got) != nil || got.Row != 5 || !got.Hold {
		t.Fatal(got)
	}
}
