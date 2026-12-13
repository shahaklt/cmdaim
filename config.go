package main

import (
	"encoding/json"
	"math"
	"os"
	"path/filepath"
	"sort"
	"time"
)

type GameProfile struct {
	Name string
	Yaw  float64 // degrees per count at sens 1
	FOV  float64 // default horizontal FOV (16:9)
}

var profiles = []GameProfile{
	{"CS2", 0.022, 106.26},
	{"Valorant", 0.07, 103},
	{"Apex Legends", 0.022, 110},
	{"Overwatch 2", 0.0066, 103},
	{"Marvel Rivals", 0.0175, 103},
	{"Call of Duty", 0.0066, 105},
	{"TF2 / Source", 0.022, 106.26},
	{"Quake / Diabotical", 0.022, 110},
	{"Custom", 0, 103},
}

type Crosshair struct {
	Style        int  `json:"style"` // see xhStyles
	Color        RGB  `json:"color"`
	Length       int  `json:"length"`
	Gap          int  `json:"gap"`
	Thick        int  `json:"thick"`
	Outline      bool `json:"outline"`
	OutlineColor RGB  `json:"outline_color"`
	DotSize      int  `json:"dot_size"`
	Radius       int  `json:"radius"`
	HitFx        int  `json:"hit_fx"` // 0 off, 1 marker, 2 flash, 3 both
	HitColor     RGB  `json:"hit_color"`
	HitMs        int  `json:"hit_ms"`
	MissFlash    bool `json:"miss_flash"`
	MissColor    RGB  `json:"miss_color"`
	VLen         int  `json:"v_len"`     // -1 = same as Length
	Glyph        int  `json:"glyph"`     // 0 blocks, 1 thin lines, 2 ascii
	DotGlyph     int  `json:"dot_glyph"` // index into dotGlyphs
	OuterLen     int  `json:"outer_len"` // 0 = no outer lines
	OuterGap     int  `json:"outer_gap"`
}

var xhGlyphs = []string{"Blocks", "Thin lines", "ASCII"}
var dotGlyphs = [][2]rune{{'·', '.'}, {'•', 'o'}, {'+', '+'}, {'■', '#'}, {'o', '*'}}

var xhStyles = []string{"Cross", "Cross + Dot", "Dot", "T-Shape", "Circle", "Circle + Dot"}

type Config struct {
	Game       string        `json:"game"`
	Sens       float64       `json:"sens"`
	CustomYaw  float64       `json:"custom_yaw"`
	DPI        int           `json:"dpi"`
	FOV        float64       `json:"fov"`
	InvertY    bool          `json:"invert_y"`
	FPSCap     int           `json:"fps_cap"`
	Duration   int           `json:"duration"`
	Countdown  int           `json:"countdown"`
	HitSound   bool          `json:"hit_sound"`
	MissSound  bool          `json:"miss_sound"`
	Volume     int           `json:"volume"`
	ShowFPS    bool          `json:"show_fps"`
	Resolution int           `json:"resolution"`
	Pure       bool          `json:"pure_white"`
	CellAspect float64       `json:"cell_aspect"`
	Threads    int           `json:"threads"`
	TargetSize float64       `json:"target_size"`
	Crosshair  Crosshair     `json:"crosshair"`
	LastMode   string        `json:"last_mode"`
	XSlots     [3]*Crosshair `json:"crosshair_slots"`

	// audio
	HitSoundType  int  `json:"hit_sound_type"`
	MissSoundType int  `json:"miss_sound_type"`
	StreakPitch   bool `json:"streak_pitch"`
	CountBeep     bool `json:"countdown_beep"`

	// latency
	Instant     bool `json:"instant_input"`
	Priority    bool `json:"boost_priority"`
	ShowLatency bool `json:"show_latency"`

	// graphics
	Gfx Gfx `json:"gfx"`
}

type Gfx struct {
	Particles int  `json:"particles"`  // 0 off .. 3 lots
	PartStyle int  `json:"part_style"` // index into partStyles
	PartSpeed int  `json:"part_speed"` // percent
	PartGrav  bool `json:"part_gravity"`
	PartLife  int  `json:"part_life"` // percent
	KillRing  bool `json:"kill_ring"`
	Charset   int  `json:"charset"`
	AA        bool `json:"aa"`
	Edges     bool `json:"edges"`
	Bright    int  `json:"room_bright"` // percent
	Grid      bool `json:"grid"`
	Shadows   bool `json:"shadows"`
	Fog       bool `json:"fog"`
	TStyle    int  `json:"target_style"`
	HUD       int  `json:"hud"` // 0 full, 1 minimal, 2 off
	Progress  bool `json:"progress_bar"`
	ScorePops bool `json:"score_pops"`
}

