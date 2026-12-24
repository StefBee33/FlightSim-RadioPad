// SPDX-FileCopyrightText: 2026/2027 StefBee33
// SPDX-License-Identifier: GPL-3.0-or-later
// See LICENSE and LICENSE-NOTICE.md; for the SimConnect additional permission see SIMCONNECT-EXCEPTION.txt.

package main

import "errors"

func startOverlay(int, bool, func(overlayFrame, int), *nativeCapture, func()) (func(overlayFrame), error) {
	return nil, errors.New("the local overlay requires Windows")
}
