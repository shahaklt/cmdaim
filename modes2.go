package main

import "math"

// Extra drills. Appended to the mode list in init(), keeping clicking modes
// before tracking modes so the menu groups stay together.

func (g *Game) waypoint(t *Target, dt, speed, accel float64, lo, hi V3, tmin, tmax float64) {
	t.Timer -= dt
	if t.Timer <= 0 || t.Goal.Sub(t.Pos).Len() < 0.6 {
		t.Goal = V3{g.rf(lo.X, hi.X), g.rf(lo.Y, hi.Y), g.rf(lo.Z, hi.Z)}
		t.Timer = g.rf(tmin, tmax)
	}
	want := t.Goal.Sub(t.Pos).Norm().Mul(speed)
	acc := want.Sub(t.Vel)
	if l := acc.Len(); l > accel*dt {
		acc = acc.Mul(accel * dt / l)
	}
	t.Vel = t.Vel.Add(acc)
	t.Pos = t.Pos.Add(t.Vel.Mul(dt))
}

// strafeX moves a target left/right with random direction changes (ADAD).
func (g *Game) strafeX(t *Target, dt, speed, bound float64) {
	t.Timer -= dt
	if t.Timer <= 0 {
		t.W = -t.W
		t.Timer = g.rf(0.25, 1.0)
	}
	if t.Pos.X > bound {
		t.W = -1
	} else if t.Pos.X < -bound {
		t.W = 1
	}
	t.Vel.X += clamp(t.W*speed-t.Vel.X, -40*dt, 40*dt)
	t.Pos.X += t.Vel.X * dt
}

func (g *Game) spawnBot() {
	k := g.SizeMul
	head := g.add(V3{g.rf(-6, 6), 0.1, wallD}, 0.2)
	head.W = 1
	if g.rng.Intn(2) == 0 {
		head.W = -1
	}
	head.Timer = g.rf(0.3, 1.0)
	for _, part := range []struct{ y, r float64 }{{-0.42, 0.3}, {-0.95, 0.34}, {-1.5, 0.32}, {-2.05, 0.26}} {
		off := V3{0, part.y * k, 0}
		p := g.add(head.Pos.Add(off), part.r)
		p.Parent, p.Off, p.Dim = head, off, true
	}
}

func (g *Game) spawnShrink() {
	t := g.add(V3{g.rf(-5.5, 5.5), g.rf(-2, 2.8), wallD}, 0.62)
	t.Shrink = true
	t.Expire = math.Max(g.T, 0) + 1.5
}

func (g *Game) spawnWide(side float64) {
	th := rad(g.rf(15, 70)) * side
	ph := rad(g.rf(-12, 22))
	g.add(V3{math.Sin(th) * math.Cos(ph) * 12, math.Sin(ph) * 12, math.Cos(th) * math.Cos(ph) * 12}, 0.45)
}

func (g *Game) spawnCluster() {
	c := V3{g.rf(-5, 5), g.rf(-1.4, 2.4), wallD}
	var pts []V3
	for tries := 0; len(pts) < 4 && tries < 200; tries++ {
		a, d := g.rf(0, 2*math.Pi), g.rf(0, 1.4)
		p := V3{c.X + math.Cos(a)*d*1.3, c.Y + math.Sin(a)*d, wallD}
		ok := true
		for _, q := range pts {
			if p.Sub(q).Len() < 0.8 {
				ok = false
			}
		}
		if ok {
			pts = append(pts, p)
		}
	}
	for _, p := range pts {
		g.add(p, 0.3)
	}
}

func (g *Game) spawnStrafer() {
	t := g.add(V3{g.rf(-5, 5), g.rf(-1.5, 2.4), wallD}, 0.42)
	t.W = 1
	if g.rng.Intn(2) == 0 {
		t.W = -1
	}
	t.Timer = g.rf(0.2, 0.8)
}