var partStyles = []struct {
	Name  string
	Glyph [3]rune // fresh, mid, fading
}{{"Sparks", [3]rune{'*', '+', '.'}}, {"Dots", [3]rune{'o', '.', '.'}}, {"Shards", [3]rune{'/', '\\', '\''}},
	{"Stars", [3]rune{'*', '*', '+'}}, {"Hash", [3]rune{'#', '=', '-'}}, {"Embers", [3]rune{'@', 'o', '.'}}}

var charsets = []struct{ Name, Ramp string }{
	{"Standard", " .:-=+*#%@"},
	{"Detailed", " .'`^\",:;Il!i><~+_-?][}{1)(|/tfjrxnuvczXYUJCLQ0OZmwqpdbkhao*#MW&8%B@$"},
	{"Simple", " .:+#@"},
	{"Dots", " .:oO@"},
	{"Blocky", " .-=#"},
	{"Binary", "  .:#@"},
}

var targetStyles = []string{"Shaded", "Flat", "Hollow ring"}
var hudModes = []string{"Full", "Minimal", "Off"}
var hitFxNames = []string{"Off", "X marker", "Color flash", "Marker + flash"}

func defaultGfx() Gfx {
	return Gfx{Particles: 2, PartSpeed: 100, PartGrav: true, PartLife: 100, KillRing: true, AA: true, Edges: true,
		Bright: 100, Grid: true, Shadows: true, Fog: true, Progress: true, ScorePops: true}
}

func defaultCrosshair() Crosshair {
	return Crosshair{Style: 0, Color: rgb(80, 255, 120), Length: 3, Gap: 1, Thick: 1, Outline: true,
		OutlineColor: rgb(0, 0, 0), DotSize: 1, Radius: 4, HitFx: 1, HitColor: rgb(255, 255, 255), HitMs: 140,
		MissColor: rgb(255, 60, 60), VLen: -1}
}

func defaultConfig() *Config {
	return &Config{Game: "CS2", Sens: 1.0, CustomYaw: 0.022, DPI: 800, FOV: 106.26, FPSCap: 240,
		Duration: 60, Countdown: 3, HitSound: true, MissSound: false, Volume: 60, Resolution: 1,
		CellAspect: 2.0, TargetSize: 1.0, Crosshair: defaultCrosshair(), LastMode: "gridlock",
		CountBeep: true, Instant: true, Priority: true, Gfx: defaultGfx()}
}

var fpsCaps = []int{60, 90, 120, 144, 165, 240, 360, 0}
var durations = []int{15, 30, 45, 60, 90, 120}

type NamedColor struct {
	Name string
	C    RGB
}

type Resolution struct {
	Name  string
	FontH int // console font height while playing (0 = leave the font alone)
}

var resolutions = []Resolution{
	{"Native", 0}, {"High", 10}, {"Ultra", 7}, {"Max", 5},
}

var xhColors = []NamedColor{
	{"Green", rgb(80, 255, 120)}, {"Cyan", rgb(0, 255, 255)}, {"Yellow", rgb(255, 255, 0)},
	{"Red", rgb(255, 40, 40)}, {"Magenta", rgb(255, 0, 255)}, {"White", rgb(255, 255, 255)},
	{"Black", rgb(0, 0, 0)},
}

func dataDir() string {
	d, err := os.UserConfigDir()
	if err != nil {
		d = "."
	}
	old := filepath.Join(d, "reticle") // pre-rename location
	d = filepath.Join(d, "cmdaim")
	if _, err := os.Stat(d); os.IsNotExist(err) {
		if _, err := os.Stat(old); err == nil {
			os.Rename(old, d)
		}
	}
	os.MkdirAll(d, 0o755)
	return d
}

func loadConfig() *Config {
	c := defaultConfig()
	if b, err := os.ReadFile(filepath.Join(dataDir(), "config.json")); err == nil {
		json.Unmarshal(b, c)
	}
	c.sanitize()
	return c
}

