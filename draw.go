package main

import (
	"fmt"
	"math"
	"strconv"
	"strings"
)

// ---------------------------------------------------------------- helpers

func (a *App) text(x, y int, s string, attr uint16) { a.scr.Text(x, y, s, attr) }

func (a *App) textR(xr, y int, s string, attr uint16) { a.text(xr-len(s), y, s, attr) }

// textC centres text on a cleared strip so it reads over the scene.
func (a *App) textC(cx, y int, s string, attr uint16) {
	x := cx - len(s)/2
	a.scr.Fill(x-1, y, x+len(s)+1, y+1, ' ', 0)
	a.text(x, y, s, attr)
}

// selRow paints a full-width inverse bar (the only "highlight" in B&W).
func (a *App) selRow(x, y, w int) {
	for i := 0; i < w; i++ {
		c := a.scr.Get(x+i, y)
		a.scr.Set(x+i, y, rune(c.Ch), aInv)
	}
}

func (a *App) region(x0, x1, y int, fn func(bool)) {
	a.regions = append(a.regions, region{x0, x1, y, fn})
}

func fmtDur(s float64) string {
	if s < 0 {
		s = 0
	}
	n := int(math.Ceil(s))
	return fmt.Sprintf("%d:%02d", n/60, n%60)
}

// ---------------------------------------------------------------- frame

func (a *App) setupScene() {
	s := &a.scene
	c := a.cfg
	s.HFov, s.CellAspect, s.Pure, s.Threads = c.FOV, c.CellAspect, c.Pure, c.Threads
	s.AxisMid = c.Crosshair.Glyph != 0
	s.G = c.Gfx
	s.Light = V3{-3.5, 5.2, 3}
	s.Spheres = s.Spheres[:0]
	if a.game != nil && (a.inGame() || a.state == stPause || a.state == stResults ||
		((a.state == stSettings || a.state == stCrosshair) && a.back == stPause) || (a.state == stGraphics && a.gfxBack == stPause)) {
		s.Cam.Yaw, s.Cam.Pitch = a.yaw, a.pitch
		if a.state == stResults {
			return
		}
		g := a.game
		for _, t := range g.Targets {
			glow := 0.0
			if g.M.Track && g.OnTarget && !t.Inactive {
				glow = 1
			}
			s.Spheres = append(s.Spheres, Sphere{t.Pos, t.VisR(g.T), glow, t.Dim})
		}
		return
	}
	// static backdrop for menus (static = no redraws while idle)
	s.Cam.Yaw, s.Cam.Pitch = 5, 1.5
	if a.state == stCrosshair {
		s.Cam.Yaw, s.Cam.Pitch = 1.5, 0.4
	}
	for _, p := range []V3{{-5.5, 1.6, 12}, {-2, -1.2, 11}, {1.2, 2.4, 12.5}, {4.5, 0.2, 11.5}, {0.6, 0.3, 12}, {6.8, 2.8, 13}} {
		s.Spheres = append(s.Spheres, Sphere{C: p, R: 0.5})
	}
}

func (a *App) draw() {
	W, H := a.scr.W, a.scr.H
	a.regions = a.regions[:0]
	if W < 60 || H < 20 {
		a.scr.Fill(0, 0, W, H, ' ', 0)
		a.text(1, 1, "cmdaim needs at least 60x20", aText)
		a.text(1, 2, fmt.Sprintf("current: %dx%d", W, H), aDim)
		a.text(1, 3, "make the window bigger", aDim)
		return
	}
	a.setupScene()
	a.scene.Render(&a.scr)
	a.drawParticles()

	switch a.state {
	case stMenu:
		a.drawMenu()
	case stCountdown, stPlay:
		a.drawHUD()
	case stPause:
		a.drawHUD()
		a.drawPause()
	case stResults:
		a.drawResults()
	case stSettings:
		a.drawSettings()
	case stCrosshair:
		a.drawCrosshairEditor()
	case stGraphics:
		a.drawGraphics()
	}
	if a.cfg.ShowFPS || a.cfg.ShowLatency {
		s := " "
		if a.cfg.ShowFPS {
			s += fmt.Sprintf("%3.0f fps | %dx%d ", a.fps, W, H)
		}
		if a.cfg.ShowLatency {
			if s != " " {
				s += "| "
			}
			s += fmt.Sprintf("input %.1f ms ", a.latency)
		}
		a.textR(W-1, H-1, s, aDim)
	}
}

