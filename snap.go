package main

// Debug helper: renders a frame offline to a text file so layouts can be
// checked without a console.
//   aim --snap out.txt <state> <mode> <cols> <rows> [seconds]

import (
	"encoding/json"
	"fmt"
	"os"
	"strconv"
	"strings"
)

func snapshot(args []string) {
	if len(args) < 5 {
		fmt.Println("usage: --snap out.png state mode cols rows [t]")
		return
	}
	cols, _ := strconv.Atoi(args[3])
	rows, _ := strconv.Atoi(args[4])
	t := 1.0
	if len(args) > 5 {
		t, _ = strconv.ParseFloat(args[5], 64)
	}
	noPersist = true
	cfg := defaultConfig()
	if j := os.Getenv("CMDAIM_CFG"); j != "" {
		json.Unmarshal([]byte(j), cfg)
	}
	if len(args) > 6 {
		g, _ := strconv.Atoi(args[6])
		cfg.Crosshair.Glyph = g
		cfg.Crosshair.Style = 1
	}
	sc := &Scores{Runs: map[string][]Run{}}
	m := findMode(args[2])
	for i := 0; i < 25; i++ {
		sc.Runs[m.ID] = append(sc.Runs[m.ID], Run{Score: 6000 + (i*937)%3000, Dur: 60})
	}
	a := newApp(cfg, sc)
	a.scr.Resize(cols, rows)
	a.now = t
	switch args[1] {
	case "menu":
		a.modeSel = indexOf(m)
	case "settings":
		a.state = stSettings
	case "crosshair":
		a.state = stCrosshair
	case "banner":
		a.startMode(m)
		a.update(t)
		a.yaw, a.pitch = 2, 3.5
		a.goAt = -100
	case "graphics":
		a.state = stGraphics
	default:
		a.startMode(m)
		a.yaw, a.pitch = 3, 1
		steps := int(t * 120)
		for i := 0; i < steps; i++ {
			a.now += 1.0 / 120
			a.update(1.0 / 120)
			if i%40 == 0 && a.state == stPlay {
				a.aim()
				a.game.Shoot()
			}
			if a.state == stPlay && len(a.game.Targets) > 0 && i%40 == 20 {
				// snap aim to a target to simulate hits
				p := a.game.Targets[0].Pos
				a.yaw = rad2deg(atan2(p.X, p.Z))
				a.pitch = rad2deg(atan2(p.Y, hyp(p.X, p.Z)))
				a.aim()
				a.game.Shoot()
			}
		}
		switch args[1] {
		case "pause":
			a.pause()
		case "results":
			a.finish()
		}
	}
	a.draw()
	if args[1] == "banner" {
		W := a.scr.W
		sx, sy := 3, 2
		title := "CMDAIM"
		tw := bigWidth(title, sx)
		ty := 3
		a.scr.Fill(W/2-tw/2-3, ty-2, W/2+tw/2+4, ty+7*sy+5, ' ', 0)
		drawBig(&a.scr, W/2-tw/2, ty, title, sx, sy, '#', aWhite, true)
		a.textC(W/2, ty+7*sy+2, "an ASCII aim trainer that lives in your terminal", aDim)
		a.textC(W/2, ty+7*sy+3, "windows  -  macos  -  linux", aFaint)
		renderCrosshair(&a.scr, a.scene.cx, a.scene.cy, a.cfg.Crosshair, false, aXhair)
	}
	if strings.HasSuffix(args[0], ".svg") {
		x := a.cfg.Crosshair
		os.WriteFile(args[0], []byte(screenSVG(&a.scr, palette(x.Color, x.OutlineColor, x.HitColor, x.MissColor))), 0o644)
		fmt.Println("wrote", args[0])
		return
	}
	var sb strings.Builder
	for y := 0; y < rows; y++ {
		for x := 0; x < cols; x++ {
			c := a.scr.C[y*cols+x]
			r := rune(c.Ch)
			if c.Ch == 0 {
				r = ' '
			}
			sb.WriteRune(r)
		}
		sb.WriteByte('\n')
	}
	os.WriteFile(args[0], []byte(sb.String()), 0o644)
	fmt.Println("wrote", args[0], "state", a.state)
}

