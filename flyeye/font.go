package main

// Type.
//
// Glyphs are rasterised once at the size they will be drawn, into one texture,
// and sampled with nearest filtering at integer positions. That keeps them
// exactly as sharp as the rasteriser made them: no scaling, no resampling, no
// pretending to be a terminal.
//
// Go Mono and Go Regular are built in, so there is nothing to install. -font
// takes either name, or the path of any TTF or OTF.

import (
	"fmt"
	"image"
	"image/draw"
	"os"

	"golang.org/x/image/font"
	"golang.org/x/image/font/gofont/gomono"
	"golang.org/x/image/font/gofont/goregular"
	"golang.org/x/image/font/opentype"
	"golang.org/x/image/math/fixed"
)

const (
	firstGlyph = 32
	lastGlyph  = 126
	glyphCount = lastGlyph - firstGlyph + 1
	atlasCols  = 16
	pad        = 1 // a texel of margin, so nearest sampling cannot reach a neighbour
)

// solidCell is the one cell holding no glyph. It is filled in, so the shader
// that draws text also fills rectangles.
const solidCell = glyphCount

type glyph struct {
	u0, v0, u1, v1 float32
	offX, offY     int // from the pen and the baseline to the cell's top left
	advance        int
}

type typeface struct {
	pixels []byte // one byte of coverage per texel
	w, h   int
	cellW  int
	cellH  int
	glyphs [glyphCount]glyph
	ascent int
	line   int // baseline to baseline
	em     int // advance of "0", a decent column width even in a proportional face
}

// builtIn holds the two faces that ship inside the binary, so there is nothing
// to install and no licence to carry. Both are Bigelow & Holmes' Go family.
var builtIn = map[string][]byte{
	"mono":    gomono.TTF,
	"regular": goregular.TTF,
}

// loadFace reads a face at a pixel size. Points equal pixels at 72 dpi.
func loadFace(name string, px float64) (font.Face, error) {
	ttf, ok := builtIn[name]
	if !ok {
		b, err := os.ReadFile(name)
		if err != nil {
			return nil, fmt.Errorf("%s is neither a built-in name (mono, regular) nor a file: %w", name, err)
		}
		ttf = b
	}
	f, err := opentype.Parse(ttf)
	if err != nil {
		return nil, fmt.Errorf("%s: %w", name, err)
	}
	return opentype.NewFace(f, &opentype.FaceOptions{Size: px, DPI: 72, Hinting: font.HintingFull})
}

func newTypeface(name string, px float64) (*typeface, error) {
	face, err := loadFace(name, px)
	if err != nil {
		return nil, err
	}
	m := face.Metrics()
	t := &typeface{ascent: m.Ascent.Ceil(), line: m.Height.Ceil()}
	if t.line < 1 {
		t.line = t.ascent + m.Descent.Ceil()
	}

	// one cell big enough for every glyph, so the atlas needs no packing
	maxW := 1
	for c := firstGlyph; c <= lastGlyph; c++ {
		b, _, ok := face.GlyphBounds(rune(c))
		if !ok {
			continue
		}
		if w := (b.Max.X - b.Min.X).Ceil(); w > maxW {
			maxW = w
		}
	}
	t.cellW = maxW + 2*pad
	t.cellH = t.ascent + m.Descent.Ceil() + 2*pad
	rows := (glyphCount + 1 + atlasCols - 1) / atlasCols // +1 for the solid cell
	t.w, t.h = atlasCols*t.cellW, rows*t.cellH

	img := image.NewAlpha(image.Rect(0, 0, t.w, t.h))
	d := &font.Drawer{Dst: img, Src: image.White, Face: face}

	for i := 0; i < glyphCount; i++ {
		r := rune(firstGlyph + i)
		cx, cy := (i%atlasCols)*t.cellW, (i/atlasCols)*t.cellH
		b, adv, ok := face.GlyphBounds(r)
		if !ok {
			b, adv, _ = face.GlyphBounds('?')
		}
		minX := b.Min.X.Floor()

		// the ink lands at cx+pad, and the baseline at cy+pad+ascent
		d.Dot = fixed.P(cx+pad-minX, cy+pad+t.ascent)
		d.DrawString(string(r))

		g := &t.glyphs[i]
		g.advance = adv.Round()
		// so that drawing the cell at pen+off puts the dot back on the pen
		g.offX, g.offY = minX-pad, -(pad + t.ascent)
		g.u0 = float32(cx) / float32(t.w)
		g.v0 = float32(cy) / float32(t.h)
		g.u1 = float32(cx+t.cellW) / float32(t.w)
		g.v1 = float32(cy+t.cellH) / float32(t.h)
	}

	// the solid cell
	sx, sy := (solidCell%atlasCols)*t.cellW, (solidCell/atlasCols)*t.cellH
	draw.Draw(img, image.Rect(sx, sy, sx+t.cellW, sy+t.cellH), image.White, image.Point{}, draw.Src)

	t.pixels = img.Pix
	t.em = t.glyphs['0'-firstGlyph].advance
	if t.em < 1 {
		t.em = t.cellW
	}
	return t, nil
}

func (t *typeface) at(c byte) *glyph {
	if c < firstGlyph || c > lastGlyph {
		c = '?'
	}
	return &t.glyphs[c-firstGlyph]
}

// width is how far the pen travels across a string.
func (t *typeface) width(s string) int {
	w := 0
	for i := 0; i < len(s); i++ {
		w += t.at(s[i]).advance
	}
	return w
}

func (t *typeface) solid() (u0, v0, u1, v1 float32) {
	sx, sy := (solidCell%atlasCols)*t.cellW, (solidCell/atlasCols)*t.cellH
	return float32(sx+pad) / float32(t.w), float32(sy+pad) / float32(t.h),
		float32(sx+t.cellW-pad) / float32(t.w), float32(sy+t.cellH-pad) / float32(t.h)
}
