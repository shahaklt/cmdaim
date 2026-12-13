package main

import (
	"math"
	"runtime"
	"sync"
)

// Room bounds (metres). Eye sits at the origin, target wall is +Z.
const (
	rX0, rX1 = -16.0, 16.0
	rY0, rY1 = -3.2, 6.0
	rZ0, rZ1 = -6.0, 16.0
)

type Sphere struct {
	C    V3
	R    float64
	Glow float64
	Dim  bool
}

type Particle struct {
	P, V       V3
	Life, Max  float64
	Grav, Ring bool
}

type Pop struct {
	P    V3
	Text string
	Life float64
}

type Camera struct {
	Pos        V3
	Yaw, Pitch float64 // degrees
	F, R, U    V3
}

func (c *Camera) Update() {
	y, p := rad(c.Yaw), rad(c.Pitch)
	sy, cy := math.Sincos(y)
	sp, cp := math.Sincos(p)
	c.F = V3{sy * cp, sp, cy * cp}
	c.R = V3{cy, 0, -sy}
	c.U = V3{-sy * sp, cp, -cy * sp}
}

// Scene ray-traces brightness only, then turns it into ASCII.
type Scene struct {
	Cam        Camera
	HFov       float64 // horizontal FOV at 16:9, like games
	CellAspect float64 // cell height / width
	Spheres    []Sphere
	Light      V3
	Pure       bool
	Threads    int
	AxisMid    bool // aim through the cell centre (glyph crosshairs)
	G          Gfx
	ramp       string

	kRow, kCol float64
	axX, axY   float64 // optical axis in cell coordinates
	cx, cy     int     // crosshair cell
	W, H       int
	corner     []float32
	center     []float32
	cid, mid   []uint8 // object id per sample (0 = room, i+1 = sphere i)
}

func vfovFromH(h float64) float64 {
	return 2 * math.Atan(math.Tan(rad(h)/2)*9.0/16.0)
}

func (s *Scene) setup(W, H int) {
	s.W, s.H = W, H
	s.cx, s.cy = W/2, H/2
	// axis through the middle of the crosshair cell's top half, so the
	// half-block crosshair's centre pixel sits exactly on it
	s.axX, s.axY = float64(s.cx)+0.5, float64(s.cy)+0.25
	if s.AxisMid {
		s.axY = float64(s.cy) + 0.5
	}
	tanV := math.Tan(vfovFromH(s.HFov) / 2)
	s.kRow = tanV / (float64(H) / 2)
	s.kCol = s.kRow / s.CellAspect
	s.Cam.Update()
	s.ramp = charsets[clampi(s.G.Charset, 0, len(charsets)-1)].Ramp
	if len(s.corner) != (W+1)*(H+1) {
		s.corner = make([]float32, (W+1)*(H+1))
		s.center = make([]float32, W*H)
		s.cid = make([]uint8, (W+1)*(H+1))
		s.mid = make([]uint8, W*H)
	}
}

func (s *Scene) dir(x, y float64) V3 {
	c := &s.Cam
	return c.F.Add(c.R.Mul((x - s.axX) * s.kCol)).Add(c.U.Mul((s.axY - y) * s.kRow))
}

func (s *Scene) threads() int {
	if s.Threads > 0 {
		return s.Threads
	}
	return max(1, min(4, runtime.NumCPU()/2))
}

func parallel(n, workers int, f func(lo, hi int)) {
	if workers <= 1 || n < 16 {
		f(0, n)
		return
	}
	var wg sync.WaitGroup
	chunk := (n + workers - 1) / workers
	for lo := 0; lo < n; lo += chunk {
		hi := min(n, lo+chunk)
		wg.Add(1)
		go func(lo, hi int) {
			defer wg.Done()
			f(lo, hi)
		}(lo, hi)
	}
	wg.Wait()
}

func (s *Scene) Render(scr *Screen) {
	W, H := scr.W, scr.H
	s.setup(W, H)
	eye := s.Cam.Pos
	parallel(H+1, s.threads(), func(lo, hi int) {
		for y := lo; y < hi; y++ {
			for x := 0; x <= W; x++ {
				l, id := s.trace(eye, s.dir(float64(x), float64(y)))
				s.corner[y*(W+1)+x], s.cid[y*(W+1)+x] = float32(l), id
			}
			if y < H && s.G.AA {
				for x := 0; x < W; x++ {
					l, id := s.trace(eye, s.dir(float64(x)+0.5, float64(y)+0.5))
					s.center[y*W+x], s.mid[y*W+x] = float32(l), id
				}
			}
		}
	})
	parallel(H, s.threads(), func(lo, hi int) {
		for y := lo; y < hi; y++ {
			for x := 0; x < W; x++ {
				scr.C[y*W+x] = s.cell(x, y)
			}
		}
	})
}

