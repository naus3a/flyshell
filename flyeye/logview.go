// The log down the right of the window.
//
// Her own words, newest at the bottom, scrolling up out of sight as more
// arrive: what the machine-readable stream is for the renderer, this is for
// the person watching. Long lines are broken to the width of the column
// rather than running off the edge, which matters because most of what she
// says is a path.
package main

import "strings"

type logView struct {
	raw     []string // the newest lines, reused between frames
	wrapped []string
}

// logWidth is the column, in characters of the log's own type. About as wide
// as the tree opposite it.
const logWidth = 30

// wrap breaks a line to fit, at a space where there is one and mid-word where
// there is not: a path has no spaces and must still be broken somewhere.
func wrap(s string, max int, out []string) []string {
	if max < 4 {
		max = 4
	}
	for len(s) > max {
		cut := -1
		for i := max; i > max/2; i-- {
			if s[i] == ' ' || s[i] == '/' {
				cut = i
				break
			}
		}
		if cut < 0 {
			cut = max // nothing to break on: break anyway
		}
		out = append(out, s[:cut])
		s = strings.TrimPrefix(s[cut:], " ")
		if s == "" {
			return out
		}
	}
	return append(out, s)
}

// draw paints the log in screen pixels, against the right edge.
func (lv *logView) draw(r *renderer, w, h, px float32, lines []string) {
	if px <= 0 || len(lines) == 0 {
		return
	}
	r.use(float64(px))
	m := ortho(w, h)
	s := px / float32(r.face.line)
	rowH := px * 1.5
	margin := px * 1.2

	// the column is measured in the font actually loaded, so it holds its
	// width whether that is the monospaced face or the proportional one
	col := r.widthPx(strings.Repeat("0", logWidth), s)
	x := w - margin - col

	rows := int((h - margin*2) / rowH)
	if rows < 1 {
		return
	}

	lv.wrapped = lv.wrapped[:0]
	for _, ln := range lines {
		lv.wrapped = wrap(ln, logWidth, lv.wrapped)
	}
	// only the newest that fit, so the column stays anchored at the bottom
	if len(lv.wrapped) > rows {
		lv.wrapped = lv.wrapped[len(lv.wrapped)-rows:]
	}

	y := h - margin - float32(len(lv.wrapped))*rowH
	for _, ln := range lv.wrapped {
		r.text2d(x, y, ln, s)
		y += rowH
	}
	r.flushText(m, sage)
}
