package tank

import (
	"fmt"
	"math"
	"sort"
	"strconv"
	"strings"
	"unicode"

	"github.com/charmbracelet/lipgloss"
	"github.com/jdoseph/git-aquarium/internal/gitlog"
	"github.com/mattn/go-runewidth"
)

// Cell is one character cell of the off-screen frame buffer.
type Cell struct {
	Rune  rune // 0 = continuation of a preceding wide rune
	FG    lipgloss.Color
	BG    lipgloss.Color
	Bold  bool
	Faint bool
}

type style struct {
	FG, BG      lipgloss.Color
	Bold, Faint bool
}

func (c Cell) style() style { return style{c.FG, c.BG, c.Bold, c.Faint} }

// Grid is a Width×Height cell buffer.
type Grid struct {
	W, H  int
	Cells []Cell
}

// NewGrid returns a blank grid.
func NewGrid(w, h int) *Grid {
	g := &Grid{W: w, H: h, Cells: make([]Cell, w*h)}
	for i := range g.Cells {
		g.Cells[i].Rune = ' '
	}
	return g
}

func (g *Grid) in(x, y int) bool { return x >= 0 && y >= 0 && x < g.W && y < g.H }

// Set writes one cell if it is within bounds.
func (g *Grid) Set(x, y int, c Cell) {
	if g.in(x, y) {
		g.Cells[y*g.W+x] = c
	}
}

// At returns a pointer to a cell (nil when out of bounds).
func (g *Grid) At(x, y int) *Cell {
	if !g.in(x, y) {
		return nil
	}
	return &g.Cells[y*g.W+x]
}

// Fill paints a row span with a style and blank runes.
func (g *Grid) FillRow(y int, s style) {
	for x := 0; x < g.W; x++ {
		g.Set(x, y, Cell{Rune: ' ', FG: s.FG, BG: s.BG, Bold: s.Bold, Faint: s.Faint})
	}
}

// Text writes s starting at (x, y) and returns the next x. Wide runes take two
// cells; zero-width and control runes are dropped; nothing is written past
// maxX (exclusive).
func (g *Grid) Text(x, y int, s string, st style, maxX int) int {
	if maxX > g.W {
		maxX = g.W
	}
	for _, r := range s {
		if unicode.IsControl(r) {
			r = ' '
		}
		w := runewidth.RuneWidth(r)
		if w == 0 {
			continue
		}
		if x+w > maxX {
			break
		}
		g.Set(x, y, Cell{Rune: r, FG: st.FG, BG: st.BG, Bold: st.Bold, Faint: st.Faint})
		if w == 2 {
			g.Set(x+1, y, Cell{Rune: 0, FG: st.FG, BG: st.BG})
		}
		x += w
	}
	return x
}

// TextWidth is the display width of s as Text would draw it.
func TextWidth(s string) int {
	n := 0
	for _, r := range s {
		if unicode.IsControl(r) {
			n++
			continue
		}
		n += runewidth.RuneWidth(r)
	}
	return n
}

// Truncate shortens s to at most w cells, adding "~" when cut.
func Truncate(s string, w int) string {
	if TextWidth(s) <= w {
		return s
	}
	if w <= 0 {
		return ""
	}
	var b strings.Builder
	n := 0
	for _, r := range s {
		rw := runewidth.RuneWidth(r)
		if unicode.IsControl(r) {
			rw = 1
		}
		if n+rw > w-1 {
			break
		}
		b.WriteRune(r)
		n += rw
	}
	b.WriteRune('~')
	return b.String()
}

// String serializes the grid. With color, SGR sequences are emitted only when
// the style changes between adjacent cells.
func (g *Grid) String(color bool) string {
	var b strings.Builder
	b.Grow(g.W * g.H * 4)
	for y := 0; y < g.H; y++ {
		if y > 0 {
			b.WriteByte('\n')
		}
		cur := style{}
		for x := 0; x < g.W; x++ {
			c := g.Cells[y*g.W+x]
			if c.Rune == 0 {
				continue
			}
			if color {
				if s := c.style(); s != cur {
					b.WriteString(sgr(s))
					cur = s
				}
			}
			b.WriteRune(c.Rune)
		}
		if color && cur != (style{}) {
			b.WriteString("\x1b[0m")
		}
	}
	return b.String()
}

