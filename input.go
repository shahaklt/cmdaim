package main

import (
	"sync"
	"time"
)

type Key struct {
	VK    uint16
	Ch    rune
	Ctrl  bool
	Shift bool
}

// ConMouse is a terminal mouse report in cell coordinates. Flags: 1 moved,
// 4 wheel (Btn > 0 = up). Flags 0 with Btn&1 = left press.
type ConMouse struct {
	X, Y  int
	Btn   uint32
	Flags uint32
}

var (
	keyCh      = make(chan Key, 256)
	conMouseCh = make(chan ConMouse, 512)
)

// RawEv is one game-accurate mouse event (device counts).
type RawEv struct {
	DX, DY int32
	Btn    uint8 // 0 move, 1 L down, 2 L up, 3 R down, 4 R up
}

var (
	rawMu      sync.Mutex
	rawAX      int32
	rawAY      int32
	rawEvs     []RawEv
	rawEnabled bool
	rawFirst   int64                    // arrival (unix ns) of oldest undrained event
	rawWake    = make(chan struct{}, 1) // signalled on each mouse event
)

// rawPushLocked queues a button event, preceded by the motion so far.
func rawPushLocked(btn uint8) {
	rawEvs = append(rawEvs, RawEv{rawAX, rawAY, btn})
	rawAX, rawAY = 0, 0
}

func rawNoteLocked() {
	if rawFirst == 0 {
		rawFirst = time.Now().UnixNano()
	}
}

func rawSignal() {
	select {
	case rawWake <- struct{}{}:
	default:
	}
}

// rawMove / rawButton are used by backends that read one event at a time.
func rawMove(dx, dy int32) {
	rawMu.Lock()
	rawAX += dx
	rawAY += dy
	rawNoteLocked()
	rawMu.Unlock()
	rawSignal()
}

func rawButton(btn uint8) {
	rawMu.Lock()
	rawPushLocked(btn)
	rawNoteLocked()
	rawMu.Unlock()
	rawSignal()
}

// drainRaw appends queued mouse events in order (the trailing motion last)
// and returns when the oldest of them arrived (unix ns, 0 if none).
func drainRaw(dst []RawEv) ([]RawEv, int64) {
	rawMu.Lock()
	dst = append(dst, rawEvs...)
	rawEvs = rawEvs[:0]
	if rawAX != 0 || rawAY != 0 {
		dst = append(dst, RawEv{rawAX, rawAY, 0})
		rawAX, rawAY = 0, 0
	}
	first := rawFirst
	rawFirst = 0
	rawMu.Unlock()
	return dst, first
}
