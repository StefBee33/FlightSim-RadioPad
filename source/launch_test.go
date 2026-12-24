// SPDX-FileCopyrightText: 2026/2027 StefBee33
// SPDX-License-Identifier: GPL-3.0-or-later
// See LICENSE and LICENSE-NOTICE.md; for the SimConnect additional permission see SIMCONNECT-EXCEPTION.txt.

package main

import (
	"strings"
	"testing"
)

func TestPublicLaunchResponse(t *testing.T) {
	if msg, bad := publicLaunchResponse(nil); msg != "" || bad {
		t.Fatal(msg, bad)
	}
	for _, arg := range []string{"--help", "--version"} {
		msg, bad := publicLaunchResponse([]string{arg})
		if bad || !strings.HasPrefix(msg, productName+" v"+appVersion) {
			t.Fatal(arg, msg, bad)
		}
	}
	for _, args := range [][]string{{"-hold-ms", "250"}, {"-sim", "xp"}, {"-xp-port", "8086"}, {"-dll", "x"}, {"-native"}, {"-native-preview"}, {"-overlay"}, {"-browser-test"}, {"-overlay-reset"}, {"-overlay-opacity", "50"}, {"--help", "--version"}, {"arbitrary"}} {
		if message, bad := publicLaunchResponse(args); !bad || message == "" {
			t.Fatal(args, message, bad)
		}
	}
}
