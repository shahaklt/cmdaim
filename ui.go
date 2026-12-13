package main

import (
	"fmt"
	"strconv"
	"strings"
)

const (
	vkBack   = 0x08
	vkTab    = 0x09
	vkReturn = 0x0D
	vkEscape = 0x1B
	vkSpace  = 0x20
	vkLeft   = 0x25
	vkUp     = 0x26
	vkRight  = 0x27
	vkDown   = 0x28
)

type Item struct {
	Label string
	Help  string
	Val   func() string
	Adj   func(d int)
	Set   func(s string) bool
	Act   func()
	Head  bool
	Hide  func() bool
}

type ListMenu struct {
	Items []*Item
	Sel   int
	Edit  bool
	Buf   string
	Off   int
}

func (m *ListMenu) ok(i int) bool {
	it := m.Items[i]
	return !it.Head && (it.Hide == nil || !it.Hide())
}

func (m *ListMenu) visible() []int {
	var v []int
	for i, it := range m.Items {
		if it.Hide == nil || !it.Hide() {
			v = append(v, i)
		}
	}
	return v
}

func (m *ListMenu) move(d int) {
	n := len(m.Items)
	for k := 0; k < n; k++ {
		m.Sel = (m.Sel + d + n) % n
		if m.ok(m.Sel) {
			return
		}
	}
}

func (m *ListMenu) fix() {
	if m.Sel >= len(m.Items) || !m.ok(m.Sel) {
		m.move(1)
	}
}

// Key handles a key; returns true when the user wants to leave the menu.
func (m *ListMenu) Key(k Key) bool {
	m.fix()
	it := m.Items[m.Sel]
	if m.Edit {
		switch {
		case k.VK == vkReturn:
			if it.Set != nil && m.Buf != "" {
				it.Set(m.Buf)
			}
			m.Edit = false
		case k.VK == vkEscape:
			m.Edit = false
		case k.VK == vkBack:
			if len(m.Buf) > 0 {
				m.Buf = m.Buf[:len(m.Buf)-1]
			}
		case (k.Ch >= '0' && k.Ch <= '9') || k.Ch == '.':
			if len(m.Buf) < 10 {
				m.Buf += string(k.Ch)
			}
		}
		return false
	}
	step := 1
	if k.Shift {
		step = 10
	}
	switch {
	case k.VK == vkUp || k.Ch == 'k':
		m.move(-1)
	case k.VK == vkDown || k.Ch == 'j' || k.VK == vkTab:
		m.move(1)
	case k.VK == vkLeft || k.Ch == 'h':
		if it.Adj != nil {
			it.Adj(-step)
		}
	case k.VK == vkRight || k.Ch == 'l':
		if it.Adj != nil {
			it.Adj(step)
		}
	case k.VK == vkReturn || k.VK == vkSpace:
		if it.Set != nil {
			m.Edit, m.Buf = true, ""
		} else if it.Act != nil {
			it.Act()
		} else if it.Adj != nil {
			it.Adj(1)
		}
	case k.VK == vkEscape || k.VK == vkBack:
		return true
	case it.Set != nil && ((k.Ch >= '0' && k.Ch <= '9') || k.Ch == '.'):
		m.Edit, m.Buf = true, string(k.Ch)
	}
	return false
}

func onoff(b bool) string {
	if b {
		return "ON"
	}
	return "OFF"
}

func fnum(v float64, prec int) string {
	s := strconv.FormatFloat(v, 'f', prec, 64)
	if strings.Contains(s, ".") {
		s = strings.TrimRight(strings.TrimRight(s, "0"), ".")
	}
	return s
}

func parseF(s string) (float64, bool) {
	v, err := strconv.ParseFloat(s, 64)
	return v, err == nil && v > 0
}

func cycle(i, d, n int) int {
	if d > 0 {
		d = 1
	} else {
		d = -1
	}
	return ((i+d)%n + n) % n
}

