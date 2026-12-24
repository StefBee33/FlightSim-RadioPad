// SPDX-FileCopyrightText: 2026/2027 StefBee33
// SPDX-License-Identifier: GPL-3.0-or-later
// See LICENSE and LICENSE-NOTICE.md; for the SimConnect additional permission see SIMCONNECT-EXCEPTION.txt.

package main

import "os"

func standaloneError(message string) { os.Stderr.WriteString(message) }

type guiLog struct{}

func (guiLog) Write(p []byte) (int, error) { return os.Stderr.Write(p) }
func standaloneLock() (func(), error)      { return func() {}, nil }