func (a *App) drawParticles() {
	st := partStyles[a.cfg.Gfx.PartStyle].Glyph
	for _, p := range a.parts {
		x, y, _, ok := a.scene.Project(p.P)
		if !ok {
			continue
		}
		al := p.Life / p.Max
		ch, at := st[2], uint16(5)
		if al > 0.6 {
			ch, at = st[0], aWhite
		} else if al > 0.3 {
			ch, at = st[1], 7
		}
		if p.Ring {
			ch = '.'
			if al > 0.5 {
				ch = 'o'
			}
		}
		if a.cfg.Pure {
			at = aWhite
		}
		a.scr.Set(x, y, ch, at)
	}
	for _, p := range a.pops {
		x, y, _, ok := a.scene.Project(p.P)
		if !ok {
			continue
		}
		at := uint16(aWhite)
		if p.Life < 0.25 {
			at = aDim
		}
		a.text(x-len(p.Text)/2, y, p.Text, at)
	}
}

// big returns ASCII-art scale factors so text is about pct% of screen height.
func (a *App) big(pct float64) (int, int) {
	sy := max(1, int(float64(a.scr.H)*pct/100/7+0.5))
	return sy * 2, sy
}

// bigBox draws big text on a cleared backing box so it stays legible.
func (a *App) bigBox(x, y int, s string, sx, sy int, attr uint16) {
	w := bigWidth(s, sx)
	a.scr.Fill(x-1, y-1, x+w+2, y+7*sy+1, ' ', 0)
	drawBig(&a.scr, x, y, s, sx, sy, '#', attr, false)
}

func (a *App) bigBoxShadow(x, y int, s string, sx, sy int, attr uint16) {
	w := bigWidth(s, sx)
	a.scr.Fill(x-2, y-1, x+w+3, y+7*sy+2, ' ', 0)
	drawBig(&a.scr, x, y, s, sx, sy, '#', attr, true)
}

// ---------------------------------------------------------------- HUD

