// SPDX-FileCopyrightText: 2026/2027 StefBee33
// SPDX-License-Identifier: GPL-3.0-or-later
// See LICENSE and LICENSE-NOTICE.md; for the SimConnect additional permission see SIMCONNECT-EXCEPTION.txt.

package main

import (
	"crypto/rand"
	"crypto/subtle"
	_ "embed"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"sync"
	"time"
)

// All values in this layer are kHz. Only the simulator owns the live values.
type panel [8]int
type adapter interface {
	read() (panel, error)
	write(row, v int, swap bool) error
	close()
}

func readable(row, v int) bool {
	if row >= 2 {
		return v >= 108000 && v <= 117950 && v%50 == 0
	}
	r := v % 25
	return v >= 118000 && v <= 136990 && (r == 0 || r == 5 || r == 10 || r == 15)
}

type state struct {
	BARO                    baroPanel  `json:"baro"`
	BARORightInHg           bool       `json:"baroRightInHg"`
	XPDRIdentTriggerDelayMS int        `json:"xpdrIdentTriggerDelayMs"`
	STDBaroToggleDelayMS    int        `json:"stdBaroToggleDelayMs"`
	CaptureReview           string     `json:"captureReview,omitempty"`
	Native                  nativeView `json:"native"`
	DME                     dmePanel   `json:"dme"`
	DMEHoldMS               int        `json:"dmeHoldMs"`
	Auto                    bool       `json:"auto"`
	SimID                   string     `json:"simId"`
	Choices                 []choice   `json:"choices"`
	XPDRIdent               identPanel `json:"xpdrIdent"`
	XPDR                    xpdrPanel  `json:"xpdr"`
	MICSelectDelayMS        int        `json:"micSelectDelayMs"`
	Audio                   audioPanel `json:"audio"`

	Radio  panel  `json:"radio"`
	Ready  bool   `json:"ready"`
	Armed  bool   `json:"armed"`
	Epoch  uint64 `json:"epoch"`
	Status string `json:"status"`
	Sim    string `json:"sim"`
}
type action struct {
	BARO          baroPanel  `json:"baro"`
	BARORightInHg bool       `json:"baroRightInHg"`
	Mode          int        `json:"mode"`
	Resume        int        `json:"resume"`
	Target        string     `json:"target"`
	XPDRIdent     identPanel `json:"xpdrIdent"`
	XPDR          xpdrPanel  `json:"xpdr"`
	Code          string     `json:"code"`
	Audio         audioPanel `json:"audio"`

	Cmd   string `json:"cmd"`
	Row   int    `json:"row"`
	Freq  int    `json:"freq"`
	Radio panel  `json:"radio"`
	Epoch uint64 `json:"epoch"`
}
type controller struct {
	native      *nativeCapture
	nativeGuard func() bool
	dmeTrack    dmeTracker
	lastPair    int
	pairKnown   bool
	d           *detection
	mu          sync.Mutex
	a           adapter
	open        func() (adapter, error)
	until       time.Time
	s           state
}

