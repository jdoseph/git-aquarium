// Command git-aquarium renders a repository's commit history as a fish tank.
package main

import (
	"bufio"
	"context"
	"errors"
	"flag"
	"fmt"
	"io"
	"math"
	"os"
	"os/signal"
	"syscall"
	"time"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/x/term"
	"github.com/jdoseph/git-aquarium/internal/gitlog"
	"github.com/jdoseph/git-aquarium/internal/tank"
)

type config struct {
	maxFish   int
	seed      int64
	since     string
	until     string
	speed     float64
	noReplay  bool
	fps       int
	frames    int
	width     int
	height    int
	colorMode string
	path      string
}

// defaultMaxFish keeps a 100x30 tank legible; raise it for large terminals.
const defaultMaxFish = 50

func main() {
	os.Exit(run(os.Args[1:], os.Stdout, os.Stderr))
}

func run(args []string, stdout, stderr io.Writer) int {
	cfg, err := parseFlags(args, stderr)
	if err != nil {
		if errors.Is(err, flag.ErrHelp) {
			return 0
		}
		fmt.Fprintf(stderr, "git-aquarium: %v\n", err)
		return 1
	}

	// Cancel the history load (and kill its git child) on SIGINT/SIGTERM.
	// The context only covers loading: once the TUI runs, Bubble Tea owns the
	// terminal and handles ctrl+c itself.
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	hist, err := gitlog.Load(ctx, gitlog.Options{
		Path: cfg.path, Since: cfg.since, Until: cfg.until, MaxFish: cfg.maxFish,
	})
	interrupted := ctx.Err() != nil
	stop()
	if interrupted {
		fmt.Fprintln(stderr, "git-aquarium: interrupted")
		return 130
	}
	if err != nil {
		fmt.Fprintf(stderr, "git-aquarium: %v\n", err)
		return 1
	}

	fixed := cfg.seed != 0
	seed := cfg.seed
	if !fixed {
		seed = time.Now().UnixNano()
	}
	opts := tank.Options{
		Seed: seed, FixedSeed: fixed, Speed: cfg.speed, Replay: !cfg.noReplay,
	}

	if cfg.frames > 0 {
		opts.Width, opts.Height = cfg.width, cfg.height
		t := tank.New(hist, opts)
		color := wantColor(cfg.colorMode, stdout)
		w := bufio.NewWriter(stdout)
		for i := 0; i < cfg.frames; i++ {
			if i > 0 {
				t.Step(1 / float64(cfg.fps))
				w.WriteString("\f\n")
			}
			w.WriteString(t.Render(color))
			w.WriteByte('\n')
		}
		if err := w.Flush(); err != nil {
			fmt.Fprintf(stderr, "git-aquarium: %v\n", err)
			return 1
		}
		return 0
	}

	opts.Width, opts.Height = 100, 30
	if w, h, err := term.GetSize(os.Stdout.Fd()); err == nil && w > 0 && h > 0 {
		opts.Width, opts.Height = w, h
	}
	t := tank.New(hist, opts)
	p := tea.NewProgram(tank.NewModel(t, cfg.fps), tea.WithAltScreen())
	if _, err := p.Run(); err != nil {
		fmt.Fprintf(stderr, "git-aquarium: %v (use --frames N for headless output)\n", err)
		return 1
	}
	return 0
}

func parseFlags(args []string, stderr io.Writer) (config, error) {
	var c config
	fs := flag.NewFlagSet("git-aquarium", flag.ContinueOnError)
	// Parse errors are reported once by run(); only -h/--help prints usage.
	fs.SetOutput(io.Discard)
	fs.Usage = func() {}
	fs.IntVar(&c.maxFish, "max-fish", defaultMaxFish, "maximum fish displayed; history is evenly sampled beyond this")
	fs.Int64Var(&c.seed, "seed", 0, "PRNG seed (0 = time-based)")
	fs.StringVar(&c.since, "since", "", "passed to git log --since")
	fs.StringVar(&c.until, "until", "", "passed to git log --until")
	fs.Float64Var(&c.speed, "speed", 1.0, "simulation & replay speed multiplier (0.25-8.0)")
	fs.BoolVar(&c.noReplay, "no-replay", false, "spawn all fish immediately instead of hatching in commit order")
	fs.IntVar(&c.fps, "fps", 20, "animation frame rate (1-60)")
	fs.IntVar(&c.frames, "frames", 0, "headless mode: render N frames to stdout and exit")
	fs.IntVar(&c.width, "width", 100, "viewport width in --frames mode")
	fs.IntVar(&c.height, "height", 30, "viewport height in --frames mode")
	fs.StringVar(&c.colorMode, "color", "auto", "ANSI color in --frames mode: auto, always, never")
	if err := fs.Parse(args); err != nil {
		if errors.Is(err, flag.ErrHelp) {
			fs.SetOutput(stderr)
			fmt.Fprintf(stderr, "Usage: git-aquarium [flags] [path]\n\nA terminal fish tank built from a Git repository's commit history.\n\nFlags:\n")
			fs.PrintDefaults()
			fmt.Fprintf(stderr, "\nKeys: space pause, +/- speed, r restart, q quit\n")
		}
		return c, err
	}
	switch fs.NArg() {
	case 0:
		c.path = "."
	case 1:
		c.path = fs.Arg(0)
	default:
		return c, fmt.Errorf("expected at most one path argument, got %d", fs.NArg())
	}
	switch {
	case c.maxFish <= 0:
		return c, fmt.Errorf("--max-fish must be positive (got %d)", c.maxFish)
	case c.fps < 1 || c.fps > 60:
		return c, fmt.Errorf("--fps must be between 1 and 60 (got %d)", c.fps)
	case math.IsNaN(c.speed) || c.speed < tank.MinSpeed || c.speed > tank.MaxSpeed:
		return c, fmt.Errorf("--speed must be between %g and %g (got %g)", tank.MinSpeed, tank.MaxSpeed, c.speed)
	case c.frames < 0:
		return c, fmt.Errorf("--frames must not be negative (got %d)", c.frames)
	case c.width < 1 || c.height < 1:
		return c, fmt.Errorf("--width and --height must be positive (got %dx%d)", c.width, c.height)
	case c.colorMode != "auto" && c.colorMode != "always" && c.colorMode != "never":
		return c, fmt.Errorf("--color must be auto, always or never (got %q)", c.colorMode)
	}
	return c, nil
}

func wantColor(mode string, w io.Writer) bool {
	switch mode {
	case "always":
		return true
	case "never":
		return false
	}
	if os.Getenv("NO_COLOR") != "" {
		return false
	}
	f, ok := w.(*os.File)
	return ok && term.IsTerminal(f.Fd())
}
