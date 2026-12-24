// SPDX-FileCopyrightText: 2026/2027 StefBee33
// SPDX-License-Identifier: GPL-3.0-or-later
// See LICENSE and LICENSE-NOTICE.md; for the SimConnect additional permission see SIMCONNECT-EXCEPTION.txt.

//go:build !windows || radiopaddev

package main

import "flag"

// Developer/test build only. A normal Windows build does not compile this
// parser, so the local browser and simulator/SDK test switches are inaccessible.
func launchConfiguration() (launchOptions, bool) {
	o := defaultLaunchOptions()
	flag.StringVar(&o.sim, "sim", o.sim, "auto, msfs or xp")
	flag.IntVar(&o.xpPort, "xp-port", o.xpPort, "X-Plane local Web API port")
	flag.StringVar(&o.dll, "dll", "", "absolute SDK SimConnect.dll path")
	flag.BoolVar(&o.capture, "native", false, "developer keypad capture")
	flag.BoolVar(&o.preview, "native-preview", false, "test keypad capture without writing to the simulator")
	flag.BoolVar(&o.overlay, "overlay", false, "developer overlay")
	flag.BoolVar(&o.resetOverlay, "overlay-reset", false, "ignore saved layout for this launch")
	flag.BoolVar(&o.browserTest, "browser-test", false, "developer browser interface")
	flag.Parse()
	return o, true
}