func (a *App) drawHUD() {
	g := a.game
	W, H := a.scr.W, a.scr.H
	cx, cy := a.scene.cx, a.scene.cy

	gx := &a.cfg.Gfx
	if gx.Progress {
		done := int(clamp(g.now()/g.Dur, 0, 1) * float64(W))
		for x := 0; x < W; x++ {
			if x < done {
				a.scr.Set(x, 0, '=', aDim)
			} else {
				a.scr.Set(x, 0, '-', 2)
			}
		}
	}

	hiRes := H >= 60
	timer := fmtDur(g.Dur - g.now())
	score := strconv.Itoa(g.Score())
	acc, has := g.Acc()
	accs := "--"
	if has {
		accs = fmt.Sprintf("%.0f%%", acc*100)
	}
	accLabel := "ACCURACY"
	if g.M.Track {
		accLabel = "ON TARGET"
	}
	switch {
	case gx.HUD == 2:
	case gx.HUD == 1:
		line := fmt.Sprintf("  %s   %s   %s  ", timer, score, accs)
		a.textC(W/2, 2, line, aDim)
	case hiRes:
		sx, sy := a.big(9)
		top := 2
		a.bigBox(W/2-bigWidth(timer, sx)/2, top, timer, sx, sy, aWhite)
		a.bigBox(3, top, score, sx, sy, aWhite)
		a.bigBox(W-3-bigWidth(accs, sx), top, accs, sx, sy, aWhite)
		ly := top + 7*sy + 1
		a.text(3, ly, " SCORE ", aFaint)
		a.textR(W-3, ly, " "+accLabel+" ", aFaint)
		a.textC(W/2, ly, " "+strings.ToUpper(g.M.Name)+" ", aFaint)
		if !g.M.Track && g.St.Streak >= 5 {
			s := fmt.Sprintf("X%d", g.St.Streak)
			ssx, ssy := a.big(5)
			a.bigBox(W/2-bigWidth(s, ssx)/2, H-2-ssy*7, s, ssx, ssy, aDim)
		}
	default:
		a.scr.Fill(0, 1, W, 4, ' ', 0)
		a.textC(W/2, 2, timer, aWhite)
		a.text(2, 1, "SCORE", aFaint)
		a.text(2, 2, score, aWhite)
		a.textR(W-2, 1, accLabel, aFaint)
		a.textR(W-2, 2, accs, aWhite)
		a.textC(W/2, 3, strings.ToUpper(g.M.Name), aFaint)
		if !g.M.Track && g.St.Streak >= 5 {
			a.textC(W/2, H-2, fmt.Sprintf("x%d streak", g.St.Streak), aDim)
		}
	}

	if g.M.Track && g.Live() {
		w := max(12, W/12)
		fill := int(clamp(g.St.Lock/2.0, 0, 1) * float64(w))
		y := cy + max(3, H/12)
		for i := 0; i < w; i++ {
			ch := '.'
			if i < fill {
				ch = '='
			}
			a.scr.Set(cx-w/2+i, y, ch, aDim)
		}
	}

	if a.state == stCountdown {
		n := max(1, int(math.Ceil(-g.T)))
		s := strconv.Itoa(n)
		sx, sy := a.big(22)
		if !hiRes {
			sx, sy = 2, 1
		}
		drawBig(&a.scr, cx-bigWidth(s, sx)/2, cy-sy*7-max(2, H/14), s, sx, sy, '#', aDim, false)
		a.textC(W/2, cy+max(3, H/10), "GET READY  |  ESC pause  |  R restart", aDim)
	} else if a.now-a.goAt < 0.45 {
		sx, sy := a.big(16)
		if !hiRes {
			sx, sy = 2, 1
		}
		drawBig(&a.scr, cx-bigWidth("GO", sx)/2, cy-sy*7-max(2, H/14), "GO", sx, sy, '#', aWhite, false)
	}

	x := a.cfg.Crosshair
	win := float64(x.HitMs) / 1000
	hit := a.now-a.hitAt < win
	slot := uint16(aXhair)
	if hit && x.HitFx >= 2 {
		slot = aHit
	} else if x.MissFlash && a.now-a.missAt < win && a.missAt > a.hitAt {
		slot = aMiss
	}
	renderCrosshair(&a.scr, cx, cy, x, hit && (x.HitFx == 1 || x.HitFx == 3), slot)
}

func (a *App) drawPause() {
	W, H := a.scr.W, a.scr.H
	opts := a.pauseOpts()
	w, h := 34, len(opts)+6
	x, y := (W-w)/2, (H-h)/2
	a.scr.Panel(x, y, w, h, "PAUSED")
	a.textC(W/2, y+1, a.mode.Name, aDim)
	for i, o := range opts {
		yy := y + 3 + i
		i := i
		a.text(x+5, yy, o.label, aText)
		if i == a.pauseSel {
			a.text(x+3, yy, ">", aText)
			a.selRow(x+2, yy, w-4)
		}
		a.region(x+1, x+w-1, yy, func(click bool) {
			a.pauseSel = i
			if click {
				opts[i].fn()
			}
		})
	}
	a.textC(W/2, y+h-2, "ESC resume | R restart | Q quit", aFaint)
}

// ---------------------------------------------------------------- main menu

