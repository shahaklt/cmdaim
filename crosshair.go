package main

import "math"

type pt struct{ X, Y int }

// crosshairPixels returns crosshair pixels relative to the centre. Pixels are
// half-cells (1 wide, 2 per row), so they are roughly square.
func (x Crosshair) vlen() int {
	if x.VLen < 0 {
		return x.Length
	}
	return x.VLen
}

// xhSlot is the palette slot for the crosshair body (swapped for hit/miss flashes).
var xhSlot uint16 = aXhair

func crosshairPixels(x Crosshair) (body, outline []pt) {
	set := map[pt]bool{}
	add := func(dx, dy int) {
		p := pt{dx, dy}
		if !set[p] {
			set[p] = true
			body = append(body, p)
		}
	}
	lo := -(x.Thick - 1) / 2
	hi := lo + x.Thick - 1
	arms := x.Style == 0 || x.Style == 1 || x.Style == 3
	if arms && x.OuterLen > 0 {
		for i := x.OuterGap + 1; i <= x.OuterGap+x.OuterLen; i++ {
			for o := lo; o <= hi; o++ {
				add(i+hi, o)
				add(-i+lo, o)
				add(o, i+hi)
				if x.Style != 3 {
					add(o, -i+lo)
				}
			}
		}
	}
	if arms {
		vl := x.vlen()
		for i := x.Gap + 1; i <= x.Gap+max(x.Length, vl); i++ {
			for o := lo; o <= hi; o++ {
				if i <= x.Gap+x.Length {
					add(i+hi, o)
					add(-i+lo, o)
				}
				if i <= x.Gap+vl {
					add(o, i+hi)
					if x.Style != 3 {
						add(o, -i+lo)
					}
				}
			}
		}
	}
	if x.Style == 1 || x.Style == 2 || x.Style == 5 {
		dlo := -(x.DotSize - 1) / 2
		for dy := dlo; dy < dlo+x.DotSize; dy++ {
			for dx := dlo; dx < dlo+x.DotSize; dx++ {
				add(dx, dy)
			}
		}
	}
	if x.Style == 4 || x.Style == 5 {
		r := float64(x.Radius)
		w := 0.5 + float64(x.Thick-1)*0.5
		n := x.Radius + x.Thick + 1
		for dy := -n; dy <= n; dy++ {
			for dx := -n; dx <= n; dx++ {
				if math.Abs(math.Hypot(float64(dx), float64(dy))-r) < w {
					add(dx, dy)
				}
			}
		}
	}
	if x.Outline {
		os := map[pt]bool{}
		for _, p := range body {
			for dy := -1; dy <= 1; dy++ {
				for dx := -1; dx <= 1; dx++ {
					q := pt{p.X + dx, p.Y + dy}
					if !set[q] && !os[q] {
						os[q] = true
						outline = append(outline, q)
					}
				}
			}
		}
	}
	return
}

// pixLayer composites half-cell pixels (palette slots) over the screen.
type pixLayer map[pt]uint16

func (l pixLayer) put(px, py int, slot uint16) { l[pt{px, py}] = slot }

// apply draws the layer with half-block glyphs. The reticle is the only
// thing on screen that is not plain ASCII / greyscale.
func (l pixLayer) apply(scr *Screen) {
	cells := map[pt]bool{}
	for p := range l {
		cells[pt{p.X, floorDiv(p.Y, 2)}] = true
	}
	for c := range cells {
		top, tok := l[pt{c.X, c.Y * 2}]
		bot, bok := l[pt{c.X, c.Y*2 + 1}]
		var under uint16
		if e := scr.Get(c.X, c.Y); e.Ch == '█' {
			under = e.Attr & 0xF
		}
		switch {
		case tok && bok && top == bot:
			scr.Set(c.X, c.Y, '█', top)
		case tok && bok:
			scr.Set(c.X, c.Y, '▀', top|bot<<4)
		case tok:
			scr.Set(c.X, c.Y, '▀', top|under<<4)
		default:
			scr.Set(c.X, c.Y, '▄', bot|under<<4)
		}
	}
}

func floorDiv(a, b int) int {
	q := a / b
	if (a%b != 0) && (a < 0) {
		q--
	}
	return q
}

