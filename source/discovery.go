// SPDX-FileCopyrightText: 2026/2027 StefBee33
// SPDX-License-Identifier: GPL-3.0-or-later
// See LICENSE and LICENSE-NOTICE.md; for the SimConnect additional permission see SIMCONNECT-EXCEPTION.txt.

package main

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/url"
	"regexp"
	"time"
)

const msLabel = "MSFS 2024"
const xpLabel = "X-Plane 12"

var lostConnection = errors.New("simulator disconnected")

const simConnectLoadNotice = "Cannot load SimConnect.dll. See manual, section 2.3."

var simConnectLoadFailure = errors.New(simConnectLoadNotice)
var xp12Version = regexp.MustCompile("^12[.][0-9]+([.][0-9]+)?([a-zA-Z0-9 ._-]*)$")

type choice struct {
	ID        string `json:"id"`
	Name      string `json:"name"`
	Available bool   `json:"available"`
	Note      string `json:"note"`
	pid       uint32
	apiRoot   string
}
type detectedOpener func(choice) (adapter, error)
type detection struct {
	scan      func() ([]choice, error)
	open      detectedOpener
	choices   []choice
	selected  choice
	manual    bool
	suspended bool
	nextScan  time.Time
}

func detect(xpPort int) ([]choice, error) {
	// Query only local interfaces. A responding API is evidence of the sim
	// version, not evidence that a flight or a writable aircraft is ready.
	procs, e := simProcesses()
	if e != nil {
		return nil, e
	}
	ms := choice{ID: "msfs", Name: msLabel, Note: "Not running"}
	xp := choice{ID: "xp", Name: xpLabel, Note: "Local API not detected"}
	if procs.msNew != 0 {
		if procs.msOld != 0 || procs.msAmbiguous {
			ms.Note = "Close the other MSFS instance before selecting MSFS 2024"
		} else {
			ms.Available, ms.pid, ms.Note = true, procs.msNew, "Detected"
		}
	} else if procs.msOld != 0 {
		ms.Note = "MSFS 2020 is not supported in this build"
	}
	if procs.xpAmbiguous {
		xp.Note = "Close the other X-Plane instance"
		return []choice{ms, xp}, nil
	}
	if procs.xp != 0 {
		xp.Note = "Running; waiting for its local Web API"
	}
	xp.pid = procs.xp
	xp.apiRoot, xp.Note = probeXP(xpPort, xp.Note)
	xp.Available = xp.apiRoot != ""
	return []choice{ms, xp}, nil
}

type processInfo struct {
	msNew, msOld, xp         uint32
	msAmbiguous, xpAmbiguous bool
}

var discoveryClient = &http.Client{Transport: &http.Transport{Proxy: nil}, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}

