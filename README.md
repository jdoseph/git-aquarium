# git-aquarium

A terminal fish tank built from a git repo's history: every commit hatches a fish, bigger diffs make bigger fish, and each author gets their own species and color.

![git-aquarium running on the bubbletea repo](demo.gif)

*The demo is `git-aquarium --seed 42` run on [charmbracelet/bubbletea](https://github.com/charmbracelet/bubbletea) (1,932 commits, 50 fish shown).*

## Install

Needs Go 1.24 or newer and `git` on your PATH.

```sh
go install github.com/jdoseph/git-aquarium@latest
```

## Run

```sh
git-aquarium                  # the repo in the current directory
git-aquarium ~/src/some-repo  # any path inside a repo, or a bare repo
```

By default it replays history: fish hatch oldest first while the date in the top bar counts forward. Use `--no-replay` to fill the tank at once.

| Key | Action |
| --- | --- |
| `space` | pause / resume |
| `+` / `-` | faster / slower |
| `r` | restart the replay |
| `q`, `ctrl+c` | quit |

## What controls size and species

**Size** comes from lines changed in the commit (added plus deleted, binary files count as 0):

| Lines changed | Fish |
| --- | --- |
| 0 to 20 (merges included) | small |
| 21 to 150 | medium |
| 151 to 800 | large |
| 801 or more | huge |

**Species and color** come from the author, matched by email. The 8 authors with the most commits get their own species (guppy, angelfish, puffer, shark, whale, swordfish, clownfish, manta) and their own color from a 16-color palette. Everyone else gets a species and color from a hash of their email, so the same author always looks the same, but two people can share a look.

**Big repos:** at most `--max-fish` fish are drawn (default 50). If the history is longer, commits are sampled evenly from first to last. The top bar still shows the real commit count, and the top authors in the bottom bar are counted over the whole history, not just the sample.

## Flags

| Flag | Default | |
| --- | --- | --- |
| `--max-fish N` | 50 | most fish to draw; more commits than this are sampled evenly |
| `--since`, `--until` | | passed to `git log` (`--since=2024-01-01`, `--until="2 weeks ago"`) |
| `--no-replay` | off | show every fish right away |
| `--speed X` | 1 | replay and swim speed, 0.25 to 8 |
| `--fps N` | 20 | frame rate, 1 to 60 |
| `--seed N` | 0 | fixed seed gives the same tank every run; 0 picks one from the clock |
| `--frames N` | 0 | no UI: print N frames as text and exit (see `--width`, `--height`, `--color`) |

The tank adapts to the terminal size. Around 100x30 looks best.

## Making the gif

`docs/demo.tape` is the [vhs](https://github.com/charmbracelet/vhs) script behind `demo.gif`. It expects a clone of bubbletea in `/tmp/bubbletea`. `vhs docs/demo.tape` regenerates the gif.

## Development

```sh
go build .
go vet ./...
go test -race ./...
git-aquarium --frames 3 --seed 42 --no-replay .   # headless output, handy for debugging
```

## License

MIT