func (a *App) drawMenu() {
	W, H := a.scr.W, a.scr.H
	sx := 2
	if W < 96 {
		sx = 1
	}
	title := "CMDAIM"
	a.bigBoxShadow(W/2-bigWidth(title, sx)/2, 1, title, sx, 1, aWhite)
	sub := 9
	a.textC(W/2, sub, "t e r m i n a l   a i m   t r a i n e r", aDim)

	total := min(W-4, 108)
	lx := (W - total) / 2
	listW := 32
	y0 := sub + 2
	ph := min(H-y0-3, len(modes)+5)
	a.scr.Panel(lx, y0, listW, ph, "MODES")

	// build rows (group headers + modes) and scroll so the selection is visible
	type mrow struct {
		head string
		i    int
	}
	var rowsL []mrow
	group, selRow := "", 0
	for i, m := range modes {
		if m.Group != group {
			if group != "" {
				rowsL = append(rowsL, mrow{"", -1})
			}
			group = m.Group
			rowsL = append(rowsL, mrow{group, -1})
		}
		if i == a.modeSel {
			selRow = len(rowsL)
		}
		rowsL = append(rowsL, mrow{"", i})
	}
	avail := ph - 2
	if selRow < a.menuOff+1 {
		a.menuOff = max(0, selRow-1)
	}
	if selRow >= a.menuOff+avail {
		a.menuOff = selRow - avail + 1
	}
	a.menuOff = clampi(a.menuOff, 0, max(0, len(rowsL)-avail))
	if a.menuOff > 0 {
		a.text(lx+listW-4, y0, " ^ ", aDim)
	}
	if a.menuOff+avail < len(rowsL) {
		a.text(lx+listW-4, y0+ph-1, " v ", aDim)
	}
	for r := 0; r < avail && a.menuOff+r < len(rowsL); r++ {
		e := rowsL[a.menuOff+r]
		row := y0 + 1 + r
		if e.i < 0 {
			a.text(lx+2, row, e.head, aFaint)
			continue
		}
		i, m := e.i, modes[e.i]
		key := "  "
		if i < 10 {
			key = strconv.Itoa((i + 1) % 10)
		}
		a.text(lx+4, row, key, aFaint)
		a.text(lx+6, row, m.Name, aText)
		if b, ok := a.sc.Best(m.ID, a.cfg.Duration); ok {
			a.textR(lx+listW-3, row, strconv.Itoa(b), aDim)
		}
		if i == a.modeSel {
			a.text(lx+2, row, ">", aText)
			a.selRow(lx+1, row, listW-2)
		}
		a.region(lx+1, lx+listW-1, row, func(click bool) {
			a.modeSel = i
			if click {
				a.startMode(modes[i])
			}
		})
	}

	dx := lx + listW + 2
	dw := total - listW - 2
	m := modes[a.modeSel]
	a.scr.Panel(dx, y0, dw, ph, m.Group)
	nsx := 1
	if bigWidth(m.Name, 2) < dw-6 {
		nsx = 2
	}
	drawBig(&a.scr, dx+3, y0+2, m.Name, nsx, 1, '#', aWhite, true)
	ty := y0 + 11
	for _, l := range wrap(m.Desc, dw-6) {
		if ty >= y0+ph-6 {
			break
		}
		a.text(dx+3, ty, l, aDim)
		ty++
	}
	ty++
	best, ok := a.sc.Best(m.ID, a.cfg.Duration)
	recent := a.sc.Recent(m.ID, a.cfg.Duration, 30)
	stat := func(x, y int, label, val string, attr uint16) {
		a.text(x, y, label, aFaint)
		a.text(x, y+1, val, attr)
	}
	colW := (dw - 6) / 3
	if ok && ty+1 < y0+ph-1 {
		stat(dx+3, ty, "BEST", strconv.Itoa(best), aWhite)
		stat(dx+3+colW, ty, "LAST", strconv.Itoa(recent[len(recent)-1].Score), aText)
		sum, n := 0, min(10, len(recent))
		for _, r := range recent[len(recent)-n:] {
			sum += r.Score
		}
		stat(dx+3+2*colW, ty, fmt.Sprintf("AVG (%d)", n), strconv.Itoa(sum/n), aText)
		if ty+6 < y0+ph-1 {
			a.drawSpark(dx+3, ty+3, dw-6, recent, false)
		}
	} else if ty+1 < y0+ph-1 {
		stat(dx+3, ty, "BEST", "no runs yet", aDim)
	}
	a.textR(dx+dw-3, y0+ph-2, fmt.Sprintf("%ds round | ENTER to play", a.cfg.Duration), aText)

	a.textC(W/2, H-2, "UP/DN select | ENTER or 1-0 play | O settings | X crosshair | G graphics | ESC quit", aDim)
	a.textC(W/2, H-1, fmt.Sprintf("%s %s | %d dpi | %.1f cm/360 | fov %s | %s res", a.cfg.Game, fnum(a.cfg.Sens, 4),
		a.cfg.DPI, a.cfg.Cm360(), fnum(a.cfg.FOV, 2), strings.ToLower(resolutions[a.cfg.Resolution].Name)), aFaint)
}