func indexOf(m *Mode) int {
	for i, x := range modes {
		if x == m {
			return i
		}
	}
	return 0
}

// screenSVG renders the cell grid as an SVG "screenshot" (used for the README).
func screenSVG(scr *Screen, pal [16]RGB) string {
	const cw, chh = 8.4, 17.0
	W, H := scr.W, scr.H
	hex := func(c RGB) string { return fmt.Sprintf("#%02x%02x%02x", c.R, c.G, c.B) }
	var b strings.Builder
	fmt.Fprintf(&b, `<svg xmlns="http://www.w3.org/2000/svg" width="%.0f" height="%.0f" viewBox="0 0 %.1f %.1f">`, float64(W)*cw, float64(H)*chh, float64(W)*cw, float64(H)*chh)
	b.WriteString(`<rect width="100%" height="100%" fill="#000"/>`)
	b.WriteString(`<g font-family="ui-monospace,SFMono-Regular,Menlo,Consolas,'DejaVu Sans Mono',monospace" font-size="14" xml:space="preserve" style="white-space:pre">`)
	for y := 0; y < H; y++ {
		ty := float64(y)*chh + 13
		for x := 0; x < W; {
			c := scr.C[y*W+x]
			fg, bg := pal[c.Attr&0xF], pal[(c.Attr>>4)&0xF]
			// block glyphs become exact rectangles
			if c.Ch == '\u2580' || c.Ch == '\u2584' || c.Ch == '\u2588' {
				px, py := float64(x)*cw, float64(y)*chh
				top, bot := bg, bg
				switch c.Ch {
				case '\u2580':
					top = fg
				case '\u2584':
					bot = fg
				default:
					top, bot = fg, fg
				}
				fmt.Fprintf(&b, `<rect x="%.1f" y="%.1f" width="%.1f" height="%.1f" fill="%s"/>`, px, py, cw+0.3, chh/2+0.3, hex(top))
				fmt.Fprintf(&b, `<rect x="%.1f" y="%.1f" width="%.1f" height="%.1f" fill="%s"/>`, px, py+chh/2, cw+0.3, chh/2+0.3, hex(bot))
				x++
				continue
			}
			if c.Ch == ' ' && (c.Attr>>4)&0xF != 0 {
				fmt.Fprintf(&b, `<rect x="%.1f" y="%.1f" width="%.1f" height="%.1f" fill="%s"/>`, float64(x)*cw, float64(y)*chh, cw+0.3, chh+0.3, hex(bg))
			}
			if c.Ch == 0 || c.Ch == ' ' {
				x++
				continue
			}
			// run of same-attribute printable cells
			x0 := x
			var run strings.Builder
			for x < W {
				d := scr.C[y*W+x]
				if d.Attr != c.Attr || d.Ch == 0 || d.Ch == ' ' || d.Ch == '\u2580' || d.Ch == '\u2584' || d.Ch == '\u2588' {
					break
				}
				if (d.Attr>>4)&0xF != 0 {
					fmt.Fprintf(&b, `<rect x="%.1f" y="%.1f" width="%.1f" height="%.1f" fill="%s"/>`, float64(x)*cw, float64(y)*chh, cw+0.3, chh+0.3, hex(pal[(d.Attr>>4)&0xF]))
				}
				r := rune(d.Ch)
				switch r {
				case '<':
					run.WriteString("&lt;")
				case '>':
					run.WriteString("&gt;")
				case '&':
					run.WriteString("&amp;")
				default:
					run.WriteRune(r)
				}
				x++
			}
			txt := strings.TrimRight(run.String(), " ")
			if txt != "" {
				fmt.Fprintf(&b, `<text x="%.1f" y="%.1f" fill="%s" textLength="%.1f" lengthAdjust="spacingAndGlyphs">%s</text>`,
					float64(x0)*cw, ty, hex(fg), float64(len([]rune(txt)))*cw, txt)
			}
		}
	}
	b.WriteString("</g></svg>")
	return b.String()
}
