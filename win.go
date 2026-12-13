//go:build windows

package main

import (
	"encoding/binary"
	"runtime"
	"sync"
	"syscall"
	"time"
	"unsafe"
)

var (
	k32 = syscall.NewLazyDLL("kernel32.dll")
	u32 = syscall.NewLazyDLL("user32.dll")
	wmm = syscall.NewLazyDLL("winmm.dll")

	pGetConsoleMode               = k32.NewProc("GetConsoleMode")
	pSetConsoleMode               = k32.NewProc("SetConsoleMode")
	pReadConsoleInputW            = k32.NewProc("ReadConsoleInputW")
	pGetConsoleScreenBufferInfo   = k32.NewProc("GetConsoleScreenBufferInfo")
	pGetConsoleScreenBufferInfoEx = k32.NewProc("GetConsoleScreenBufferInfoEx")
	pSetConsoleScreenBufferInfoEx = k32.NewProc("SetConsoleScreenBufferInfoEx")
	pSetConsoleCtrlHandler        = k32.NewProc("SetConsoleCtrlHandler")
	pGetModuleHandleW             = k32.NewProc("GetModuleHandleW")
	pCreateConsoleScreenBuffer    = k32.NewProc("CreateConsoleScreenBuffer")
	pSetConsoleActiveScreenBuffer = k32.NewProc("SetConsoleActiveScreenBuffer")
	pWriteConsoleOutputW          = k32.NewProc("WriteConsoleOutputW")
	pSetConsoleCursorInfo         = k32.NewProc("SetConsoleCursorInfo")
	pGetCurrentConsoleFontEx      = k32.NewProc("GetCurrentConsoleFontEx")
	pSetCurrentConsoleFontEx      = k32.NewProc("SetCurrentConsoleFontEx")
	pGetLargestConsoleWindowSize  = k32.NewProc("GetLargestConsoleWindowSize")
	pSetConsoleScreenBufferSize   = k32.NewProc("SetConsoleScreenBufferSize")
	pSetConsoleWindowInfo         = k32.NewProc("SetConsoleWindowInfo")
	pGetConsoleWindow             = k32.NewProc("GetConsoleWindow")
	pSetConsoleTitleW             = k32.NewProc("SetConsoleTitleW")

	pRegisterClassExW        = u32.NewProc("RegisterClassExW")
	pCreateWindowExW         = u32.NewProc("CreateWindowExW")
	pDefWindowProcW          = u32.NewProc("DefWindowProcW")
	pGetMessageW             = u32.NewProc("GetMessageW")
	pDispatchMessageW        = u32.NewProc("DispatchMessageW")
	pPostMessageW            = u32.NewProc("PostMessageW")
	pRegisterRawInputDevices = u32.NewProc("RegisterRawInputDevices")
	pGetRawInputData         = u32.NewProc("GetRawInputData")
	pGetForegroundWindow     = u32.NewProc("GetForegroundWindow")
	pGetClientRect           = u32.NewProc("GetClientRect")
	pClientToScreen          = u32.NewProc("ClientToScreen")
	pClipCursor              = u32.NewProc("ClipCursor")
	pShowWindow              = u32.NewProc("ShowWindow")
	pIsZoomed                = u32.NewProc("IsZoomed")

	pPlaySoundW      = wmm.NewProc("PlaySoundW")
	pTimeBeginPeriod = wmm.NewProc("timeBeginPeriod")
	pTimeEndPeriod   = wmm.NewProc("timeEndPeriod")
)

var (
	hIn, hOut   syscall.Handle // original console handles
	hBuf        uintptr        // our private screen buffer
	oldInMode   uint32
	consoleUp   bool
	restoreMu   sync.Mutex
	origFont    [84]byte
	haveFont    bool
	curFontH    int
	conHwnd     uintptr
	wasZoomed   bool
	didMaximize bool
)