// drawSpark draws a 3-row ASCII column chart of recent scores.
func (a *App) drawSpark(x, y, w int, runs []Run, markLast bool) {
	if len(runs) == 0 {
		return
	}
	w -= 9
	if len(runs) > w {
		runs = runs[len(runs)-w:]
	}
	lo, top := math.Inf(1), math.Inf(-1)
	best := 0
	for i, r := range runs {
		lo = math.Min(lo, float64(r.Score))
		top = math.Max(top, float64(r.Score))
		if r.Score >= runs[best].Score {
			best = i
		}
	}
	for i, r := range runs {
		t := 0.5
		if top > lo {
			t = (float64(r.Score) - lo) / (top - lo)
		}
		h := 1 + int(t*5+0.5) // half-rows, 1..6
		ch, at := '|', uint16(aDim)
		if i == best {
			ch, at = '#', aWhite
		}
		if markLast && i == len(runs)-1 {
			ch, at = '@', aWhite
		}
		for row := 0; row < 3; row++ {
			lvl := h - (2-row)*2
			switch {
			case lvl >= 2:
				a.scr.Set(x+i, y+row, ch, at)
			case lvl == 1:
				a.scr.Set(x+i, y+row, '.', at)
			}
		}
	}
	a.text(x+len(runs)+2, y+2, fmt.Sprintf("last %d", len(runs)), aFaint)
}

// ---------------------------------------------------------------- results

