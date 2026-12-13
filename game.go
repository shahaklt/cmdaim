package main

import (
	"math"
	"math/rand"
	"strings"
)

const wallD = 12.0 // distance of the target plane

type Target struct {
	Pos, Vel V3
	Goal     V3
	R        float64
	Born     float64
	Expire   float64 // 0 = never
	Cell     int
	Center   bool
	Lit      float64
	Timer    float64
	W, WGoal float64
	Shrink   bool    // radius shrinks to 0 at Expire
	Inactive bool    // switch-track decoy (dim, not scored)
	Parent   *Target // body part that follows a head
	Off      V3      // offset from Parent
	Dim      bool    // drawn darker (bodies)
}

// VisR is the radius used for both drawing and hit tests (pop-in / fade-out).
func (t *Target) VisR(now float64) float64 {
	age := now - t.Born
	s := 1.0
	if age >= 0 && age < 0.09 {
		x := age / 0.09
		s = 1 + 2.2*(x-1)*(x-1)*(x-1) + 1.2*(x-1)*(x-1) // ease-out-back
		s = clamp(s, 0.05, 1.15)
	}
	if t.Shrink && t.Expire > t.Born {
		return t.R * s * clamp((t.Expire-now)/(t.Expire-t.Born), 0.02, 1)
	}
	if t.Expire > 0 {
		left := t.Expire - now
		if left < 0.18 {
			s *= clamp(left/0.18, 0.05, 1)
		}
	}
	return t.R * s
}

type Stats struct {
	Shots, Hits, Misses, Expired int
	Points                       float64
	Streak, BestStreak           int
	OnTime, TrackTime            float64
	Lock, BestLock               float64
	RTs                          []float64
}

type Mode struct {
	ID, Name, Group, Desc string
	Track                 bool
	Setup                 func(g *Game)
	Tick                  func(g *Game, dt float64)
	Hit                   func(g *Game, t *Target)
}

type Game struct {
	M        *Mode
	T        float64 // <0 during countdown
	Dur      float64
	Targets  []*Target
	St       Stats
	rng      *rand.Rand
	nextAt   float64
	Eye, Dir V3
	OnTarget bool
	SizeMul  float64
	onKill   func(t *Target)
	onMiss   func()
}

func (g *Game) Live() bool { return g.T >= 0 }
func (g *Game) now() float64 {
	if g.T < 0 {
		return 0
	}
	return g.T
}

func (g *Game) rf(a, b float64) float64 { return a + g.rng.Float64()*(b-a) }

func (g *Game) add(p V3, r float64) *Target {
	t := &Target{Pos: p, R: r * g.SizeMul, Born: g.T, Cell: -1}
	g.Targets = append(g.Targets, t)
	return t
}

func (g *Game) remove(t *Target) {
	for i, x := range g.Targets {
		if x == t {
			g.Targets = append(g.Targets[:i], g.Targets[i+1:]...)
			return
		}
	}
}

func gridPos(cols, rows int, sp float64, cell int) V3 {
	c, r := cell%cols, cell/cols
	return V3{(float64(c) - float64(cols-1)/2) * sp, (float64(rows-1)/2-float64(r))*sp + 0.3, wallD}
}

func (g *Game) spawnGrid(cols, rows int, sp, r float64, avoid int) *Target {
	used := map[int]bool{avoid: true}
	for _, t := range g.Targets {
		used[t.Cell] = true
	}
	free := []int{}
	for i := 0; i < cols*rows; i++ {
		if !used[i] {
			free = append(free, i)
		}
	}
	if len(free) == 0 {
		return nil
	}
	c := free[g.rng.Intn(len(free))]
	t := g.add(gridPos(cols, rows, sp, c), r)
	t.Cell = c
	return t
}

func gridMode(id, name, desc string, cols, rows, count int, sp, r float64) *Mode {
	return &Mode{ID: id, Name: name, Group: "CLICKING", Desc: desc,
		Setup: func(g *Game) {
			for i := 0; i < count; i++ {
				g.spawnGrid(cols, rows, sp, r, -1)
			}
		},
		Hit: func(g *Game, t *Target) {
			g.spawnGrid(cols, rows, sp, r, t.Cell)
		},
	}
}

