package tank

import (
	"math"
	"math/rand"

	"github.com/charmbracelet/lipgloss"
	"github.com/jdoseph/git-aquarium/internal/gitlog"
)

// Speed limits for the simulation multiplier.
const (
	MinSpeed = 0.25
	MaxSpeed = 8.0
)

// Fish is one swimming commit.
type Fish struct {
	Commit   gitlog.Commit
	Species  SpeciesID
	Size     SizeClass
	Color    lipgloss.Color
	X, Y     float64 // Top-left sprite anchor in cell coordinates
	VX       float64 // Horizontal velocity (cells/sec); sign determines L/R facing
	BobPhase float64 // Vertical sine-wave drift phase
	Depth    int     // Z-order layer (0=back .. 2=front)

	Facing  Facing
	Cruise  float64 // Cruising speed magnitude (cells/sec)
	Dir     float64 // Desired direction: +1 right, -1 left
	BaseY   float64 // Vertical center line before bobbing
	TargetY float64 // Slowly drifted-toward base line
	Age     float64 // Seconds since hatching
	W, H    int     // Sprite dimensions
}

// Bubble is a rising air bubble.
type Bubble struct {
	X, Y, VY float64
	Glyph    rune
	Phase    float64
	Age      float64
}

// Seaweed is a swaying plant anchored on the seabed.
type Seaweed struct {
	X, Height int
	Phase     float64
	Color     lipgloss.Color
}

// Tank is the whole aquarium state.
type Tank struct {
	Width, Height int
	History       gitlog.History
	Fish          []Fish
	Bubbles       []Bubble
	Seaweeds      []Seaweed
	Hatched       int     // Index into History.Sampled
	Speed         float64 // Hatch & swim multiplier (clamped 0.25..8.0)
	Paused        bool
	Tick          int64
	RNG           *rand.Rand

	Time      float64 // Simulated seconds (speed-scaled)
	Replay    bool
	Seed      int64
	FixedSeed bool

	looks      *Assigner
	hatchAccum float64
	vents      []int
}

// Options configures a new Tank.
type Options struct {
	Width, Height int
	Seed          int64
	FixedSeed     bool // Restart reseeds with Seed when true
	Speed         float64
	Replay        bool
}

// New builds a tank from a history.
func New(h gitlog.History, o Options) *Tank {
	t := &Tank{
		History:   h,
		Width:     o.Width,
		Height:    o.Height,
		Speed:     ClampSpeed(o.Speed),
		Replay:    o.Replay,
		Seed:      o.Seed,
		FixedSeed: o.FixedSeed,
		looks:     NewAssigner(h.TopAuthors),
	}
	t.reset(rand.New(rand.NewSource(o.Seed)))
	return t
}

// ClampSpeed limits a speed multiplier to [MinSpeed, MaxSpeed].
func ClampSpeed(s float64) float64 {
	if s <= 0 || math.IsNaN(s) {
		return 1
	}
	return math.Max(MinSpeed, math.Min(MaxSpeed, s))
}

func (t *Tank) reset(rng *rand.Rand) {
	t.RNG = rng
	t.Fish = t.Fish[:0]
	t.Bubbles = t.Bubbles[:0]
	t.Hatched = 0
	t.Tick = 0
	t.Time = 0
	t.hatchAccum = 0
	t.layoutScenery()
	if t.Replay {
		t.hatchNext()
	} else {
		for t.Hatched < len(t.History.Sampled) {
			t.hatchNext()
		}
	}
}

// Restart replays history from commit 0. With a fixed seed the replay is
// identical to the first run.
func (t *Tank) Restart() {
	if t.FixedSeed {
		t.reset(rand.New(rand.NewSource(t.Seed)))
		return
	}
	t.reset(rand.New(rand.NewSource(t.RNG.Int63())))
}

// LookFor exposes the author → look mapping (used by the HUD).
func (t *Tank) LookFor(email string) Look { return t.looks.LookFor(email) }

// Swim zone bounds (inclusive rows).
func (t *Tank) swimTop() int    { return 2 }
func (t *Tank) swimBottom() int { return t.Height - 3 }

// layoutScenery places seaweed and bubble vents. It uses its own RNG derived
// from the seed and width so resizes are stable and don't perturb motion.
func (t *Tank) layoutScenery() {
	r := rand.New(rand.NewSource(t.Seed*31 + int64(t.Width)))
	t.Seaweeds = t.Seaweeds[:0]
	t.vents = t.vents[:0]
	if t.Width < 4 {
		return
	}
	greens := []lipgloss.Color{"34", "71", "41", "77", "29"}
	x := 2 + r.Intn(4)
	for x < t.Width-2 {
		n := 1
		if r.Float64() < 0.45 {
			n = 2 // a little clump
		}
		for k := 0; k < n && x < t.Width-2; k++ {
			t.Seaweeds = append(t.Seaweeds, Seaweed{
				X:      x,
				Height: 3 + r.Intn(4),
				Phase:  r.Float64() * 2 * math.Pi,
				Color:  greens[r.Intn(len(greens))],
			})
			x += 2
		}
		x += 6 + r.Intn(10)
	}
	nv := 1 + t.Width/40
	for i := 0; i < nv; i++ {
		t.vents = append(t.vents, (i*2+1)*t.Width/(2*nv)+r.Intn(5)-2)
	}
	t.clampSeaweed()
}

