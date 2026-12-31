package main

import (
	"math"
	"testing"
)

// offsetOf does in Go exactly what the vertex shader does: take the two ends
// a vertex carries, work out the screen-space perpendicular, and step along
// it by its side. Running the same arithmetic here is what makes the quad
// checkable without a window.
func offsetOf(pos, other [3]float32, side, halfW float32) [3]float32 {
	dx := other[0] - pos[0]
	dy := other[1] - pos[1]
	l := float32(math.Hypot(float64(dx), float64(dy)))
	if l < 1e-5 {
		dx, dy, l = 1, 0, 1
	}
	nx, ny := -dy/l, dx/l
	return [3]float32{pos[0] + nx*halfW*side, pos[1] + ny*halfW*side, pos[2]}
}

// A segment must come out as two triangles that tile its quad exactly: every
// corner present, the shared diagonal twice, and no gap in the middle.
func TestExpandTilesTheQuad(t *testing.T) {
	// a segment along +X, so the perpendicular is +Y and the corners are easy
	seg := []float32{0, 0, 0, 10, 0, 0}
	pos, other, side := expand(seg)

	if len(pos) != 18 || len(other) != 18 || len(side) != 6 {
		t.Fatalf("one segment gave %d/%d/%d floats, want 18/18/6",
			len(pos), len(other), len(side))
	}

	const halfW = 1
	corners := map[[2]float32]int{}
	for v := 0; v < 6; v++ {
		p := [3]float32{pos[v*3], pos[v*3+1], pos[v*3+2]}
		o := [3]float32{other[v*3], other[v*3+1], other[v*3+2]}
		if side[v] != 1 && side[v] != -1 {
			t.Fatalf("vertex %d has side %v, want +1 or -1", v, side[v])
		}
		// the far end must really be the other end of this segment
		if !((p == [3]float32{0, 0, 0} && o == [3]float32{10, 0, 0}) ||
			(p == [3]float32{10, 0, 0} && o == [3]float32{0, 0, 0})) {
			t.Fatalf("vertex %d pairs %v with %v, which is not the segment", v, p, o)
		}
		q := offsetOf(p, o, side[v], halfW)
		corners[[2]float32{q[0], q[1]}]++
	}

	// four distinct corners, two of them shared by both triangles
	if len(corners) != 4 {
		t.Fatalf("the quad has %d distinct corners, want 4: %v", len(corners), corners)
	}
	var once, twice int
	for c, n := range corners {
		switch n {
		case 1:
			once++
		case 2:
			twice++
		default:
			t.Fatalf("corner %v appears %d times", c, n)
		}
	}
	if once != 2 || twice != 2 {
		t.Fatalf("corners appear %d once and %d twice, want 2 and 2 "+
			"(the two triangles must share one diagonal)", once, twice)
	}
	for _, want := range [][2]float32{{0, -1}, {0, 1}, {10, -1}, {10, 1}} {
		if corners[want] == 0 {
			t.Fatalf("corner %v is missing from the quad", want)
		}
	}
}

// The middle of the segment must be covered. Two triangles picked from
// crossing diagonals leave a hole exactly here, and nothing else catches it.
func TestExpandLeavesNoHole(t *testing.T) {
	seg := []float32{0, 0, 0, 10, 0, 0}
	pos, other, side := expand(seg)
	const halfW = 1

	var tri [2][3][2]float32
	for v := 0; v < 6; v++ {
		p := [3]float32{pos[v*3], pos[v*3+1], pos[v*3+2]}
		o := [3]float32{other[v*3], other[v*3+1], other[v*3+2]}
		q := offsetOf(p, o, side[v], halfW)
		tri[v/3][v%3] = [2]float32{q[0], q[1]}
	}

	inside := func(tr [3][2]float32, px, py float32) bool {
		sign := func(a, b, c [2]float32) float32 {
			return (a[0]-c[0])*(b[1]-c[1]) - (b[0]-c[0])*(a[1]-c[1])
		}
		p := [2]float32{px, py}
		d1 := sign(p, tr[0], tr[1])
		d2 := sign(p, tr[1], tr[2])
		d3 := sign(p, tr[2], tr[0])
		neg := d1 < 0 || d2 < 0 || d3 < 0
		pos := d1 > 0 || d2 > 0 || d3 > 0
		return !(neg && pos)
	}

	// sample the quad: every point in it must be in one triangle or the other
	for ix := 1; ix < 20; ix++ {
		for iy := -9; iy <= 9; iy++ {
			px, py := float32(ix)*0.5, float32(iy)*0.1
			if !inside(tri[0], px, py) && !inside(tri[1], px, py) {
				t.Fatalf("(%.2f, %.2f) is inside the line but in neither "+
					"triangle: the quad has a hole", px, py)
			}
		}
	}
}

func TestExpandHandlesNothingAndMany(t *testing.T) {
	if p, o, s := expand(nil); len(p) != 0 || len(o) != 0 || len(s) != 0 {
		t.Fatal("expanding nothing produced vertices")
	}
	seg := make([]float32, 0, 60)
	for i := 0; i < 10; i++ {
		seg = append(seg, float32(i), 0, 0, float32(i)+1, 1, 2)
	}
	p, o, s := expand(seg)
	if len(p) != 10*18 || len(o) != 10*18 || len(s) != 10*6 {
		t.Fatalf("ten segments gave %d/%d/%d", len(p), len(o), len(s))
	}
	// the z of a vertex is its own end's z, never the far end's
	for v := 0; v < len(s); v++ {
		if p[v*3+2] != 0 && p[v*3+2] != 2 {
			t.Fatalf("vertex %d has z %v, which is neither end", v, p[v*3+2])
		}
	}
}

// A degenerate segment must not produce NaN, which would take the whole
// buffer with it.
func TestExpandSurvivesAZeroLengthSegment(t *testing.T) {
	pos, other, side := expand([]float32{5, 5, 5, 5, 5, 5})
	for v := 0; v < 6; v++ {
		p := [3]float32{pos[v*3], pos[v*3+1], pos[v*3+2]}
		o := [3]float32{other[v*3], other[v*3+1], other[v*3+2]}
		q := offsetOf(p, o, side[v], 1)
		for i, f := range q {
			if math.IsNaN(float64(f)) || math.IsInf(float64(f), 0) {
				t.Fatalf("vertex %d component %d is %v", v, i, f)
			}
		}
	}
}
