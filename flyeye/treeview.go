// The tree down the left of the window.
//
// A plain terminal-style tree, drawn in screen space: the branches are lines
// rather than box-drawing characters, since there is a line renderer to hand
// and no need to find a font with the glyphs in it. Where she is and what she
// is looking at are each ringed, and the view slides to keep them near the
// middle.
package main

import "sort"

// row is one line of the tree.
//
// lastOf has one entry per level from 1 down to this row's own: whether the
// node at that level was the last of its siblings. That is all the branches
// need. A vertical carries on down column i whenever the node at level i+1
// was not last, and the row's own entry decides whether its connector is a
// corner or a tee.
type row struct {
	n      *node
	depth  int
	lastOf []bool
}

func (rw row) last() bool {
	if rw.depth == 0 {
		return true
	}
	return rw.lastOf[rw.depth-1]
}

type treeView struct {
	rows   []row
	at     map[string]int // path to row, for finding what to ring
	scroll float32        // in rows, eased toward want
	want   float32
}

// newTreeView flattens the tree once. It only changes when the tree does.
func newTreeView(t *tree) *treeView {
	tv := &treeView{at: map[string]int{}}
	if t == nil || t.root == nil {
		return tv
	}
	var walk func(n *node, depth int, lastOf []bool)
	walk = func(n *node, depth int, lastOf []bool) {
		tv.at[n.path] = len(tv.rows)
		tv.rows = append(tv.rows, row{n: n, depth: depth, lastOf: lastOf})
		kids := append([]*node(nil), n.children...)
		sort.Slice(kids, func(i, j int) bool {
			if kids[i].dir != kids[j].dir {
				return kids[i].dir // folders first, as a file manager shows them
			}
			return kids[i].name < kids[j].name
		})
		for i, c := range kids {
			// a fresh slice per child: appending to the parent's would let
			// siblings share a backing array and overwrite each other
			next := make([]bool, depth+1)
			copy(next, lastOf)
			next[depth] = i == len(kids)-1
			walk(c, depth+1, next)
		}
	}
	walk(t.root, 0, nil)
	return tv
}

// follow slides the view so that the given rows sit near the middle. The
// first that exists wins, so what she is looking at takes precedence over
// the folder it is in.
func (tv *treeView) follow(visible int, paths ...string) {
	if visible <= 0 || len(tv.rows) == 0 {
		return
	}
	sel := -1
	for _, p := range paths {
		if i, ok := tv.at[p]; ok {
			sel = i
			break
		}
	}
	if sel < 0 {
		return
	}
	want := float32(sel - visible/2)
	if max := float32(len(tv.rows) - visible); want > max {
		want = max
	}
	if want < 0 {
		want = 0
	}
	tv.want = want
}

// ease moves the view toward where it wants to be, so a jump of thirty rows
// reads as a scroll rather than a cut.
func (tv *treeView) ease(dt float32) {
	k := dt * 9
	if k > 1 {
		k = 1
	}
	tv.scroll += (tv.want - tv.scroll) * k
	if d := tv.want - tv.scroll; d < 0.01 && d > -0.01 {
		tv.scroll = tv.want
	}
}

// draw paints the tree in screen pixels. px is the type size; everything else
// is laid out from it.
func (tv *treeView) draw(r *renderer, w, h float32, px float32, here, facing string) {
	if px <= 0 || len(tv.rows) == 0 {
		return
	}
	r.use(float64(px)) // rasterised at this size, so the type is sharp
	m := ortho(w, h)
	s := px / float32(r.face.line)
	rowH := px * 1.5
	indent := px * 1.1
	x0 := px * 1.2
	top := px * 1.2

	visible := int((h - top*2) / rowH)
	if visible < 1 {
		visible = 1
	}

	// the column a branch at depth i runs down
	cx := func(i int) float32 { return x0 + float32(i)*indent + indent*0.5 }
	// where a row's name starts
	tx := func(d int) float32 {
		if d == 0 {
			return x0
		}
		return cx(d-1) + indent*0.9
	}

	first := int(tv.scroll)
	yOff := -(tv.scroll - float32(first)) * rowH // the part of a row scrolled off

	// the branches
	for i := first; i < first+visible+1 && i < len(tv.rows); i++ {
		rw := tv.rows[i]
		y := top + float32(i-first)*rowH + yOff
		mid := y + rowH*0.5

		// a vertical wherever an ancestor still has siblings to come
		for i := 0; i < rw.depth-1; i++ {
			if !rw.lastOf[i] {
				r.line(vec3{cx(i), y, 0}, vec3{cx(i), y + rowH, 0})
			}
		}
		if rw.depth > 0 {
			c := cx(rw.depth - 1)
			r.line(vec3{c, y, 0}, vec3{c, mid, 0}) // down to the corner
			if !rw.last() {
				r.line(vec3{c, mid, 0}, vec3{c, y + rowH, 0}) // and onward
			}
			r.line(vec3{c, mid, 0}, vec3{tx(rw.depth) - indent*0.2, mid, 0})
		}
	}
	r.flushLines(m, sage)

	// what she is in, and what she is looking at: a ring round each
	for _, p := range []string{here, facing} {
		if p == "" {
			continue
		}
		i, ok := tv.at[p]
		if !ok || i < first || i > first+visible {
			continue
		}
		rw := tv.rows[i]
		y := top + float32(i-first)*rowH + yOff
		x := tx(rw.depth)
		wd := r.widthPx(rw.n.name, s) + px*0.5
		a := vec3{x - px*0.25, y + rowH*0.1, 0}
		b := vec3{x + wd, y + rowH*0.9, 0}
		r.line(a, vec3{b.x, a.y, 0})
		r.line(vec3{b.x, a.y, 0}, b)
		r.line(b, vec3{a.x, b.y, 0})
		r.line(vec3{a.x, b.y, 0}, a)
	}
	r.flushLines(m, sage)

	// and the names, in two passes: one colour to a flush, and the folder
	// she is in and the file she is facing are in the other colour
	marked := func(p string) bool {
		return p != "" && (p == here || p == facing)
	}
	for _, pass := range []struct {
		sel bool
		c   rgba
	}{{false, sage}, {true, dracula}} {
		for i := first; i < first+visible+1 && i < len(tv.rows); i++ {
			rw := tv.rows[i]
			if marked(rw.n.path) != pass.sel {
				continue
			}
			y := top + float32(i-first)*rowH + yOff
			name := rw.n.name
			if rw.n.dir && rw.depth > 0 {
				name += "/"
			}
			r.text2d(tx(rw.depth), y+rowH*0.1, name, s)
		}
		r.flushText(m, pass.c)
	}
}
