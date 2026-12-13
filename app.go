package main

import (
	"fmt"
	"math"
	"math/rand"
	"os"
	"strconv"
	"time"
)

type State int

const (
	stMenu State = iota
	stCountdown
	stPlay
	stPause
	stResults
	stSettings
	stCrosshair
	stGraphics
)

type region struct {
	X0, X1, Y int
	Fn        func(click bool)
}

type Result struct {
	Mode                    *Mode
	Score, PrevBest         int
	HadBest, NewBest        bool
	Acc                     float64
	Hits, Misses, Expired   int
	KPS, TTK                float64
	BestStreak              int
	BestLock, AvgRT, BestRT float64
	Dur                     int
}

type App struct {
	cfg *Config
	sc  *Scores
	snd Sounds

	scr   Screen
	scene Scene

	state, back State
	game        *Game
	mode        *Mode
	modeSel     int
	settings    *ListMenu
	xhair       *ListMenu
	pauseSel    int

	now     float64
	focused bool
	host    uintptr
	quit    bool

	gfx           *ListMenu
	gfxBack       State
	parts         []Particle
	pops          []Pop
	lastPts       float64
	latency       float64 // smoothed input->frame ms
	prio          bool
	hitAt, missAt float64
	goAt          float64
	lastCount     int
	res           *Result
	regions       []region
	mx, my        int
	yaw, pitch    float64
	evs           []RawEv
	inputSeq      int
	menuOff       int

	fps       float64
	frames    int
	fpsT      float64
	lastSize  float64
	sig, sig2 []byte
	palXH     [4]RGB
	palSet    bool
}

func newApp(cfg *Config, sc *Scores) *App {
	a := &App{cfg: cfg, sc: sc, focused: true}
	a.snd = buildSounds(cfg)
	a.settings = a.buildSettings()
	a.xhair = a.buildCrosshair()
	a.gfx = a.buildGraphics()
	for i, m := range modes {
		if m.ID == cfg.LastMode {
			a.modeSel = i
		}
	}
	a.mode = modes[a.modeSel]
	return a
}

// ---------------------------------------------------------------- loop

func (a *App) syncSize() {
	c, r := termSize()
	a.scr.Resize(c, r)
}

// applyDisplay switches to the tiny high-res font only while a round is
// live, so menus stay readable in your own font.
func (a *App) applyDisplay() {
	want := 0
	if a.inGame() {
		want = resolutions[a.cfg.Resolution].FontH
	}
	if want != curFontH {
		setFontHeight(want)
		a.palSet = false
		a.syncSize()
		a.scr.full = true
	}
	cx := &a.cfg.Crosshair
	xh := [4]RGB{cx.Color, cx.OutlineColor, cx.HitColor, cx.MissColor}
	if !a.palSet || xh != a.palXH {
		setPalette(xh[0], xh[1], xh[2], xh[3])
		a.palXH, a.palSet = xh, true
		a.syncSize()
		a.scr.full = true
	}
}

func (a *App) loop() {
	a.host = hostWindow()
	if resolutions[a.cfg.Resolution].FontH != 0 {
		maximizeWindow()
	}
	a.syncSize()
	last := time.Now()
	for !a.quit {
		start := time.Now()
		dt := start.Sub(last).Seconds()
		last = start
		if dt > 0.1 {
			dt = 0.1
		}
		a.now += dt
		a.checkFocus()
		if !a.focused {
			a.setPriority(false)
			a.drainKeys()
			drainRaw(nil)
			time.Sleep(80 * time.Millisecond)
			last = time.Now()
			a.scr.full = true
			continue
		}
		a.applyDisplay()
		if a.now-a.lastSize > 0.3 {
			a.lastSize = a.now
			a.syncSize()
		}
		a.drainKeys()
		a.drainConMouse()
		inT := a.processRaw()
		a.setPriority(a.cfg.Priority && a.inGame())
		a.update(dt)
		// skip the whole frame when nothing visible changed
		a.sig2 = a.signature(a.sig2[:0])
		if a.scr.full || string(a.sig2) != string(a.sig) {
			a.sig, a.sig2 = a.sig2, a.sig
			a.draw()
			a.scr.Flush()
			a.frames++
			if inT != 0 {
				ms := float64(time.Now().UnixNano()-inT) / 1e6
				if a.latency == 0 {
					a.latency = ms
				}
				a.latency += (ms - a.latency) * 0.1
			}
		}
		if a.now-a.fpsT >= 0.5 {
			a.fps = float64(a.frames) / (a.now - a.fpsT)
			a.frames, a.fpsT = 0, a.now
		}
		a.wait(start)
	}
}