func sgr(s style) string {
	var b strings.Builder
	b.WriteString("\x1b[0")
	if s.Bold {
		b.WriteString(";1")
	}
	if s.Faint {
		b.WriteString(";2")
	}
	if s.FG != "" {
		b.WriteString(";38;5;")
		b.WriteString(string(s.FG))
	}
	if s.BG != "" {
		b.WriteString(";48;5;")
		b.WriteString(string(s.BG))
	}
	b.WriteByte('m')
	return b.String()
}

// Theme colors.
const (
	hudBG      lipgloss.Color = "236"
	hudFG      lipgloss.Color = "252"
	hudDim     lipgloss.Color = "245"
	hudAccent  lipgloss.Color = "87"
	hudDate    lipgloss.Color = "222"
	hudPaused  lipgloss.Color = "203"
	hudPlay    lipgloss.Color = "120"
	eyeColor   lipgloss.Color = "231"
	bubbleNew  lipgloss.Color = "73"
	bubbleOld  lipgloss.Color = "116"
	surfaceHi  lipgloss.Color = "123"
	surfaceMid lipgloss.Color = "38"
	surfaceLo  lipgloss.Color = "31"
)

// MinWidth and MinHeight are the smallest tank that renders a scene.
const (
	MinWidth  = 30
	MinHeight = 9
)

// Render composites the whole scene into a Width×Height string.
func (t *Tank) Render(color bool) string {
	return t.Compose().String(color)
}

// Compose draws every layer into a fresh grid.
func (t *Tank) Compose() *Grid {
	g := NewGrid(max(0, t.Width), max(0, t.Height))
	if t.Width < MinWidth || t.Height < MinHeight {
		msg := fmt.Sprintf("tank too small (%dx%d)", t.Width, t.Height)
		if t.Width > 0 && t.Height > 0 {
			msg = Truncate(msg, t.Width)
			g.Text(max(0, (t.Width-TextWidth(msg))/2), t.Height/2, msg, style{FG: hudAccent}, t.Width)
		}
		return g
	}
	t.drawSurface(g)
	t.drawSeabed(g)

	order := make([]int, len(t.Fish))
	for i := range order {
		order[i] = i
	}
	sort.SliceStable(order, func(a, b int) bool { return t.Fish[order[a]].Depth < t.Fish[order[b]].Depth })

	t.drawSeaweed(g)
	t.drawBubbles(g)
	for _, i := range order {
		t.drawFish(g, &t.Fish[i])
	}
	t.drawTopHUD(g)
	t.drawBottomHUD(g)
	return g
}

func (t *Tank) drawSurface(g *Grid) {
	ph := t.Time
	for x := 0; x < g.W; x++ {
		fx := float64(x)
		v := math.Sin(fx*0.32-ph*2.1) + 0.6*math.Sin(fx*0.11+ph*1.3)
		c := Cell{Rune: '~', FG: surfaceMid}
		switch {
		case v > 0.9:
			c = Cell{Rune: '~', FG: surfaceHi, Bold: true}
		case v < -0.9:
			c = Cell{Rune: '-', FG: surfaceLo}
		case v < -0.3:
			c = Cell{Rune: '~', FG: surfaceLo}
		}
		g.Set(x, 1, c)
	}
}

func hash32(x int) uint32 {
	h := uint32(x)*2654435761 ^ 0x9e3779b9
	h ^= h >> 15
	h *= 2246822519
	h ^= h >> 13
	return h
}

func (t *Tank) drawSeabed(g *Grid) {
	y := t.Height - 2
	for x := 0; x < g.W; x++ {
		h := hash32(x+int(t.Seed%9973)) % 100
		c := Cell{Rune: '_', FG: "137"}
		switch {
		case h < 10:
			c = Cell{Rune: '.', FG: "180"}
		case h < 17:
			c = Cell{Rune: ',', FG: "180"}
		case h < 21:
			c = Cell{Rune: 'o', FG: "244"}
		case h < 24:
			c = Cell{Rune: '_', FG: "180"}
		}
		g.Set(x, y, c)
	}
}

