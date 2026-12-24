// SPDX-FileCopyrightText: 2026/2027 StefBee33
// SPDX-License-Identifier: GPL-3.0-or-later
// See LICENSE and LICENSE-NOTICE.md; for the SimConnect additional permission see SIMCONNECT-EXCEPTION.txt.

package main

import (
	"encoding/json"
	"net/http"
	"sync"
	"time"
)

// Bounded, read-only snapshot stream authenticated by the existing local key.
// No polling or simulator access is done by subscribers.
type nativeHub struct {
	mu     sync.Mutex
	latest nativeView
	subs   map[chan nativeView]struct{}
}

func (h *nativeHub) set(v nativeView) {
	h.mu.Lock()
	defer h.mu.Unlock()
	if v == h.latest {
		return
	}
	h.latest = v
	for sub := range h.subs {
		select {
		case sub <- v:
		default:
			delete(h.subs, sub)
			close(sub)
		}
	}
}
func (h *nativeHub) subscribe() (chan nativeView, bool) {
	h.mu.Lock()
	defer h.mu.Unlock()
	if len(h.subs) >= 6 {
		return nil, false
	}
	if h.subs == nil {
		h.subs = make(map[chan nativeView]struct{})
	}
	sub := make(chan nativeView, 32)
	sub <- h.latest
	h.subs[sub] = struct{}{}
	return sub, true
}
func (h *nativeHub) serve(w http.ResponseWriter, r *http.Request) {
	sub, ok := h.subscribe()
	if !ok {
		http.Error(w, "Too many display connections", 429)
		return
	}
	defer func() { h.mu.Lock(); delete(h.subs, sub); h.mu.Unlock() }()
	w.Header().Set("Content-Type", "application/x-ndjson; charset=utf-8")
	ctrl := http.NewResponseController(w)
	write := func(v any) bool {
		_ = ctrl.SetWriteDeadline(time.Now().Add(2 * time.Second))
		return json.NewEncoder(w).Encode(v) == nil && ctrl.Flush() == nil
	}
	keep := time.NewTicker(4 * time.Second)
	defer keep.Stop()
	for {
		select {
		case v, open := <-sub:
			if !open || !write(v) {
				return
			}
		case <-keep.C:
			if !write(nil) {
				return
			}
		case <-r.Context().Done():
			return
		}
	}
}