// wait sleeps until the next frame is due. With instant input a mouse event
// during a round wakes the loop at once, so the frame showing it starts
// immediately instead of at the next tick.
func (a *App) wait(start time.Time) {
	cap := a.fpsTarget()
	if cap <= 0 {
		return
	}
	d := time.Until(start.Add(time.Second / time.Duration(cap)))
	if d <= 0 {
		return
	}
	if !(a.cfg.Instant && a.inGame()) {
		time.Sleep(d)
		return
	}
	// keep at least ~1ms between frames so a 1000Hz mouse can't spin the CPU
	if m := time.Until(start.Add(time.Millisecond)); m > 0 {
		time.Sleep(m)
	}
	t := time.NewTimer(time.Until(start.Add(time.Second / time.Duration(cap))))
	select {
	case <-rawWake:
	case <-t.C:
	}
	t.Stop()
}

func (a *App) setPriority(on bool) {
	if on == a.prio {
		return
	}
	a.prio = on
	setProcessPriority(on)
}

func (a *App) signature(b []byte) []byte {
	f := func(v float64) { b = strconv.AppendFloat(b, v, 'g', 7, 64); b = append(b, ',') }
	i := func(v int) { b = strconv.AppendInt(b, int64(v), 10); b = append(b, ',') }
	i(int(a.state))
	i(a.inputSeq)
	i(a.scr.W)
	i(a.scr.H)
	f(a.yaw)
	f(a.pitch)
	i(len(a.parts))
	i(len(a.pops))
	for _, p := range a.pops {
		f(p.P.Y)
	}
	if a.now-a.missAt < 0.7 {
		f(a.missAt)
	}
	if a.cfg.ShowLatency {
		i(int(a.latency * 10))
	}
	for _, p := range a.parts {
		f(p.P.X)
		f(p.P.Y)
	}
	if a.now-a.hitAt < 0.7 {
		f(a.hitAt)
	}
	if a.settings.Edit || a.xhair.Edit || a.gfx.Edit {
		i(int(a.now * 3))
	}
	if a.cfg.ShowFPS {
		i(int(a.fps))
	}
	if g := a.game; g != nil && (a.inGame() || a.state == stPause) {
		for _, t := range g.Targets {
			f(t.Pos.X)
			f(t.Pos.Y)
			f(t.Pos.Z)
			f(t.VisR(g.T))
		}
		i(int(math.Ceil(g.Dur - g.now())))
		i(g.Score())
		if g.M.Track {
			i(int(g.St.Lock * 20))
		}
		if a.state == stCountdown {
			i(int(-g.T * 10))
		}
		if a.now-a.goAt < 0.5 {
			i(int(a.now * 10))
		}
	}
	return b
}

func (a *App) inGame() bool { return a.state == stPlay || a.state == stCountdown }

func (a *App) fpsTarget() int {
	switch a.state {
	case stPlay, stCountdown:
		return a.cfg.FPSCap
	case stCrosshair:
		return 60
	case stPause:
		return 20
	}
	return 30
}

func (a *App) checkFocus() {
	f := isFocused(a.host)
	if f != a.focused {
		a.focused = f
		if !f && a.inGame() {
			a.pause()
		}
	}
	want := a.focused && a.inGame()
	setRawInput(want)
	confineCursor(want, a.host)
}

// ---------------------------------------------------------------- input

func (a *App) drainKeys() {
	for {
		select {
		case k := <-keyCh:
			if a.focused {
				a.key(k)
			}
		default:
			return
		}
	}
}