// lost is reserved for an uncertain write (or legacy disarm). Never
// automatically resume after a command may have changed the cockpit.
func (c *controller) lost(e error) {
	if c.native != nil && c.native.tray != nil {
		if c.s.Armed || c.native.tray.requested.Load() {
			c.s.CaptureReview = strings.SplitN(e.Error(), ". Check the cockpit before resuming keypad capture:", 2)[0]
		}
		c.native.latchReview()
		c.native.recovering = false
	}
	c.resetReadback(e)
}
func (c *controller) suspendReadback(e error) {
	if c.native != nil && c.native.tray != nil {
		if c.s.Armed && c.native.tray.requested.Load() {
			c.native.recovering = true
		}
		c.resetReadback(e)
		return
	}
	c.lost(e)
}
func (c *controller) resetReadback(e error) {
	if c.native != nil && c.native.tray != nil {
		// Close the capture gate before touching the adapter. Old queued events
		// cannot match the new session, even if the simulator responds quickly.
		c.native.gate.Store(nil)
		c.native.session.Add(1)
		c.native.signal()
	}
	if c.a != nil {
		c.a.close()
		c.a = nil
	}
	c.s.Ready = false
	c.s.Armed = false
	c.s.Radio = panel{}
	c.clearDME()
	c.s.Audio = audioPanel{}
	c.s.XPDR = xpdrPanel{}
	c.s.XPDRIdent = identPanel{}
	c.s.BARO = baroPanel{}
	c.s.Epoch++
	c.s.Status = e.Error()
	if errors.Is(e, simConnectLoadFailure) {
		c.s.Status = simConnectLoadNotice
	}
	c.until = time.Now().Add(2 * time.Second)
}
func (c *controller) refresh() bool {
	c.scanChoices(false)
	if c.d != nil && c.d.suspended {
		return false
	}
	if c.open == nil {
		return false
	}
	if c.a == nil {
		if time.Now().Before(c.until) {
			return false
		}
		a, e := c.open()
		if e != nil {
			c.suspendReadback(e)
			return false
		}
		c.a = a
		c.s.Armed = false
		c.s.Epoch++
	}
	p, e := c.a.read()
	if e != nil {
		c.handleReadFailure(e)
		return false
	}
	if !c.s.Ready {
		c.s.Status = "Read-only. Arm RadioPad to enable control."
		if c.native != nil && c.native.tray != nil {
			c.s.Status = "Read-only. Keypad capture paused. Click Resume or use tray."
		}
	}
	c.s.Ready = true
	c.s.Radio = p
	c.s.Audio = readAudio(c.a)
	c.s.XPDR = readXPDR(c.a)
	c.s.XPDRIdent = readIdent(c.a)
	c.s.BARO = readBARO(c.a)
	c.refreshDME()
	if c.native != nil {
		c.native.lastRefresh = time.Now()
	}
	return true
}
func (c *controller) perform(x action) {
	if x.Cmd == "choose" || x.Cmd == "deselect" {
		c.choose(x)
		return
	}
	if x.Cmd == "disarm" {
		if c.native != nil {
			c.native.mu.Lock()
			c.native.overlayKeep = false
			c.native.blockForOverlay(false)
			c.native.mu.Unlock()
		}
		c.s.Armed = false
		c.s.Epoch++
		c.s.Status = "Disarmed. Read-only."
		return
	}
	if !c.s.Ready || x.Epoch != c.s.Epoch {
		c.s.Status = "Change not sent: reconnect or stale session. Check the cockpit."
		return
	}
	c.scanChoices(true)
	if c.s.Epoch != x.Epoch {
		return
	}
	if !c.refresh() {
		return
	}
	if c.s.Epoch != x.Epoch || c.s.Radio != x.Radio {
		c.s.Status = "Change not sent: cockpit changed. Review values and try again."
		return
	}
	if x.Cmd == "arm" {
		c.s.Armed = true
		c.s.Epoch++
		c.s.Status = "Armed for " + c.s.Sim + "."
		return
	}
	if !c.s.Armed {
		c.s.Status = "Read-only. Arm RadioPad first."
		return
	}
	switch x.Cmd {
	case "baro-units", "baro-set", "baro-transfer", "baro-std":
		c.performBARO(x)
		return
	}
	if x.Cmd == "xpdr-ident" {
		c.performIdent(x)
		return
	}
	if x.Cmd == "xpdr-set" || x.Cmd == "xpdr-mode" {
		c.performXPDR(x)
		return
	}
	if x.Cmd == "rx" || x.Cmd == "mic" {
		c.performAudio(x)
		return
	}
	if x.Cmd == "dme-next" || x.Cmd == "dme-hold" || x.Cmd == "dme-release" {
		c.performDME(x)
		return
	}
	if x.Row < 0 || x.Row > 3 || (x.Cmd != "set" && x.Cmd != "swap" && x.Cmd != "transfer") {
		return
	}
	if x.Cmd != "swap" && !readable(x.Row, x.Freq) {
		if x.Row < 2 {
			c.s.Status = "Invalid COM channel. COM supports 25 and 8.33 kHz channel spacing. Nothing sent."
		} else {
			c.s.Status = "Invalid NAV frequency. NAV uses 50 kHz channel spacing. Nothing sent."
		}
		return
	}
	if x.Cmd != "swap" && x.Row < 2 && x.Freq%25 != 0 {
		if a, ok := c.a.(interface{ com833(int) bool }); ok && !a.com833(x.Row) {
			c.s.Status = "Nothing sent. Set COM spacing to 8.33 kHz on the MFD, then retry."
			return
		}
	}
	old := c.s.Radio
	i := x.Row * 2
	changed := false
	if x.Cmd != "swap" && old[i+1] != x.Freq {
		expected := old
		expected[i+1] = x.Freq
		if e := c.frequencyStep(x.Row, x.Freq, false, old, expected); e != nil {
			msg := "Standby change not confirmed"
			if x.Cmd == "transfer" {
				msg += "; swap not attempted"
			}
			c.frequencyFailure(msg, e)
			return
		}
		changed = true
	}
	if x.Cmd != "set" {
		before := c.s.Radio
		expected := before
		expected[i], expected[i+1] = before[i+1], before[i]
		if before != expected {
			if e := c.frequencyStep(x.Row, 0, true, before, expected); e != nil {
				msg := "Swap not confirmed"
				if x.Cmd == "transfer" {
					msg = "Standby set. Swap not confirmed"
				}
				c.frequencyFailure(msg, e)
				return
			}
			changed = true
		}
	}
	if !changed {
		c.s.Status = "Already at that value. Nothing sent."
		return
	}
	c.s.Audio = readAudio(c.a)
	c.s.XPDR = readXPDR(c.a)
	c.s.XPDRIdent = readIdent(c.a)
	c.s.BARO = readBARO(c.a)
	c.refreshDME()
	c.s.Status = "Confirmed by the simulator."
	c.s.Epoch++
}
func (c *controller) frequencyFailure(msg string, e error) {
	c.lost(fmt.Errorf("%s. Check the cockpit before resuming keypad capture: %w", msg, e))
	c.until = time.Now().Add(4 * time.Second)
}
func (c *controller) frequencyStep(row, v int, swap bool, old, expected panel) error {
	if e := c.allowNativeWrite(); e != nil {
		return e
	}
	if e := c.a.write(row, v, swap); e != nil {
		return e
	}
	until := time.Now().Add(2 * time.Second)
	for time.Now().Before(until) {
		p, e := c.a.read()
		if e != nil {
			return e
		}
		if p == expected {
			c.s.Radio = p
			return nil
		}
		if p != old {
			return fmt.Errorf("unexpected radio readback")
		}
		time.Sleep(80 * time.Millisecond)
	}
	return fmt.Errorf("no matching radio readback")
}

