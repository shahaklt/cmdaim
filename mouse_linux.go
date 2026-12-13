//go:build linux

package main

import (
	"encoding/binary"
	"os"
	"strconv"
	"strings"

	"golang.org/x/sys/unix"
)

// Linux raw mouse: read relative counts straight from evdev
// (/dev/input/event*), the same numbers games see. Needs read access to the
// device (the "input" group). During a focused round the mice are grabbed,
// so clicks and movement go only to cmdaim; the grab ends on pause, focus
// loss or exit (the kernel also drops it if the process dies).

var (
	evFiles   []*os.File
	evDenied  bool
	evGrabbed bool
)

func platformName() string { return "linux" }

func mouseBackend() string {
	if len(evFiles) > 0 {
		return "evdev raw"
	}
	if evDenied {
		return "terminal (no /dev/input access)"
	}
	return "terminal"
}

func termMouseAim() bool { return len(evFiles) == 0 }

// mouseEventNodes lists eventN handlers of devices that report REL_X+REL_Y.
func mouseEventNodes() []string {
	b, err := os.ReadFile("/proc/bus/input/devices")
	if err != nil {
		return nil
	}
	var out []string
	for _, blk := range strings.Split(string(b), "\n\n") {
		var ev string
		rel := false
		for _, ln := range strings.Split(blk, "\n") {
			if strings.HasPrefix(ln, "H: Handlers=") {
				for _, h := range strings.Fields(ln[len("H: Handlers="):]) {
					if strings.HasPrefix(h, "event") {
						ev = h
					}
				}
			}
			if strings.HasPrefix(ln, "B: REL=") {
				f := strings.Fields(ln[len("B: REL="):])
				if len(f) > 0 {
					if v, err := strconv.ParseUint(f[len(f)-1], 16, 64); err == nil && v&3 == 3 {
						rel = true
					}
				}
			}
		}
		if ev != "" && rel {
			out = append(out, "/dev/input/"+ev)
		}
	}
	return out
}

func startRawInput() {
	for _, p := range mouseEventNodes() {
		f, err := os.OpenFile(p, os.O_RDONLY, 0)
		if err != nil {
			evDenied = true
			continue
		}
		evFiles = append(evFiles, f)
		go readEvdev(f)
	}
}

func readEvdev(f *os.File) {
	const sz = 24 // struct input_event on 64-bit
	buf := make([]byte, sz*64)
	le := binary.LittleEndian
	var ax, ay int32
	for {
		n, err := f.Read(buf)
		if err != nil {
			return
		}
		if !rawOn.Load() {
			ax, ay = 0, 0
			continue
		}
		for i := 0; i+sz <= n; i += sz {
			typ, code, val := le.Uint16(buf[i+16:]), le.Uint16(buf[i+18:]), int32(le.Uint32(buf[i+20:]))
			switch typ {
			case 2: // EV_REL
				if code == 0 {
					ax += val
				} else if code == 1 {
					ay += val
				}
			case 1: // EV_KEY
				var btn uint8
				switch {
				case code == 0x110 && val == 1:
					btn = 1
				case code == 0x110 && val == 0:
					btn = 2
				case code == 0x111 && val == 1:
					btn = 3
				case code == 0x111 && val == 0:
					btn = 4
				}
				if btn != 0 {
					if ax != 0 || ay != 0 {
						rawMove(ax, ay)
						ax, ay = 0, 0
					}
					rawButton(btn)
				}
			case 0: // EV_SYN
				if ax != 0 || ay != 0 {
					rawMove(ax, ay)
					ax, ay = 0, 0
				}
			}
		}
	}
}

const eviocgrab = 0x40044590

func confineCursor(on bool, _ uintptr) {
	if on == evGrabbed {
		return
	}
	evGrabbed = on
	v := 0
	if on {
		v = 1
	}
	for _, f := range evFiles {
		unix.IoctlSetInt(int(f.Fd()), eviocgrab, v)
	}
}