func (a *App) drainConMouse() {
	for {
		select {
		case m := <-conMouseCh:
			if a.inGame() {
				continue
			}
			a.inputSeq++
			switch {
			case m.Flags&4 != 0: // wheel
				d := 1
				if int32(m.Btn) > 0 {
					d = -1
				}
				a.wheel(d)
			case m.Flags&1 != 0: // moved
				if m.X != a.mx || m.Y != a.my {
					a.mx, a.my = m.X, m.Y
					if r := a.regionAt(m.X, m.Y); r != nil {
						r.Fn(false)
					}
				}
			case m.Flags == 0 && m.Btn&1 != 0: // left press
				if r := a.regionAt(m.X, m.Y); r != nil {
					r.Fn(true)
				}
			}
		default:
			return
		}
	}
}

func (a *App) regionAt(x, y int) *region {
	for i := range a.regions {
		r := &a.regions[i]
		if r.Y == y && x >= r.X0 && x < r.X1 {
			return r
		}
	}
	return nil
}

func (a *App) wheel(d int) {
	switch a.state {
	case stMenu:
		a.modeSel = (a.modeSel + d + len(modes)) % len(modes)
	case stSettings:
		a.settings.move(d)
	case stCrosshair:
		a.xhair.move(d)
	case stGraphics:
		a.gfx.move(d)
	}
}

// processRaw applies queued mouse input and returns the arrival time
// (unix ns) of the oldest event, or 0.
func (a *App) processRaw() int64 {
	var first int64
	a.evs, first = drainRaw(a.evs[:0])
	if !a.inGame() {
		return 0
	}
	dpc := a.cfg.DegPerCount()
	for _, e := range a.evs {
		a.yaw += float64(e.DX) * dpc
		dy := float64(e.DY) * dpc
		if a.cfg.InvertY {
			dy = -dy
		}
		a.pitch = clamp(a.pitch-dy, -89, 89)
		if e.Btn == 1 && a.state == stPlay {
			a.aim()
			a.game.Shoot()
		}
	}
	a.yaw = math.Mod(a.yaw, 360)
	return first
}

func (a *App) aim() {
	c := Camera{Yaw: a.yaw, Pitch: a.pitch}
	c.Update()
	a.game.Eye, a.game.Dir = V3{}, c.F
}

func (a *App) key(k Key) {
	a.inputSeq++
	if k.Ctrl && (k.Ch == 3 || k.VK == 'C') {
		a.quit = true
		return
	}
	switch a.state {
	case stMenu:
		switch {
		case k.VK == vkUp || k.Ch == 'k' || k.Ch == 'w':
			a.modeSel = (a.modeSel + len(modes) - 1) % len(modes)
		case k.VK == vkDown || k.Ch == 'j' || k.Ch == 's' || k.VK == vkTab:
			a.modeSel = (a.modeSel + 1) % len(modes)
		case k.VK == vkReturn || k.VK == vkSpace:
			a.startMode(modes[a.modeSel])
		case k.Ch >= '1' && k.Ch <= '9' && int(k.Ch-'1') < len(modes):
			a.modeSel = int(k.Ch - '1')
			a.startMode(modes[a.modeSel])
		case k.Ch == '0' && len(modes) >= 10:
			a.modeSel = 9
			a.startMode(modes[9])
		case k.Ch == 'o' || k.Ch == 'O':
			a.back, a.state = stMenu, stSettings
		case k.Ch == 'x' || k.Ch == 'X' || k.Ch == 'c' || k.Ch == 'C':
			a.back, a.state = stMenu, stCrosshair
		case k.Ch == 'g' || k.Ch == 'G':
			a.gfxBack, a.state = stMenu, stGraphics
		case k.VK == vkEscape || k.Ch == 'q' || k.Ch == 'Q':
			a.quit = true
		}
	case stCountdown, stPlay:
		switch {
		case k.VK == vkEscape || k.Ch == 'p':
			a.pause()
		case k.Ch == 'r' || k.Ch == 'R' || k.VK == vkTab:
			a.startMode(a.mode)
		}
	case stPause:
		opts := a.pauseOpts()
		switch {
		case k.VK == vkUp || k.Ch == 'k' || k.Ch == 'w':
			a.pauseSel = (a.pauseSel + len(opts) - 1) % len(opts)
		case k.VK == vkDown || k.Ch == 'j' || k.Ch == 's' || k.VK == vkTab:
			a.pauseSel = (a.pauseSel + 1) % len(opts)
		case k.VK == vkReturn || k.VK == vkSpace:
			opts[a.pauseSel].fn()
		case k.VK == vkEscape:
			a.resume()
		case k.Ch == 'r' || k.Ch == 'R':
			a.startMode(a.mode)
		case k.Ch == 'm' || k.Ch == 'M':
			a.state = stMenu
		case k.Ch == 'q' || k.Ch == 'Q':
			a.quit = true
		}
	case stResults:
		switch {
		case k.VK == vkReturn || k.VK == vkSpace || k.Ch == 'r' || k.Ch == 'R' || k.VK == vkTab:
			a.startMode(a.mode)
		case k.VK == vkEscape || k.Ch == 'm' || k.Ch == 'M' || k.VK == vkBack:
			a.state = stMenu
		case k.Ch == 'q' || k.Ch == 'Q':
			a.quit = true
		case k.VK == vkLeft || k.VK == vkRight:
			d := 1
			if k.VK == vkLeft {
				d = -1
			}
			for i, m := range modes {
				if m == a.mode {
					a.modeSel = (i + d + len(modes)) % len(modes)
				}
			}
			a.startMode(modes[a.modeSel])
		}
	case stSettings:
		if a.settings.Key(k) {
			a.cfg.Save()
			a.state = a.back
		}
	case stCrosshair:
		if a.xhair.Key(k) {
			a.cfg.Save()
			a.state = a.back
		}
	case stGraphics:
		if a.gfx.Key(k) {
			a.cfg.Save()
			a.state = a.gfxBack
		}
	}
}

