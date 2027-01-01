package main

import (
	"math"
	"testing"
)

// runs returns the occupied stretches of the strip, as (start, length) in
// bins, walked round the wrap.
func runs(s []float32, floor float32) [][2]int {
	start := -1
	for b := 0; b < skyBins; b++ {
		if s[b] <= floor && s[(b+1)%skyBins] > floor {
			start = (b + 1) % skyBins
			break
		}
	}
	if start < 0 {
		return nil // all of it, or none of it
	}
	var out [][2]int
	b, n := start, 0
	for n < skyBins {
		if s[b] > floor {
			i, l := b, 0
			for s[b] > floor && l < skyBins {
				b = (b + 1) % skyBins
				l++
				n++
			}
			out = append(out, [2]int{i, l})
			continue
		}
		b = (b + 1) % skyBins
		n++
	}
	return out
}

func gaps(rs [][2]int) []int {
	if len(rs) < 2 {
		return nil
	}
	out := make([]int, 0, len(rs))
	for i := range rs {
		j := (i + 1) % len(rs)
		g := rs[j][0] - (rs[i][0] + rs[i][1])
		for g < 0 {
			g += skyBins
		}
		out = append(out, g)
	}
	return out
}

// The shipped settings, not numbers picked for the tests: sparseness,
// clumping and thinness are properties of what actually runs, and a default
// that loses one of them should fail here rather than on a wall.
func testBake() []float32 {
	c := defaults()
	return bakeSkyline(int(c.TreeClumps), int(c.TreeCount),
		float32(c.TreeSpread), float32(c.TreeWide), uint64(c.TreeSeed))
}

const floor = 0.01

// A bin has to be finer than a pixel, or a line a pixel wide cannot be held
// in the strip at all and no setting will make one.
func TestStripIsFinerThanAPixel(t *testing.T) {
	const degPerBin = 360.0 / skyBins
	// 60 degrees vertical at 16:9 is about 92 across; 1920 pixels over that
	const degPerPixel = 92.0 / 1920
	if degPerBin > degPerPixel {
		t.Fatalf("a bin is %.4f degrees and a pixel is %.4f: the strip is too coarse "+
			"to hold a thin line", degPerBin, degPerPixel)
	}
}

// Thin. This is the whole look: a vertical at that distance is a hair, not a
// band.
func TestVerticalsAreThin(t *testing.T) {
	rs := runs(testBake(), floor)
	if len(rs) == 0 {
		t.Fatal("nothing stands anywhere")
	}
	widths := make([]int, len(rs))
	for i, r := range rs {
		widths[i] = r[1]
	}
	sortInts(widths)
	median := widths[len(widths)/2]
	worst := widths[len(widths)-1]

	const degPerBin = 360.0 / skyBins
	// a pixel is about 0.048 degrees; a blurred one is a few of those at most
	if d := float64(median) * degPerBin; d > 0.15 {
		t.Fatalf("the usual vertical is %.3f degrees wide (%d bins): too thick",
			d, median)
	}
	if d := float64(worst) * degPerBin; d > 0.6 {
		t.Fatalf("the widest vertical is %.3f degrees (%d bins): a band, not a line",
			d, worst)
	}
}

// Sparse. An unbroken ring is fog, and the horizon band is already doing fog.
func TestSkylineIsSparse(t *testing.T) {
	s := testBake()
	var standing int
	for _, v := range s {
		if v > floor {
			standing++
		}
	}
	if f := float64(standing) / skyBins; f > 0.10 {
		t.Fatalf("%.0f%% of the turn is occupied: that is a continuous band, "+
			"not verticals", f*100)
	}
	if standing == 0 {
		t.Fatal("nothing stands anywhere")
	}
}

// In knots, not evenly spread. Evenly spaced verticals read as a comb; what
// says distance is a few groups with real emptiness between them.
func TestVerticalsComeInClumps(t *testing.T) {
	g := gaps(runs(testBake(), floor))
	if len(g) < 4 {
		t.Fatalf("only %d gaps to judge", len(g))
	}
	sortInts(g)
	median, biggest := g[len(g)/2], g[len(g)-1]
	if median == 0 {
		median = 1
	}
	// between clumps the sky is tens of degrees wide; inside one the gaps
	// are fractions of a degree. A comb would have them all alike.
	if r := biggest / median; r < 20 {
		t.Fatalf("the largest gap is only %dx the usual one (%d vs %d bins): "+
			"these are evenly spread, not clumped", r, biggest, median)
	}
}

