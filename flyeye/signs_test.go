package main

import (
	"math"
	"testing"
)

// offsetOf2 does what the sign shader does: take the two flat ends a vertex
// carries, find the perpendicular, and step along it by its side.
func offsetOf2(pos, other [2]float32, side, halfW float32) [2]float32 {
	dx, dy := other[0]-pos[0], other[1]-pos[1]
	l := float32(math.Hypot(float64(dx), float64(dy)))
	if l < 1e-5 {
		dx, dy, l = 1, 0, 1
	}
	nx, ny := -dy/l, dx/l
	return [2]float32{pos[0] + nx*halfW*side, pos[1] + ny*halfW*side}
}

// The flat expansion must tile its quad exactly, like the world-space one.
// Both triangles have to come off the same diagonal: taking one from each
// leaves a hole down the middle of every line, and nothing else catches it.
func TestExpand2LeavesNoHole(t *testing.T) {
	pos, other, side := expand2([]seg{{0, 0, 1, 0}})
	if len(pos) != 12 || len(other) != 12 || len(side) != 6 {
		t.Fatalf("one segment gave %d/%d/%d floats, want 12/12/6",
			len(pos), len(other), len(side))
	}

	const halfW = 0.1
	var tri [2][3][2]float32
	corners := map[[2]float32]int{}
	for v := 0; v < 6; v++ {
		p := [2]float32{pos[v*2], pos[v*2+1]}
		o := [2]float32{other[v*2], other[v*2+1]}
		if !((p == [2]float32{0, 0} && o == [2]float32{1, 0}) ||
			(p == [2]float32{1, 0} && o == [2]float32{0, 0})) {
			t.Fatalf("vertex %d pairs %v with %v, not the segment", v, p, o)
		}
		q := offsetOf2(p, o, side[v], halfW)
		tri[v/3][v%3] = q
		corners[q]++
	}

	if len(corners) != 4 {
		t.Fatalf("the quad has %d corners, want 4: %v", len(corners), corners)
	}
	var once, twice int
	for _, n := range corners {
		switch n {
		case 1:
			once++
		case 2:
			twice++
		default:
			t.Fatalf("a corner appears %d times", n)
		}
	}
	if once != 2 || twice != 2 {
		t.Fatalf("corners appear %d once and %d twice, want 2 and 2: the two "+
			"triangles must share one diagonal", once, twice)
	}

	inside := func(tr [3][2]float32, px, py float32) bool {
		sign := func(a, b, c [2]float32) float32 {
			return (a[0]-c[0])*(b[1]-c[1]) - (b[0]-c[0])*(a[1]-c[1])
		}
		p := [2]float32{px, py}
		d1, d2, d3 := sign(p, tr[0], tr[1]), sign(p, tr[1], tr[2]), sign(p, tr[2], tr[0])
		neg := d1 < 0 || d2 < 0 || d3 < 0
		pos := d1 > 0 || d2 > 0 || d3 > 0
		return !(neg && pos)
	}
	for ix := 1; ix < 20; ix++ {
		for iy := -9; iy <= 9; iy++ {
			px, py := float32(ix)*0.05, float32(iy)*0.01
			if !inside(tri[0], px, py) && !inside(tri[1], px, py) {
				t.Fatalf("(%.3f, %.3f) is inside the line but in neither "+
					"triangle: the quad has a hole", px, py)
			}
		}
	}
}

// The three templates must be closed shapes of the right size, since the
// instanced marks and the world-space ones both come from them.
func TestTemplates(t *testing.T) {
	for _, tc := range []struct {
		name  string
		segs  []seg
		lines int
	}{
		{"folder", triDownSegs(), 3},
		{"back", triUpSegs(), 3},
		{"file", saltSegs(), saltSegments + 1}, // round, plus the diameter
	} {
		if len(tc.segs) != tc.lines {
			t.Fatalf("%s has %d lines, want %d", tc.name, len(tc.segs), tc.lines)
		}
		// a template fits a unit box about the origin, so "size" is its
		// full width and every mark on a ring measures the same
		for _, s := range tc.segs {
			for _, v := range [][2]float32{{s.x0, s.y0}, {s.x1, s.y1}} {
				if abs(v[0]) > 0.5+1e-4 || abs(v[1]) > 0.5+1e-4 {
					t.Fatalf("%s reaches (%v, %v), outside the unit box",
						tc.name, v[0], v[1])
				}
			}
		}
	}

	// the triangles point the way they are named
	var lowest, highest float32
	for _, s := range triDownSegs() {
		lowest = minF32(lowest, minF32(s.y0, s.y1))
	}
	for _, s := range triUpSegs() {
		highest = maxF32(highest, maxF32(s.y0, s.y1))
	}
	if !near(lowest, -0.5) {
		t.Fatalf("the folder mark reaches down to %v, want -0.5", lowest)
	}
	if !near(highest, 0.5) {
		t.Fatalf("the back mark reaches up to %v, want 0.5", highest)
	}

	// the salt circle closes, and its last line is the diameter
	s := saltSegs()
	if first, last := s[0], s[len(s)-2]; !near(first.x0, last.x1) || !near(first.y0, last.y1) {
		t.Fatalf("the circle does not close: starts %v,%v ends %v,%v",
			first.x0, first.y0, last.x1, last.y1)
	}
	if bar := s[len(s)-1]; !near(bar.y0, 0) || !near(bar.y1, 0) ||
		!near(bar.x0, -0.5) || !near(bar.x1, 0.5) {
		t.Fatalf("the diameter is %+v, want a flat line across", bar)
	}
}

// Every mark must reach the template for its own kind, and none go missing.
func TestSignsAreSortedByKind(t *testing.T) {
	s := buildScene(deepTree(), defaults(), nil)
	var down, up, file int
	for _, d := range s.discs {
		for _, m := range d.marks {
			switch m.kind {
			case markDir:
				down++
			case markUp:
				up++
			default:
				file++
			}
		}
	}
	if total := down + up + file; total != len(s.allMarks()) {
		t.Fatalf("sorting found %d marks, the scene holds %d", total, len(s.allMarks()))
	}
	// every folder below the top has exactly one way back out
	var nested int
	for _, d := range s.discs {
		if d.parent != nil {
			nested++
		}
	}
	if up != nested {
		t.Fatalf("%d ways back out for %d nested folders", up, nested)
	}
	if down == 0 || file == 0 {
		t.Fatalf("nothing to instance: %d folders, %d files", down, file)
	}
}
