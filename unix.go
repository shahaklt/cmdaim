//go:build linux || darwin

package main

import (
	"errors"
	"os"
	"os/signal"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"syscall"
	"time"
	"unicode/utf8"

	"golang.org/x/sys/unix"
	"golang.org/x/term"
)

// Terminal backend for macOS / Linux: ANSI output (greyscale, with exact
// colour only for the reticle), stdin parsing for keys, terminal mouse
// reports for menus, and focus reporting so rounds pause when you tab out.

const canSetFont = false

var (
	inFd, outFd  int
	oldState     *term.State
	consoleUp    bool
	restoreMu    sync.Mutex
	curFontH     int
	focusedFlag  atomic.Bool
	trueColor    bool
	fgSGR, bgSGR [16]string
	outBuf       []byte
)

const (
	enterSeq = "\x1b[?1049h\x1b[?25l\x1b[?7l\x1b[?1000h\x1b[?1003h\x1b[?1006h\x1b[?1004h\x1b[0m\x1b[2J"
	leaveSeq = "\x1b[?1004l\x1b[?1006l\x1b[?1003l\x1b[?1000l\x1b[?7h\x1b[0m\x1b[?25h\x1b[?1049l"
)

func initConsole() error {
	inFd, outFd = int(os.Stdin.Fd()), int(os.Stdout.Fd())
	if !term.IsTerminal(inFd) || !term.IsTerminal(outFd) {
		return errors.New("stdin/stdout is not a terminal")
	}
	st, err := term.MakeRaw(inFd)
	if err != nil {
		return err
	}
	oldState = st
	ct := strings.ToLower(os.Getenv("COLORTERM"))
	trueColor = strings.Contains(ct, "truecolor") || strings.Contains(ct, "24bit")
	focusedFlag.Store(true)
	setPalette(rgb(80, 255, 120), rgb(0, 0, 0), rgb(255, 255, 255), rgb(255, 60, 60))
	os.Stdout.WriteString(enterSeq)
	consoleUp = true
	sig := make(chan os.Signal, 1)
	signal.Notify(sig, syscall.SIGTERM, syscall.SIGHUP, syscall.SIGINT, syscall.SIGQUIT)
	go func() {
		<-sig
		restoreConsole()
		os.Exit(130)
	}()
	return nil
}

func restoreConsole() {
	restoreMu.Lock()
	defer restoreMu.Unlock()
	if !consoleUp {
		return
	}
	consoleUp = false
	setRawInput(false)
	confineCursor(false, 0)
	os.Stdout.WriteString(leaveSeq)
	if oldState != nil {
		term.Restore(inFd, oldState)
	}
}

func termSize() (int, int) {
	w, h, err := term.GetSize(outFd)
	if err != nil || w <= 0 || h <= 0 {
		return 80, 24
	}
	return w, h
}

// cellAspectHint returns cell height/width from the terminal's pixel size, or 0.
func cellAspectHint() float64 {
	ws, err := unix.IoctlGetWinsize(outFd, unix.TIOCGWINSZ)
	if err != nil || ws.Xpixel == 0 || ws.Ypixel == 0 || ws.Col == 0 || ws.Row == 0 {
		return 0
	}
	cw := float64(ws.Xpixel) / float64(ws.Col)
	ch := float64(ws.Ypixel) / float64(ws.Row)
	return ch / cw
}

func setFontHeight(h int)     { curFontH = h }
func maximizeWindow()         {}
func setProcessPriority(bool) {}
func hostWindow() uintptr     { return 0 }

func isFocused(uintptr) bool { return focusedFlag.Load() }

// ---- colours ----

func xterm256(c RGB) int {
	r, g, b := int(c.R), int(c.G), int(c.B)
	if r == g && g == b {
		switch {
		case r < 4:
			return 16
		case r > 246:
			return 231
		}
		return 232 + min(23, (r-8)/10)
	}
	q := func(v int) int {
		if v < 48 {
			return 0
		}
		if v < 115 {
			return 1
		}
		return (v - 35) / 40
	}
	return 16 + 36*q(r) + 6*q(g) + q(b)
}