//go:embed ui.html
var page string

func handler(c *controller, host, token string) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Host != host {
			http.Error(w, "Invalid host", 403)
			return
		}
		origin := r.Header.Get("Origin")
		if origin != "" && origin != "http://"+host {
			http.Error(w, "Invalid origin", 403)
			return
		}
		w.Header().Set("Cache-Control", "no-store")
		w.Header().Set("Referrer-Policy", "no-referrer")
		w.Header().Set("X-Content-Type-Options", "nosniff")
		w.Header().Set("Content-Security-Policy", "default-src 'none'; script-src 'unsafe-inline'; style-src 'unsafe-inline'; connect-src 'self'; base-uri 'none'; frame-ancestors 'none'; form-action 'none'")
		if r.URL.Path == "/" && r.Method == "GET" {
			w.Header().Set("Content-Type", "text/html; charset=utf-8")
			io.WriteString(w, page)
			return
		}
		if (r.URL.Path != "/radio" && r.URL.Path != "/native-view") || subtle.ConstantTimeCompare([]byte(r.Header.Get("X-RadioPad-Key")), []byte(token)) != 1 {
			http.Error(w, "Not available", 403)
			return
		}
		if r.URL.Path == "/native-view" {
			if c.native == nil || r.Method != "GET" {
				http.Error(w, "Not available", 404)
				return
			}
			c.native.hub.serve(w, r)
			return
		}
		c.mu.Lock()
		defer c.mu.Unlock()
		switch r.Method {
		case "GET":
			c.refresh()
		case "POST":
			if origin != "http://"+host || !strings.HasPrefix(r.Header.Get("Content-Type"), "application/json") {
				http.Error(w, "Invalid command origin", 403)
				return
			}
			var x action
			d := json.NewDecoder(http.MaxBytesReader(w, r.Body, 1024))
			d.DisallowUnknownFields()
			if d.Decode(&x) != nil || d.Decode(new(any)) != io.EOF {
				http.Error(w, "Invalid command", 400)
				return
			}
			if c.native != nil && x.Cmd != "choose" && x.Cmd != "deselect" && x.Cmd != "arm" && x.Cmd != "disarm" {
				http.Error(w, "Use the keypad while capture is on", 409)
				return
			}
			c.perform(x)
		default:
			http.Error(w, "Invalid method", 405)
			return
		}
		c.publishNative()
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(c.s)
	})
}
func main() {
	opts, run := launchConfiguration()
	if !run {
		return
	}
	sim, xpPort, dll := &opts.sim, &opts.xpPort, &opts.dll
	native, preview, overlay := &opts.capture, &opts.preview, &opts.overlay
	opacity, resetOverlay, browserTest := &opts.prefs.Opacity, &opts.resetOverlay, &opts.browserTest
	standalone := runtime.GOOS == "windows" && !*browserTest
	if standalone {
		log.SetOutput(guiLog{})
		release, e := standaloneLock()
		if e != nil {
			log.Fatal(e)
		}
		defer release()
		*native, *overlay = true, true
	}
	if *overlay && !(*native || *preview) {
		log.Fatal("The overlay requires keypad capture.")
	}
	if (*native || *preview) && *sim != "auto" {
		log.Fatal("Keypad capture requires automatic simulator detection.")
	}
	if *xpPort < 1 || *xpPort > 65535 {
		log.Fatal("Invalid X-Plane Web API port.")
	}
	if e := opts.prefs.validate(); e != nil {
		log.Fatal(e)
	}
	c := &controller{}
	opts.prefs.applyStartPressureUnit(&c.s)
	opts.prefs.applyTiming(&c.s)
	switch *sim {
	case "auto":
		c.s.Auto = true
		c.d = &detection{scan: func() ([]choice, error) { return detect(*xpPort) }, open: func(o choice) (adapter, error) {
			if o.ID == "msfs" {
				return openMSFSDetected(*dll)
			}
			if o.ID == "xp" {
				return openXPAt(o.apiRoot)
			}
			return nil, fmt.Errorf("unknown simulator")
		}}
	case "msfs":
		c.s.Sim = "MSFS 2024"
		c.open = func() (adapter, error) { return openMSFS(*dll) }
	case "xp":
		c.s.Sim = "X-Plane 12"
		c.open = openXP
	default:
		log.Fatal("Invalid simulator. Start RadioPad normally.")
	}
	if *native || *preview {
		n := &nativeCapture{events: make(chan nativeEvent, 64), actions: make(chan nativeCommand, 1), wake: make(chan struct{}, 1), preview: *preview, stop: make(chan struct{})}
		done := make(chan struct{})
		if standalone {
			path := ""
			if base, e := os.UserConfigDir(); e == nil && base != "" {
				path = filepath.Join(base, "RadioPad", "auto-capture-v1.txt")
			}
			n.tray = newTrayControl(path, *preview)
			prefPath := ""
			if path != "" {
				prefPath = filepath.Join(filepath.Dir(path), "settings-v5.json")
			}
			initial := opts.prefs
			store, e := newPreferenceStore(prefPath, initial)
			n.prefs = store
			if e != nil {
				standaloneError("Saved settings could not be read. Using defaults without overwriting the file. " + e.Error())
			}
			n.prefs.get().applyTiming(&c.s)
			n.prefs.get().applyStartPressureUnit(&c.s)
			*opacity = n.prefs.get().Opacity
		}
		if e := startNative(n); e != nil {
			log.Fatal(e)
		}
		c.native = n
		if *overlay {
			var err error
			n.overlayPicks = make(chan overlayPick, 1)
			n.overlay, err = startOverlay(*opacity, *resetOverlay, n.overlayClick, n, func() {
				n.fault.Store(true)
				n.session.Add(1)
				n.signal()
				close(done)
			})
			if err != nil {
				log.Fatal(err)
			}
		}
		go c.nativeLoop()
		if standalone {
			<-done
			n.requestCapture(false)
			close(n.stop)
			return
		}
	}
	ln, e := net.Listen("tcp4", "127.0.0.1:0")
	if e != nil {
		log.Fatal(e)
	}
	var bytes [32]byte
	if _, e = rand.Read(bytes[:]); e != nil {
		log.Fatal(e)
	}
	token := hex.EncodeToString(bytes[:])
	host := ln.Addr().String()
	link := "http://" + host + "/#" + token
	fmt.Println("RadioPad\nClose this window to end the session.\nIf your browser does not open, copy this private local URL:\n" + link)
	if e := openBrowser(link); e != nil {
		fmt.Fprintln(os.Stderr, "Open the displayed local URL in your browser.")
	}
	srv := &http.Server{Handler: handler(c, host, token), ReadHeaderTimeout: 2 * time.Second, ReadTimeout: 4 * time.Second, WriteTimeout: 12 * time.Second, IdleTimeout: 15 * time.Second, MaxHeaderBytes: 8192}
	log.Fatal(srv.Serve(ln))
}
