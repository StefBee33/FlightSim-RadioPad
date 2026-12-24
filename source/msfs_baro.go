// SPDX-FileCopyrightText: 2026/2027 StefBee33
// SPDX-License-Identifier: GPL-3.0-or-later
// See LICENSE and LICENSE-NOTICE.md; for the SimConnect additional permission see SIMCONNECT-EXCEPTION.txt.

package main

import (
	"bytes"
	"encoding/binary"
	"encoding/json"
	"math"
	"strconv"
	"strings"
)

const pfdQuery = "RadioPad.BaroBridge.V2.Query"
const pfdReply = "RadioPad.BaroBridge.V2.Reply"
const pfdProtocol = "RadioPad.BaroBridge.V2"
const pfdSubID uint32 = 0x5D7002

type pfdRequest struct {
	Op       string `json:"op"`
	Nonce    string `json:"nonce"`
	Deadline int64  `json:"deadline,omitempty"`
	Ticket   string `json:"ticket,omitempty"`
}

type pfdState struct {
	Nonce     string `json:"nonce"`
	Kind      string `json:"kind"`
	Mode      string `json:"mode"`
	Text      string `json:"text"`
	Key4      string `json:"key4"`
	Key10     string `json:"key10"`
	StockC172 bool   `json:"stockC172"`
	Status    string `json:"status"`
	Stage     string `json:"stage"`
	Armed     bool   `json:"armed"`
}

func decodePFDReply(b []byte, nonce string) (pfdState, bool) {
	var p pfdState
	if len(b) < 33 || nonce == "" {
		return p, false
	}
	w := func(i int) uint32 { return binary.LittleEndian.Uint32(b[i : i+4]) }
	end := int(w(0))
	if end < 33 || end > len(b) || end > 512 || w(8) != 43 || w(20) != 0 || w(24) != 1 || w(28) != pfdSubID {
		return p, false
	}
	payload, _, _ := bytes.Cut(b[32:end], []byte{0})
	if json.Unmarshal(bytes.TrimSpace(payload), &p) != nil || p.Nonce != nonce || p.Kind != pfdProtocol ||
		len(p.Text) > 40 || len(p.Stage) > 100 || (p.Mode != "unknown" && p.Mode != "std" && p.Mode != "numeric") {
		return pfdState{}, false
	}
	return p, true
}

func (p pfdState) menuReady() bool {
	return p.Key4 == "PFD OPT" && p.Key10 != "" && p.Key10 != "STD BARO"
}

// The PFD supplies mode; SimConnect supplies the precise pressure.
// Require the numeric display to agree with the effective pressure to the
// instrument's displayed precision. Numeric 1013 is never taken as STD.
func (p pfdState) agrees(inHg float64) bool {
	if !p.StockC172 {
		return false
	}
	text := strings.Join(strings.Fields(p.Text), "")
	if p.Mode == "std" {
		return text == "STDBARO" && math.Abs(inHg*hPaPerInHg-1013.25) <= 0.15
	}
	if p.Mode != "numeric" {
		return false
	}
	for _, u := range []string{"HPA", "INHG", "IN"} {
		if strings.HasSuffix(text, u) {
			v, e := strconv.ParseFloat(strings.TrimSuffix(text, u), 64)
			if e != nil {
				return false
			}
			if u == "HPA" {
				return math.Abs(v-inHg*hPaPerInHg) <= 0.50001
			}
			return math.Abs(v-inHg) <= 0.0052
		}
	}
	return false
}

func msfsBARO(raw float64, pfd pfdState, mapped bool) baroPanel {
	if !(raw >= 700 && raw <= 1300) {
		return baroPanel{}
	}
	q := baroPanel{Valid: true, Pressure: raw / hPaPerInHg}
	if pfd.Status == "read" && pfd.agrees(q.Pressure) {
		q.STD = pfd.Mode == "std"
		q.CanWrite = mapped
		q.CanSTD = pfd.menuReady()
		if !q.CanSTD && pfd.Key10 == "STD BARO" && pfd.Key4 != "PFD OPT" {
			q.STDNotice = "STD BARO not changed. Press BACK on the PFD, then try again."
		}
		if !q.CanWrite {
			q.WriteNotice = "Pressure is read-only."
		}
	} else if pfd.Status == "" {
		q.WriteNotice = "BARO bridge unavailable. Pressure is read-only."
		q.STDNotice = "BARO bridge unavailable. STD BARO not changed."
	} else {
		q.WriteNotice = "PFD pressure or mode not verified. Pressure is read-only."
		q.STDNotice = "PFD pressure or mode not verified. STD BARO not changed."
	}
	return q
}

func msfsBAROParam(inHg float64) uint32 { return uint32(math.Round(inHg * hPaPerInHg * 16)) }

func msfsBAROMatches(p baroPanel, modeKnown, toggle, wantSTD bool, target float64) bool {
	if !p.Valid || !modeKnown || p.STD != wantSTD {
		return false
	}
	if toggle {
		return true
	} // Native mode and valid correlated readback; never restore a cached preset.
	expected := float64(msfsBAROParam(target)) / 16 / hPaPerInHg
	return math.Abs(p.Pressure-expected) <= baroReadTolerance
}