// drawCrosshair draws centred on pixel (px, py); scale enlarges for previews.
func drawCrosshair(l pixLayer, px, py int, x Crosshair, scale int) {
	body, outline := crosshairPixels(x)
	put := func(p pt, slot uint16) {
		for sy := 0; sy < scale; sy++ {
			for sx := 0; sx < scale; sx++ {
				l.put(px+p.X*scale+sx-scale/2, py+p.Y*scale+sy-scale/2, slot)
			}
		}
	}
	for _, p := range outline {
		put(p, aOutline)
	}
	for _, p := range body {
		put(p, xhSlot)
	}
}

func drawHitmarker(l pixLayer, px, py int) {
	for i := 3; i <= 5; i++ {
		l.put(px+i, py+i, aWhite)
		l.put(px-i, py+i, aWhite)
		l.put(px+i, py-i, aWhite)
		l.put(px-i, py-i, aWhite)
	}
}

// drawCrosshairCells draws the thin-line / ASCII crosshair on whole cells.
// Horizontal distances are doubled because cells are about twice as tall as wide.
func drawCrosshairCells(scr *Screen, cx, cy int, x Crosshair, hit bool) {
	ascii := x.Glyph == 2
	h, v, cross := '─', '│', '┼'
	switch {
	case ascii && x.Thick >= 2:
		h, v, cross = '=', '|', '#'
	case ascii:
		h, v, cross = '-', '|', '+'
	case x.Thick == 2:
		h, v, cross = '━', '┃', '╋'
	case x.Thick >= 3:
		h, v, cross = '═', '║', '╬'
	}
	attr := xhSlot
	if x.Outline {
		attr |= aOutline << 4
	}
	put := func(px, py int, r rune) { scr.Set(px, py, r, attr) }
	arm := func(gap, n, nv int) {
		for i := 1; i <= n; i++ {
			put(cx+gap*2+i*2-1, cy, h)
			put(cx+gap*2+i*2, cy, h)
			put(cx-gap*2-i*2+1, cy, h)
			put(cx-gap*2-i*2, cy, h)
		}
		for i := 1; i <= nv; i++ {
			put(cx, cy+gap+i, v)
			if x.Style != 3 {
				put(cx, cy-gap-i, v)
			}
		}
	}
	arms := x.Style == 0 || x.Style == 1 || x.Style == 3
	if arms {
		arm(x.Gap, x.Length, x.vlen())
		if x.OuterLen > 0 {
			arm(x.OuterGap, x.OuterLen, x.OuterLen)
		}
	}
	if x.Style == 4 || x.Style == 5 {
		ch := '·'
		if ascii {
			ch = '.'
		}
		r := float64(x.Radius)
		for a := 0.0; a < 2*math.Pi; a += 0.05 {
			px := cx + int(math.Round(r*math.Cos(a)*2))
			py := cy + int(math.Round(r*math.Sin(a)))
			if px != cx || py != cy {
				put(px, py, ch)
			}
		}
	}
	dg := dotGlyphs[x.DotGlyph]
	switch {
	case x.Style == 1 || x.Style == 2 || x.Style == 5:
		if ascii {
			put(cx, cy, dg[1])
		} else {
			put(cx, cy, dg[0])
		}
	case arms && x.Gap == 0 && x.Length > 0 && x.vlen() > 0:
		put(cx, cy, cross)
	}
	if hit {
		for _, d := range [][3]int{{-3, -2, '\\'}, {3, -2, '/'}, {-3, 2, '/'}, {3, 2, '\\'}} {
			scr.Set(cx+d[0], cy+d[1], rune(d[2]), aWhite)
		}
	}
}

// renderCrosshair draws the configured crosshair centred on cell (cx, cy).
func renderCrosshair(scr *Screen, cx, cy int, x Crosshair, hit bool, slot uint16) {
	xhSlot = slot
	defer func() { xhSlot = aXhair }()
	if x.Glyph != 0 {
		drawCrosshairCells(scr, cx, cy, x, hit)
		return
	}
	l := pixLayer{}
	drawCrosshair(l, cx, 2*cy, x, 1)
	if hit {
		drawHitmarker(l, cx, 2*cy)
	}
	l.apply(scr)
}
