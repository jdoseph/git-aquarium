// Package tank holds the aquarium simulation, sprites and renderer.
package tank

import (
	"hash/fnv"
	"strings"

	"github.com/charmbracelet/lipgloss"
	"github.com/jdoseph/git-aquarium/internal/gitlog"
)

// SizeClass buckets a commit's diff size into a fish size.
type SizeClass int

const (
	SizeSmall  SizeClass = iota // 0..20 lines changed (incl. merges & binary-only)
	SizeMedium                  // 21..150 lines changed
	SizeLarge                   // 151..800 lines changed
	SizeHuge                    // 801+ lines changed
)

// NumSizes is the number of size classes.
const NumSizes = 4

func (s SizeClass) String() string {
	return [...]string{"small", "medium", "large", "huge"}[s]
}

// SizeFor maps a diff size (lines added + deleted) to a SizeClass.
func SizeFor(diff int) SizeClass {
	switch {
	case diff <= 20:
		return SizeSmall
	case diff <= 150:
		return SizeMedium
	case diff <= 800:
		return SizeLarge
	default:
		return SizeHuge
	}
}

// SpeciesID identifies one of the 8 fish species.
type SpeciesID int

const (
	Guppy SpeciesID = iota
	Angelfish
	Puffer
	Shark
	Whale
	Swordfish
	Clownfish
	Manta
)

// NumSpecies is the number of distinct species.
const NumSpecies = 8

var speciesNames = [NumSpecies]string{"guppy", "angelfish", "puffer", "shark", "whale", "swordfish", "clownfish", "manta"}

func (s SpeciesID) String() string { return speciesNames[s] }

// Facing is the direction a sprite faces.
type Facing int

const (
	FacingRight Facing = iota
	FacingLeft
)

// SpriteSet holds both facings of one (species, size) sprite.
type SpriteSet struct {
	Right []string
	Left  []string
}

// Palette is a curated 16-color ANSI256 palette that reads well on dark
// terminals (no dark blues or blacks).
var Palette = [16]lipgloss.Color{
	"203", // coral
	"214", // orange
	"227", // lemon
	"120", // mint
	"87",  // aqua
	"141", // violet
	"213", // pink
	"117", // sky
	"210", // salmon
	"222", // sand gold
	"157", // pale green
	"123", // pale cyan
	"183", // lilac
	"218", // rose
	"229", // cream
	"159", // ice
}

// Look is the species and color assigned to an author.
type Look struct {
	Species SpeciesID
	Color   lipgloss.Color
}

// Assigner maps author keys to deterministic looks.
type Assigner struct {
	top map[string]Look
}

// NewAssigner gives the top 8 authors unique species and colors in rank order.
func NewAssigner(authors []gitlog.AuthorStat) *Assigner {
	a := &Assigner{top: make(map[string]Look)}
	for i, au := range authors {
		if i >= NumSpecies {
			break
		}
		a.top[au.Email] = Look{Species: SpeciesID(i), Color: Palette[i]}
	}
	return a
}

// LookFor returns the look for an author key (normalized lowercase email).
func (a *Assigner) LookFor(email string) Look {
	if l, ok := a.top[email]; ok {
		return l
	}
	return HashLook(email)
}

// HashLook is the fnv32a-based look used for authors outside the top 8.
func HashLook(email string) Look {
	h := fnv.New32a()
	_, _ = h.Write([]byte(email))
	v := h.Sum32()
	return Look{Species: SpeciesID(v % NumSpecies), Color: Palette[(v/NumSpecies)%uint32(len(Palette))]}
}

// Sprite returns the sprite lines for a species/size/facing.
func Sprite(sp SpeciesID, sz SizeClass, f Facing) []string {
	s := sprites[sp][sz]
	if f == FacingLeft {
		return s.Left
	}
	return s.Right
}

// SpriteSize returns the (width, height) of a sprite.
func SpriteSize(sp SpeciesID, sz SizeClass) (int, int) {
	s := sprites[sp][sz].Right
	w := 0
	for _, l := range s {
		if len(l) > w {
			w = len(l)
		}
	}
	return w, len(s)
}

var mirrorMap = map[rune]rune{
	'(': ')', ')': '(', '<': '>', '>': '<', '[': ']', ']': '[',
	'{': '}', '}': '{', '/': '\\', '\\': '/', 'd': 'b', 'b': 'd',
	'p': 'q', 'q': 'p',
}

// mirror flips a right-facing sprite into a left-facing one.
func mirror(lines []string, width int) []string {
	out := make([]string, len(lines))
	for i, l := range lines {
		l += strings.Repeat(" ", width-len(l))
		r := []rune(l)
		for a, b := 0, len(r)-1; a < b; a, b = a+1, b-1 {
			r[a], r[b] = r[b], r[a]
		}
		for j, c := range r {
			if m, ok := mirrorMap[c]; ok {
				r[j] = m
			}
		}
		out[i] = strings.TrimRight(string(r), " ")
	}
	return out
}