func (t *Tank) clampSeaweed() {
	zone := t.swimBottom() - t.swimTop() + 1
	for i := range t.Seaweeds {
		if t.Seaweeds[i].Height > zone-1 {
			t.Seaweeds[i].Height = max(1, zone-1)
		}
	}
}

// hatchInterval is the simulated time between hatches during replay.
func (t *Tank) hatchInterval() float64 {
	n := len(t.History.Sampled)
	if n == 0 {
		return 1
	}
	return math.Max(0.05, math.Min(0.12, 7.5/float64(n)))
}

// Done reports whether every sampled commit has hatched.
func (t *Tank) Done() bool { return t.Hatched >= len(t.History.Sampled) }

// CurrentCommit is the most recently hatched commit (ok=false if none).
func (t *Tank) CurrentCommit() (gitlog.Commit, bool) {
	if t.Hatched == 0 {
		return gitlog.Commit{}, false
	}
	return t.History.Sampled[t.Hatched-1], true
}

var cruiseRange = [NumSizes][2]float64{
	SizeSmall:  {6, 9},
	SizeMedium: {4, 6},
	SizeLarge:  {2.6, 3.8},
	SizeHuge:   {1.5, 2.3},
}

func (t *Tank) hatchNext() {
	if t.Done() {
		return
	}
	c := t.History.Sampled[t.Hatched]
	t.Hatched++
	look := t.looks.LookFor(c.Email)
	size := SizeFor(c.DiffSize())
	w, h := SpriteSize(look.Species, size)
	r := t.RNG

	f := Fish{
		Commit:   c,
		Species:  look.Species,
		Size:     size,
		Color:    look.Color,
		BobPhase: r.Float64() * 2 * math.Pi,
		W:        w,
		H:        h,
	}
	switch size {
	case SizeHuge:
		f.Depth = 0
	case SizeLarge:
		f.Depth = r.Intn(2)
	default:
		f.Depth = r.Intn(3)
	}
	cr := cruiseRange[size]
	f.Cruise = cr[0] + r.Float64()*(cr[1]-cr[0])
	f.Dir = 1
	f.Facing = FacingRight
	if r.Intn(2) == 0 {
		f.Dir = -1
		f.Facing = FacingLeft
	}
	f.VX = f.Dir * f.Cruise
	f.X = r.Float64() * float64(max(0, t.Width-w))
	f.BaseY = t.randomRow(h)
	f.TargetY = f.BaseY
	f.Y = f.BaseY
	t.Fish = append(t.Fish, f)

	if t.Replay {
		// A little hatching puff.
		for i := 0; i < 1; i++ {
			t.addBubble(f.X+float64(w)/2+r.Float64()*4-2, f.Y+float64(h)-1-float64(i)*0.8)
		}
	}
}

func (t *Tank) randomRow(h int) float64 {
	lo := float64(t.swimTop())
	hi := float64(t.swimBottom() - h + 1)
	if hi <= lo {
		return lo
	}
	return lo + t.RNG.Float64()*(hi-lo)
}

func (t *Tank) addBubble(x, y float64) {
	if len(t.Bubbles) >= 60+t.Width/2 {
		return
	}
	t.Bubbles = append(t.Bubbles, Bubble{
		X: x, Y: y,
		VY:    -(2.2 + t.RNG.Float64()*1.8),
		Glyph: '.',
		Phase: t.RNG.Float64() * 2 * math.Pi,
	})
}

// Step advances the simulation by dt real seconds (scaled by Speed).
func (t *Tank) Step(dt float64) {
	if t.Paused || dt <= 0 {
		return
	}
	dt *= t.Speed
	t.Tick++
	t.Time += dt

	if t.Replay && !t.Done() {
		t.hatchAccum += dt
		iv := t.hatchInterval()
		for t.hatchAccum >= iv && !t.Done() {
			t.hatchAccum -= iv
			t.hatchNext()
		}
	}

	for i := range t.Fish {
		t.stepFish(&t.Fish[i], dt)
	}
	t.stepBubbles(dt)
}