func (a *App) buildSettings() *ListMenu {
	c := a.cfg
	pi := func() int {
		for i, p := range profiles {
			if p.Name == c.Game {
				return i
			}
		}
		return 0
	}
	items := []*Item{
		{Head: true, Label: "MOUSE"},
		{Label: "Game", Help: "Uses that game's exact degrees-per-count, so your sens feels 1:1.",
			Val: func() string { return c.Game },
			Adj: func(d int) {
				p := profiles[cycle(pi(), d, len(profiles))]
				c.Game, c.FOV = p.Name, p.FOV
			}},
		{Label: "Sensitivity", Help: "Your in-game sens. Type a number or Left/Right (Shift = x10).",
			Val: func() string { return fnum(c.Sens, 4) },
			Adj: func(d int) { c.Sens = clamp(c.Sens+float64(d)*0.01, 0.001, 100) },
			Set: func(s string) bool {
				if v, ok := parseF(s); ok {
					c.Sens = v
					return true
				}
				return false
			}},
		{Label: "Yaw (deg/count)", Help: "Degrees turned per mouse count at sens 1.",
			Hide: func() bool { return c.Game != "Custom" },
			Val:  func() string { return fnum(c.CustomYaw, 6) },
			Adj:  func(d int) { c.CustomYaw = clamp(c.CustomYaw+float64(d)*0.0005, 0.0001, 10) },
			Set: func(s string) bool {
				if v, ok := parseF(s); ok {
					c.CustomYaw = v
					return true
				}
				return false
			}},
		{Label: "Mouse DPI", Help: "Only used to show cm/360.",
			Val: func() string { return strconv.Itoa(c.DPI) },
			Adj: func(d int) { c.DPI = clampi(c.DPI+d*50, 50, 64000) },
			Set: func(s string) bool {
				if v, ok := parseF(s); ok {
					c.DPI = int(v)
					return true
				}
				return false
			}},
		{Label: "Invert Y", Val: func() string { return onoff(c.InvertY) }, Adj: func(int) { c.InvertY = !c.InvertY }},
		{Head: true, Label: "VIEW"},
		{Label: "Field of view", Help: "Horizontal FOV at 16:9, like in game. CS2 106.26, Valorant/OW 103.",
			Val: func() string { return fnum(c.FOV, 2) },
			Adj: func(d int) { c.FOV = clamp(c.FOV+float64(d), 60, 150) },
			Set: func(s string) bool {
				if v, ok := parseF(s); ok {
					c.FOV = clamp(v, 60, 150)
					return true
				}
				return false
			}},
		{Label: "Resolution", Hide: func() bool { return !canSetFont }, Help: "In-game console font: smaller font = more ASCII cells. Menus keep yours.",
			Val: func() string {
				r := resolutions[c.Resolution]
				if r.FontH == 0 {
					return r.Name + " (your font)"
				}
				return fmt.Sprintf("%s (%dpx font)", r.Name, r.FontH)
			},
			Adj: func(d int) { c.Resolution = cycle(c.Resolution, d, len(resolutions)) }},
		{Label: "Shading", Help: "Grey = depth via grey levels. Pure = white characters only.",
			Val: func() string {
				if c.Pure {
					return "Pure white"
				}
				return "Grey levels"
			},
			Adj: func(int) { c.Pure = !c.Pure }},
		{Label: "Cell aspect", Help: "Character height / width. Tune until targets look perfectly round.",
			Val: func() string { return fnum(c.CellAspect, 2) },
			Adj: func(d int) { c.CellAspect = clamp(c.CellAspect+float64(d)*0.02, 1.2, 3) }},
		{Label: "Target size", Help: "Scales every target.",
			Val: func() string { return fmt.Sprintf("%d%%", int(c.TargetSize*100+0.5)) },
			Adj: func(d int) { c.TargetSize = clamp(c.TargetSize+float64(sign(d))*0.05, 0.4, 3) }},
		{Label: "Render threads", Help: "CPU cores used for drawing. Fewer = lighter on your game.",
			Val: func() string {
				if c.Threads == 0 {
					return "Auto"
				}
				return strconv.Itoa(c.Threads)
			},
			Adj: func(d int) { c.Threads = clampi(c.Threads+sign(d), 0, 16) }},
		{Label: "FPS cap", Help: "Higher = lower input latency. Uncapped uses more CPU.",
			Val: func() string {
				if c.FPSCap == 0 {
					return "Uncapped"
				}
				return strconv.Itoa(c.FPSCap)
			},
			Adj: func(d int) {
				i := 0
				for j, v := range fpsCaps {
					if v == c.FPSCap {
						i = j
					}
				}
				c.FPSCap = fpsCaps[cycle(i, d, len(fpsCaps))]
			}},
		{Label: "Show FPS", Val: func() string { return onoff(c.ShowFPS) }, Adj: func(int) { c.ShowFPS = !c.ShowFPS }},
		{Head: true, Label: "SESSION"},
		{Label: "Round length", Val: func() string { return fmt.Sprintf("%ds", c.Duration) },
			Adj: func(d int) {
				i := 3
				for j, v := range durations {
					if v == c.Duration {
						i = j
					}
				}
				c.Duration = durations[cycle(i, d, len(durations))]
			}},
		{Label: "Countdown", Val: func() string { return fmt.Sprintf("%ds", c.Countdown) },
			Adj: func(d int) { c.Countdown = clampi(c.Countdown+sign(d), 0, 5) }},
		{Head: true, Label: "LATENCY"},
		{Label: "Instant input", Help: "Start a new frame the moment the mouse moves instead of waiting for the next tick.",
			Val: func() string { return onoff(c.Instant) }, Adj: func(int) { c.Instant = !c.Instant }},
		{Label: "Boost priority", Hide: func() bool { return !canSetFont }, Help: "Above-normal CPU priority only while a round is focused.",
			Val: func() string { return onoff(c.Priority) }, Adj: func(int) { c.Priority = !c.Priority }},
		{Label: "Show latency", Help: "Mouse event to frame-on-screen time, bottom right.",
			Val: func() string { return onoff(c.ShowLatency) }, Adj: func(int) { c.ShowLatency = !c.ShowLatency }},
		{Head: true, Label: "AUDIO"},
		{Label: "Hit sound", Val: func() string { return onoff(c.HitSound) }, Adj: func(int) { c.HitSound = !c.HitSound }},
		{Label: "  Sound", Help: "Left/Right to preview.", Hide: func() bool { return !c.HitSound },
			Val: func() string { return hitSounds[c.HitSoundType].Name },
			Adj: func(d int) {
				c.HitSoundType = cycle(c.HitSoundType, d, len(hitSounds))
				a.snd = buildSounds(c)
				playPCM(a.snd.Hit[0])
			}},
		{Label: "  Streak pitch", Help: "Each hit in a streak plays a little higher.", Hide: func() bool { return !c.HitSound },
			Val: func() string { return onoff(c.StreakPitch) }, Adj: func(int) { c.StreakPitch = !c.StreakPitch }},
		{Label: "Miss sound", Val: func() string { return onoff(c.MissSound) }, Adj: func(int) { c.MissSound = !c.MissSound }},
		{Label: "  Sound", Help: "Left/Right to preview.", Hide: func() bool { return !c.MissSound },
			Val: func() string { return missSounds[c.MissSoundType].Name },
			Adj: func(d int) {
				c.MissSoundType = cycle(c.MissSoundType, d, len(missSounds))
				a.snd = buildSounds(c)
				playPCM(a.snd.Miss)
			}},
		{Label: "Countdown beep", Val: func() string { return onoff(c.CountBeep) }, Adj: func(int) { c.CountBeep = !c.CountBeep }},
		{Label: "Volume", Val: func() string { return fmt.Sprintf("%d%%", c.Volume) },
			Adj: func(d int) {
				c.Volume = clampi(c.Volume+sign(d)*5, 0, 100)
				a.snd = buildSounds(c)
				playPCM(a.snd.Hit[0])
			}},
		{Head: true, Label: "MORE"},
		{Label: "Graphics...", Help: "Particles, characters, lighting, HUD. Also G from the menu.",
			Val: func() string { return "" }, Act: func() { a.gfxBack, a.state = stSettings, stGraphics }},
	}
	m := &ListMenu{Items: items}
	m.fix()
	return m
}