func probeXP(port int, note string) (string, string) {
	ctx, cancel := context.WithTimeout(context.Background(), 450*time.Millisecond)
	defer cancel()
	for _, host := range []string{"127.0.0.1", "::1"} {
		address := "http://" + net.JoinHostPort(host, fmt.Sprint(port)) + "/api/"
		req, _ := http.NewRequestWithContext(ctx, "GET", address+"capabilities", nil)
		resp, e := discoveryClient.Do(req)
		if e != nil {
			var u *url.Error
			var n *net.OpError
			if errors.As(e, &u) && errors.As(u.Err, &n) && n.Op == "dial" {
				continue
			}
			break
		}
		if resp.StatusCode == http.StatusForbidden {
			resp.Body.Close()
			return "", "Local Web API denied access; check incoming traffic settings"
		}
		if resp.StatusCode != http.StatusOK {
			resp.Body.Close()
			continue
		}
		var v struct {
			API struct{ Versions []string }
			XP  struct{ Version string } `json:"x-plane"`
		}
		e = json.NewDecoder(io.LimitReader(resp.Body, 8192)).Decode(&v)
		resp.Body.Close()
		if e != nil || !xp12Version.MatchString(v.XP.Version) {
			return "", "Local API did not identify X-Plane 12"
		}
		for _, n := range v.API.Versions {
			if n == "v3" {
				return address + "v3/", "Local API detected"
			}
		}
		return "", "X-Plane 12 detected; local Web API unavailable or incompatible"
	}
	return "", note
}
func (c *controller) clearChoice(message string) {
	if c.native != nil && c.native.tray != nil {
		// Preserve run-local consent, but destroy the old capture gate,
		// target and editor state. A new selection must still be explicit.
		if c.d.selected.ID != "" && c.native.tray.requested.Load() {
			c.native.recovering = true
		}
		if c.native.tray.reviewPhase() == reviewNone {
			c.s.CaptureReview = ""
		}
		c.resetReadback(errors.New(message))
	} else {
		c.lost(errors.New(message))
	}
	c.d.suspended = false
	c.until = time.Time{}
	c.open = nil
	c.d.selected = choice{}
	c.d.manual = true
	c.d.nextScan = time.Time{}
	c.s.Sim, c.s.SimID = "", ""
}
func (c *controller) scanChoices(force bool) {
	d := c.d
	if d == nil || (!force && time.Now().Before(d.nextScan)) {
		return
	}
	opts, e := d.scan()
	d.nextScan = time.Now().Add(time.Second)
	if e != nil {
		if d.selected.ID != "" {
			if c.native != nil && c.native.tray != nil && d.selected.pid != 0 {
				if !d.suspended {
					c.suspendReadback(e)
				}
				d.suspended = true
			} else {
				c.clearChoice("Simulator discovery failed. Select again after it recovers.")
			}
		}
		d.choices = nil
		c.s.Choices = nil
		c.s.Status = "Cannot check for simulators: " + e.Error()
		return
	}
	d.choices = opts
	c.s.Choices = opts
	var unique choice
	count := 0
	for _, o := range opts {
		if o.Available {
			count++
			unique = o
		}
	}
	if d.selected.ID != "" {
		for _, o := range opts {
			if o.ID == d.selected.ID && o.pid == d.selected.pid && o.pid != 0 && c.native != nil && c.native.tray != nil {
				if o.Available && o.apiRoot == d.selected.apiRoot {
					d.suspended = false
					return
				}
				if !o.Available {
					if !d.suspended {
						c.suspendReadback(errors.New("Simulator readback temporarily unavailable."))
					}
					d.suspended = true
					return
				}
			}
			if o.Available && o.ID == d.selected.ID && o.pid == d.selected.pid && o.apiRoot == d.selected.apiRoot {
				d.suspended = false
				return
			}
		}
		c.clearChoice("Simulator disconnected. Entry cleared. Select a simulator.")
		return
	}
	if count == 1 && !d.manual {
		c.selectChoice(unique)
		return
	}
	if count > 1 || d.manual && count > 0 {
		c.s.Status = "Select a simulator. RadioPad will start read-only."
		if c.native != nil && c.native.tray != nil && c.native.tray.requested.Load() {
			c.s.Status = "Select a simulator to resume keypad capture."
		}
	} else {
		c.s.Status = "Waiting for MSFS 2024 or X-Plane 12."
	}
}
func (c *controller) selectChoice(o choice) {
	c.clearChoice("Waiting for stock C172 cockpit data.")
	c.d.selected = o
	c.s.Sim, c.s.SimID = o.Name, o.ID
	c.open = func() (adapter, error) { return c.d.open(o) }
}
func (c *controller) choose(x action) {
	if c.d == nil || x.Epoch != c.s.Epoch {
		return
	}
	if x.Cmd == "deselect" {
		c.clearChoice("Entry cleared. Select a simulator.")
		c.scanChoices(true)
		return
	}
	c.scanChoices(true)
	if x.Epoch != c.s.Epoch || c.d.selected.ID != "" {
		return
	}
	for _, o := range c.d.choices {
		if o.ID == x.Target && o.Available {
			c.selectChoice(o)
			return
		}
	}
	c.s.Status = "That simulator is not available. Nothing was sent."
}
func (c *controller) handleReadFailure(e error) {
	if c.native != nil && c.native.tray != nil {
		c.suspendReadback(e)
		// Recheck the process before any reconnection.
		if c.d != nil {
			c.d.nextScan = time.Time{}
			c.d.suspended = c.d.selected.pid != 0
		}
		return
	}
	var n *net.OpError
	if c.d != nil && (errors.Is(e, lostConnection) || (errors.As(e, &n) && n.Op == "dial")) {
		c.clearChoice("Simulator disconnected. Entry cleared. Select a simulator.")
		return
	}
	c.lost(e)
}