func initConsole() error {
	var err error
	if hIn, err = syscall.GetStdHandle(syscall.STD_INPUT_HANDLE); err != nil {
		return err
	}
	if hOut, err = syscall.GetStdHandle(syscall.STD_OUTPUT_HANDLE); err != nil {
		return err
	}
	if r, _, e := pGetConsoleMode.Call(uintptr(hIn), uintptr(unsafe.Pointer(&oldInMode))); r == 0 {
		return e
	}
	h, _, e := pCreateConsoleScreenBuffer.Call(0xC0000000, 3, 0, 1, 0)
	if h == 0 || h == ^uintptr(0) {
		return e
	}
	hBuf = h
	binary.LittleEndian.PutUint32(origFont[0:], 84)
	if r, _, _ := pGetCurrentConsoleFontEx.Call(uintptr(hOut), 0, uintptr(unsafe.Pointer(&origFont[0]))); r != 0 {
		haveFont = true
	}
	conHwnd, _, _ = pGetConsoleWindow.Call()
	if conHwnd != 0 {
		z, _, _ := pIsZoomed.Call(conHwnd)
		wasZoomed = z != 0
	}
	pSetConsoleActiveScreenBuffer.Call(hBuf)
	ci := [2]uint32{1, 0} // size 1, invisible
	pSetConsoleCursorInfo.Call(hBuf, uintptr(unsafe.Pointer(&ci[0])))
	// window input | mouse input | extended flags (turns quick-edit off)
	pSetConsoleMode.Call(uintptr(hIn), 0x8|0x10|0x80)
	t, _ := syscall.UTF16PtrFromString("cmdaim")
	pSetConsoleTitleW.Call(uintptr(unsafe.Pointer(t)))
	pTimeBeginPeriod.Call(1)
	pSetConsoleCtrlHandler.Call(syscall.NewCallback(func(t uintptr) uintptr {
		restoreConsole()
		return 0
	}), 1)
	consoleUp = true
	return nil
}

func restoreConsole() {
	restoreMu.Lock()
	defer restoreMu.Unlock()
	if !consoleUp {
		return
	}
	consoleUp = false
	pClipCursor.Call(0)
	if haveFont && curFontH != 0 {
		pSetCurrentConsoleFontEx.Call(uintptr(hOut), 0, uintptr(unsafe.Pointer(&origFont[0])))
	}
	pSetConsoleActiveScreenBuffer.Call(uintptr(hOut))
	if didMaximize && !wasZoomed && conHwnd != 0 {
		pShowWindow.Call(conHwnd, 9) // SW_RESTORE
	}
	pSetConsoleMode.Call(uintptr(hIn), uintptr(oldInMode))
	syscall.CloseHandle(syscall.Handle(hBuf))
	pTimeEndPeriod.Call(1)
}

func termSize() (int, int) {
	var info [22]byte
	r, _, _ := pGetConsoleScreenBufferInfo.Call(hBuf, uintptr(unsafe.Pointer(&info[0])))
	if r == 0 {
		return 120, 40
	}
	le := binary.LittleEndian
	l, t := int16(le.Uint16(info[10:])), int16(le.Uint16(info[12:]))
	rr, b := int16(le.Uint16(info[14:])), int16(le.Uint16(info[16:]))
	return int(rr-l) + 1, int(b-t) + 1
}

// writeRect blits the cell rectangle (x0,y0)-(x1,y1) straight into the
// console: no escape codes, no parsing.
func writeRect(c []Cell, w, h, x0, y0, x1, y1 int) {
	size := uintptr(uint16(w)) | uintptr(uint16(h))<<16
	coord := uintptr(uint16(x0)) | uintptr(uint16(y0))<<16
	reg := [4]int16{int16(x0), int16(y0), int16(x1), int16(y1)}
	pWriteConsoleOutputW.Call(hBuf, uintptr(unsafe.Pointer(&c[0])), size, coord, uintptr(unsafe.Pointer(&reg[0])))
}

func colorref(c RGB) uint32 { return uint32(c.R) | uint32(c.G)<<8 | uint32(c.B)<<16 }

// setPalette loads the 16-entry palette of our private buffer: a grey ramp
// for the ASCII scene plus the crosshair's exact colours.
func setPalette(xh, outline, hit, miss RGB) {
	var b [96]byte
	le := binary.LittleEndian
	le.PutUint32(b[0:], 96)
	if r, _, _ := pGetConsoleScreenBufferInfoEx.Call(hBuf, uintptr(unsafe.Pointer(&b[0]))); r == 0 {
		return
	}
	for i, c := range palette(xh, outline, hit, miss) {
		le.PutUint32(b[32+i*4:], colorref(c))
	}
	le.PutUint16(b[18:], le.Uint16(b[18:])+1) // API shrinks the window by one cell otherwise
	le.PutUint16(b[20:], le.Uint16(b[20:])+1)
	pSetConsoleScreenBufferInfoEx.Call(hBuf, uintptr(unsafe.Pointer(&b[0])))
}