func setPalette(xh, outline, hit, miss RGB) {
	p := palette(xh, outline, hit, miss)
	for i, c := range p {
		if trueColor {
			s := strconv.Itoa(int(c.R)) + ";" + strconv.Itoa(int(c.G)) + ";" + strconv.Itoa(int(c.B))
			fgSGR[i], bgSGR[i] = "38;2;"+s, "48;2;"+s
		} else {
			n := strconv.Itoa(xterm256(c))
			fgSGR[i], bgSGR[i] = "38;5;"+n, "48;5;"+n
		}
	}
}

// ---- output ----

// flushScreen writes only the changed runs of each row, with SGR changes only
// when the attribute changes, wrapped in synchronized-update markers so the
// terminal never shows half a frame.
func flushScreen(s *Screen) int {
	W, H := s.W, s.H
	b := outBuf[:0]
	b = append(b, "\x1b[?2026h"...)
	cur := uint16(0xFFFF)
	n := 0
	for y := 0; y < H; y++ {
		row, prev := s.C[y*W:(y+1)*W], s.P[y*W:(y+1)*W]
		x := 0
		for x < W {
			if !s.full && row[x] == prev[x] {
				x++
				continue
			}
			b = append(b, "\x1b["...)
			b = strconv.AppendInt(b, int64(y+1), 10)
			b = append(b, ';')
			b = strconv.AppendInt(b, int64(x+1), 10)
			b = append(b, 'H')
			gap := 0
			for x < W && gap <= 4 {
				c := row[x]
				if !s.full && c == prev[x] {
					gap++
				} else {
					gap = 0
				}
				if c.Attr != cur {
					cur = c.Attr
					b = append(b, "\x1b[0;"...)
					b = append(b, fgSGR[c.Attr&0xF]...)
					b = append(b, ';')
					b = append(b, bgSGR[(c.Attr>>4)&0xF]...)
					b = append(b, 'm')
				}
				ch := rune(c.Ch)
				if ch == 0 {
					ch = ' '
				}
				b = utf8.AppendRune(b, ch)
				prev[x] = c
				x++
				n++
			}
		}
	}
	s.full = false
	if n == 0 {
		outBuf = b
		return 0
	}
	b = append(b, "\x1b[?2026l"...)
	os.Stdout.Write(b)
	outBuf = b
	return n
}

// ---- input ----

func readConsole() {
	bytesCh := make(chan []byte, 64)
	go func() {
		for {
			buf := make([]byte, 4096)
			n, err := os.Stdin.Read(buf)
			if err != nil {
				time.Sleep(20 * time.Millisecond)
				continue
			}
			bytesCh <- buf[:n]
		}
	}()
	var pend []byte
	for {
		if len(pend) > 0 && pend[0] == 0x1b && incomplete(pend) {
			select {
			case b := <-bytesCh:
				pend = append(pend, b...)
			case <-time.After(30 * time.Millisecond):
				sendKey(Key{VK: vkEscape, Ch: 27}) // a lone Esc
				pend = pend[1:]
			}
			continue
		}
		if len(pend) == 0 {
			pend = append(pend, <-bytesCh...)
		}
		pend = parseInput(pend)
	}
}

func sendKey(k Key) {
	select {
	case keyCh <- k:
	default:
	}
}

// incomplete reports whether pend starts with an escape sequence still being received.
func incomplete(p []byte) bool {
	if len(p) == 1 {
		return true
	}
	if p[1] == '[' {
		for _, c := range p[2:] {
			if c >= 0x40 && c <= 0x7E {
				return false
			}
		}
		return true
	}
	if p[1] == 'O' {
		return len(p) < 3
	}
	return false
}