func (g *Game) bounce(t *Target, dt float64, x, y0, y1, z0, z1 float64) {
	t.Pos = t.Pos.Add(t.Vel.Mul(dt))
	if t.Pos.X < -x && t.Vel.X < 0 || t.Pos.X > x && t.Vel.X > 0 {
		t.Vel.X = -t.Vel.X
	}
	if t.Pos.Y < y0 && t.Vel.Y < 0 || t.Pos.Y > y1 && t.Vel.Y > 0 {
		t.Vel.Y = -t.Vel.Y
	}
	if t.Pos.Z < z0 && t.Vel.Z < 0 || t.Pos.Z > z1 && t.Vel.Z > 0 {
		t.Vel.Z = -t.Vel.Z
	}
}

func (g *Game) randVel(speed float64) V3 {
	a := g.rf(0, 2*math.Pi)
	return V3{math.Cos(a) * speed, math.Sin(a) * speed * 0.6, g.rf(-0.3, 0.3) * speed}
}

var modes = []*Mode{
	gridMode("gridlock", "Gridlock", "Three big targets on a 4x4 wall grid. Clear them as fast as you can; a new one pops up for every kill. Speed + target switching.", 4, 4, 3, 1.75, 0.55),
	gridMode("tilerush", "Tile Rush", "Small targets packed on a wide 6x4 grid, three at a time. Short precise flicks between tight tiles.", 6, 4, 3, 1.2, 0.31),
	gridMode("sixgrid", "Sixgrid", "Six small targets on a 5x5 grid. Plan your path and keep the rhythm going.", 5, 5, 6, 1.3, 0.36),
	{ID: "spider", Name: "Spider", Group: "CLICKING", Desc: "Hit the centre target, then flick out to a random target around it, and back. Flick + reset.",
		Setup: func(g *Game) {
			t := g.add(V3{0, 0.3, wallD}, 0.5)
			t.Center = true
		},
		Hit: func(g *Game, t *Target) {
			if t.Center {
				a := g.rf(0, 2*math.Pi)
				d := g.rf(2.6, 5.4)
				g.add(V3{math.Cos(a) * d * 1.25, 0.3 + math.Sin(a)*d*0.6, wallD}, 0.42)
			} else {
				n := g.add(V3{0, 0.3, wallD}, 0.5)
				n.Center = true
			}
		}},
	{ID: "microflick", Name: "Microflick", Group: "CLICKING", Desc: "One tiny target at a time, close to the last. Pure micro-adjustment precision.",
		Setup: func(g *Game) { g.add(V3{0, 0.3, wallD}, 0.17) },
		Hit: func(g *Game, t *Target) {
			for i := 0; i < 20; i++ {
				p := V3{g.rf(-3.6, 3.6), g.rf(-1.6, 2.2), wallD}
				if p.Sub(t.Pos).Len() > 0.9 || i == 19 {
					g.add(p, 0.17)
					return
				}
			}
		}},
	{ID: "reflex", Name: "Reflex", Group: "CLICKING", Desc: "A single target flashes up anywhere and vanishes after 0.9s. Measures reaction time and flick accuracy.",
		Setup: func(g *Game) { g.nextAt = 0.4 },
		Tick: func(g *Game, dt float64) {
			if !g.Live() {
				return
			}
			if len(g.Targets) == 0 && g.T >= g.nextAt {
				t := g.add(V3{g.rf(-7, 7), g.rf(-2.2, 3.2), wallD}, 0.45)
				t.Expire = g.T + 0.9
			}
			for _, t := range g.Targets {
				if t.Expire > 0 && g.T >= t.Expire {
					g.remove(t)
					g.St.Expired++
					g.St.Streak = 0
					g.nextAt = g.T + g.rf(0.3, 0.9)
					if g.onMiss != nil {
						g.onMiss()
					}
					break
				}
			}
		},
		Hit: func(g *Game, t *Target) {
			g.nextAt = g.T + g.rf(0.3, 0.9)
		}},
	{ID: "motion", Name: "Motion", Group: "CLICKING", Desc: "Three targets drifting and bouncing around the room. Lead and click.",
		Setup: func(g *Game) {
			for i := 0; i < 3; i++ {
				t := g.add(V3{g.rf(-5, 5), g.rf(-1.5, 2.5), g.rf(10, 13)}, 0.5)
				t.Vel = g.randVel(g.rf(2.4, 4.2))
			}
		},
		Tick: func(g *Game, dt float64) {
			if !g.Live() {
				return
			}
			for _, t := range g.Targets {
				g.bounce(t, dt, 6.5, -2.2, 3.4, 9.5, 14)
			}
		},
		Hit: func(g *Game, t *Target) {
			n := g.add(V3{g.rf(-5.5, 5.5), g.rf(-1.8, 2.8), g.rf(10, 13)}, 0.5)
			n.Vel = g.randVel(g.rf(2.4, 4.2))
		}},
	{ID: "strafe", Name: "Strafe Track", Group: "TRACKING", Track: true, Desc: "Keep your crosshair on a target that strafes left/right with random direction changes and the odd jump. Just aim, no clicking.",
		Setup: func(g *Game) {
			t := g.add(V3{0, 0, wallD}, 0.6)
			t.W = 1
			t.Timer = 0.5
		},
		Tick: func(g *Game, dt float64) {
			if !g.Live() || len(g.Targets) == 0 {
				return
			}
			t := g.Targets[0]
			t.Timer -= dt
			if t.Timer <= 0 {
				t.W = -t.W
				t.Timer = g.rf(0.22, 0.95)
				if t.Pos.Y <= 0.001 && g.rng.Float64() < 0.18 {
					t.Vel.Y = 5.2
				}
			}
			if t.Pos.X > 6 {
				t.W = -1
			} else if t.Pos.X < -6 {
				t.W = 1
			}
			goal := t.W * 4.6
			t.Vel.X += clamp(goal-t.Vel.X, -48*dt, 48*dt)
			t.Vel.Y -= 15 * dt
			t.Pos = t.Pos.Add(t.Vel.Mul(dt))
			if t.Pos.Y < 0 {
				t.Pos.Y, t.Vel.Y = 0, 0
			}
		}},
	{ID: "orbit", Name: "Orbit Track", Group: "TRACKING", Track: true, Desc: "Track a target looping an ellipse with smooth speed changes and surprise reversals.",
		Setup: func(g *Game) {
			t := g.add(V3{4.6, 0.3, wallD}, 0.55)
			t.W, t.WGoal = 1.0, 1.0
		},
		Tick: func(g *Game, dt float64) {
			if !g.Live() || len(g.Targets) == 0 {
				return
			}
			t := g.Targets[0]
			t.Timer -= dt
			if t.Timer <= 0 {
				t.Timer = g.rf(0.6, 1.8)
				t.WGoal = g.rf(0.6, 1.45)
				if g.rng.Float64() < 0.35 {
					t.WGoal = -math.Copysign(t.WGoal, t.W)
				} else {
					t.WGoal = math.Copysign(t.WGoal, t.W)
				}
			}
			t.W += clamp(t.WGoal-t.W, -3*dt, 3*dt)
			t.Goal.X += t.W * dt
			a := t.Goal.X
			t.Pos = V3{math.Cos(a) * 4.6, 0.3 + math.Sin(a)*2.2, wallD}
		}},
	{ID: "airtrack", Name: "Air Track", Group: "TRACKING", Track: true, Desc: "A target floating freely in 3D space, swerving toward random waypoints. Smooth all-direction tracking.",
		Setup: func(g *Game) {
			t := g.add(V3{0, 0.5, 11}, 0.55)
			t.Goal = t.Pos
		},
		Tick: func(g *Game, dt float64) {
			if !g.Live() || len(g.Targets) == 0 {
				return
			}
			t := g.Targets[0]
			t.Timer -= dt
			if t.Timer <= 0 || t.Goal.Sub(t.Pos).Len() < 0.8 {
				t.Goal = V3{g.rf(-6.5, 6.5), g.rf(-2, 3.6), g.rf(8.5, 14)}
				t.Timer = g.rf(0.5, 1.6)
			}
			want := t.Goal.Sub(t.Pos).Norm().Mul(4.4)
			acc := want.Sub(t.Vel)
			if l := acc.Len(); l > 16*dt {
				acc = acc.Mul(16 * dt / l)
			}
			t.Vel = t.Vel.Add(acc)
			t.Pos = t.Pos.Add(t.Vel.Mul(dt))
		}},
}