type pauseOpt struct {
	label string
	fn    func()
}

func (a *App) pauseOpts() []pauseOpt {
	return []pauseOpt{
		{"Resume", a.resume},
		{"Restart", func() { a.startMode(a.mode) }},
		{"Settings", func() { a.back, a.state = stPause, stSettings }},
		{"Crosshair", func() { a.back, a.state = stPause, stCrosshair }},
		{"Graphics", func() { a.gfxBack, a.state = stPause, stGraphics }},
		{"Main menu", func() { a.state = stMenu }},
		{"Quit", func() { a.quit = true }},
	}
}

func (a *App) pause() {
	if a.inGame() {
		a.state, a.pauseSel = stPause, 0
	}
}

func (a *App) resume() {
	if a.game == nil {
		a.state = stMenu
		return
	}
	drainRaw(nil)
	if a.game.T < 0 {
		a.state = stCountdown
	} else {
		a.state = stPlay
	}
}

// ---------------------------------------------------------------- game flow

func (a *App) startMode(m *Mode) {
	a.mode = m
	a.cfg.LastMode = m.ID
	for i, x := range modes {
		if x == m {
			a.modeSel = i
		}
	}
	g := newGame(m, float64(a.cfg.Duration), float64(a.cfg.Countdown), a.cfg.TargetSize, time.Now().UnixNano())
	g.onKill = func(t *Target) { a.kill(t) }
	g.onMiss = func() {
		a.missAt = a.now
		if a.cfg.MissSound {
			playPCM(a.snd.Miss)
		}
	}
	a.game = g
	a.yaw, a.pitch = 0, 0
	a.parts = a.parts[:0]
	a.pops = a.pops[:0]
	a.lastPts = 0
	a.lastCount = -1
	drainRaw(nil)
	if a.cfg.Countdown == 0 {
		a.state = stPlay
		a.goAt = a.now
	} else {
		a.state = stCountdown
	}
}

