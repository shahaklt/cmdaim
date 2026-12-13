package main

import (
	"encoding/json"
	"fmt"
	"os"
	"time"
)

// bench renders a sweeping camera in the real console and reports throughput.
func bench(out string, res int) {
	if err := initConsole(); err != nil {
		return
	}
	noPersist = true
	cfg := defaultConfig()
	cfg.Countdown = 0
	if j := os.Getenv("CMDAIM_CFG"); j != "" {
		json.Unmarshal([]byte(j), cfg)
	}
	cfg.Resolution = res
	a := newApp(cfg, &Scores{Runs: map[string][]Run{}})
	if resolutions[res].FontH != 0 {
		maximizeWindow()
	}
	a.startMode(findMode("gridlock"))
	a.applyDisplay()
	a.syncSize()
	start := time.Now()
	n := 0
	var renderT, flushT time.Duration
	for time.Since(start) < 4*time.Second {
		a.yaw = 20 * sinf(time.Since(start).Seconds()*1.7)
		a.pitch = 6 * sinf(time.Since(start).Seconds()*1.1)
		a.update(1.0 / 240)
		t0 := time.Now()
		a.draw()
		t1 := time.Now()
		a.scr.Flush()
		renderT += t1.Sub(t0)
		flushT += time.Since(t1)
		n++
	}
	el := time.Since(start).Seconds()
	W, H := a.scr.W, a.scr.H
	restoreConsole()
	s := fmt.Sprintf("res %s  term %dx%d  frames %d  fps %.0f  render %.2fms  blit %.2fms\n", resolutions[res].Name, W, H, n, float64(n)/el,
		renderT.Seconds()*1000/float64(n), flushT.Seconds()*1000/float64(n))
	f, _ := os.OpenFile(out, os.O_APPEND|os.O_CREATE|os.O_WRONLY, 0o644)
	f.WriteString(s)
	f.Close()
}