var extraClick = []*Mode{
	gridMode("gridmini", "Gridlock Mini", "Gridlock with small targets: the same speed drill, now with a precision tax.", 4, 4, 3, 1.75, 0.3),
	{ID: "burst", Name: "Burst", Group: "CLICKING", Desc: "Tight clusters of four small targets. Clear the whole cluster and a new one appears somewhere else. Fast micro-corrections plus a flick between clusters.",
		Setup: func(g *Game) { g.spawnCluster() },
		Hit: func(g *Game, t *Target) {
			if len(g.Targets) == 0 {
				g.spawnCluster()
			}
		}},
	{ID: "shrink", Name: "Shrink", Group: "CLICKING", Desc: "Two targets that shrink away in 1.5s. Hit them early for more points; let one vanish and it counts as a miss. Speed under pressure.",
		Setup: func(g *Game) { g.spawnShrink(); g.spawnShrink() },
		Tick: func(g *Game, dt float64) {
			if !g.Live() {
				for _, t := range g.Targets {
					t.Born, t.Expire = 0, 1.5
				}
				return
			}
			for i := 0; i < len(g.Targets); i++ {
				if t := g.Targets[i]; g.T >= t.Expire {
					g.remove(t)
					i--
					g.St.Expired++
					g.St.Streak = 0
					if g.onMiss != nil {
						g.onMiss()
					}
					g.spawnShrink()
				}
			}
		},
		Hit: func(g *Game, t *Target) { g.spawnShrink() }},
	{ID: "wideflick", Name: "Wide Flick", Group: "CLICKING", Desc: "One target at a time, anywhere in a 140 degree arc, often behind your shoulder. Big turns, then stop dead. Tracks reaction time.",
		Setup: func(g *Game) { g.spawnWide(1) },
		Hit: func(g *Game, t *Target) {
			side := -math.Copysign(1, t.Pos.X)
			if g.rng.Float64() < 0.3 {
				side = -side
			}
			g.spawnWide(side)
		}},
	{ID: "headline", Name: "Headline", Group: "CLICKING", Desc: "Strafing bodies with small heads. Only headshots count; hitting the body is a miss. Crosshair placement at head height.",
		Setup: func(g *Game) { g.spawnBot(); g.spawnBot() },
		Tick: func(g *Game, dt float64) {
			if !g.Live() {
				return
			}
			for _, t := range g.Targets {
				if t.Parent == nil {
					g.strafeX(t, dt, 2.2, 7)
				}
			}
			for _, t := range g.Targets {
				if t.Parent != nil {
					t.Pos = t.Parent.Pos.Add(t.Off)
				}
			}
		},
		Hit: func(g *Game, t *Target) { g.spawnBot() }},
	{ID: "strafeclick", Name: "Strafe Click", Group: "CLICKING", Desc: "Two targets strafing left and right with sudden direction changes. Click them, don't track them: time the shot on the stop.",
		Setup: func(g *Game) { g.spawnStrafer(); g.spawnStrafer() },
		Tick: func(g *Game, dt float64) {
			if !g.Live() {
				return
			}
			for _, t := range g.Targets {
				g.strafeX(t, dt, 4.2, 6.5)
			}
		},
		Hit: func(g *Game, t *Target) { g.spawnStrafer() }},
}

var extraTrack = []*Mode{
	{ID: "switchtrack", Name: "Switch Track", Group: "TRACKING", Track: true, Desc: "Three floating targets; only the bright one counts and it changes every 1-2.5s. Track, spot the switch, snap over.",
		Setup: func(g *Game) {
			for i := 0; i < 3; i++ {
				t := g.add(V3{float64(i-1) * 4, g.rf(-0.5, 1.5), g.rf(11, 13)}, 0.5)
				t.Goal, t.Inactive, t.Dim = t.Pos, i != 1, i != 1
			}
			g.nextAt = 1.5
		},
		Tick: func(g *Game, dt float64) {
			if !g.Live() {
				return
			}
			for _, t := range g.Targets {
				g.waypoint(t, dt, 3.2, 10, V3{-6.5, -1.8, 10}, V3{6.5, 3.2, 14}, 0.6, 1.8)
			}
			if g.T >= g.nextAt {
				cur := 0
				for i, t := range g.Targets {
					if !t.Inactive {
						cur = i
					}
				}
				nx := (cur + 1 + g.rng.Intn(len(g.Targets)-1)) % len(g.Targets)
				for i, t := range g.Targets {
					t.Inactive, t.Dim = i != nx, i != nx
				}
				g.nextAt = g.T + g.rf(1.0, 2.5)
			}
		}},
	{ID: "closetrack", Name: "Close Track", Group: "TRACKING", Track: true, Desc: "A target darting around just a few metres away. Huge angular speed with sharp changes: reactive close-range tracking.",
		Setup: func(g *Game) {
			t := g.add(V3{0, 0, 6.5}, 0.42)
			t.Goal = t.Pos
		},
		Tick: func(g *Game, dt float64) {
			if !g.Live() || len(g.Targets) == 0 {
				return
			}
			g.waypoint(g.Targets[0], dt, 6.5, 32, V3{-3.5, -1.6, 5}, V3{3.5, 2.2, 8}, 0.25, 0.8)
		}},
}

func init() {
	var click, track []*Mode
	for _, m := range modes {
		if m.Group == "TRACKING" {
			track = append(track, m)
		} else {
			click = append(click, m)
		}
	}
	click = append(click, extraClick...)
	track = append(track, extraTrack...)
	modes = append(click, track...)
}
