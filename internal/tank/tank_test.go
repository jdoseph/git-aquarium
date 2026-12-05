package tank

import (
	"fmt"
	"strings"
	"testing"
	"time"

	"github.com/jdoseph/git-aquarium/internal/gitlog"
	"github.com/mattn/go-runewidth"
)

func TestSizeForBoundaries(t *testing.T) {
	cases := []struct {
		diff int
		want SizeClass
	}{
		{0, SizeSmall}, {20, SizeSmall}, {21, SizeMedium}, {150, SizeMedium},
		{151, SizeLarge}, {800, SizeLarge}, {801, SizeHuge}, {1_000_000, SizeHuge},
	}
	for _, c := range cases {
		if got := SizeFor(c.diff); got != c.want {
			t.Errorf("SizeFor(%d) = %v, want %v", c.diff, got, c.want)
		}
	}
}

func authors(n int) []gitlog.AuthorStat {
	out := make([]gitlog.AuthorStat, n)
	for i := range out {
		out[i] = gitlog.AuthorStat{Name: fmt.Sprintf("A%d", i), Email: fmt.Sprintf("a%d@x.io", i), Commits: 100 - i}
	}
	return out
}

func TestTopAuthorsDistinctLooks(t *testing.T) {
	as := authors(12)
	a := NewAssigner(as)
	species := map[SpeciesID]bool{}
	colors := map[string]bool{}
	for i := 0; i < NumSpecies; i++ {
		l := a.LookFor(as[i].Email)
		if l.Species != SpeciesID(i) || l.Color != Palette[i] {
			t.Errorf("author %d got %+v, want species %d color %s", i, l, i, Palette[i])
		}
		species[l.Species] = true
		colors[string(l.Color)] = true
	}
	if len(species) != NumSpecies || len(colors) != NumSpecies {
		t.Fatalf("top 8 not distinct: %d species, %d colors", len(species), len(colors))
	}
	// Non-top authors fall back to the fnv hash, deterministically.
	for _, au := range as[NumSpecies:] {
		l1, l2 := a.LookFor(au.Email), NewAssigner(as).LookFor(au.Email)
		if l1 != l2 || l1 != HashLook(au.Email) {
			t.Errorf("non-top author %s not deterministic: %+v %+v", au.Email, l1, l2)
		}
	}
	if got := a.LookFor("stranger@x.io"); got != HashLook("stranger@x.io") {
		t.Errorf("unknown author should hash: %+v", got)
	}
}

func TestHashLookKnownValue(t *testing.T) {
	// fnv32a("") = 0x811c9dc5 = 2166136261.
	const h = 2166136261
	l := HashLook("")
	if l.Species != SpeciesID(h%8) || l.Color != Palette[(h/8)%16] {
		t.Fatalf("HashLook(\"\") = %+v", l)
	}
}

func TestPaletteDistinct(t *testing.T) {
	seen := map[string]bool{}
	for _, c := range Palette {
		if seen[string(c)] {
			t.Fatalf("duplicate palette color %s", c)
		}
		seen[string(c)] = true
	}
}

var sizeBounds = [NumSizes]struct{ minH, maxH, minW, maxW int }{
	SizeSmall:  {1, 2, 5, 8},
	SizeMedium: {2, 3, 9, 13},
	SizeLarge:  {3, 4, 14, 19},
	SizeHuge:   {4, 5, 20, 26},
}

func TestSpritesExistAndFit(t *testing.T) {
	for sp := SpeciesID(0); sp < NumSpecies; sp++ {
		for sz := SizeClass(0); sz < NumSizes; sz++ {
			w, h := SpriteSize(sp, sz)
			b := sizeBounds[sz]
			if h < b.minH || h > b.maxH || w < b.minW || w > b.maxW {
				t.Errorf("%s/%s is %dx%d, want %d-%d cols x %d-%d rows", sp, sz, w, h, b.minW, b.maxW, b.minH, b.maxH)
			}
			for _, f := range []Facing{FacingRight, FacingLeft} {
				lines := Sprite(sp, sz, f)
				if len(lines) != h {
					t.Errorf("%s/%s facing %d has %d rows, want %d", sp, sz, f, len(lines), h)
				}
				nonEmpty := false
				for _, l := range lines {
					if len(l) > w {
						t.Errorf("%s/%s row %q wider than %d", sp, sz, l, w)
					}
					if strings.TrimSpace(l) != "" {
						nonEmpty = true
					}
					for _, r := range l {
						if r > 0x7e || r < 0x20 || runewidth.RuneWidth(r) != 1 {
							t.Errorf("%s/%s contains unsafe glyph %q", sp, sz, r)
						}
					}
				}
				if !nonEmpty {
					t.Errorf("%s/%s facing %d is empty", sp, sz, f)
				}
			}
			if strings.Join(Sprite(sp, sz, FacingLeft), "") == strings.Join(Sprite(sp, sz, FacingRight), "") {
				t.Errorf("%s/%s left sprite identical to right", sp, sz)
			}
		}
	}
}