func (t *Tank) drawSeaweed(g *Grid) {
	base := t.swimBottom()
	for _, s := range t.Seaweeds {
		flip := int(math.Floor(t.Time*1.6 + s.Phase))
		for i := 0; i < s.Height; i++ {
			y := base - i
			if y < t.swimTop() {
				break
			}
			x := s.X
			r := '('
			if (i+flip)%2 != 0 {
				r = ')'
				x++
			}
			c := Cell{Rune: r, FG: s.Color}
			if i == s.Height-1 {
				c.Bold = true
			}
			g.Set(x, y, c)
		}
	}
}

func (t *Tank) drawBubbles(g *Grid) {
	for _, b := range t.Bubbles {
		x, y := int(math.Round(b.X)), int(math.Round(b.Y))
		if y < t.swimTop() || y > t.swimBottom() {
			continue
		}
		fg := bubbleNew
		if b.Glyph == 'O' {
			fg = bubbleOld
		}
		g.Set(x, y, Cell{Rune: b.Glyph, FG: fg})
	}
}

func (t *Tank) drawFish(g *Grid, f *Fish) {
	lines := Sprite(f.Species, f.Size, f.Facing)
	x0 := int(math.Round(f.X))
	y0 := int(math.Round(f.Y))
	bold := f.Depth == 2 || f.Age < 0.8
	for dy, line := range lines {
		y := y0 + dy
		if y < t.swimTop() || y > t.swimBottom() {
			continue
		}
		first := strings.IndexFunc(line, func(r rune) bool { return r != ' ' })
		if first < 0 {
			continue
		}
		for dx := first; dx < len(line); dx++ {
			r := rune(line[dx])
			c := Cell{Rune: r, FG: f.Color, Bold: bold, Faint: f.Depth == 0 && f.Age >= 0.8}
			if r == 'o' {
				c.FG, c.Bold = eyeColor, !c.Faint
			}
			g.Set(x0+dx, y, c)
		}
	}
}

func (t *Tank) drawTopHUD(g *Grid) {
	base := style{FG: hudFG, BG: hudBG}
	g.FillRow(0, base)
	W := g.W

	// Right-aligned speed / pause badge.
	badge := fmt.Sprintf(" > %sx ", fmtSpeed(t.Speed))
	bst := style{FG: "16", BG: hudPlay, Bold: true}
	if t.Paused {
		badge = " || PAUSED "
		bst = style{FG: "16", BG: hudPaused, Bold: true}
	}
	bx := W - TextWidth(badge)
	g.Text(bx, 0, badge, bst, W)
	limit := bx - 1

	x := g.Text(1, 0, "><> ", style{FG: hudAccent, BG: hudBG, Bold: true}, limit)
	x = g.Text(x, 0, Truncate(t.History.RepoName, 24), style{FG: "231", BG: hudBG, Bold: true}, limit)

	date := "----------"
	c, ok := t.CurrentCommit()
	if ok && !c.Timestamp.IsZero() {
		date = c.Timestamp.UTC().Format("2006-01-02")
	}
	x = g.Text(x, 0, "  ", base, limit)
	x = g.Text(x, 0, date, style{FG: hudDate, BG: hudBG, Bold: true}, limit)

	count := fmt.Sprintf("  %d/%d", t.Hatched, len(t.History.Sampled))
	x = g.Text(x, 0, count, style{FG: hudFG, BG: hudBG, Bold: true}, limit)
	noun := "commits"
	if t.History.TotalCommits == 1 {
		noun = "commit"
	}
	x = g.Text(x, 0, fmt.Sprintf(" (%s %s)", commas(t.History.TotalCommits), noun), style{FG: hudDim, BG: hudBG}, limit)

	// Latest hatchling, if it fits.
	if ok {
		hash := c.Hash
		if len(hash) > 7 {
			hash = hash[:7]
		}
		look := t.LookFor(c.Email)
		info := fmt.Sprintf("+%d -%d", c.Added, c.Deleted)
		room := limit - x - 2
		name := c.Author
		need := 2 + len(hash) + 1 + TextWidth(info) + 1
		if room-need >= 6 {
			name = Truncate(name, min(18, room-need))
			x = g.Text(x, 0, "  ", base, limit)
			x = g.Text(x, 0, hash, style{FG: hudDim, BG: hudBG}, limit)
			x = g.Text(x, 0, " ", base, limit)
			x = g.Text(x, 0, name, style{FG: look.Color, BG: hudBG, Bold: true}, limit)
			x = g.Text(x, 0, " ", base, limit)
			x = g.Text(x, 0, fmt.Sprintf("+%d", c.Added), style{FG: "114", BG: hudBG}, limit)
			x = g.Text(x, 0, " ", base, limit)
			g.Text(x, 0, fmt.Sprintf("-%d", c.Deleted), style{FG: "174", BG: hudBG}, limit)
		}
	}
}