func (a *App) drawResults() {
	r := a.res
	W, H := a.scr.W, a.scr.H
	w := min(W-4, 68)
	h := min(H-2, 26)
	x, y := (W-w)/2, (H-h)/2
	a.scr.Panel(x, y, w, h, "RESULTS")
	a.textC(W/2, y+1, fmt.Sprintf("%s | %ds", strings.ToUpper(r.Mode.Name), r.Dur), aDim)

	s := strconv.Itoa(r.Score)
	sx := 2
	if bigWidth(s, 2) > w-4 {
		sx = 1
	}
	drawBig(&a.scr, W/2-bigWidth(s, sx)/2, y+3, s, sx, 1, '#', aWhite, true)
	ly := y + 11
	switch {
	case r.NewBest && r.HadBest:
		a.textC(W/2, ly, fmt.Sprintf("^ NEW PERSONAL BEST (+%d) ^", r.Score-r.PrevBest), aWhite)
	case r.NewBest:
		a.textC(W/2, ly, "first run - personal best set", aText)
	default:
		a.textC(W/2, ly, fmt.Sprintf("best %d  (%d)", r.PrevBest, r.Score-r.PrevBest), aDim)
	}

	type kv struct{ k, v string }
	var st []kv
	if r.Mode.Track {
		st = []kv{{"On target", fmt.Sprintf("%.1f%%", r.Acc*100)}, {"Longest lock", fmt.Sprintf("%.2fs", r.BestLock)}}
	} else {
		st = []kv{
			{"Accuracy", fmt.Sprintf("%.1f%%", r.Acc*100)},
			{"Hits", strconv.Itoa(r.Hits)},
			{"Misses", strconv.Itoa(r.Misses + r.Expired)},
			{"Kills / sec", fmt.Sprintf("%.2f", r.KPS)},
			{"Avg kill time", fmt.Sprintf("%.0f ms", r.TTK*1000)},
			{"Best streak", strconv.Itoa(r.BestStreak)},
		}
		if r.AvgRT > 0 {
			st = append(st, kv{"Avg reaction", fmt.Sprintf("%.0f ms", r.AvgRT*1000)}, kv{"Best reaction", fmt.Sprintf("%.0f ms", r.BestRT*1000)})
		}
	}
	cw := (w - 8) / 2
	sy := ly + 2
	for i, e := range st {
		cx := x + 3 + (i%2)*(cw+2)
		yy := sy + i/2
		a.text(cx, yy, e.k, aDim)
		a.textR(cx+cw, yy, e.v, aText)
		for d := cx + len(e.k) + 1; d < cx+cw-len(e.v)-1; d++ {
			a.scr.Set(d, yy, '.', 2)
		}
	}
	py := sy + (len(st)+1)/2 + 1
	if py+3 <= y+h-2 {
		a.drawSpark(x+3, py, w-6, a.sc.Recent(r.Mode.ID, r.Dur, 50), true)
	}
	a.textC(W/2, y+h-2, "ENTER retry | LEFT/RIGHT other mode | ESC menu | Q quit", aText)
	a.region(x, x+w, y+h-2, func(click bool) {
		if click {
			a.startMode(a.mode)
		}
	})
}

// ---------------------------------------------------------------- settings / crosshair

func (a *App) drawList(m *ListMenu, x, y, w, h int, title string) {
	a.scr.Panel(x, y, w, h, title)
	vis := m.visible()
	m.fix()
	selPos := 0
	for i, idx := range vis {
		if idx == m.Sel {
			selPos = i
		}
	}
	rowsAvail := h - 4
	if selPos < m.Off {
		m.Off = selPos
	}
	if selPos >= m.Off+rowsAvail {
		m.Off = selPos - rowsAvail + 1
	}
	if m.Off > max(0, len(vis)-rowsAvail) {
		m.Off = max(0, len(vis)-rowsAvail)
	}
	for r := 0; r < rowsAvail && m.Off+r < len(vis); r++ {
		idx := vis[m.Off+r]
		it := m.Items[idx]
		yy := y + 1 + r
		if it.Head {
			a.text(x+2, yy, "-- "+it.Label+" --", aFaint)
			continue
		}
		sel := idx == m.Sel
		a.text(x+4, yy, it.Label, aText)
		val := ""
		if it.Val != nil {
			val = it.Val()
		}
		switch {
		case sel && m.Edit:
			cur := " "
			if int(a.now*3)%2 == 0 {
				cur = "_"
			}
			a.textR(x+w-3, yy, "["+m.Buf+cur+"]", aText)
		case sel && it.Adj != nil && it.Set == nil && it.Act == nil:
			a.textR(x+w-3, yy, "< "+val+" >", aText)
		case sel:
			a.textR(x+w-3, yy, val, aText)
		default:
			a.textR(x+w-3, yy, val, aDim)
		}
		if sel {
			a.text(x+2, yy, ">", aText)
			a.selRow(x+1, yy, w-2)
		}
		idx2 := idx
		a.region(x+1, x+w-1, yy, func(click bool) {
			if m.Edit {
				return
			}
			m.Sel = idx2
			if click {
				it := m.Items[idx2]
				if it.Act != nil {
					it.Act()
				} else if it.Set != nil {
					m.Edit, m.Buf = true, ""
				} else if it.Adj != nil {
					it.Adj(1)
				}
			}
		})
	}
	if it := m.Items[m.Sel]; it.Help != "" {
		a.text(x+2, y+h-2, it.Help, aFaint)
	}
}