func findMode(s string) *Mode {
	s = strings.ToLower(strings.ReplaceAll(s, " ", ""))
	for _, m := range modes {
		if m.ID == s || strings.ToLower(strings.ReplaceAll(m.Name, " ", "")) == s {
			return m
		}
	}
	for _, m := range modes {
		if strings.HasPrefix(m.ID, s) {
			return m
		}
	}
	return nil
}

func newGame(m *Mode, dur, countdown, size float64, seed int64) *Game {
	g := &Game{M: m, T: -countdown, Dur: dur, SizeMul: size, rng: rand.New(rand.NewSource(seed))}
	m.Setup(g)
	return g
}

// Shoot fires along the current view ray (g.Eye, g.Dir).
func (g *Game) Shoot() *Target {
	if !g.Live() || g.M.Track {
		return nil
	}
	g.St.Shots++
	var hit *Target
	best := math.Inf(1)
	for _, t := range g.Targets {
		if d, ok := raySphere(g.Eye, g.Dir, t.Pos, t.VisR(g.T)); ok && d < best {
			best, hit = d, t
		}
	}
	if hit == nil || hit.Parent != nil {
		g.St.Misses++
		g.St.Streak = 0
		if g.onMiss != nil {
			g.onMiss()
		}
		return nil
	}
	g.St.Hits++
	g.St.Streak++
	if g.St.Streak > g.St.BestStreak {
		g.St.BestStreak = g.St.Streak
	}
	switch {
	case g.M.ID == "reflex" || g.M.ID == "wideflick":
		rt := g.T - hit.Born
		g.St.RTs = append(g.St.RTs, rt)
		g.St.Points += 100 + math.Max(0, 700-rt*1000)
	case hit.Shrink:
		g.St.Points += 100 + 150*clamp((hit.Expire-g.T)/(hit.Expire-hit.Born), 0, 1)
	default:
		g.St.Points += 100 + 60*clamp(1-(g.T-math.Max(hit.Born, 0))/1.3, 0, 1)
	}
	g.remove(hit)
	for i := 0; i < len(g.Targets); i++ {
		if g.Targets[i].Parent == hit {
			g.Targets = append(g.Targets[:i], g.Targets[i+1:]...)
			i--
		}
	}
	if g.onKill != nil {
		g.onKill(hit)
	}
	g.M.Hit(g, hit)
	return hit
}

