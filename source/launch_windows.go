// SPDX-FileCopyrightText: 2026/2027 StefBee33
// SPDX-License-Identifier: GPL-3.0-or-later
// See LICENSE and LICENSE-NOTICE.md; for the SimConnect additional permission see SIMCONNECT-EXCEPTION.txt.

//go:build windows && !radiopaddev

package main

import "os"

// The normal GUI executable has no configuration or development switches.
// Only explicit informational requests are accepted.
func launchConfiguration() (launchOptions, bool) {
	opts := defaultLaunchOptions()
	message, invalid := publicLaunchResponse(os.Args[1:])
	if invalid {
		standaloneError(message)
		os.Exit(2)
	}
	if message != "" {
		dialogMessage(0, productName, message, 0x40)
		return opts, false
	}
	return opts, true
}