func sign(d int) int {
	if d < 0 {
		return -1
	}
	return 1
}

type xhPreset struct {
	Name string
	X    Crosshair
}

func xhPresets() []xhPreset {
	d := defaultCrosshair()
	tiny := d
	tiny.Color, tiny.Length, tiny.Gap = rgb(0, 255, 255), 2, 1
	dot := d
	dot.Style, dot.DotSize, dot.Color = 2, 2, rgb(255, 255, 255)
	t := d
	t.Style, t.Length, t.Gap = 3, 4, 2
	circ := d
	circ.Style, circ.Radius, circ.Color = 5, 5, rgb(255, 60, 200)
	fat := d
	fat.Thick, fat.Length, fat.Gap, fat.Color = 2, 4, 2, rgb(255, 255, 0)
	hair := d
	hair.Glyph, hair.Length, hair.Gap, hair.Outline = 1, 2, 1, false
	pin := d
	pin.Glyph, pin.Style, pin.DotGlyph, pin.Outline, pin.Color = 1, 2, 0, false, rgb(0, 255, 255)
	plus := d
	plus.Glyph, plus.Length, plus.Gap, plus.Outline = 2, 1, 0, false
	return []xhPreset{{"Classic", d}, {"Tiny", tiny}, {"Hairline", hair}, {"Pinpoint", pin}, {"ASCII plus", plus},
		{"Dot", dot}, {"T-Shape", t}, {"Circle Dot", circ}, {"Bold", fat}}
}