func (g *Game) Update(dt float64) {
	g.T += dt
	if g.M.Tick != nil {
		g.M.Tick(g, dt)
	}
	if g.M.Track && g.Live() {
		on := false
		for _, t := range g.Targets {
			if t.Inactive {
				continue
			}
			if _, ok := raySphere(g.Eye, g.Dir, t.Pos, t.VisR(g.T)); ok {
				on = true
			}
		}
		g.OnTarget = on
		g.St.TrackTime += dt
		if on {
			g.St.OnTime += dt
			g.St.Lock += dt
			if g.St.Lock > g.St.BestLock {
				g.St.BestLock = g.St.Lock
			}
		} else {
			g.St.Lock = 0
		}
	}
}

func (g *Game) Acc() (float64, bool) {
	if g.M.Track {
		if g.St.TrackTime <= 0 {
			return 0, false
		}
		return g.St.OnTime / g.St.TrackTime, true
	}
	den := g.St.Hits + g.St.Misses + g.St.Expired
	if den == 0 {
		return 0, false
	}
	return float64(g.St.Hits) / float64(den), true
}

func (g *Game) Score() int {
	acc, _ := g.Acc()
	if g.M.Track {
		return int(acc*10000 + 0.5)
	}
	return int(g.St.Points*(0.4+0.6*acc) + 0.5)
}
