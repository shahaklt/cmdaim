//go:build darwin

package main

import (
	"runtime"
	"unsafe"

	"github.com/ebitengine/purego"
)

// macOS raw mouse: IOKit HID reports the mouse's own counts (before pointer
// acceleration), like raw input on Windows. During a focused round the system
// cursor is detached from the mouse so it can't wander off the terminal.

var (
	hidOK     bool
	hidErr    int32
	detached  bool
	cgAssoc   func(connected uint32) int32
	hidLoaded bool
)

func platformName() string { return "macos" }

func mouseBackend() string {
	if hidOK {
		return "IOKit HID raw"
	}
	return "terminal"
}

func termMouseAim() bool { return !hidOK }

func startRawInput() {
	ready := make(chan struct{})
	go func() {
		defer func() {
			if recover() != nil {
				hidOK = false
				select {
				case <-ready:
				default:
					close(ready)
				}
			}
		}()
		runtime.LockOSThread()
		const rtld = purego.RTLD_NOW | purego.RTLD_GLOBAL
		iokit, err := purego.Dlopen("/System/Library/Frameworks/IOKit.framework/IOKit", rtld)
		if err != nil {
			close(ready)
			return
		}
		cf, err := purego.Dlopen("/System/Library/Frameworks/CoreFoundation.framework/CoreFoundation", rtld)
		if err != nil {
			close(ready)
			return
		}
		if cg, err := purego.Dlopen("/System/Library/Frameworks/CoreGraphics.framework/CoreGraphics", rtld); err == nil {
			purego.RegisterLibFunc(&cgAssoc, cg, "CGAssociateMouseAndMouseCursorPosition")
		}

		var (
			mgrCreate   func(alloc uintptr, opts uint32) uintptr
			setMatching func(mgr, dict uintptr)
			registerCB  func(mgr, cb, ctx uintptr)
			schedule    func(mgr, rl, mode uintptr)
			mgrOpen     func(mgr uintptr, opts uint32) int32
			valElem     func(v uintptr) uintptr
			valInt      func(v uintptr) int64
			elemPage    func(e uintptr) uint32
			elemUsage   func(e uintptr) uint32
			rlCurrent   func() uintptr
			rlRun       func()
			dictCreate  func(alloc uintptr, cap int64, kcb, vcb uintptr) uintptr
			dictSet     func(d, k, v uintptr)
			numCreate   func(alloc uintptr, typ int64, p unsafe.Pointer) uintptr
			strCreate   func(alloc uintptr, s string, enc uint32) uintptr
		)
		purego.RegisterLibFunc(&mgrCreate, iokit, "IOHIDManagerCreate")
		purego.RegisterLibFunc(&setMatching, iokit, "IOHIDManagerSetDeviceMatching")
		purego.RegisterLibFunc(&registerCB, iokit, "IOHIDManagerRegisterInputValueCallback")
		purego.RegisterLibFunc(&schedule, iokit, "IOHIDManagerScheduleWithRunLoop")
		purego.RegisterLibFunc(&mgrOpen, iokit, "IOHIDManagerOpen")
		purego.RegisterLibFunc(&valElem, iokit, "IOHIDValueGetElement")
		purego.RegisterLibFunc(&valInt, iokit, "IOHIDValueGetIntegerValue")
		purego.RegisterLibFunc(&elemPage, iokit, "IOHIDElementGetUsagePage")
		purego.RegisterLibFunc(&elemUsage, iokit, "IOHIDElementGetUsage")
		purego.RegisterLibFunc(&rlCurrent, cf, "CFRunLoopGetCurrent")
		purego.RegisterLibFunc(&rlRun, cf, "CFRunLoopRun")
		purego.RegisterLibFunc(&dictCreate, cf, "CFDictionaryCreateMutable")
		purego.RegisterLibFunc(&dictSet, cf, "CFDictionarySetValue")
		purego.RegisterLibFunc(&numCreate, cf, "CFNumberCreate")
		purego.RegisterLibFunc(&strCreate, cf, "CFStringCreateWithCString")

		kcb, _ := purego.Dlsym(cf, "kCFTypeDictionaryKeyCallBacks")
		vcb, _ := purego.Dlsym(cf, "kCFTypeDictionaryValueCallBacks")
		modeSym, _ := purego.Dlsym(cf, "kCFRunLoopDefaultMode")
		mode := **(**uintptr)(unsafe.Pointer(&modeSym))

		const utf8 = 0x08000100
		dict := dictCreate(0, 0, kcb, vcb)
		page, usage := int32(1), int32(2) // generic desktop / mouse
		dictSet(dict, strCreate(0, "DeviceUsagePage", utf8), numCreate(0, 3, unsafe.Pointer(&page)))
		dictSet(dict, strCreate(0, "DeviceUsage", utf8), numCreate(0, 3, unsafe.Pointer(&usage)))

		mgr := mgrCreate(0, 0)
		setMatching(mgr, dict)
		cb := purego.NewCallback(func(ctx, result, sender, value uintptr) {
			if !rawOn.Load() {
				return
			}
			e := valElem(value)
			p, u := elemPage(e), elemUsage(e)
			v := valInt(value)
			switch {
			case p == 1 && u == 0x30:
				rawMove(int32(v), 0)
			case p == 1 && u == 0x31:
				rawMove(0, int32(v))
			case p == 9 && u == 1:
				if v != 0 {
					rawButton(1)
				} else {
					rawButton(2)
				}
			case p == 9 && u == 2:
				if v != 0 {
					rawButton(3)
				} else {
					rawButton(4)
				}
			}
		})
		registerCB(mgr, cb, 0)
		schedule(mgr, rlCurrent(), mode)
		hidErr = mgrOpen(mgr, 0)
		hidOK = hidErr == 0
		hidLoaded = true
		close(ready)
		if hidOK {
			rlRun()
		}
	}()
	<-ready
}

// confineCursor freezes the on-screen cursor during a focused round.
func confineCursor(on bool, _ uintptr) {
	if on == detached || cgAssoc == nil || !hidOK {
		return
	}
	detached = on
	if on {
		cgAssoc(0)
	} else {
		cgAssoc(1)
	}
}