func (a *App) buildCrosshair() *ListMenu {
	x := &a.cfg.Crosshair
	colorName := func(c RGB) string {
		for _, n := range xhColors {
			if n.C == c {
				return n.Name
			}
		}
		return "Custom"
	}
	colorIdx := func(c RGB) int {
		for i, n := range xhColors {
			if n.C == c {
				return i
			}
		}
		return -1
	}
	hasArms := func() bool { return x.Style == 0 || x.Style == 1 || x.Style == 3 }
	hasDot := func() bool { return x.Style == 1 || x.Style == 2 || x.Style == 5 }
	hasCirc := func() bool { return x.Style == 4 || x.Style == 5 }
	chan8 := func(label string, p func() *uint8) *Item {
		return &Item{Label: label, Help: "0-255. Type a value or Left/Right (Shift = x10).",
			Val: func() string { return strconv.Itoa(int(*p())) },
			Adj: func(d int) { *p() = uint8(clampi(int(*p())+d*5, 0, 255)) },
			Set: func(s string) bool {
				v, err := strconv.Atoi(s)
				if err != nil {
					return false
				}
				*p() = uint8(clampi(v, 0, 255))
				return true
			}}
	}
	intItem := func(label string, p *int, lo, hi int, hide func() bool) *Item {
		return &Item{Label: label, Hide: func() bool { return hide != nil && !hide() },
			Val: func() string { return strconv.Itoa(*p) },
			Adj: func(d int) { *p = clampi(*p+sign(d), lo, hi) }}
	}
	presetI, slot := 0, 0
	items := []*Item{
		{Head: true, Label: "SHAPE"},
		{Label: "Load preset", Help: "Enter or Left/Right to load a starting point, then tweak.",
			Val: func() string { return xhPresets()[presetI].Name },
			Adj: func(d int) {
				ps := xhPresets()
				presetI = cycle(presetI, d, len(ps))
				*x = ps[presetI].X
			}},
		{Label: "Render", Help: "Blocks = solid half-cell pixels. Thin lines / ASCII = hairline glyphs (smallest).",
			Val: func() string { return xhGlyphs[x.Glyph] }, Adj: func(d int) { x.Glyph = cycle(x.Glyph, d, len(xhGlyphs)) }},
		{Label: "Style", Val: func() string { return xhStyles[x.Style] }, Adj: func(d int) { x.Style = cycle(x.Style, d, len(xhStyles)) }},
		intItem("Length", &x.Length, 0, 16, hasArms),
		{Label: "Vertical length", Help: "Separate length for the up/down arms.", Hide: func() bool { return !hasArms() },
			Val: func() string {
				if x.VLen < 0 {
					return "same"
				}
				return strconv.Itoa(x.VLen)
			}, Adj: func(d int) { x.VLen = clampi(x.VLen+sign(d), -1, 16) }},
		intItem("Gap", &x.Gap, 0, 10, hasArms),
		{Label: "Thickness", Help: "Blocks: pixels wide. Lines: light / heavy / double.",
			Val: func() string { return strconv.Itoa(x.Thick) }, Adj: func(d int) { x.Thick = clampi(x.Thick+sign(d), 1, 4) }},
		intItem("Dot size", &x.DotSize, 1, 4, func() bool { return hasDot() && x.Glyph == 0 }),
		{Label: "Dot glyph", Help: "Character used for the centre dot. The middle dot is the smallest reticle possible.",
			Hide: func() bool { return !hasDot() || x.Glyph == 0 },
			Val: func() string {
				g := dotGlyphs[x.DotGlyph]
				if x.Glyph == 2 {
					return string(g[1])
				}
				return string(g[0])
			},
			Adj: func(d int) { x.DotGlyph = cycle(x.DotGlyph, d, len(dotGlyphs)) }},
		intItem("Circle radius", &x.Radius, 2, 12, hasCirc),
		{Label: "Outer lines", Help: "Second set of arms further out (0 = off).",
			Hide: func() bool { return !hasArms() }, Val: func() string {
				if x.OuterLen == 0 {
					return "off"
				}
				return strconv.Itoa(x.OuterLen)
			}, Adj: func(d int) { x.OuterLen = clampi(x.OuterLen+sign(d), 0, 16) }},
		intItem("Outer gap", &x.OuterGap, 0, 20, func() bool { return hasArms() && x.OuterLen > 0 }),
		{Head: true, Label: "COLOR"},
		{Label: "Color", Val: func() string { return colorName(x.Color) },
			Adj: func(d int) {
				i := colorIdx(x.Color)
				if i < 0 {
					i = 0
				} else {
					i = cycle(i, d, len(xhColors))
				}
				x.Color = xhColors[i].C
			}},
		chan8("  Red", func() *uint8 { return &x.Color.R }),
		chan8("  Green", func() *uint8 { return &x.Color.G }),
		chan8("  Blue", func() *uint8 { return &x.Color.B }),
		{Label: "Outline", Val: func() string { return onoff(x.Outline) }, Adj: func(int) { x.Outline = !x.Outline }},
		{Label: "Outline color", Hide: func() bool { return !x.Outline }, Val: func() string { return colorName(x.OutlineColor) },
			Adj: func(d int) {
				i := colorIdx(x.OutlineColor)
				if i < 0 {
					i = len(xhColors) - 1
				}
				x.OutlineColor = xhColors[cycle(i, d, len(xhColors))].C
			}},
		{Head: true, Label: "FEEDBACK"},
		{Label: "On hit", Help: "X marker around the crosshair, a colour flash, or both.",
			Val: func() string { return hitFxNames[x.HitFx] }, Adj: func(d int) { x.HitFx = cycle(x.HitFx, d, len(hitFxNames)) }},
		{Label: "  Flash color", Hide: func() bool { return x.HitFx < 2 }, Val: func() string { return colorName(x.HitColor) },
			Adj: func(d int) { x.HitColor = xhColors[cycle(max(0, colorIdx(x.HitColor)), d, len(xhColors))].C }},
		{Label: "  Duration", Hide: func() bool { return x.HitFx == 0 }, Val: func() string { return fmt.Sprintf("%d ms", x.HitMs) },
			Adj: func(d int) { x.HitMs = clampi(x.HitMs+sign(d)*20, 40, 600) }},
		{Label: "Miss flash", Help: "Crosshair flashes a colour when you miss.",
			Val: func() string { return onoff(x.MissFlash) }, Adj: func(int) { x.MissFlash = !x.MissFlash }},
		{Label: "  Miss color", Hide: func() bool { return !x.MissFlash }, Val: func() string { return colorName(x.MissColor) },
			Adj: func(d int) { x.MissColor = xhColors[cycle(max(0, colorIdx(x.MissColor)), d, len(xhColors))].C }},
		{Head: true, Label: "SAVED"},
		{Label: "Slot", Help: "Pick a slot, then save to it or load from it.",
			Val: func() string {
				st := "empty"
				if a.cfg.XSlots[slot] != nil {
					st = "saved"
				}
				return fmt.Sprintf("%d (%s)", slot+1, st)
			}, Adj: func(d int) { slot = cycle(slot, d, 3) }},
		{Label: "Save to slot", Val: func() string { return "" }, Act: func() {
			c := *x
			a.cfg.XSlots[slot] = &c
			a.cfg.Save()
		}},
		{Label: "Load slot", Val: func() string { return "" }, Act: func() {
			if s := a.cfg.XSlots[slot]; s != nil {
				*x = *s
			}
		}},
		{Label: "Reset to default", Act: func() { *x = defaultCrosshair() }, Val: func() string { return "" }},
	}
	m := &ListMenu{Items: items}
	m.fix()
	return m
}