// setFontHeight switches the console font (0 = the user's own font) and
// grows the buffer to fill the window.
func setFontHeight(hpx int) {
	if !haveFont || hpx == curFontH {
		return
	}
	if hpx == 0 {
		pSetCurrentConsoleFontEx.Call(hBuf, 0, uintptr(unsafe.Pointer(&origFont[0])))
	} else {
		var f [84]byte
		le := binary.LittleEndian
		le.PutUint32(f[0:], 84)
		le.PutUint16(f[10:], uint16(hpx))
		le.PutUint32(f[12:], 54) // FF_MODERN | TMPF_TRUETYPE | TMPF_VECTOR
		le.PutUint32(f[16:], 400)
		for i, r := range "Consolas" {
			le.PutUint16(f[20+i*2:], uint16(r))
		}
		pSetCurrentConsoleFontEx.Call(hBuf, 0, uintptr(unsafe.Pointer(&f[0])))
	}
	curFontH = hpx
	fitWindow()
}

func maximizeWindow() {
	if conHwnd != 0 && !wasZoomed && !didMaximize {
		pShowWindow.Call(conHwnd, 3) // SW_MAXIMIZE
		didMaximize = true
	}
	fitWindow()
}

func fitWindow() {
	r, _, _ := pGetLargestConsoleWindowSize.Call(hBuf)
	w, h := int16(r&0xFFFF), int16(r>>16)
	if w <= 0 || h <= 0 {
		return
	}
	small := [4]int16{0, 0, 0, 0}
	pSetConsoleWindowInfo.Call(hBuf, 1, uintptr(unsafe.Pointer(&small[0])))
	pSetConsoleScreenBufferSize.Call(hBuf, uintptr(uint16(w))|uintptr(uint16(h))<<16)
	full := [4]int16{0, 0, w - 1, h - 1}
	pSetConsoleWindowInfo.Call(hBuf, 1, uintptr(unsafe.Pointer(&full[0])))
	if didMaximize || wasZoomed {
		pShowWindow.Call(conHwnd, 3)
	}
}

// ---- console input (keyboard + mouse for menus) ----

func readConsole() {
	var recs [64 * 20]byte
	le := binary.LittleEndian
	for {
		var n uint32
		r, _, _ := pReadConsoleInputW.Call(uintptr(hIn), uintptr(unsafe.Pointer(&recs[0])), 64, uintptr(unsafe.Pointer(&n)))
		if r == 0 {
			time.Sleep(20 * time.Millisecond)
			continue
		}
		for i := 0; i < int(n); i++ {
			rec := recs[i*20 : i*20+20]
			switch le.Uint16(rec[0:]) {
			case 1: // KEY_EVENT
				if le.Uint32(rec[4:]) == 0 {
					continue
				}
				st := le.Uint32(rec[16:])
				k := Key{VK: le.Uint16(rec[10:]), Ch: rune(le.Uint16(rec[14:])), Ctrl: st&0xC != 0, Shift: st&0x10 != 0}
				select {
				case keyCh <- k:
				default:
				}
			case 2: // MOUSE_EVENT
				m := ConMouse{X: int(int16(le.Uint16(rec[4:]))), Y: int(int16(le.Uint16(rec[6:]))), Btn: le.Uint32(rec[8:]), Flags: le.Uint32(rec[16:])}
				select {
				case conMouseCh <- m:
				default:
				}
			}
		}
	}
}

// ---- raw mouse input (game-accurate counts) ----

var (
	rawHwnd uintptr
	rawBuf  [16]uint64

	rawRegResult uintptr
	rawRegErr    error
	rawMsgs      int
)

type wndClassEx struct {
	Size       uint32
	Style      uint32
	WndProc    uintptr
	ClsExtra   int32
	WndExtra   int32
	Instance   uintptr
	Icon       uintptr
	Cursor     uintptr
	Background uintptr
	MenuName   uintptr
	ClassName  *uint16
	IconSm     uintptr
}

type winMsg struct {
	Hwnd    uintptr
	Message uint32
	WParam  uintptr
	LParam  uintptr
	Time    uint32
	Pt      [2]int32
	Private uint32
}

type rawDevice struct {
	UsagePage uint16
	Usage     uint16
	Flags     uint32
	Target    uintptr
}

const (
	wmInput  = 0x00FF
	wmRawOn  = 0x8001
	wmRawOff = 0x8002
)

