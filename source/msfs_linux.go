// SPDX-FileCopyrightText: 2026/2027 StefBee33
// SPDX-License-Identifier: GPL-3.0-or-later
// See LICENSE and LICENSE-NOTICE.md; for the SimConnect additional permission see SIMCONNECT-EXCEPTION.txt.

package main

import "errors"

func openMSFS(string) (adapter, error) { return nil, errors.New("SimConnect needs Windows") }
func openBrowser(string) error         { return errors.New("Open the local URL manually") }

func openMSFSDetected(p string) (adapter, error) { return openMSFS(p) }