func (s *Scene) attr(l float64) uint16 {
	if s.Pure {
		return aWhite
	}
	return greys[int(clamp(l, 0, 0.999)*8)]
}

func (s *Scene) rampCh(l float64) uint16 {
	return uint16(s.ramp[int(clamp(l, 0, 0.999)*float64(len(s.ramp)))])
}

// edge glyphs indexed by bright-corner mask (TL=1 TR=2 BL=4 BR=8)
var edgeCh = [16]byte{0, '`', '\'', '"', ',', '[', '/', 0, '.', '\\', ']', 0, '_', 0, 0, 0}

func (s *Scene) cell(x, y int) Cell {
	W := s.W
	tl := float64(s.corner[y*(W+1)+x])
	tr := float64(s.corner[y*(W+1)+x+1])
	bl := float64(s.corner[(y+1)*(W+1)+x])
	br := float64(s.corner[(y+1)*(W+1)+x+1])
	i0, i1 := y*(W+1)+x, (y+1)*(W+1)+x
	var c float64
	var id uint8
	if s.G.AA {
		c, id = float64(s.center[y*W+x]), s.mid[y*W+x]
	} else {
		c, id = (tl+tr+bl+br)/4, s.cid[i0]
	}
	mean := (tl+tr+bl+br)*0.125 + c*0.5
	mx := math.Max(math.Max(math.Max(tl, tr), math.Max(bl, br)), c)
	mn := math.Min(math.Min(math.Min(tl, tr), math.Min(bl, br)), c)
	edge := s.cid[i0] != id || s.cid[i0+1] != id || s.cid[i1] != id || s.cid[i1+1] != id
	if s.G.Edges && edge && mx-mn > 0.12 {
		th := (mx + mn) / 2
		m := 0
		if tl > th {
			m |= 1
		}
		if tr > th {
			m |= 2
		}
		if bl > th {
			m |= 4
		}
		if br > th {
			m |= 8
		}
		if ch := edgeCh[m]; ch != 0 {
			return Cell{uint16(ch), s.attr((mx + mean) / 2)}
		}
	}
	ch := s.rampCh(mean)
	if ch == ' ' {
		return Cell{' ', 0}
	}
	return Cell{ch, s.attr(mean)}
}

// Project maps a world point to a cell.
func (s *Scene) Project(p V3) (int, int, float64, bool) {
	c := &s.Cam
	v := p.Sub(c.Pos)
	z := v.Dot(c.F)
	if z < 0.05 {
		return 0, 0, 0, false
	}
	x := s.axX + v.Dot(c.R)/z/s.kCol
	y := s.axY - v.Dot(c.U)/z/s.kRow
	return int(math.Floor(x)), int(math.Floor(y)), z, true
}

func (s *Scene) trace(o, d V3) (float64, uint8) {
	dd := d.Dot(d)
	dl := math.Sqrt(dd)
	dn := d.Mul(1 / dl)
	best, bi, bcov, bdp2 := math.Inf(1), -1, 0.0, 0.0
	for i := range s.Spheres {
		sp := &s.Spheres[i]
		oc := sp.C.Sub(o)
		tc := oc.Dot(dn)
		if tc <= 0 || tc >= best {
			continue
		}
		dp2 := oc.Dot(oc) - tc*tc
		foot := tc * s.kRow * 0.5
		rr := sp.R + foot*0.5
		if dp2 >= rr*rr {
			continue
		}
		cov := clamp((sp.R-math.Sqrt(dp2))/foot+0.5, 0, 1)
		if cov <= 0 {
			continue
		}
		best, bi, bcov, bdp2 = tc, i, cov, dp2
	}
	if bi < 0 {
		return s.shadeRoom(o, d, dd), 0
	}
	sp := &s.Spheres[bi]
	var p, n V3
	if bcov >= 1 {
		p = o.Add(dn.Mul(best - math.Sqrt(math.Max(0, sp.R*sp.R-bdp2))))
		n = p.Sub(sp.C).Mul(1 / sp.R)
	} else {
		n = o.Add(dn.Mul(best)).Sub(sp.C).Norm()
		p = sp.C.Add(n.Mul(sp.R))
	}
	l := s.shadeSphere(p, n, dn.Mul(-1), sp)
	if bcov < 1 {
		l = lerp(s.shadeRoom(o, d, dd), l, bcov)
		if bcov < 0.5 {
			return l, 0
		}
	}
	return l, uint8(bi + 1)
}