func wrap(s string, w int) []string {
	var lines []string
	cur := ""
	for _, word := range strings.Fields(s) {
		if cur == "" {
			cur = word
		} else if len(cur)+1+len(word) <= w {
			cur += " " + word
		} else {
			lines = append(lines, cur)
			cur = word
		}
	}
	if cur != "" {
		lines = append(lines, cur)
	}
	return lines
}

func (a *App) buildGraphics() *ListMenu {
	g := &a.cfg.Gfx
	pct := func(label, help string, p *int, lo, hi, step int, hide func() bool) *Item {
		return &Item{Label: label, Help: help, Hide: hide, Val: func() string { return fmt.Sprintf("%d%%", *p) },
			Adj: func(d int) { *p = clampi(*p+sign(d)*step, lo, hi) }}
	}
	tog := func(label, help string, p *bool) *Item {
		return &Item{Label: label, Help: help, Val: func() string { return onoff(*p) }, Adj: func(int) { *p = !*p }}
	}
	noParts := func() bool { return g.Particles == 0 }
	items := []*Item{
		{Head: true, Label: "PARTICLES"},
		{Label: "Amount", Val: func() string { return []string{"Off", "Low", "Normal", "Lots"}[g.Particles] },
			Adj: func(d int) { g.Particles = clampi(g.Particles+sign(d), 0, 3) }},
		{Label: "Style", Hide: noParts, Help: "Characters used for the burst, fresh to fading.",
			Val: func() string {
				s := partStyles[g.PartStyle]
				return fmt.Sprintf("%s  %c %c %c", s.Name, s.Glyph[0], s.Glyph[1], s.Glyph[2])
			},
			Adj: func(d int) { g.PartStyle = cycle(g.PartStyle, d, len(partStyles)) }},
		pct("Speed", "", &g.PartSpeed, 25, 300, 25, noParts),
		pct("Lifetime", "", &g.PartLife, 25, 300, 25, noParts),
		{Label: "Gravity", Hide: noParts, Val: func() string { return onoff(g.PartGrav) }, Adj: func(int) { g.PartGrav = !g.PartGrav }},
		tog("Kill ring", "Expanding ring where a target was destroyed.", &g.KillRing),
		tog("Score popups", "Floating +points at each kill.", &g.ScorePops),
		{Head: true, Label: "RENDERING"},
		{Label: "Characters", Help: "ASCII ramp from dark to bright.",
			Val: func() string { c := charsets[g.Charset]; return fmt.Sprintf("%s  \"%s\"", c.Name, trunc(c.Ramp, 18)) },
			Adj: func(d int) { g.Charset = cycle(g.Charset, d, len(charsets)) }},
		tog("Anti-aliasing", "2 rays per cell instead of 1. Off = smoother FPS at high resolution.", &g.AA),
		tog("Edge glyphs", "Use / \\ [ ] _ on target outlines for sharper silhouettes.", &g.Edges),
		{Label: "Target style", Val: func() string { return targetStyles[g.TStyle] },
			Adj: func(d int) { g.TStyle = cycle(g.TStyle, d, len(targetStyles)) }},
		pct("Room brightness", "", &g.Bright, 30, 200, 10, nil),
		tog("Grid lines", "", &g.Grid),
		tog("Shadows", "Soft shadows under targets.", &g.Shadows),
		tog("Fog", "Distance fade.", &g.Fog),
		{Head: true, Label: "HUD"},
		{Label: "HUD", Help: "Full = big numbers. Minimal = one small line. Off = crosshair only.",
			Val: func() string { return hudModes[g.HUD] }, Adj: func(d int) { g.HUD = cycle(g.HUD, d, len(hudModes)) }},
		tog("Progress bar", "Thin time bar along the top.", &g.Progress),
		{Label: "Reset graphics", Val: func() string { return "" }, Act: func() { *g = defaultGfx() }},
	}
	m := &ListMenu{Items: items}
	m.fix()
	return m
}

func trunc(s string, n int) string {
	if len(s) > n {
		return s[:n-1] + "~"
	}
	return s
}