func pad(lines []string, width int) []string {
	out := make([]string, len(lines))
	for i, l := range lines {
		out[i] = strings.TrimRight(l, " ")
	}
	return out
}

var sprites [NumSpecies][NumSizes]SpriteSet

// stripCommonIndent removes the leading spaces shared by every row, so both
// facings span exactly the same columns and a fish does not jump on turning.
func stripCommonIndent(lines []string) []string {
	indent := -1
	for _, l := range lines {
		if strings.TrimSpace(l) == "" {
			continue
		}
		if n := len(l) - len(strings.TrimLeft(l, " ")); indent < 0 || n < indent {
			indent = n
		}
	}
	if indent <= 0 {
		return lines
	}
	out := make([]string, len(lines))
	for i, l := range lines {
		if len(l) >= indent {
			out[i] = l[indent:]
		}
	}
	return out
}

func init() {
	for sp := 0; sp < NumSpecies; sp++ {
		for sz := 0; sz < NumSizes; sz++ {
			raw := stripCommonIndent(strings.Split(strings.Trim(rightArt[sp][sz], "\n"), "\n"))
			w := 0
			for _, l := range raw {
				if len(l) > w {
					w = len(l)
				}
			}
			sprites[sp][sz] = SpriteSet{Right: pad(raw, w), Left: mirror(raw, w)}
		}
	}
}

// rightArt holds right-facing ASCII art. Leading/trailing spaces on each row
// are transparent; interior spaces are opaque body.
var rightArt = [NumSpecies][NumSizes]string{
	Guppy: {
		`><(('>`,
		`
\\  .-~-.
 >=(  o  >
//  '-~-'`,
		`
\\\    .-~~-.
 \\\.-'  ((  '.
 ///'-.  ((  o >
///    '-~~-'`,
		`
\\\\       .-~~~~-.
 \\\\  .-~'  ((    '.
  >>>=(  (((((   o   >
 ////  '-~.  ((    .'
////       '-~~~~-'`,
	},
	Angelfish: {
		`
  /|
<(||'>`,
		`
   ,/|\
>=( ||| o>
   '\|/`,
		`
       /|
\\  ,-' | '.
 >>(  | |   o>
//  '-.\|  ,'`,
		`
          /|
\\\   ,-' |\ '.
 >>>=(  | | |     o>
///   '-. |/  ,'
          \|`,
	},
	Puffer: {
		`
 .^^.
<(  o)`,
		`
  ' ^ ' ^
}( : :  o)
  , v , v`,
		`
   \ ' | ' /
 }(  : : :  o )
}=(  : : :    >)
   / , | , \`,
		`
     \  ' |  ' /
  }-(  :  :  :   o  )
 }=(   :  :  :      >)
  }-(  :  :  :     _)
     /  , |  , \`,
	},
	Shark: {
		`
   _/|
>=-__'>`,
		`
      |\
\_.--'  '--.
/_'-------^^'`,
		`
         _/|
 \    .-'  '---._
  >==<     o  ___>
 /    '--.__.\/\/`,
		`
             _/|
  \\     _.-'   '-----.__
   >>=--<          o  ___>
  //     '--.___.-'\/\/\/
               \|`,
	},
	Whale: {
		`
    :
\_( o)`,
		`
      .'.
\_.--~~~--.
/_(_______o)`,
		`
           '.'.
\    .--~~~~~~--.
 >==(            o\
/    '--.______.--'`,
		`
               '. : .'
 \\     .--~~~~~~~~~~--.
  \\_.-'                '.
  //  '.             o   )
 //     '--.._______..--'`,
	},
	Swordfish: {
		`>=(o>---`,
		`
    _/\
>=-(__o>-----`,
		`
      _/|_
 \_.-'    '-.
 /  '-.___o >-----`,
		`
        _./|__
 \\_.--'      '--._
  >>=   ) ) )    o >-----
 //  '--.______.--'`,
	},
	Clownfish: {
		`><|)|o>`,
		`
   _.-._
 >(| ) |o\
   '-'-'`,
		`
      _.-~-._
 \_.-' |  ) | '.
 /_'-. |  ) | o >
      '-~-~-'`,
		`
         _..-~~~-.._
  \\  .-' |   )   |  '.
   >>(    |   )   |   o>
  //  '-. |   )   |  .'
         '--..~..--'`,
	},
	Manta: {
		`
  /'.
~~--=>`,
		`
     \'-._
 ~~~~=( o >
     /,-'`,
		`
       \'-.__
        \    '-.
 ~~~~~~~==(  o  o>
        /  __,-'`,
		`
        \'-._
         \   '--.__
  ~~~~~~~~=)       o  )
         /   __.--'
        /,-'`,
	},
}
