package main

import "math"

type V3 struct{ X, Y, Z float64 }

func (a V3) Add(b V3) V3      { return V3{a.X + b.X, a.Y + b.Y, a.Z + b.Z} }
func (a V3) Sub(b V3) V3      { return V3{a.X - b.X, a.Y - b.Y, a.Z - b.Z} }
func (a V3) Mul(s float64) V3 { return V3{a.X * s, a.Y * s, a.Z * s} }
func (a V3) Dot(b V3) float64 { return a.X*b.X + a.Y*b.Y + a.Z*b.Z }
func (a V3) Len() float64     { return math.Sqrt(a.Dot(a)) }
func (a V3) Norm() V3 {
	l := a.Len()
	if l == 0 {
		return a
	}
	return a.Mul(1 / l)
}

func clamp(v, lo, hi float64) float64 {
	if v < lo {
		return lo
	}
	if v > hi {
		return hi
	}
	return v
}

func lerp(a, b, t float64) float64 { return a + (b-a)*t }

func smoothstep(e0, e1, x float64) float64 {
	t := clamp((x-e0)/(e1-e0), 0, 1)
	return t * t * (3 - 2*t)
}

func rad(d float64) float64 { return d * math.Pi / 180 }

// raySphere returns the distance along a normalized ray to the sphere, if hit.
func raySphere(o, d, c V3, r float64) (float64, bool) {
	oc := o.Sub(c)
	b := oc.Dot(d)
	cc := oc.Dot(oc) - r*r
	disc := b*b - cc
	if disc < 0 {
		return 0, false
	}
	t := -b - math.Sqrt(disc)
	if t < 0 {
		return 0, false
	}
	return t, true
}

// ---- colour ----

type RGB struct{ R, G, B uint8 }

func rgb(r, g, b int) RGB { return RGB{uint8(r), uint8(g), uint8(b)} }

type fc struct{ r, g, b float64 }

func (c RGB) f() fc { return fc{float64(c.R), float64(c.G), float64(c.B)} }

func (a fc) add(b fc) fc      { return fc{a.r + b.r, a.g + b.g, a.b + b.b} }
func (a fc) mul(s float64) fc { return fc{a.r * s, a.g * s, a.b * s} }
func (a fc) mix(b fc, t float64) fc {
	return fc{a.r + (b.r-a.r)*t, a.g + (b.g-a.g)*t, a.b + (b.b-a.b)*t}
}

func c8(v float64) uint8 {
	if v <= 0 {
		return 0
	}
	if v >= 255 {
		return 255
	}
	return uint8(v + 0.5)
}

func (a fc) rgb() RGB { return RGB{c8(a.r), c8(a.g), c8(a.b)} }

func mixc(a, b RGB, t float64) RGB { return a.f().mix(b.f(), t).rgb() }
func scalec(a RGB, s float64) RGB  { return a.f().mul(s).rgb() }

func rad2deg(r float64) float64  { return r * 180 / math.Pi }
func atan2(y, x float64) float64 { return math.Atan2(y, x) }
func hyp(a, b float64) float64   { return math.Hypot(a, b) }

func sinf(x float64) float64 { return math.Sin(x) }
