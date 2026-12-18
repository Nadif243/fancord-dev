package room

import (
	"image"
	"image/color"
	"strconv"
)

// The coordinate grid is drawn by the bot on top of a finished room, so players can see which tile is which: every tile of the floor gets its "x,y",
// and every cell of the two walls gets its "column,row" with a K (kiri, the left wall) or an N (kanan, the right wall) in front.
// It is not part of the artists' work and not in the palette: it only has to be easy to read on any floor.
var (
	colGridText   = rgb(0xffffff)
	colGridShadow = colInk
)

// glyphs are the characters of the labels, as 3 pixels wide and 5 tall (a comma is 2 wide). "1" is a pixel.
var glyphs = map[byte][5]string{
	'0': {"111", "101", "101", "101", "111"},
	'1': {"010", "110", "010", "010", "111"},
	'2': {"111", "001", "111", "100", "111"},
	'3': {"111", "001", "111", "001", "111"},
	'4': {"101", "101", "111", "001", "001"},
	'5': {"111", "100", "111", "001", "111"},
	'6': {"111", "100", "111", "101", "111"},
	'7': {"111", "001", "001", "001", "001"},
	'8': {"111", "101", "111", "101", "111"},
	'9': {"111", "101", "111", "001", "111"},
	',': {"00", "00", "00", "01", "10"},
	' ': {"00", "00", "00", "00", "00"},
	'K': {"101", "101", "110", "101", "101"},
	'M': {"101", "111", "111", "101", "101"},
	'N': {"110", "101", "101", "101", "101"},
	'O': {"111", "101", "101", "101", "111"},
	'R': {"110", "101", "110", "101", "101"},
	'S': {"111", "100", "111", "001", "111"},
}

// textWidth is how many pixels wide a label is: the glyphs and one empty column between them.
func textWidth(s string) int {
	w := 0
	for i := 0; i < len(s); i++ {
		if i > 0 {
			w++
		}
		w += len(glyphs[s[i]][0])
	}
	return w
}

// drawText writes s with its top-left corner at (x, y): white letters with a dark shadow one pixel down and to the right.
// A character with no glyph is skipped, and pixels outside the image are ignored (SetNRGBA does that itself).
func drawText(dst *image.NRGBA, s string, x, y int) {
	for _, pass := range []struct {
		dx, dy int
		c      color.NRGBA
	}{{1, 1, colGridShadow}, {0, 0, colGridText}} {
		cx := x
		for i := 0; i < len(s); i++ {
			g, ok := glyphs[s[i]]
			if !ok {
				continue
			}
			for row, line := range g {
				for col := 0; col < len(line); col++ {
					if line[col] == '1' {
						dst.SetNRGBA(cx+col+pass.dx, y+row+pass.dy, pass.c)
					}
				}
			}
			cx += len(g[0]) + 1
		}
	}
}

// drawGrid writes the "x,y" of every floor tile, counted from 1, in the middle of the tile, and the cell of every wall cell. It draws over everything, furniture and decoration included.
func drawGrid(dst *image.NRGBA) {
	for ty := 0; ty < Grid; ty++ {
		for tx := 0; tx < Grid; tx++ {
			label := strconv.Itoa(tx+1) + "," + strconv.Itoa(ty+1)
			ox, oy := tileOrigin(tx, ty)
			drawText(dst, label, ox+(TileW-textWidth(label))/2, oy+(TileH-5)/2)
		}
	}
	for _, wall := range []struct {
		letter string
		right  bool
	}{{"K", false}, {"N", true}} {
		for col := 1; col <= DecorCols; col++ {
			for row := 1; row <= DecorRows; row++ {
				label := wall.letter + strconv.Itoa(col) + "," + strconv.Itoa(row)
				x, y := decorSpot(DecorFootprint{X: col, Y: row, W: 1, D: 1}, wall.right)
				drawText(dst, label, x+(WallW-textWidth(label))/2, y+wallLabelDrop)
			}
		}
	}
}

// wallLabelDrop is how far below the top of a wall cell's picture its label starts: about the middle of the cell, where the wall is.
const wallLabelDrop = 19
