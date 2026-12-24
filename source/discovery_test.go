// SPDX-FileCopyrightText: 2026/2027 StefBee33
// SPDX-License-Identifier: GPL-3.0-or-later
// See LICENSE and LICENSE-NOTICE.md; for the SimConnect additional permission see SIMCONNECT-EXCEPTION.txt.

package main

import (
	"fmt"
	"net"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

func TestDiscoverySelectionAndDisconnect(t *testing.T) {
	ms := choice{ID: "msfs", Name: msLabel, Available: true, pid: 1}
	xp := choice{ID: "xp", Name: xpLabel, Available: true, pid: 2, apiRoot: "local"}
	options := []choice{ms, xp}
	a, b := &mock{}, &mock{}
	opens := 0
	c := controller{d: &detection{
		scan: func() ([]choice, error) { return options, nil },
		open: func(o choice) (adapter, error) {
			opens++
			if o.ID == "msfs" {
				return a, nil
			}
			return b, nil
		},
	}}
	refresh := func() { c.d.nextScan = time.Time{}; c.refresh() }
	cmd := func(name, target string) {
		c.perform(action{Cmd: name, Target: target, Epoch: c.s.Epoch, Radio: c.s.Radio, Row: 0, Freq: 123450})
	}
	refresh()
	if c.s.SimID != "" || c.s.Ready || opens != 0 {
		t.Fatal("both should require a choice", c.s, opens)
	}
	cmd("choose", "msfs")
	if c.s.Ready || c.s.Armed || opens != 0 {
		t.Fatal("choice alone must not open or arm", c.s, opens)
	}
	refresh()
	if !c.s.Ready || c.s.Armed || opens != 1 {
		t.Fatal(c.s, opens)
	}
	cmd("arm", "")
	if !c.s.Armed {
		t.Fatal(c.s)
	}
	stale := action{Cmd: "set", Row: 0, Freq: 123450, Epoch: c.s.Epoch, Radio: c.s.Radio}
	options = []choice{xp}
	refresh()
	if c.s.SimID != "" || c.s.Ready || c.s.Armed || opens != 1 {
		t.Fatal("must not switch on loss", c.s, opens)
	}
	c.perform(stale)
	refresh()
	if c.s.SimID != "" || opens != 1 || a.writes != 0 || b.writes != 0 {
		t.Fatal(c.s, opens)
	}
	cmd("choose", "xp")
	refresh()
	c.perform(stale)
	if c.s.SimID != "xp" || c.s.Armed || a.writes != 0 || b.writes != 0 {
		t.Fatal(c.s)
	}
	cmd("arm", "")
	cmd("set", "")
	if b.writes != 1 || a.writes != 0 {
		t.Fatal(a, b)
	}
	xp.pid++
	options = []choice{xp}
	refresh()
	if c.s.SimID != "" || c.s.Armed {
		t.Fatal("changed PID must invalidate old session", c.s)
	}
}
func TestDiscoveryOneCandidateNotReady(t *testing.T) {
	c := controller{d: &detection{
		scan: func() ([]choice, error) { return []choice{{ID: "xp", Name: xpLabel, Available: true}}, nil },
		open: func(choice) (adapter, error) { return nil, fmt.Errorf("no cockpit readback") },
	}}
	if c.refresh() || c.s.SimID != "xp" || c.s.Ready || c.s.Armed || !strings.Contains(c.s.Status, "no cockpit") {
		t.Fatal(c.s)
	}
	c.perform(action{Cmd: "arm", Epoch: c.s.Epoch, Radio: c.s.Radio})
	if c.s.Armed {
		t.Fatal("discovery is not readiness")
	}
	c.handleReadFailure(lostConnection)
	if c.s.SimID != "" || c.s.Armed {
		t.Fatal(c.s)
	}
}
func TestXPDiscoveryRefusesOldAndUnsupportedAPI(t *testing.T) {
	for _, tc := range []struct {
		name, body string
		status     int
		want       bool
	}{
		{"XP12", `{"api":{"versions":["v1","v2","v3"]},"x-plane":{"version":"12.4.4"}}`, 200, true},
		{"XP11", `{"api":{"versions":["v3"]},"x-plane":{"version":"11.55"}}`, 200, false},
		{"missing v3", `{"api":{"versions":["v1"]},"x-plane":{"version":"12.1.1"}}`, 200, false},
		{"disabled", "", 403, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			l, e := net.Listen("tcp4", "127.0.0.1:0")
			if e != nil {
				t.Fatal(e)
			}
			s := httptest.NewUnstartedServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				if r.Method != "GET" || r.URL.Path != "/api/capabilities" {
					t.Error("discovery should only GET capabilities")
				}
				w.WriteHeader(tc.status)
				fmt.Fprint(w, tc.body)
			}))
			s.Listener.Close()
			s.Listener = l
			s.Start()
			defer s.Close()
			got, note := probeXP(l.Addr().(*net.TCPAddr).Port, "")
			if (got != "") != tc.want {
				t.Fatal(got, note)
			}
		})
	}
}
