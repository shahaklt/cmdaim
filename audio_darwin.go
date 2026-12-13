//go:build darwin

package main

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"sync"
	"unsafe"
)

// macOS audio: sounds are written once as WAV files and played with afplay.

var (
	wavMu    sync.Mutex
	wavPaths = map[uintptr]string{}
	wavDir   string
)

func audioBackend() string { return "afplay" }

func startAudio() {
	wavDir, _ = os.MkdirTemp("", "cmdaim-snd")
}

func playPCM(b []byte) {
	if len(b) == 0 || wavDir == "" {
		return
	}
	key := uintptr(unsafe.Pointer(&b[0]))
	wavMu.Lock()
	p, ok := wavPaths[key]
	if !ok {
		p = filepath.Join(wavDir, fmt.Sprintf("s%d.wav", len(wavPaths)))
		if os.WriteFile(p, wavFile(b), 0o644) != nil {
			wavMu.Unlock()
			return
		}
		wavPaths[key] = p
	}
	wavMu.Unlock()
	go exec.Command("afplay", p).Run()
}