func (t *Tank) drawBottomHUD(g *Grid) {
	y := g.H - 1
	base := style{FG: hudFG, BG: hudBG}
	g.FillRow(y, base)
	W := g.W

	type hint struct{ key, desc string }
	hints := []hint{{"space", "pause"}, {"+/-", "speed"}, {"r", "restart"}, {"q", "quit"}}
	hintsW := func(hs []hint) int {
		n := 0
		for _, h := range hs {
			n += TextWidth(h.key) + 1 + TextWidth(h.desc) + 1
		}
		return n
	}
	// Drop hints until authors get a reasonable share, keeping q:quit (the
	// last hint) for as long as possible.
	for len(hints) > 1 && hintsW(hints) > W/2 {
		hints = append(hints[:len(hints)-2], hints[len(hints)-1])
	}
	if hintsW(hints) > W/2 {
		hints = nil
	}
	hx := W - hintsW(hints)
	x := hx
	for _, h := range hints {
		x = g.Text(x, y, h.key, style{FG: "231", BG: hudBG, Bold: true}, W)
		x = g.Text(x, y, ":", style{FG: hudDim, BG: hudBG}, W)
		x = g.Text(x, y, h.desc, style{FG: hudDim, BG: hudBG}, W)
		x = g.Text(x, y, " ", base, W)
	}

	// Leaderboard: pick the name format that fits the most authors (max 5).
	limit := hx - 2
	top := t.History.TopAuthors
	if len(top) > 5 {
		top = top[:5]
	}
	type format struct {
		name func(string) string
		gap  int
	}
	full := func(n string) string { return Truncate(n, 16) }
	short := func(n string) string { return Truncate(shortName(n), 14) }
	first := func(n string) string { return Truncate(firstWord(n), 8) }
	formats := []format{{full, 2}, {short, 2}, {short, 1}, {first, 1}}
	entryW := func(f format, a gitlog.AuthorStat) int {
		return 4 + TextWidth(f.name(a.Name)) + 1 + len(commas(a.Commits)) + f.gap
	}
	best, bestN := 0, -1
	for fi, f := range formats {
		n, w := 0, 1
		for _, a := range top {
			w += entryW(f, a)
			if w-f.gap > limit {
				break
			}
			n++
		}
		if n > bestN {
			best, bestN = fi, n
		}
		if n == len(top) {
			break
		}
	}
	f := formats[best]
	x = 1
	for i, a := range top {
		if i >= bestN {
			break
		}
		look := t.LookFor(a.Email)
		x = g.Text(x, y, "><> ", style{FG: look.Color, BG: hudBG, Bold: true}, limit)
		x = g.Text(x, y, f.name(a.Name), style{FG: hudFG, BG: hudBG}, limit)
		x = g.Text(x, y, " "+commas(a.Commits), style{FG: hudDim, BG: hudBG}, limit)
		x = g.Text(x, y, strings.Repeat(" ", f.gap), base, limit)
	}
}

// shortName turns "Christian Rocha" into "Christian R.".
func shortName(s string) string {
	fs := strings.Fields(s)
	if len(fs) < 2 {
		return s
	}
	last := []rune(fs[len(fs)-1])
	return fs[0] + " " + string(last[0]) + "."
}

func firstWord(s string) string {
	s = strings.TrimSpace(s)
	if i := strings.IndexAny(s, " \t"); i > 0 {
		return s[:i]
	}
	return s
}

func fmtSpeed(s float64) string {
	if s == math.Trunc(s) {
		return strconv.FormatFloat(s, 'f', 1, 64)
	}
	str := strconv.FormatFloat(s, 'f', 2, 64)
	str = strings.TrimRight(str, "0")
	return str
}

func commas(n int) string {
	s := strconv.Itoa(n)
	if n < 0 {
		return s
	}
	for i := len(s) - 3; i > 0; i -= 3 {
		s = s[:i] + "," + s[i:]
	}
	return s
}
