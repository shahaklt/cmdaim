package main

// Cell matches the Win32 CHAR_INFO layout so the buffer is blitted as-is.
type Cell struct {
	Ch   uint16
	Attr uint16
}

// Palette slots. 1..7 + 15 form a grey ramp; 8/9 are the crosshair colours.
const (
	aOutline = 8
	aXhair   = 9
	aWhite   = 15
)

var greys = []uint16{1, 2, 3, 4, 5, 6, 7, 15}

// UI attributes (still strictly greyscale).
const (
	aText  = 15
	aDim   = 6
	aFaint = 4
	aInv   = 0xF0 // black on white
)

const (
	aHit  = 10
	aMiss = 11
)

func palette(xh, outline, hit, miss RGB) [16]RGB {
	var p [16]RGB
	lv := []int{0, 30, 48, 70, 98, 132, 172, 212}
	for i, v := range lv {
		p[i] = rgb(v, v, v)
	}
	for i := 10; i < 15; i++ {
		p[i] = rgb(255, 255, 255)
	}
	p[aOutline] = outline
	p[aXhair] = xh
	p[aHit] = hit
	p[aMiss] = miss
	p[aWhite] = rgb(255, 255, 255)
	return p
}

type Screen struct {
	W, H int
	C, P []Cell
	full bool
}

func (s *Screen) Resize(w, h int) {
	if w == s.W && h == s.H {
		return
	}
	s.W, s.H = w, h
	s.C = make([]Cell, w*h)
	s.P = make([]Cell, w*h)
	s.full = true
}

func (s *Screen) Set(x, y int, ch rune, attr uint16) {
	if x < 0 || y < 0 || x >= s.W || y >= s.H {
		return
	}
	s.C[y*s.W+x] = Cell{uint16(ch), attr}
}

func (s *Screen) Get(x, y int) Cell {
	if x < 0 || y < 0 || x >= s.W || y >= s.H {
		return Cell{}
	}
	return s.C[y*s.W+x]
}

func (s *Screen) Text(x, y int, str string, attr uint16) int {
	n := 0
	for _, r := range str {
		s.Set(x+n, y, r, attr)
		n++
	}
	return n
}

func (s *Screen) Fill(x0, y0, x1, y1 int, ch rune, attr uint16) {
	for y := y0; y < y1; y++ {
		for x := x0; x < x1; x++ {
			s.Set(x, y, ch, attr)
		}
	}
}

// Panel clears a region (opaque black) and draws an ASCII frame.
func (s *Screen) Panel(x, y, w, h int, title string) {
	s.Fill(x, y, x+w, y+h, ' ', aText)
	for i := 1; i < w-1; i++ {
		s.Set(x+i, y, '-', aFaint)
		s.Set(x+i, y+h-1, '-', aFaint)
	}
	for j := 1; j < h-1; j++ {
		s.Set(x, y+j, '|', aFaint)
		s.Set(x+w-1, y+j, '|', aFaint)
	}
	for _, c := range [][2]int{{x, y}, {x + w - 1, y}, {x, y + h - 1}, {x + w - 1, y + h - 1}} {
		s.Set(c[0], c[1], '+', aDim)
	}
	if title != "" {
		s.Text(x+2, y, "[ "+title+" ]", aText)
	}
}

// Flush blits the bounding box of everything that changed in one call
// (the console host's per-call overhead beats any finer-grained diff).
// Flush sends changed cells to the terminal (see flushScreen per platform).
func (s *Screen) Flush() int { return flushScreen(s) }