// The strip is a circle. A seam would stand in the distance as a crease at
// one fixed bearing, which nobody notices until it is on a wall in a gallery.
func TestSkylineHasNoSeam(t *testing.T) {
	s := bakeSkyline(40, 6, 3, 0.05, 7)
	var worst float32
	for b := 1; b < skyBins-1; b++ {
		if d := float32(math.Abs(float64(s[b+1] - s[b]))); d > worst {
			worst = d
		}
	}
	if seam := float32(math.Abs(float64(s[0] - s[skyBins-1]))); seam > worst {
		t.Fatalf("the wrap jumps %.5f, worse than the worst step elsewhere %.5f",
			seam, worst)
	}
}

// Same seed, same skyline, run after run.
func TestSkylineIsDeterministic(t *testing.T) {
	a, b := testBake(), testBake()
	for i := range a {
		if a[i] != b[i] {
			t.Fatalf("bin %d differs between bakes", i)
		}
	}
	d := defaults()
	c := bakeSkyline(int(d.TreeClumps), int(d.TreeCount),
		float32(d.TreeSpread), float32(d.TreeWide), uint64(d.TreeSeed)+1)
	var same int
	for i := range a {
		if a[i] == c[i] {
			same++
		}
	}
	if same == len(a) {
		t.Fatal("a different seed gave the identical skyline")
	}
}

// Strength has to vary, or it reads as a printed pattern.
func TestStrengthVaries(t *testing.T) {
	s := testBake()
	var lo, hi float32 = 9, -9
	for _, r := range runs(s, floor) {
		var peak float32
		for d := 0; d < r[1]; d++ {
			peak = maxF32(peak, s[(r[0]+d)%skyBins])
		}
		lo, hi = minF32(lo, peak), maxF32(hi, peak)
	}
	if hi/lo < 1.8 {
		t.Fatalf("the verticals run %v to %v: too alike", lo, hi)
	}
}

// Turning the knobs up has to fill the sky, and down has to empty it: the
// point of them is that they reach.
func TestTheKnobsReach(t *testing.T) {
	var last float64 = -1
	for _, clumps := range []int{2, 9, 40, 200} {
		s := bakeSkyline(clumps, 4, 2.5, 0.05, 7)
		var standing int
		for _, v := range s {
			if v > floor {
				standing++
			}
		}
		f := float64(standing) / skyBins
		if f <= last {
			t.Fatalf("%d clumps filled %.3f of the turn, no more than the step before (%.3f)",
				clumps, f, last)
		}
		last = f
	}
	// and a wider setting makes a wider line
	thin := runs(bakeSkyline(9, 4, 2.5, 0.04, 7), floor)
	fat := runs(bakeSkyline(9, 4, 2.5, 0.4, 7), floor)
	if len(thin) == 0 || len(fat) == 0 {
		t.Fatal("one of the bakes is empty")
	}
	var tw, fw int
	for _, r := range thin {
		tw += r[1]
	}
	for _, r := range fat {
		fw += r[1]
	}
	if fw <= tw {
		t.Fatalf("width 0.4 covered %d bins, width 0.04 covered %d", fw, tw)
	}
}

// The settings reachable by typing in the panel must not produce rubbish.
func TestSkylineSurvivesSillySettings(t *testing.T) {
	for _, c := range []struct {
		clumps, per  int
		spread, wide float32
		seed         uint64
	}{
		{0, 4, 2.5, 0.05, 7}, {9, 0, 2.5, 0.05, 7}, {-3, -3, 2.5, 0.05, 7},
		{9, 4, 0, 0.05, 7}, {9, 4, 2.5, 0, 7}, {9, 4, -5, -5, 7},
		{9, 4, 2.5, 0.05, 0}, {1, 1, 0, 0.05, 1}, {9, 4, 400, 0.05, 7},
	} {
		s := bakeSkyline(c.clumps, c.per, c.spread, c.wide, c.seed)
		if len(s) != skyBins {
			t.Fatalf("%+v gave a strip of %d", c, len(s))
		}
		for i, v := range s {
			if math.IsNaN(float64(v)) || math.IsInf(float64(v), 0) || v < 0 {
				t.Fatalf("%+v put %v in bin %d", c, v, i)
			}
		}
	}
}

// The strip is the same size whatever stands in it: that is the bake.
func TestStripSizeDoesNotFollowTheCount(t *testing.T) {
	for _, n := range []int{1, 50, 500} {
		if got := len(bakeSkyline(n, n, 2.5, 0.05, 1)); got != skyBins {
			t.Fatalf("%d clumps gave a strip of %d", n, got)
		}
	}
}

func sortInts(a []int) {
	for i := 1; i < len(a); i++ {
		for j := i; j > 0 && a[j] < a[j-1]; j-- {
			a[j], a[j-1] = a[j-1], a[j]
		}
	}
}