func (c *Config) sanitize() {
	if c.profile() == nil {
		c.Game = "CS2"
	}
	if c.Sens <= 0 || math.IsNaN(c.Sens) {
		c.Sens = 1
	}
	if c.CustomYaw <= 0 {
		c.CustomYaw = 0.022
	}
	if c.DPI <= 0 {
		c.DPI = 800
	}
	c.FOV = clamp(c.FOV, 60, 150)
	if c.CellAspect < 1.2 || c.CellAspect > 3 {
		c.CellAspect = 2
	}
	c.Resolution = clampi(c.Resolution, 0, len(resolutions)-1)
	c.Threads = clampi(c.Threads, 0, 16)
	if c.TargetSize < 0.4 || c.TargetSize > 3 {
		c.TargetSize = 1
	}
	if c.Duration < 5 {
		c.Duration = 60
	}
	x := &c.Crosshair
	x.Style = clampi(x.Style, 0, len(xhStyles)-1)
	x.Length = clampi(x.Length, 0, 16)
	x.Glyph = clampi(x.Glyph, 0, len(xhGlyphs)-1)
	x.DotGlyph = clampi(x.DotGlyph, 0, len(dotGlyphs)-1)
	x.OuterLen = clampi(x.OuterLen, 0, 16)
	x.OuterGap = clampi(x.OuterGap, 0, 20)
	x.Gap = clampi(x.Gap, 0, 10)
	x.Thick = clampi(x.Thick, 1, 4)
	x.DotSize = clampi(x.DotSize, 1, 4)
	x.Radius = clampi(x.Radius, 2, 12)
	c.Volume = clampi(c.Volume, 0, 100)
	c.HitSoundType = clampi(c.HitSoundType, 0, len(hitSounds)-1)
	c.MissSoundType = clampi(c.MissSoundType, 0, len(missSounds)-1)
	x.HitFx = clampi(x.HitFx, 0, len(hitFxNames)-1)
	x.HitMs = clampi(x.HitMs, 40, 600)
	x.VLen = clampi(x.VLen, -1, 16)
	g := &c.Gfx
	g.Particles = clampi(g.Particles, 0, 3)
	g.PartStyle = clampi(g.PartStyle, 0, len(partStyles)-1)
	g.PartSpeed = clampi(g.PartSpeed, 25, 300)
	g.PartLife = clampi(g.PartLife, 25, 300)
	g.Charset = clampi(g.Charset, 0, len(charsets)-1)
	g.Bright = clampi(g.Bright, 30, 200)
	g.TStyle = clampi(g.TStyle, 0, len(targetStyles)-1)
	g.HUD = clampi(g.HUD, 0, len(hudModes)-1)
	c.Countdown = clampi(c.Countdown, 0, 5)
}

func clampi(v, lo, hi int) int {
	if v < lo {
		return lo
	}
	if v > hi {
		return hi
	}
	return v
}

// noPersist disables all disk writes (offline snapshot rendering).
var noPersist bool

func (c *Config) Save() {
	if noPersist {
		return
	}
	b, _ := json.MarshalIndent(c, "", "  ")
	os.WriteFile(filepath.Join(dataDir(), "config.json"), b, 0o644)
}

func (c *Config) profile() *GameProfile {
	for i := range profiles {
		if profiles[i].Name == c.Game {
			return &profiles[i]
		}
	}
	return nil
}

func (c *Config) Yaw() float64 {
	p := c.profile()
	if p == nil || p.Yaw == 0 {
		return c.CustomYaw
	}
	return p.Yaw
}

func (c *Config) DegPerCount() float64 { return c.Yaw() * c.Sens }

func (c *Config) Cm360() float64 {
	counts := 360 / c.DegPerCount()
	return counts / float64(c.DPI) * 2.54
}

// ---- scores ----

type Run struct {
	Score int     `json:"score"`
	Acc   float64 `json:"acc"`
	Hits  int     `json:"hits"`
	Extra float64 `json:"extra"`
	At    int64   `json:"at"`
	Dur   int     `json:"dur"`
}

type Scores struct {
	Runs map[string][]Run `json:"runs"`
}

func loadScores() *Scores {
	s := &Scores{Runs: map[string][]Run{}}
	if b, err := os.ReadFile(filepath.Join(dataDir(), "scores.json")); err == nil {
		json.Unmarshal(b, s)
	}
	if s.Runs == nil {
		s.Runs = map[string][]Run{}
	}
	return s
}

func (s *Scores) Add(mode string, r Run) {
	r.At = time.Now().Unix()
	rs := append(s.Runs[mode], r)
	if len(rs) > 200 {
		rs = rs[len(rs)-200:]
	}
	s.Runs[mode] = rs
	if noPersist {
		return
	}
	b, _ := json.Marshal(s)
	os.WriteFile(filepath.Join(dataDir(), "scores.json"), b, 0o644)
}

// Best returns the best score for a mode at a given round length (0 = any).
func (s *Scores) Best(mode string, dur int) (int, bool) {
	best, ok := 0, false
	for _, r := range s.Runs[mode] {
		if dur != 0 && r.Dur != dur {
			continue
		}
		if !ok || r.Score > best {
			best, ok = r.Score, true
		}
	}
	return best, ok
}

func (s *Scores) Recent(mode string, dur, n int) []Run {
	var out []Run
	for _, r := range s.Runs[mode] {
		if dur == 0 || r.Dur == dur {
			out = append(out, r)
		}
	}
	if len(out) > n {
		out = out[len(out)-n:]
	}
	return out
}

func median(v []float64) float64 {
	if len(v) == 0 {
		return 0
	}
	c := append([]float64(nil), v...)
	sort.Float64s(c)
	return c[len(c)/2]
}
