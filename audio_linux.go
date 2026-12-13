//go:build linux

package main

import (
	"io"
	"os/exec"
	"time"
)

// Linux audio: one long-lived player process (pacat / pw-cat / aplay) fed
// raw 16-bit mono PCM by a small real-time mixer, so sounds overlap and
// start with ~20ms latency instead of spawning a process per hit.

var (
	audioCh   = make(chan []byte, 16)
	audioName string
)

func audioBackend() string {
	if audioName == "" {
		return "none"
	}
	return audioName
}

func startAudio() {
	players := [][]string{
		{"pacat", "--playback", "--raw", "--format=s16le", "--rate=44100", "--channels=1", "--latency-msec=20"},
		{"pw-cat", "--playback", "--format=s16", "--rate=44100", "--channels=1", "--latency=20ms", "-"},
		{"aplay", "-q", "-t", "raw", "-f", "S16_LE", "-r", "44100", "-c", "1", "--buffer-time=40000"},
	}
	for _, p := range players {
		if _, err := exec.LookPath(p[0]); err != nil {
			continue
		}
		cmd := exec.Command(p[0], p[1:]...)
		w, err := cmd.StdinPipe()
		if err != nil {
			continue
		}
		if cmd.Start() != nil {
			continue
		}
		audioName = p[0]
		go mixer(w)
		return
	}
}

func mixer(w io.WriteCloser) {
	const chunk = sampleRate / 200 // 5ms
	const lead = sampleRate / 50   // stay ~20ms ahead of real time
	var voices [][]byte
	out := make([]byte, chunk*2)
	var start time.Time
	written := 0
	for {
		if len(voices) == 0 {
			voices = append(voices, <-audioCh)
			start, written = time.Now(), 0
		}
		for {
			select {
			case b := <-audioCh:
				voices = append(voices, b)
				continue
			default:
			}
			break
		}
		due := int(time.Since(start).Seconds()*sampleRate) + lead
		if written >= due {
			time.Sleep(2 * time.Millisecond)
			continue
		}
		for i := 0; i < chunk; i++ {
			s := 0
			for _, v := range voices {
				if i*2+1 < len(v) {
					s += int(int16(uint16(v[i*2]) | uint16(v[i*2+1])<<8))
				}
			}
			s = max(-32768, min(32767, s))
			out[i*2], out[i*2+1] = byte(s), byte(uint16(int16(s))>>8)
		}
		live := voices[:0]
		for _, v := range voices {
			if len(v) > chunk*2 {
				live = append(live, v[chunk*2:])
			}
		}
		voices = live
		if _, err := w.Write(out); err != nil {
			audioName = ""
			return
		}
		written += chunk
	}
}

func playPCM(b []byte) {
	if len(b) == 0 || audioName == "" {
		return
	}
	select {
	case audioCh <- b:
	default:
	}
}
