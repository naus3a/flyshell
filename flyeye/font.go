package main

// Turning the picture in font_table.go into a texture.

import (
	"fmt"
	"strings"
)

// solidCell is the one cell of the atlas that holds no glyph. It is filled in
// completely, so the same shader that draws text can fill rectangles.
const solidCell = glyphCount

type font struct {
	pixels []byte // atlasCols*cellW by atlasRows*cellH, one byte per texel
	w, h   int
}

func parseFont() (*font, error) {
	lines := strings.Split(strings.Trim(glyphArt, "\n"), "\n")
	if len(lines) != glyphCount {
		return nil, fmt.Errorf("the font has %d lines, it needs %d: a glyph was added or lost", len(lines), glyphCount)
	}
	f := &font{w: atlasCols * cellW, h: atlasRows * cellH}
	f.pixels = make([]byte, f.w*f.h)

	for i, line := range lines {
		rows := strings.Fields(line)
		if len(rows) != glyphH {
			return nil, fmt.Errorf("glyph %q (%d) has %d rows, it needs %d", rune(firstGlyph+i), i, len(rows), glyphH)
		}
		cx, cy := (i%atlasCols)*cellW, (i/atlasCols)*cellH
		for y, row := range rows {
			if len(row) != glyphW {
				return nil, fmt.Errorf("glyph %q row %d is %d wide, it needs %d", rune(firstGlyph+i), y, len(row), glyphW)
			}
			for x := 0; x < glyphW; x++ {
				if row[x] == '#' {
					f.pixels[(cy+y)*f.w+cx+x] = 255
				}
			}
		}
	}

	// the solid cell, for rectangles
	cx, cy := (solidCell%atlasCols)*cellW, (solidCell/atlasCols)*cellH
	for y := 0; y < cellH; y++ {
		for x := 0; x < cellW; x++ {
			f.pixels[(cy+y)*f.w+cx+x] = 255
		}
	}
	return f, nil
}

// cell gives the texture coordinates of one cell, inset by half a texel so
// nearest sampling cannot pick up the neighbour.
func (f *font) cell(i int, w, h int) (u0, v0, u1, v1 float32) {
	cx, cy := float32((i%atlasCols)*cellW), float32((i/atlasCols)*cellH)
	return cx / float32(f.w), cy / float32(f.h),
		(cx + float32(w)) / float32(f.w), (cy + float32(h)) / float32(f.h)
}

// index returns the cell for a byte, falling back to '?' for anything outside
// the printable range, so a stray byte in a path cannot crash the draw.
func index(c byte) int {
	if c < firstGlyph || c > lastGlyph {
		return '?' - firstGlyph
	}
	return int(c) - firstGlyph
}
