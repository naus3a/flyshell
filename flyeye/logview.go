// The log down the right of the window.
//
// Her own words, newest at the bottom, scrolling up out of sight as more
// arrive. Each line is coloured by field, so the shape of what she said is
// readable before the words are: when she is laying, a column of purple
// verbs; when the tree refuses her, red.
//
// Long lines are broken to the width of the column, which matters because
// most of what she says is a path. Wrapping keeps every character, so a
// fragment's offset into the original line is exact and the field boundaries
// found on arrival still apply.
package main

import "strings"

type logView struct {
	raw   []logLine // the newest lines, reused between frames
	frags []frag
	runs  [][]run // one bucket per field, so a flush is one colour
}

// logWidth is the column, in characters of the log's own type. About as wide
// as the tree opposite it.
const logWidth = 30

// frag is one wrapped piece of a line, and where it starts in that line.
type frag struct {
	text string
	off  int
}

// run is a stretch of one colour, placed.
type run struct {
	x, y float32
	text string
}

// wrapAt breaks a line to fit, preferring a slash or a space within reach and
// breaking mid-word only when there is neither. Nothing is dropped: a space
// stays at the end of the line it broke, where it costs no ink, so that every
// fragment's offset into the original is exact.
func wrapAt(s string, max int, out []frag) []frag {
	if max < 4 {
		max = 4
	}
	base := 0
	for len(s) > max {
		cut := -1
		for i := max; i > max/2; i-- {
			if s[i] == '/' {
				cut = i // before the slash, so the path reads on
				break
			}
			if s[i] == ' ' {
				cut = i + 1 // after the space, so nothing is lost
				break
			}
		}
		if cut < 0 || cut > len(s) {
			cut = max
		}
		out = append(out, frag{s[:cut], base})
		base += cut
		s = s[cut:]
	}
	return append(out, frag{s, base})
}

// draw paints the log in screen pixels, against the right edge.
func (lv *logView) draw(r *renderer, w, h, px float32, lines []logLine) {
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
	x0 := w - margin - col

	rows := int((h - margin*2) / rowH)
	if rows < 1 {
		return
	}

	// wrap everything, remembering which line each fragment came from
	lv.frags = lv.frags[:0]
	owner := make([]int, 0, rows*2)
	for i, ln := range lines {
		before := len(lv.frags)
		lv.frags = wrapAt(ln.text, logWidth, lv.frags)
		for range lv.frags[before:] {
			owner = append(owner, i)
		}
	}
	// only the newest that fit, so the column stays anchored at the bottom
	if n := len(lv.frags); n > rows {
		lv.frags, owner = lv.frags[n-rows:], owner[n-rows:]
	}

	if lv.runs == nil {
		lv.runs = make([][]run, 5)
	}
	for i := range lv.runs {
		lv.runs[i] = lv.runs[i][:0]
	}

	// walk each fragment once, cutting it into stretches of one colour
	y := h - margin - float32(len(lv.frags))*rowH
	for fi, f := range lv.frags {
		ln := lines[owner[fi]]
		x := x0
		start, bucket := 0, -1
		flushRun := func(end int) {
			if bucket >= 0 && end > start {
				part := f.text[start:end]
				lv.runs[bucket] = append(lv.runs[bucket], run{x, y, part})
				x += r.widthPx(part, s)
				start = end
			}
		}
		for i := 0; i < len(f.text); i++ {
			b := ln.bucket(f.off + i)
			if b != bucket {
				flushRun(i)
				bucket = b
			}
		}
		flushRun(len(f.text))
		y += rowH
	}

	for i, c := range []rgba{dim, dracula, sage, fade, red} {
		if len(lv.runs[i]) == 0 {
			continue
		}
		for _, rn := range lv.runs[i] {
			r.text2d(rn.x, rn.y, rn.text, s)
		}
		r.flushText(m, c)
	}
}