func (s *Scene) shadeSphere(p, n, v V3, sp *Sphere) float64 {
	switch s.G.TStyle {
	case 1: // flat
		l := 0.82 + sp.Glow*0.18
		if sp.Dim {
			l *= 0.5
		}
		return l
	case 2: // hollow ring
		rim := 1 - math.Max(0, n.Dot(v))
		l := 0.03
		if rim > 0.55 {
			l = 0.9 + sp.Glow*0.1
		} else if sp.Glow > 0 {
			l = 0.2
		}
		if sp.Dim {
			l *= 0.5
		}
		return l
	}
	l := s.Light.Sub(p).Norm()
	diff := math.Max(0, n.Dot(l))
	h := l.Add(v).Norm()
	spec := math.Pow(math.Max(0, n.Dot(h)), 30)
	rim := math.Pow(1-math.Max(0, n.Dot(v)), 2)
	l2 := clamp(0.50+0.38*diff+0.5*spec+0.12*rim+sp.Glow*0.35, 0, 1)
	if sp.Dim {
		return l2 * 0.5
	}
	return l2
}

func lineCov(u, sp, foot float64) float64 {
	m := u / sp
	m -= math.Floor(m)
	d := math.Min(m, 1-m) * sp
	w := math.Max(0.05, foot*0.9)
	lo := math.Max(d-foot/2, -w/2)
	hi := math.Min(d+foot/2, w/2)
	if hi <= lo {
		return 0
	}
	return clamp((hi-lo)/foot, 0, 1)
}

func (s *Scene) shadeRoom(o, d V3, dd float64) float64 {
	t, face := math.Inf(1), 0
	try := func(bound, oc, dc float64, f int) {
		if dc == 0 {
			return
		}
		if tt := (bound - oc) / dc; tt > 0 && tt < t {
			t, face = tt, f
		}
	}
	if d.X > 0 {
		try(rX1, o.X, d.X, 3)
	} else {
		try(rX0, o.X, d.X, 2)
	}
	if d.Y > 0 {
		try(rY1, o.Y, d.Y, 1)
	} else {
		try(rY0, o.Y, d.Y, 0)
	}
	if d.Z > 0 {
		try(rZ1, o.Z, d.Z, 4)
	} else {
		try(rZ0, o.Z, d.Z, 5)
	}
	p := o.Add(d.Mul(t))
	dl := math.Sqrt(dd)
	dist := t * dl
	var base float64
	var n V3
	var u, v, sp float64
	switch face {
	case 0:
		base, n, u, v, sp = 0.10, V3{0, 1, 0}, p.X, p.Z, 3
	case 1:
		base, n, u, v, sp = 0.06, V3{0, -1, 0}, p.X, p.Z, 4
	case 2:
		base, n, u, v, sp = 0.14, V3{1, 0, 0}, p.Z, p.Y, 2
	case 3:
		base, n, u, v, sp = 0.14, V3{-1, 0, 0}, p.Z, p.Y, 2
	case 4:
		base, n, u, v, sp = 0.19, V3{0, 0, -1}, p.X, p.Y-rY0, 2
	case 5:
		base, n, u, v, sp = 0.15, V3{0, 0, 1}, p.X, p.Y-rY0, 2
	}
	cosT := math.Abs(n.Dot(d)) / dl
	foot := dist * s.kRow * 0.5 / math.Max(cosT, 0.12)
	cov := 0.0
	if s.G.Grid {
		cov = math.Max(lineCov(u, sp, foot), lineCov(v, sp, foot))
	}
	l := lerp(base, 0.36, cov)

	lv := s.Light.Sub(p)
	ld := lv.Len()
	lam := math.Max(0, n.Dot(lv)/ld)
	inten := 0.66 + 0.5*lam/(1+ld*ld*0.003)
	e := math.Inf(1)
	for _, dd := range [6]float64{p.X - rX0, rX1 - p.X, p.Y - rY0, rY1 - p.Y, p.Z - rZ0, rZ1 - p.Z} {
		if dd > 1e-3 && dd < e {
			e = dd
		}
	}
	inten *= 0.72 + 0.28*smoothstep(0, 2.4, e)
	for i := range s.Spheres {
		if !s.G.Shadows {
			break
		}
		sph := &s.Spheres[i]
		tt := clamp(sph.C.Sub(p).Dot(lv)/(ld*ld), 0, 1)
		cd := sph.C.Sub(p.Add(lv.Mul(tt))).Len()
		pen := sph.R * (0.5 + 1.2*tt)
		occ := smoothstep(sph.R+pen, sph.R-pen*0.5, cd)
		inten *= 1 - 0.6*occ
	}
	l *= inten
	// bright skirting line where walls meet the floor
	if face >= 2 {
		if hy := p.Y - rY0; hy < math.Max(0.10, foot*0.9) {
			l = 0.62
		}
	}
	l *= float64(s.G.Bright) / 100
	if !s.G.Fog {
		return l
	}
	fog := 1 - math.Exp(-dist*0.02)
	return lerp(l, 0.02, fog)
}