// parseInput consumes complete sequences from p and returns what is left.
func parseInput(p []byte) []byte {
	for len(p) > 0 {
		c := p[0]
		if c == 0x1b {
			if incomplete(p) {
				return p
			}
			switch p[1] {
			case '[':
				end := 2
				for p[end] < 0x40 || p[end] > 0x7E {
					end++
				}
				csi(string(p[2:end]), p[end])
				p = p[end+1:]
			case 'O':
				csi("", p[2])
				p = p[3:]
			default: // Alt+key: treat as the key
				p = p[1:]
			}
			continue
		}
		switch {
		case c == '\r' || c == '\n':
			sendKey(Key{VK: vkReturn, Ch: '\r'})
		case c == '\t':
			sendKey(Key{VK: vkTab, Ch: '\t'})
		case c == 0x7F || c == 0x08:
			sendKey(Key{VK: vkBack, Ch: 8})
		case c == 3:
			sendKey(Key{VK: 'C', Ch: 3, Ctrl: true})
		case c < 0x20:
			sendKey(Key{VK: uint16('A' + c - 1), Ch: rune(c), Ctrl: true})
		default:
			r, sz := utf8.DecodeRune(p)
			if r == utf8.RuneError && sz <= 1 && !utf8.FullRune(p) {
				return p
			}
			k := Key{Ch: r}
			switch {
			case r >= 'a' && r <= 'z':
				k.VK = uint16(r - 32)
			case r >= 'A' && r <= 'Z':
				k.VK, k.Shift = uint16(r), true
			case r < 0x80:
				k.VK = uint16(r)
			}
			sendKey(k)
			p = p[sz:]
			continue
		}
		p = p[1:]
	}
	return p
}

var lastMX, lastMY = -1, -1

func csi(params string, final byte) {
	if strings.HasPrefix(params, "<") && (final == 'M' || final == 'm') {
		mouseReport(params[1:], final == 'M')
		return
	}
	mod := 1
	if i := strings.IndexByte(params, ';'); i >= 0 {
		mod, _ = strconv.Atoi(params[i+1:])
	}
	shift, ctrl := (mod-1)&1 != 0, (mod-1)&4 != 0
	vk := uint16(0)
	switch final {
	case 'A':
		vk = vkUp
	case 'B':
		vk = vkDown
	case 'C':
		vk = vkRight
	case 'D':
		vk = vkLeft
	case 'Z':
		sendKey(Key{VK: vkTab, Ch: '\t', Shift: true})
		return
	case 'I':
		focusedFlag.Store(true)
		return
	case 'O':
		if params == "" {
			focusedFlag.Store(false)
			return
		}
	case 'P', 'Q', 'R', 'S', '~':
		return
	}
	if vk != 0 {
		sendKey(Key{VK: vk, Shift: shift, Ctrl: ctrl})
	}
}

// terminal mouse: counts per cell when no raw device is available
const termCountsX, termCountsY = 12, 24

func mouseReport(params string, press bool) {
	f := strings.Split(params, ";")
	if len(f) != 3 {
		return
	}
	b, _ := strconv.Atoi(f[0])
	x, _ := strconv.Atoi(f[1])
	y, _ := strconv.Atoi(f[2])
	x--
	y--
	m := ConMouse{X: x, Y: y}
	switch {
	case b&64 != 0:
		m.Flags = 4
		if b&1 == 0 {
			m.Btn = 1 // up
		} else {
			m.Btn = 0xFF880000
		}
	case b&32 != 0:
		m.Flags = 1
	case press && b&3 == 0:
		m.Btn = 1
	default:
		m.Btn = 0
		m.Flags = 8 // release, ignored by menus
	}
	if termMouseAim() && rawOn.Load() {
		if lastMX >= 0 && (m.Flags == 1 || m.Flags == 0) {
			if dx, dy := x-lastMX, y-lastMY; dx != 0 || dy != 0 {
				rawMove(int32(dx*termCountsX), int32(dy*termCountsY))
			}
		}
		if b&64 == 0 && b&32 == 0 && b&3 == 0 {
			if press {
				rawButton(1)
			} else {
				rawButton(2)
			}
		}
	}
	lastMX, lastMY = x, y
	select {
	case conMouseCh <- m:
	default:
	}
}

var rawOn atomic.Bool

func setRawInput(on bool) {
	if on == rawEnabled {
		return
	}
	rawEnabled = on
	rawOn.Store(on)
	if !on {
		drainRaw(nil)
	}
}