func (a *App) drawSettings() {
	W, H := a.scr.W, a.scr.H
	w := min(W-4, 80)
	h := min(H-4, len(a.settings.Items)+5)
	x, y := (W-w)/2, max(0, (H-h)/2-1)
	a.drawList(a.settings, x, y, w, h, "SETTINGS")
	c := a.cfg
	var eq []string
	for _, p := range profiles {
		if p.Yaw == 0 || p.Name == c.Game || len(eq) >= 3 {
			continue
		}
		eq = append(eq, fmt.Sprintf("%s %s", p.Name, fnum(c.DegPerCount()/p.Yaw, 3)))
	}
	if y+h+1 < H-1 {
		a.textC(W/2, y+h, fmt.Sprintf(" %.2f cm/360 | %.5f deg/count ", c.Cm360(), c.DegPerCount()), aWhite)
		a.textC(W/2, y+h+1, " = "+strings.Join(eq, " | ")+" ", aDim)
	}
	a.textC(W/2, H-1, "UP/DN move | LEFT/RIGHT change (Shift x10) | type numbers | ESC save & back", aFaint)
	a.textR(W-1, 0, " mouse: "+mouseBackend()+" | audio: "+audioBackend()+" | v"+version+" ", aFaint)
}

func (a *App) drawCrosshairEditor() {
	W, H := a.scr.W, a.scr.H
	cx, cy := a.scene.cx, a.scene.cy
	x := a.cfg.Crosshair

	w := min(42, W/2-8)
	h := min(H-4, len(a.xhair.Items)+5)
	a.drawList(a.xhair, 2, 2, w, h, "CROSSHAIR")

	// zoom preview on dark + light halves
	pw, ph := min(32, W-cx-6), min(18, H-6)
	px, py := W-pw-2, 2
	a.scr.Panel(px, py, pw, ph, "ZOOM")
	ix0, iy0, ix1, iy1 := px+1, py+1, px+pw-1, py+ph-1
	mid := (ix0 + ix1) / 2
	for yy := iy0; yy < iy1; yy++ {
		for xx := mid; xx < ix1; xx++ {
			a.scr.Set(xx, yy, '█', 7)
		}
	}
	if x.Glyph == 0 {
		body, outline := crosshairPixels(x)
		ext := 1
		for _, p := range append(body, outline...) {
			ext = max(ext, max(abs(p.X), abs(p.Y)))
		}
		room := min(ix1-ix0, 2*(iy1-iy0))/2 - 1
		scale := clampi(room/(ext+1), 1, 6)
		l := pixLayer{}
		drawCrosshair(l, mid, iy0+iy1, x, scale)
		l.apply(&a.scr)
	} else {
		// glyph crosshairs can't be magnified; show them on dark and light
		renderCrosshair(&a.scr, (ix0+mid)/2, (iy0+iy1)/2, x, false, aXhair)
		renderCrosshair(&a.scr, (mid+ix1)/2, (iy0+iy1)/2, x, false, aXhair)
	}

	// real size at screen centre
	renderCrosshair(&a.scr, cx, cy, x, false, aXhair)
	a.textC(cx, cy+6, "actual size at this font", aFaint)
	a.textC(W/2, H-1, "UP/DN move | LEFT/RIGHT change | type numbers for RGB | ESC save & back", aFaint)
}

func abs(v int) int {
	if v < 0 {
		return -v
	}
	return v
}

func (a *App) drawGraphics() {
	W, H := a.scr.W, a.scr.H
	w := min(W-4, 76)
	h := min(H-4, len(a.gfx.Items)+5)
	x, y := (W-w)/2, max(0, (H-h)/2-1)
	a.drawList(a.gfx, x, y, w, h, "GRAPHICS")
	a.textC(W/2, H-1, "UP/DN move | LEFT/RIGHT change | changes show behind the panel | ESC save & back", aFaint)
}
