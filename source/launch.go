// SPDX-FileCopyrightText: 2026/2027 StefBee33
// SPDX-License-Identifier: GPL-3.0-or-later
// See LICENSE and LICENSE-NOTICE.md; for the SimConnect additional permission see SIMCONNECT-EXCEPTION.txt.

package main

type launchOptions struct {
	sim                                                  string
	xpPort                                               int
	dll                                                  string
	capture, preview, overlay, resetOverlay, browserTest bool
	prefs                                                preferences
}

func defaultLaunchOptions() launchOptions {
	return launchOptions{sim: "auto", xpPort: 8086, prefs: factoryPreferences()}
}

// An informational request never initializes the controller, keypad, or tray.
func publicLaunchResponse(args []string) (message string, invalid bool) {
	if len(args) == 0 {
		return "", false
	}
	if len(args) == 1 {
		switch args[0] {
		case "--version":
			return productName + " v" + appVersion + " (Windows x64)", false
		case "--help":
			return productName + " v" + appVersion + " (Windows x64)\n\nKeypad radio and instrument controls for MSFS 2024 and X-Plane 12. For flight simulation only.\nFree software under GNU GPLv3 or later; without warranty. See LICENSE and LICENSE-NOTICE.md.\n\nStart without options. Use Settings in the Windows tray. See RadioPadUserManual.md for instructions.\n\n--help: Show this message.\n--version: Show the version.", false
		}
	}
	return "Unknown command-line option. Start RadioPad without options. Use Settings in the Windows tray.", true
}