func testHistory(n int) gitlog.History {
	h := gitlog.History{RepoName: "demo", TotalCommits: n * 10, TopAuthors: authors(10)}
	base := time.Date(2020, 1, 1, 0, 0, 0, 0, time.UTC)
	for i := 0; i < n; i++ {
		h.Sampled = append(h.Sampled, gitlog.Commit{
			Hash:      fmt.Sprintf("%040x", i),
			Timestamp: base.Add(time.Duration(i) * 24 * time.Hour),
			Author:    fmt.Sprintf("A%d", i%10),
			Email:     fmt.Sprintf("a%d@x.io", i%10),
			Added:     (i * 97) % 1200,
			Deleted:   i % 7,
		})
	}
	return h
}

func run(h gitlog.History, o Options, frames int) []string {
	t := New(h, o)
	var out []string
	for i := 0; i < frames; i++ {
		if i > 0 {
			t.Step(0.05)
		}
		out = append(out, t.Render(true))
	}
	return out
}

func TestDeterministicRendering(t *testing.T) {
	o := Options{Width: 100, Height: 30, Seed: 42, FixedSeed: true, Speed: 1, Replay: true}
	a := run(testHistory(60), o, 40)
	b := run(testHistory(60), o, 40)
	for i := range a {
		if a[i] != b[i] {
			t.Fatalf("frame %d differs between identical runs", i)
		}
	}
	o.Seed = 43
	c := run(testHistory(60), o, 40)
	if strings.Join(a, "") == strings.Join(c, "") {
		t.Fatal("different seeds produced identical output")
	}
}

func TestFrameDimensions(t *testing.T) {
	for _, sz := range [][2]int{{100, 30}, {80, 24}, {200, 60}, {31, 9}, {10, 4}, {1, 1}} {
		tk := New(testHistory(50), Options{Width: sz[0], Height: sz[1], Seed: 1, Replay: false, Speed: 1})
		for i := 0; i < 30; i++ {
			tk.Step(0.1)
		}
		lines := strings.Split(tk.Render(false), "\n")
		if len(lines) != sz[1] {
			t.Fatalf("%v: got %d lines", sz, len(lines))
		}
		for j, l := range lines {
			if w := runewidth.StringWidth(l); w != sz[0] {
				t.Fatalf("%v: line %d width %d: %q", sz, j, w, l)
			}
		}
	}
}

func TestReplayVsInstant(t *testing.T) {
	h := testHistory(80)
	inst := New(h, Options{Width: 100, Height: 30, Seed: 5, Replay: false, Speed: 1})
	if inst.Hatched != 80 || len(inst.Fish) != 80 {
		t.Fatalf("instant mode hatched %d", inst.Hatched)
	}
	rp := New(h, Options{Width: 100, Height: 30, Seed: 5, Replay: true, Speed: 1})
	if rp.Hatched != 1 {
		t.Fatalf("replay should start with 1 fish, got %d", rp.Hatched)
	}
	prev := rp.Hatched
	for i := 0; i < 400 && !rp.Done(); i++ {
		rp.Step(0.05)
		if rp.Hatched < prev {
			t.Fatal("hatch count decreased")
		}
		prev = rp.Hatched
	}
	if !rp.Done() {
		t.Fatal("replay never finished")
	}
	for i, f := range rp.Fish {
		if f.Commit.Hash != h.Sampled[i].Hash {
			t.Fatalf("fish %d hatched out of chronological order", i)
		}
	}
}

func TestPauseSpeedRestartResize(t *testing.T) {
	tk := New(testHistory(40), Options{Width: 100, Height: 30, Seed: 9, FixedSeed: true, Replay: true, Speed: 1})
	first := tk.Render(false)
	tk.Paused = true
	tk.Step(1)
	tk.Paused = false
	if tk.Render(false) != first {
		t.Fatal("paused tank changed")
	}
	tk.SetSpeed(100)
	if tk.Speed != MaxSpeed {
		t.Fatalf("speed not clamped: %v", tk.Speed)
	}
	tk.SetSpeed(0.01)
	if tk.Speed != MinSpeed {
		t.Fatalf("speed not clamped: %v", tk.Speed)
	}
	tk.SetSpeed(1)
	for i := 0; i < 50; i++ {
		tk.Step(0.05)
	}
	tk.Restart()
	if tk.Render(false) != first {
		t.Fatal("restart with fixed seed should reproduce the first frame")
	}
	for i := 0; i < 200; i++ {
		tk.Step(0.05)
	}
	tk.Resize(40, 12)
	for _, f := range tk.Fish {
		if f.X < 0 || (f.W <= 40 && int(f.X)+f.W > 40) || f.Y < 2 {
			t.Fatalf("fish out of bounds after resize: x=%v y=%v w=%d", f.X, f.Y, f.W)
		}
		if f.H <= 8 && int(f.Y+0.5)+f.H-1 > 12-3 {
			t.Fatalf("fish below swim zone after resize: y=%v h=%d", f.Y, f.H)
		}
	}
	tk.Resize(5, 3)
	tk.Step(0.05)
	_ = tk.Render(true)
	tk.Resize(120, 40)
	tk.Step(0.05)
	if got := len(strings.Split(tk.Render(false), "\n")); got != 40 {
		t.Fatalf("got %d lines after resize", got)
	}
}

