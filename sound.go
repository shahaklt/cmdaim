package main

import (
	"encoding/binary"
	"math"
	"math/rand"
)

const sampleRate = 44100

type synthFn func(t, p float64, r *rand.Rand) float64

type SoundDef struct {
	Name string
	Dur  float64
	F    synthFn
}

func noise(r *rand.Rand) float64 { return r.Float64()*2 - 1 }
func sq(x float64) float64 {
	if math.Sin(x) >= 0 {
		return 1
	}
	return -1
}

// phase of an exponential sweep from f0 to f1 with rate k
func sweep(t, f0, f1, k float64) float64 {
	return 2 * math.Pi * (f1*t + (f0-f1)*(1-math.Exp(-t*k))/k)
}

var hitSounds = []SoundDef{
	{"Tick", 0.075, func(t, p float64, r *rand.Rand) float64 {
		c := 0.0
		if t < 0.003 {
			c = noise(r) * (1 - t/0.003) * 0.6
		}
		return math.Sin(sweep(t, 2350*p, 1250*p, 55))*math.Exp(-t*48)*0.75 + c
	}},
	{"Pop", 0.06, func(t, p float64, r *rand.Rand) float64 {
		return (math.Sin(sweep(t, 900*p, 300*p, 70))*0.8 + noise(r)*0.25*math.Exp(-t*300)) * math.Exp(-t*60)
	}},
	{"Click", 0.03, func(t, p float64, r *rand.Rand) float64 {
		return (noise(r)*math.Exp(-t*900)*0.7 + math.Sin(2*math.Pi*4200*p*t)*math.Exp(-t*220)*0.5)
	}},
	{"Ding", 0.32, func(t, p float64, r *rand.Rand) float64 {
		f := 1320 * p
		return (math.Sin(2*math.Pi*f*t) + 0.35*math.Sin(2*math.Pi*2*f*t)) * math.Exp(-t*11) * 0.55
	}},
	{"Bell", 0.45, func(t, p float64, r *rand.Rand) float64 {
		f := 880 * p
		return (math.Sin(2*math.Pi*f*t) + 0.5*math.Sin(2*math.Pi*2.76*f*t)*math.Exp(-t*6) + 0.25*math.Sin(2*math.Pi*5.4*f*t)*math.Exp(-t*12)) * math.Exp(-t*7) * 0.45
	}},
	{"Thud", 0.13, func(t, p float64, r *rand.Rand) float64 {
		return (math.Sin(sweep(t, 160*p, 60*p, 30))*0.9 + noise(r)*0.3*math.Exp(-t*120)) * math.Exp(-t*28)
	}},
	{"Laser", 0.13, func(t, p float64, r *rand.Rand) float64 {
		return sq(sweep(t, 2200*p, 250*p, 22)) * math.Exp(-t*18) * 0.28
	}},
	{"Coin", 0.22, func(t, p float64, r *rand.Rand) float64 {
		f := 988.0
		if t > 0.055 {
			f = 1319
		}
		return sq(2*math.Pi*f*p*t) * math.Exp(-math.Max(0, t-0.055)*14) * 0.22
	}},
	{"Snare", 0.14, func(t, p float64, r *rand.Rand) float64 {
		return (noise(r)*0.6 + math.Sin(2*math.Pi*210*p*t)*0.5) * math.Exp(-t*32)
	}},
	{"Blip", 0.045, func(t, p float64, r *rand.Rand) float64 {
		return sq(2*math.Pi*1050*p*t) * math.Exp(-t*40) * 0.25
	}},
	{"Tink", 0.14, func(t, p float64, r *rand.Rand) float64 {
		f := 3100 * p
		return (math.Sin(2*math.Pi*f*t) + 0.6*math.Sin(2*math.Pi*1.47*f*t) + 0.4*math.Sin(2*math.Pi*2.09*f*t)) * math.Exp(-t*30) * 0.35
	}},
}

var missSounds = []SoundDef{
	{"Low thud", 0.06, func(t, p float64, r *rand.Rand) float64 {
		return math.Sin(2*math.Pi*170*t) * math.Exp(-t*55) * 0.6
	}},
	{"Buzz", 0.08, func(t, p float64, r *rand.Rand) float64 {
		return sq(2*math.Pi*115*t) * math.Exp(-t*30) * 0.22
	}},
	{"Whiff", 0.12, func(t, p float64, r *rand.Rand) float64 {
		env := math.Sin(math.Pi * t / 0.12)
		return noise(r) * env * env * 0.3
	}},
	{"Click", 0.02, func(t, p float64, r *rand.Rand) float64 {
		return noise(r) * math.Exp(-t*700) * 0.5
	}},
}

func render(d SoundDef, vol, pitch float64) []byte {
	r := rand.New(rand.NewSource(7))
	n := int(d.Dur * sampleRate)
	b := make([]byte, n*2)
	for i := 0; i < n; i++ {
		t := float64(i) / sampleRate
		// 2ms fade-out at the tail avoids clicks when cut short
		v := d.F(t, pitch, r) * vol * math.Min(1, (d.Dur-t)/0.002)
		s := int16(clamp(v, -1, 1) * 32000)
		b[i*2], b[i*2+1] = byte(s), byte(uint16(s)>>8)
	}
	return b
}

// Sounds holds raw 16-bit mono PCM. Hit has 8 pitch steps for streak pitch.
type Sounds struct {
	Hit  [8][]byte
	Miss []byte
	Tick []byte
}

func buildSounds(c *Config) Sounds {
	v := float64(c.Volume) / 100
	v *= v
	var s Sounds
	hd := hitSounds[clampi(c.HitSoundType, 0, len(hitSounds)-1)]
	for i := range s.Hit {
		s.Hit[i] = render(hd, v, math.Pow(2, float64(i)/12*2)) // whole-tone steps
	}
	s.Miss = render(missSounds[clampi(c.MissSoundType, 0, len(missSounds)-1)], v*0.8, 1)
	s.Tick = render(SoundDef{"", 0.04, func(t, p float64, r *rand.Rand) float64 {
		return math.Sin(2*math.Pi*880*t) * math.Exp(-t*90) * 0.5
	}}, v*0.6, 1)
	return s
}

func wavFile(pcm []byte) []byte {
	h := make([]byte, 44, 44+len(pcm))
	le := binary.LittleEndian
	copy(h[0:], "RIFF")
	le.PutUint32(h[4:], uint32(36+len(pcm)))
	copy(h[8:], "WAVEfmt ")
	le.PutUint32(h[16:], 16)
	le.PutUint16(h[20:], 1)
	le.PutUint16(h[22:], 1)
	le.PutUint32(h[24:], sampleRate)
	le.PutUint32(h[28:], sampleRate*2)
	le.PutUint16(h[32:], 2)
	le.PutUint16(h[34:], 16)
	copy(h[36:], "data")
	le.PutUint32(h[40:], uint32(len(pcm)))
	return append(h, pcm...)
}