func startRawInput() {
	ready := make(chan struct{})
	go func() {
		runtime.LockOSThread()
		hinst, _, _ := pGetModuleHandleW.Call(0)
		cls, _ := syscall.UTF16PtrFromString("CmdaimRawInput")
		wc := wndClassEx{WndProc: syscall.NewCallback(wndProc), Instance: hinst, ClassName: cls}
		wc.Size = uint32(unsafe.Sizeof(wc))
		pRegisterClassExW.Call(uintptr(unsafe.Pointer(&wc)))
		h, _, _ := pCreateWindowExW.Call(0, uintptr(unsafe.Pointer(cls)), uintptr(unsafe.Pointer(cls)),
			0x80000000, 0, 0, 0, 0, 0, 0, hinst, 0)
		rawHwnd = h
		close(ready)
		var m winMsg
		for {
			r, _, _ := pGetMessageW.Call(uintptr(unsafe.Pointer(&m)), 0, 0, 0)
			if int32(r) <= 0 {
				return
			}
			pDispatchMessageW.Call(uintptr(unsafe.Pointer(&m)))
		}
	}()
	<-ready
}

func wndProc(h, msg, wp, lp uintptr) uintptr {
	switch msg {
	case wmInput:
		rawMsgs++
		handleRaw(lp)
	case wmRawOn, wmRawOff:
		rid := rawDevice{UsagePage: 1, Usage: 2}
		if msg == wmRawOn {
			rid.Flags, rid.Target = 0x100, h // RIDEV_INPUTSINK
		} else {
			rid.Flags = 0x1 // RIDEV_REMOVE
		}
		r, _, e := pRegisterRawInputDevices.Call(uintptr(unsafe.Pointer(&rid)), 1, unsafe.Sizeof(rid))
		rawRegResult, rawRegErr = r, e
		return 0
	}
	r, _, _ := pDefWindowProcW.Call(h, msg, wp, lp)
	return r
}

func handleRaw(lp uintptr) {
	size := uint32(len(rawBuf) * 8)
	r, _, _ := pGetRawInputData.Call(lp, 0x10000003, uintptr(unsafe.Pointer(&rawBuf[0])), uintptr(unsafe.Pointer(&size)), 24)
	if int32(r) <= 0 {
		return
	}
	b := unsafe.Slice((*byte)(unsafe.Pointer(&rawBuf[0])), 128)
	le := binary.LittleEndian
	if le.Uint32(b[0:]) != 0 { // RIM_TYPEMOUSE
		return
	}
	m := b[24:]
	flags := le.Uint16(m[0:])
	bf := le.Uint16(m[4:])
	x, y := int32(le.Uint32(m[12:])), int32(le.Uint32(m[16:]))
	rawMu.Lock()
	if flags&1 == 0 {
		rawAX += x
		rawAY += y
	}
	for i, btn := range [4]uint8{1, 2, 3, 4} {
		if bf&(1<<i) != 0 {
			rawPushLocked(btn)
		}
	}
	rawNoteLocked()
	rawMu.Unlock()
	rawSignal()
}

func setRawInput(on bool) {
	if on == rawEnabled || rawHwnd == 0 {
		return
	}
	rawEnabled = on
	m := uintptr(wmRawOff)
	if on {
		m = wmRawOn
	}
	pPostMessageW.Call(rawHwnd, m, 0, 0)
}

// ---- window focus + cursor confinement ----

func foregroundWindow() uintptr {
	h, _, _ := pGetForegroundWindow.Call()
	return h
}

// Platform hooks used by the shared code.

const canSetFont = true

func platformName() string { return "windows" }

func hostWindow() uintptr { return foregroundWindow() }

func isFocused(host uintptr) bool { return host == 0 || foregroundWindow() == host }

var (
	clipped  bool
	lastClip time.Time
)

// confineCursor keeps the OS cursor pinned inside the console during a round
// (re-applied every 250ms in case Windows drops the clip).
func confineCursor(on bool, host uintptr) {
	if on {
		if !clipped || time.Since(lastClip) > 250*time.Millisecond {
			clipCursorTo(host)
			clipped, lastClip = true, time.Now()
		}
	} else if clipped {
		unclipCursor()
		clipped = false
	}
}

func mouseBackend() string { return "raw input" }

func audioBackend() string {
	if len(voices) > 0 {
		return "waveout"
	}
	return "playsound"
}

type rect struct{ L, T, R, B int32 }

// clipCursorTo pins the OS cursor to one pixel near the bottom-left of the
// window so clicks stay inside the console and the pointer is out of the way.
func clipCursorTo(host uintptr) {
	var rc rect
	if r, _, _ := pGetClientRect.Call(host, uintptr(unsafe.Pointer(&rc))); r == 0 {
		return
	}
	pt := [2]int32{rc.L + 6, rc.B - 6}
	pClientToScreen.Call(host, uintptr(unsafe.Pointer(&pt[0])))
	cr := rect{pt[0], pt[1], pt[0] + 1, pt[1] + 1}
	pClipCursor.Call(uintptr(unsafe.Pointer(&cr)))
}

