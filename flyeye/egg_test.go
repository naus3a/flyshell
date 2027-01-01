package main

import (
	"fmt"
	"math"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// Counting must agree with flyshell, which writes one ";; laid " per egg.
func TestEggsAtCountsRecords(t *testing.T) {
	dir := t.TempDir()
	var b strings.Builder
	const want = 7
	for i := 0; i < want; i++ {
		fmt.Fprintf(&b, ";; flyshell egg\n;; laid 2026-12-31T15:58:3%dZ at %s\n", i, dir)
		fmt.Fprintf(&b, ";; mother 36f16852  egg %d  age %ds\n", i+1, i*2)
		b.WriteString(";; smell DP1l=100 VM5d=73\n")
		b.WriteString(";; carries 690 of 2770 synapses in 3 segments\n")
		b.WriteString("H4sIAAAAAAAC/4y9Sa5lS24t2P9jCQjkWixHIySQ2VAr\n\n")
	}
	if err := os.WriteFile(filepath.Join(dir, eggName), []byte(b.String()), 0o644); err != nil {
		t.Fatal(err)
	}
	if got := eggsAt(dir); got != want {
		t.Fatalf("counted %d eggs, want %d", got, want)
	}
	if got := eggsAt(t.TempDir()); got != 0 {
		t.Fatalf("a folder with no clutch counted %d", got)
	}
}

// And against one she really wrote, if it is still around.
func TestEggsAtOnARealClutch(t *testing.T) {
	const real = "/tmp/lay/world"
	if _, err := os.Stat(filepath.Join(real, eggName)); err != nil {
		t.Skip("no real clutch to hand")
	}
	if got := eggsAt(real); got != 5 {
		t.Fatalf("counted %d in the real clutch, want 5", got)
	}
}

// The walk must pick the count up, and must not let .eggs into the ring.
func TestWalkFindsTheClutch(t *testing.T) {
	root := t.TempDir()
	sub := filepath.Join(root, "nest")
	os.MkdirAll(sub, 0o755)
	os.WriteFile(filepath.Join(sub, "a.txt"), []byte("x"), 0o644)
	os.WriteFile(filepath.Join(sub, eggName),
		[]byte(";; laid 1 at x\nblob\n\n;; laid 2 at x\nblob\n\n"), 0o644)

	tr, err := walk(root, 500000)
	if err != nil {
		t.Fatal(err)
	}
	n := tr.find(sub)
	if n == nil {
		t.Fatal("the nest folder is missing")
	}
	if n.eggs != 2 {
		t.Fatalf("the walk found %d eggs, want 2", n.eggs)
	}
	for _, c := range n.children {
		if c.name == eggName {
			t.Fatal(".eggs entered the tree as a thing in the world")
		}
	}
	if len(n.children) != 1 {
		t.Fatalf("the nest holds %d entries, want just a.txt", len(n.children))
	}
}

// orbits is the scatter with the orbit rates pinned, for the tests that only
// care about where a clutch starts.
func orbits(path string, n int, radius float32) []egg {
	return eggSpots(path, n, radius, 0.02, 0.06)
}

func TestEggSpotsStayInsideTheFolder(t *testing.T) {
	const r = 6
	spots := orbits("/r/somewhere", 400, r)
	if len(spots) != 400 {
		t.Fatalf("%d spots for 400 eggs", len(spots))
	}
	for _, e := range spots {
		// an orbit is a circle about the middle, so testing the start tests
		// every moment of it
		p := e.at(0)
		d := math.Sqrt(float64(p.x*p.x + p.y*p.y + p.z*p.z))
		if d > r {
			t.Fatalf("an egg is %.3f from the middle, outside the radius %v", d, r)
		}
	}
}

// They must fill the space around the middle, not lie on the plane.
func TestEggSpotsAreThreeDimensional(t *testing.T) {
	spots := orbits("/r/somewhere", 600, 6)
	var lo, hi vec3
	for _, e := range spots {
		p := e.at(0)
		lo = vec3{minF32(lo.x, p.x), minF32(lo.y, p.y), minF32(lo.z, p.z)}
		hi = vec3{maxF32(hi.x, p.x), maxF32(hi.y, p.y), maxF32(hi.z, p.z)}
	}
	// every axis must reach both ways, Y included: the point of the exercise
	for _, a := range []struct {
		name   string
		lo, hi float32
	}{{"x", lo.x, hi.x}, {"y", lo.y, hi.y}, {"z", lo.z, hi.z}} {
		if a.lo >= -1 || a.hi <= 1 {
			t.Fatalf("%s only spans %.2f to %.2f: not spread in three dimensions",
				a.name, a.lo, a.hi)
		}
	}
	// and they must not all sit at the same distance, which a shell would be
	var near, far int
	for _, e := range spots {
		if e.radius < 3 {
			near++
		} else {
			far++
		}
	}
	if near == 0 || far == 0 {
		t.Fatalf("the distances are not varied: %d near, %d far", near, far)
	}
}

func TestEggSpotsAreStable(t *testing.T) {
	a := orbits("/r/nest", 12, 5)
	b := orbits("/r/nest", 12, 5)
	for i := range a {
		if a[i] != b[i] {
			t.Fatalf("egg %d moved or changed pace between runs", i)
		}
	}
	// a different folder, and a different egg, must land elsewhere
	if c := orbits("/r/other", 12, 5); c[0] == a[0] {
		t.Fatal("two folders put their first egg in the same place")
	}
	if a[0] == a[1] {
		t.Fatal("two eggs in one nest share a spot")
	}
	// growing the clutch must not move the eggs already in it
	for i, p := range orbits("/r/nest", 20, 5)[:12] {
		if p != a[i] {
			t.Fatalf("laying more moved egg %d", i)
		}
	}
	if orbits("/r/nest", 0, 5) != nil {
		t.Fatal("an empty nest produced spots")
	}
}

// ---- the orbits ----

// Turning must not carry an egg out of its folder, or let it drift inward:
// the distance is the one thing the motion may not change.
func TestOrbitsHoldTheirDistance(t *testing.T) {
	for _, e := range orbits("/r/nest", 60, 5) {
		want := float64(e.radius)
		for _, t2 := range []float64{0, 0.3, 7, 41.5, 600, 10000} {
			p := e.at(t2)
			got := math.Sqrt(float64(p.dot(p)))
			if math.Abs(got-want) > 1e-3 {
				t.Fatalf("at t=%v the egg is %.4f out, want %.4f", t2, got, want)
			}
		}
	}
}

// The orbit has to start exactly where the egg used to sit: the motion was
// added to the scatter, it did not replace it.
func TestOrbitsStartWhereTheyWerePlaced(t *testing.T) {
	for i, e := range orbits("/r/nest", 40, 5) {
		if p, want := e.at(0), e.u.scale(e.radius); !near(p.x, want.x) ||
			!near(p.y, want.y) || !near(p.z, want.z) {
			t.Fatalf("egg %d starts at %+v, want %+v", i, p, want)
		}
	}
}

// A plane needs two axes at right angles, or the circle comes out an ellipse.
func TestOrbitPlanesAreSquare(t *testing.T) {
	for i, e := range orbits("/r/nest", 200, 5) {
		if d := e.u.dot(e.v); math.Abs(float64(d)) > 1e-4 {
			t.Fatalf("egg %d has axes %v off square", i, d)
		}
		for _, a := range []struct {
			name string
			v    vec3
		}{{"u", e.u}, {"v", e.v}} {
			if l := math.Sqrt(float64(a.v.dot(a.v))); math.Abs(l-1) > 1e-4 {
				t.Fatalf("egg %d axis %s is %.4f long, want 1", i, a.name, l)
			}
		}
	}
}

// The planes must actually differ, or the whole clutch turns as one disc.
func TestOrbitPlanesVary(t *testing.T) {
	es := orbits("/r/nest", 80, 5)
	first := es[0].u.cross(es[0].v)
	var differs int
	for _, e := range es[1:] {
		if n := e.u.cross(e.v); math.Abs(float64(n.dot(first))) < 0.95 {
			differs++
		}
	}
	if differs < len(es)/2 {
		t.Fatalf("only %d of %d eggs turn in their own plane", differs, len(es)-1)
	}
}

// The pace stays between the two the panel exposes, and the clutch does not
// wheel round together: some go one way, some the other.
func TestOrbitRatesStayWithinTheirBounds(t *testing.T) {
	const slow, fast = 0.02, 0.06
	var cw, ccw int
	for i, e := range eggSpots("/r/nest", 200, 5, slow, fast) {
		m := float32(math.Abs(float64(e.rate)))
		if m < slow-1e-6 || m > fast+1e-6 {
			t.Fatalf("egg %d turns at %v, outside %v..%v", i, m, slow, fast)
		}
		if e.rate < 0 {
			cw++
		} else {
			ccw++
		}
	}
	if cw == 0 || ccw == 0 {
		t.Fatalf("every egg turns the same way: %d one way, %d the other", cw, ccw)
	}
}

// The two knobs may be typed in either order without everything stopping.
func TestOrbitRatesTolerateSwappedBounds(t *testing.T) {
	for i, e := range eggSpots("/r/nest", 30, 5, 0.06, 0.02) {
		if m := float32(math.Abs(float64(e.rate))); m < 0.02-1e-6 || m > 0.06+1e-6 {
			t.Fatalf("egg %d turns at %v with the bounds the wrong way round", i, m)
		}
	}
}

// A single rate means a clutch that turns in step, which is a thing someone
// may well want to set.
func TestEqualBoundsGiveOneRate(t *testing.T) {
	for i, e := range eggSpots("/r/nest", 20, 5, 0.04, 0.04) {
		if m := float32(math.Abs(float64(e.rate))); !near(m, 0.04) {
			t.Fatalf("egg %d turns at %v, want 0.04", i, m)
		}
	}
}

// Standing still has to stay possible: zero is a legitimate setting and must
// leave the clutch exactly where it was scattered.
func TestZeroRatesHoldStill(t *testing.T) {
	for i, e := range eggSpots("/r/nest", 20, 5, 0, 0) {
		if p, q := e.at(0), e.at(9999); p != q {
			t.Fatalf("egg %d moved from %+v to %+v at rate zero", i, p, q)
		}
	}
}

// Only an egg that reached the disk counts, and it must say so.
func TestOnlyWrittenEggsCount(t *testing.T) {
	st := newState()
	st.read(strings.NewReader(strings.Join([]string{
		"R /r",
		"P 100 /r/alpha",
		"2450 lay /r/alpha 1 here 1 total",
		"2550 egg /r/alpha 338 of 1955 synapses, mother b0b7f01b",
		"4300 lay /r/beta 1 here 2 total",
	}, "\n")))

	got := st.eggCounts()
	if got["/r/alpha"] != 1 {
		t.Fatalf("alpha has %d eggs, want 1", got["/r/alpha"])
	}
	if got["/r/beta"] != 0 {
		t.Fatalf("beta was only decided on, never written, but counted %d", got["/r/beta"])
	}
	if v := st.snapshot().eggVer; v != 1 {
		t.Fatalf("the version is %d after one egg, want 1", v)
	}

	// a second egg bumps it again, so the drawing knows to rebuild
	st.read(strings.NewReader("6300 egg /r/alpha 690 of 2770 synapses, mother 36f16852\n"))
	if v := st.snapshot().eggVer; v != 2 {
		t.Fatalf("the version is %d after two eggs, want 2", v)
	}
	if st.eggCounts()["/r/alpha"] != 2 {
		t.Fatal("the second egg was not counted")
	}
}

func minF32(a, b float32) float32 {
	if a < b {
		return a
	}
	return b
}
func maxF32(a, b float32) float32 {
	if a > b {
		return a
	}
	return b
}