func (a *App) kill(t *Target) {
	a.hitAt = a.now
	if a.cfg.HitSound {
		step := 0
		if a.cfg.StreakPitch && a.game != nil {
			step = min(7, max(0, a.game.St.Streak-1))
		}
		playPCM(a.snd.Hit[step])
	}
	g := &a.cfg.Gfx
	if a.game != nil && g.ScorePops {
		if d := int(a.game.St.Points - a.lastPts); d > 0 {
			a.pops = append(a.pops, Pop{P: t.Pos.Add(V3{0, t.R + 0.2, 0}), Text: "+" + strconv.Itoa(d), Life: 0.6})
		}
	}
	if a.game != nil {
		a.lastPts = a.game.St.Points
	}
	n := [4]int{0, 8, 22, 48}[g.Particles]
	spd := float64(g.PartSpeed) / 100
	lifeK := float64(g.PartLife) / 100
	for i := 0; i < n; i++ {
		d := V3{rand.Float64()*2 - 1, rand.Float64()*2 - 1, rand.Float64()*2 - 1}.Norm()
		life := (0.25 + rand.Float64()*0.3) * lifeK
		a.parts = append(a.parts, Particle{P: t.Pos.Add(d.Mul(t.R * 0.8)), V: d.Mul((3 + rand.Float64()*5) * spd), Life: life, Max: life, Grav: g.PartGrav})
	}
	if g.KillRing {
		c := Camera{Yaw: a.yaw, Pitch: a.pitch}
		c.Update()
		r := t.VisR(a.game.T)
		for i := 0; i < 20; i++ {
			s, co := math.Sincos(float64(i) / 20 * 2 * math.Pi)
			d := c.R.Mul(co).Add(c.U.Mul(s))
			life := 0.22 * lifeK
			a.parts = append(a.parts, Particle{P: t.Pos.Add(d.Mul(r)), V: d.Mul(6 * spd), Life: life, Max: life, Ring: true})
		}
	}
}

func (a *App) finish() {
	g := a.game
	acc, _ := g.Acc()
	r := &Result{Mode: g.M, Score: g.Score(), Acc: acc, Hits: g.St.Hits, Misses: g.St.Misses, Expired: g.St.Expired,
		BestStreak: g.St.BestStreak, BestLock: g.St.BestLock, Dur: a.cfg.Duration}
	r.KPS = float64(g.St.Hits) / g.Dur
	if g.St.Hits > 0 {
		r.TTK = g.Dur / float64(g.St.Hits)
	}
	if n := len(g.St.RTs); n > 0 {
		s, b := 0.0, math.Inf(1)
		for _, v := range g.St.RTs {
			s += v
			b = math.Min(b, v)
		}
		r.AvgRT, r.BestRT = s/float64(n), b
	}
	r.PrevBest, r.HadBest = a.sc.Best(g.M.ID, a.cfg.Duration)
	r.NewBest = !r.HadBest || r.Score > r.PrevBest
	extra := r.AvgRT
	if g.M.Track {
		extra = acc
	}
	a.sc.Add(g.M.ID, Run{Score: r.Score, Acc: acc, Hits: r.Hits, Extra: extra, Dur: a.cfg.Duration})
	a.cfg.Save()
	if p := os.Getenv("CMDAIM_DEBUG"); p != "" {
		f, _ := os.OpenFile(p, os.O_APPEND|os.O_CREATE|os.O_WRONLY, 0o644)
		fmt.Fprintf(f, "mode=%s shots=%d hits=%d misses=%d yaw=%.3f pitch=%.3f score=%d latency=%.2fms fps=%.0f audio=%s\n", g.M.ID, g.St.Shots, g.St.Hits, g.St.Misses, a.yaw, a.pitch, r.Score, a.latency, a.fps, audioBackend())
		f.Close()
	}
	a.res = r
	a.state = stResults
}

func (a *App) update(dt float64) {
	live := a.parts[:0]
	for _, p := range a.parts {
		p.Life -= dt
		if p.Life <= 0 {
			continue
		}
		if p.Grav {
			p.V.Y -= 9 * dt
		}
		p.V = p.V.Mul(1 - 2.5*dt)
		p.P = p.P.Add(p.V.Mul(dt))
		live = append(live, p)
	}
	a.parts = live
	lp := a.pops[:0]
	for _, p := range a.pops {
		p.Life -= dt
		p.P.Y += dt * 1.2
		if p.Life > 0 {
			lp = append(lp, p)
		}
	}
	a.pops = lp

	if !a.inGame() {
		return
	}
	g := a.game
	a.aim()
	g.Update(dt)
	if a.state == stCountdown {
		n := int(math.Ceil(-g.T))
		if n != a.lastCount && n > 0 {
			a.lastCount = n
			if a.cfg.CountBeep {
				playPCM(a.snd.Tick)
			}
		}
		if g.T >= 0 {
			a.state = stPlay
			a.goAt = a.now
		}
	}
	if a.state == stPlay && g.T >= g.Dur {
		a.finish()
	}
}