func unclipCursor() { pClipCursor.Call(0) }

// ---- sound ----
// A few waveOut voices are opened once at startup and reused, so a hit sound
// starts in a few ms instead of going through PlaySound's per-call setup.

var (
	pWaveOutOpen    = wmm.NewProc("waveOutOpen")
	pWaveOutPrepare = wmm.NewProc("waveOutPrepareHeader")
	pWaveOutUnprep  = wmm.NewProc("waveOutUnprepareHeader")
	pWaveOutWrite   = wmm.NewProc("waveOutWrite")
	pWaveOutReset   = wmm.NewProc("waveOutReset")
	pSetPriority    = k32.NewProc("SetPriorityClass")
	pGetCurProc     = k32.NewProc("GetCurrentProcess")
)

type waveHdr struct {
	data     uintptr
	len      uint32
	recorded uint32
	user     uintptr
	flags    uint32
	loops    uint32
	next     uintptr
	reserved uintptr
}

type voice struct {
	h   uintptr
	hdr waveHdr
	buf []byte
}

var (
	voices  []*voice
	audioCh = make(chan []byte, 8)
)

func startAudio() {
	fmt := struct {
		tag, ch     uint16
		rate, bps   uint32
		align, bits uint16
		cb          uint16
	}{1, 1, sampleRate, sampleRate * 2, 2, 16, 0}
	for i := 0; i < 4; i++ {
		v := &voice{}
		if r, _, _ := pWaveOutOpen.Call(uintptr(unsafe.Pointer(&v.h)), 0xFFFFFFFF, uintptr(unsafe.Pointer(&fmt)), 0, 0, 0); r != 0 {
			break
		}
		voices = append(voices, v)
	}
	go func() {
		next := 0
		for b := range audioCh {
			if len(voices) == 0 {
				playWav(wavFile(b))
				continue
			}
			v := voices[next]
			next = (next + 1) % len(voices)
			if v.hdr.flags&0x2 != 0 { // WHDR_PREPARED
				pWaveOutReset.Call(v.h)
				pWaveOutUnprep.Call(v.h, uintptr(unsafe.Pointer(&v.hdr)), unsafe.Sizeof(v.hdr))
			}
			v.buf = b
			v.hdr = waveHdr{data: uintptr(unsafe.Pointer(&b[0])), len: uint32(len(b))}
			pWaveOutPrepare.Call(v.h, uintptr(unsafe.Pointer(&v.hdr)), unsafe.Sizeof(v.hdr))
			pWaveOutWrite.Call(v.h, uintptr(unsafe.Pointer(&v.hdr)), unsafe.Sizeof(v.hdr))
		}
	}()
}

// playPCM queues 16-bit mono PCM; it never blocks the game loop.
func playPCM(b []byte) {
	if len(b) == 0 {
		return
	}
	select {
	case audioCh <- b:
	default:
	}
}

func playWav(b []byte) {
	if len(b) == 0 {
		return
	}
	go pPlaySoundW.Call(uintptr(unsafe.Pointer(&b[0])), 0, 0x4|0x1|0x2) // MEMORY|ASYNC|NODEFAULT
}

// setProcessPriority raises the process to ABOVE_NORMAL during a focused round.
func setProcessPriority(high bool) {
	cls := uintptr(0x20) // NORMAL
	if high {
		cls = 0x8000 // ABOVE_NORMAL
	}
	h, _, _ := pGetCurProc.Call()
	pSetPriority.Call(h, cls)
}

func flushScreen(s *Screen) int {
	W := s.W
	y0, y1, x0, x1 := -1, -1, W, -1
	for y := 0; y < s.H; y++ {
		a, b := s.C[y*W:(y+1)*W], s.P[y*W:(y+1)*W]
		l, r := 0, W-1
		if !s.full {
			for l < W && a[l] == b[l] {
				l++
			}
			if l == W {
				continue
			}
			for a[r] == b[r] {
				r--
			}
		}
		if y0 < 0 {
			y0 = y
		}
		y1 = y
		x0, x1 = min(x0, l), max(x1, r)
	}
	s.full = false
	if y0 < 0 {
		return 0
	}
	for y := y0; y <= y1; y++ {
		copy(s.P[y*W+x0:y*W+x1+1], s.C[y*W+x0:y*W+x1+1])
	}
	writeRect(s.C, W, s.H, x0, y0, x1, y1)
	return (y1 - y0 + 1) * (x1 - x0 + 1)
}

func cellAspectHint() float64 { return 0 }