func TestHUDContent(t *testing.T) {
	tk := New(testHistory(30), Options{Width: 100, Height: 30, Seed: 3, Replay: false, Speed: 1})
	lines := strings.Split(tk.Render(false), "\n")
	top, bottom := lines[0], lines[29]
	for _, want := range []string{"demo", "2020-01-30", "30/30", "(300 commits)", "1.0x"} {
		if !strings.Contains(top, want) {
			t.Errorf("top HUD %q missing %q", top, want)
		}
	}
	for _, want := range []string{"A0 100", "A1 99", "A2 98", "space:pause", "q:quit"} {
		if !strings.Contains(bottom, want) {
			t.Errorf("bottom HUD %q missing %q", bottom, want)
		}
	}
	if !strings.ContainsAny(lines[1], "~") || !strings.ContainsAny(lines[28], "_") {
		t.Error("missing water surface or seabed")
	}
	tk.Paused = true
	if !strings.Contains(strings.Split(tk.Render(false), "\n")[0], "PAUSED") {
		t.Error("pause badge missing")
	}
}

func TestWideAuthorNamesKeepWidth(t *testing.T) {
	h := testHistory(5)
	h.TopAuthors[0].Name = "山田太郎さんの長い名前です"
	h.Sampled[4].Author = "山田太郎́\x07"
	tk := New(h, Options{Width: 77, Height: 20, Seed: 3, Replay: false, Speed: 1})
	for _, l := range strings.Split(tk.Render(false), "\n") {
		if w := runewidth.StringWidth(l); w != 77 {
			t.Fatalf("line width %d: %q", w, l)
		}
	}
}

func TestEmptyHistoryDoesNotPanic(t *testing.T) {
	tk := New(gitlog.History{RepoName: "x"}, Options{Width: 100, Height: 30, Seed: 1, Replay: true, Speed: 1})
	tk.Step(0.1)
	if !strings.Contains(tk.Render(false), "0/0") {
		t.Fatal("expected 0/0 in HUD")
	}
}

// Both facings must occupy the same columns, otherwise a fish visibly jumps
// sideways every time it turns.
func TestSpriteFacingsShareBounds(t *testing.T) {
	bounds := func(lines []string) (lo, hi int) {
		lo = 1 << 30
		for _, l := range lines {
			if strings.TrimSpace(l) == "" {
				continue
			}
			lo = min(lo, len(l)-len(strings.TrimLeft(l, " ")))
			hi = max(hi, len(strings.TrimRight(l, " ")))
		}
		return lo, hi
	}
	for sp := SpeciesID(0); sp < NumSpecies; sp++ {
		for sz := SizeClass(0); sz < NumSizes; sz++ {
			w, _ := SpriteSize(sp, sz)
			rl, rh := bounds(Sprite(sp, sz, FacingRight))
			ll, lh := bounds(Sprite(sp, sz, FacingLeft))
			if rl != 0 || ll != 0 || rh != w || lh != w {
				t.Errorf("%s/%s: right cols [%d,%d) left cols [%d,%d), want [0,%d)", sp, sz, rl, rh, ll, lh, w)
			}
		}
	}
}

func TestHUDSingularCommitAndQuitHint(t *testing.T) {
	h := testHistory(1)
	h.TotalCommits = 1
	tk := New(h, Options{Width: 100, Height: 30, Seed: 1, Replay: false, Speed: 1})
	out := tk.Render(false)
	if !strings.Contains(out, "(1 commit)") {
		t.Errorf("expected singular \"(1 commit)\" in HUD")
	}
	for _, w := range []int{40, 60, 100} {
		tk := New(testHistory(5), Options{Width: w, Height: 20, Seed: 1, Replay: false, Speed: 1})
		lines := strings.Split(tk.Render(false), "\n")
		if !strings.Contains(lines[len(lines)-1], "q:quit") {
			t.Errorf("width %d: bottom HUD lost q:quit: %q", w, lines[len(lines)-1])
		}
	}
}
