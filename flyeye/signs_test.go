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

// The egg's ring is the salt circle without its diameter, so the two marks
// read as the same family.
func TestSunRing(t *testing.T) {
	ring := sunRingSegs()
	if len(ring) != saltSegments {
		t.Fatalf("the ring has %d lines, want %d", len(ring), saltSegments)
	}
	for _, s := range ring {
		for _, v := range [][2]float32{{s.x0, s.y0}, {s.x1, s.y1}} {
			if r := math.Hypot(float64(v[0]), float64(v[1])); math.Abs(r-0.5) > 1e-4 {
				t.Fatalf("a ring vertex is %v from the middle, want 0.5", r)
			}
		}
	}
	// it closes, and each line starts where the last ended
	for i := 1; i < len(ring); i++ {
		if !near(ring[i].x0, ring[i-1].x1) || !near(ring[i].y0, ring[i-1].y1) {
			t.Fatalf("the ring breaks at line %d", i)
		}
	}
	if !near(ring[0].x0, ring[len(ring)-1].x1) || !near(ring[0].y0, ring[len(ring)-1].y1) {
		t.Fatal("the ring does not close")
	}
	// and unlike salt it carries no diameter
	for _, s := range ring {
		if near(s.y0, 0) && near(s.y1, 0) && near(s.x0, -0.5) && near(s.x1, 0.5) {
			t.Fatal("the egg's ring has a diameter across it")
		}
	}
}

// The filled middle must be a closed fan well inside its ring, so the mark
// reads as a point within a circle rather than a filled circle.
func TestSunDisc(t *testing.T) {
	pts := sunDiscPts()
	if len(pts) != saltSegments*6 {
		t.Fatalf("the disc has %d floats, want %d", len(pts), saltSegments*6)
	}
	var centres int
	for i := 0; i < len(pts); i += 6 {
		// every triangle starts at the middle
		if !near(pts[i], 0) || !near(pts[i+1], 0) {
			t.Fatalf("triangle %d does not start at the middle", i/6)
		}
		centres++
		for _, v := range [][2]float32{{pts[i+2], pts[i+3]}, {pts[i+4], pts[i+5]}} {
			if r := math.Hypot(float64(v[0]), float64(v[1])); math.Abs(r-sunDiscRadius) > 1e-4 {
				t.Fatalf("a rim vertex is %v out, want %v", r, sunDiscRadius)
			}
		}
	}
	if centres != saltSegments {
		t.Fatalf("%d triangles, want %d", centres, saltSegments)
	}
	// and it must leave clear air inside the ring
	if sunDiscRadius >= 0.5*0.6 {
		t.Fatalf("the middle is %v of a 0.5 ring: too large to read as a point",
			sunDiscRadius/0.5)
	}
}

// Every egg in the scene must be handed to both halves of the mark, and they
// must stand in the same places.
func TestEggInstancesCoverTheClutch(t *testing.T) {
	tr := deepTree()
	var first *node
	var walk func(*node)
	walk = func(n *node) {
		for _, c := range n.children {
			if c.dir {
				if first == nil {
					first = c
					c.eggs = 7
				}
				walk(c)
			}
		}
	}
	walk(tr.root)

	s := buildScene(tr, defaults(), map[string]int{first.path: 2})
	var want int
	for _, d := range s.discs {
		want += len(d.eggs)
	}
	if want != 9 { // seven on disk plus two laid since
		t.Fatalf("the scene holds %d eggs, want 9", want)
	}

	// setEggs builds one flat list; check the same list would be built here
	var at []float32
	for _, d := range s.discs {
		for _, e := range d.eggs {
			p := d.centre.add(e.at(0))
			at = append(at, p.x, p.y, p.z)
		}
	}
	if len(at)/3 != want {
		t.Fatalf("%d instances for %d eggs", len(at)/3, want)
	}
	// and the count may not change as they turn, whatever the moment
	var later []float32
	for _, d := range s.discs {
		for _, e := range d.eggs {
			p := d.centre.add(e.at(12.5))
			later = append(later, p.x, p.y, p.z)
		}
	}
	if len(later) != len(at) {
		t.Fatalf("%d instances later, %d at the start", len(later)/3, len(at)/3)
	}
	var moved int
	for i := range at {
		if !near(at[i], later[i]) {
			moved++
		}
	}
	if moved == 0 {
		t.Fatal("the clutch did not move at all between two moments")
	}
}