func (t *Tank) stepFish(f *Fish, dt float64) {
	r := t.RNG
	f.Age += dt
	W := float64(t.Width)
	w := float64(f.W)

	// Rare spontaneous turns keep the tank lively.
	if r.Float64() < 0.04*dt {
		f.Dir = -f.Dir
	}
	// Turn before hitting the glass: look ahead by the braking distance.
	accel := f.Cruise * 1.4
	brake := f.Cruise*f.Cruise/(2*accel) + 1
	if f.Dir > 0 && f.X+w+brake >= W {
		f.Dir = -1
	} else if f.Dir < 0 && f.X-brake <= 0 {
		f.Dir = 1
	}
	target := f.Dir * f.Cruise
	if f.VX < target {
		f.VX = math.Min(target, f.VX+accel*dt)
	} else if f.VX > target {
		f.VX = math.Max(target, f.VX-accel*dt)
	}
	if f.VX > 0.05 {
		f.Facing = FacingRight
	} else if f.VX < -0.05 {
		f.Facing = FacingLeft
	}
	f.X += f.VX * dt
	f.X = math.Max(0, math.Min(math.Max(0, W-w), f.X))

	// Slow vertical wandering plus a gentle bob.
	if r.Float64() < 0.08*dt {
		f.TargetY = t.randomRow(f.H)
	}
	dy := f.TargetY - f.BaseY
	step := 0.6 * dt
	if math.Abs(dy) <= step {
		f.BaseY = f.TargetY
	} else {
		f.BaseY += math.Copysign(step, dy)
	}
	f.BobPhase += dt * (1.2 + 0.6/float64(f.Size+1))
	f.Y = f.BaseY + 0.45*math.Sin(f.BobPhase)
	t.clampFishY(f)

	// Occasionally breathe out a bubble from the mouth.
	if r.Float64() < 0.035*dt {
		mx := f.X + w
		if f.Facing == FacingLeft {
			mx = f.X - 1
		}
		t.addBubble(mx, f.Y+float64(f.H)/2-0.5)
	}
}

func (t *Tank) clampFishY(f *Fish) {
	lo := float64(t.swimTop())
	hi := math.Max(lo, float64(t.swimBottom()-f.H+1))
	f.BaseY = math.Max(lo, math.Min(hi, f.BaseY))
	f.TargetY = math.Max(lo, math.Min(hi, f.TargetY))
	f.Y = math.Max(lo, math.Min(hi+0.49, f.Y))
	if f.Y > hi {
		f.Y = hi
	}
}

func (t *Tank) stepBubbles(dt float64) {
	// Seabed vents.
	for _, v := range t.vents {
		if t.RNG.Float64() < 0.9*dt {
			t.addBubble(float64(v), float64(t.swimBottom()))
		}
	}
	top := float64(t.swimTop())
	out := t.Bubbles[:0]
	for _, b := range t.Bubbles {
		b.Age += dt
		b.Y += b.VY * dt
		b.Phase += dt * 3
		b.X += math.Sin(b.Phase) * 0.6 * dt
		// Bubbles grow as they rise and the pressure drops.
		switch {
		case b.Y < top+1.5:
			b.Glyph = 'O'
		case b.Age > 0.8:
			b.Glyph = 'o'
		default:
			b.Glyph = '.'
		}
		if b.Y >= top-0.5 && b.X >= 0 && b.X < float64(t.Width) {
			out = append(out, b)
		}
	}
	t.Bubbles = out
}

// Resize updates tank bounds, re-anchors scenery and clamps entities.
func (t *Tank) Resize(w, h int) {
	if w == t.Width && h == t.Height {
		return
	}
	ow, oh := t.Width, t.Height
	oldTop, oldBot := t.swimTop(), t.swimBottom()
	t.Width, t.Height = w, h
	t.layoutScenery()
	for i := range t.Fish {
		f := &t.Fish[i]
		// Keep each fish at the same relative spot in the new swim zone.
		if ow > f.W && w > f.W {
			f.X = f.X / float64(ow-f.W) * float64(w-f.W)
		}
		if span := float64(oldBot - oldTop - f.H + 1); oh > 0 && span > 0 {
			rel := (f.BaseY - float64(oldTop)) / span
			nspan := float64(t.swimBottom() - t.swimTop() - f.H + 1)
			f.BaseY = float64(t.swimTop()) + rel*math.Max(0, nspan)
			f.TargetY = f.BaseY
			f.Y = f.BaseY
		}
		f.X = math.Max(0, math.Min(math.Max(0, float64(w-f.W)), f.X))
		t.clampFishY(f)
	}
	out := t.Bubbles[:0]
	for _, b := range t.Bubbles {
		if b.X < float64(w) && b.Y < float64(t.swimBottom())+1 {
			out = append(out, b)
		}
	}
	t.Bubbles = out
}

// SetSpeed sets the (clamped) speed multiplier.
func (t *Tank) SetSpeed(s float64) { t.Speed = ClampSpeed(s) }
