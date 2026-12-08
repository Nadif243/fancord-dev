package room

import (
	"bufio"
	"fmt"
	"image/color"
	"io"
	"regexp"
	"strconv"
	"strings"
)

// The colors the renderer draws by itself (everything else comes from the artists' pictures).
// Each must also be in the palette file; Load checks that.
var (
	colInk       = rgb(0x1a1328) // the outline around the room
	colNight     = rgb(0x2b2147) // the solid background behind the room
	colSlabLeft  = rgb(0x6b4328) // wood: the floor's thick edge, left side
	colSlabRight = rgb(0x6e0c06) // oxblood: the floor's thick edge, right side
)

func rgb(hex uint32) color.NRGBA {
	return color.NRGBA{R: uint8(hex >> 16), G: uint8(hex >> 8), B: uint8(hex), A: 255}
}

// MaxPaletteColors is the size limit of the palette.
const MaxPaletteColors = 32

// Palette is the list of colors the pictures may use. It is read from assets/palette.txt, so a new color is one new line there and no Go change.
type Palette struct {
	names  []string
	colors []color.NRGBA
	byRGB  map[color.NRGBA]string
	dark   map[color.NRGBA]color.NRGBA // precomputed darker palette color for each opaque color in the palette
}

var paletteName = regexp.MustCompile(`^[a-z][a-z0-9_]*$`)

// ParsePalette reads the palette file: one "name #rrggbb" per line; blank lines and lines starting with // are ignored.
// It reports every problem it finds, with line numbers.
func ParsePalette(r io.Reader) (*Palette, error) {
	p := &Palette{byRGB: map[color.NRGBA]string{}}
	var problems []string
	sc := bufio.NewScanner(r)
	for n := 1; sc.Scan(); n++ {
		line := strings.TrimSpace(sc.Text())
		if line == "" || strings.HasPrefix(line, "//") {
			continue
		}
		f := strings.Fields(line)
		if len(f) != 2 || !strings.HasPrefix(f[1], "#") || len(f[1]) != 7 {
			problems = append(problems, fmt.Sprintf("line %d: expected `name #rrggbb`, got %q", n, line))
			continue
		}
		v, err := strconv.ParseUint(f[1][1:], 16, 32)
		if err != nil {
			problems = append(problems, fmt.Sprintf("line %d: %q is not a hex color", n, f[1]))
			continue
		}
		c := rgb(uint32(v))
		switch {
		case !paletteName.MatchString(f[0]):
			problems = append(problems, fmt.Sprintf("line %d: the name %q must be lowercase letters, digits and _, starting with a letter", n, f[0]))
		case p.byRGB[c] != "":
			problems = append(problems, fmt.Sprintf("line %d: %s is the same color as %s", n, f[0], p.byRGB[c]))
		case p.hasName(f[0]):
			problems = append(problems, fmt.Sprintf("line %d: the name %q is used twice", n, f[0]))
		default:
			p.names = append(p.names, f[0])
			p.colors = append(p.colors, c)
			p.byRGB[c] = f[0]
		}
	}
	if err := sc.Err(); err != nil {
		return nil, fmt.Errorf("read palette: %w", err)
	}
	if len(p.colors) == 0 && len(problems) == 0 {
		problems = append(problems, "the palette is empty")
	}
	if len(p.colors) > MaxPaletteColors {
		problems = append(problems, fmt.Sprintf("the palette has %d colors; the limit is %d", len(p.colors), MaxPaletteColors))
	}
	if len(problems) > 0 {
		return nil, fmt.Errorf("palette: %s", strings.Join(problems, "; "))
	}
	p.dark = make(map[color.NRGBA]color.NRGBA, len(p.colors))
	for _, c := range p.colors {
		p.dark[c] = p.computeDarker(c)
	}
	return p, nil
}

func (p *Palette) hasName(name string) bool {
	for _, n := range p.names {
		if n == name {
			return true
		}
	}
	return false
}

// Len is the number of colors.
func (p *Palette) Len() int { return len(p.colors) }

// Has says whether the color (ignoring transparency) is in the palette.
func (p *Palette) Has(c color.NRGBA) bool {
	c.A = 255
	_, ok := p.byRGB[c]
	return ok
}

// Colors lists the colors in file order. The slice is a copy.
func (p *Palette) Colors() []color.NRGBA { return append([]color.NRGBA(nil), p.colors...) }

// darker is the color of the right wall: the left wall's color made darker, then moved to the nearest palette color,
// so the room never contains a color that is not in the palette.
func (p *Palette) darker(c color.NRGBA) color.NRGBA {
	key := color.NRGBA{R: c.R, G: c.G, B: c.B, A: 255}
	if best, ok := p.dark[key]; ok {
		best.A = c.A
		return best
	}
	return p.computeDarker(c)
}

func (p *Palette) computeDarker(c color.NRGBA) color.NRGBA {
	const keep = 0.70 // how much of the brightness stays
	want := [3]float64{float64(c.R) * keep, float64(c.G) * keep, float64(c.B) * keep}
	best, bestDist := p.colors[0], 1e18
	for _, q := range p.colors {
		d := sq(want[0]-float64(q.R)) + sq(want[1]-float64(q.G)) + sq(want[2]-float64(q.B))
		if d < bestDist {
			best, bestDist = q, d
		}
	}
	best.A = c.A
	return best
}

func sq(v float64) float64 { return v * v }
