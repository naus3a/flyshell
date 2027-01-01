package main

import (
	"math"
	"testing"
)

// A range set in the panel has to be the range: if the noise ran past one,
// the camera would reach further than it was told to.
func TestWanderStaysInRange(t *testing.T) {
	// a lane repeats every 256, so one period at a fine step is every value
	// the drift will ever take
	var worst float32
	for i := 0; i < 256*2000; i++ {
		a, b := wander(float64(i)*0.0005, 1)
		for _, v := range [2]float32{a, b} {
			if m := float32(math.Abs(float64(v))); m > worst {
				worst = m
			}
		}
	}
	if worst > 1 {
		t.Fatalf("the drift reaches %.4f, past the range it was given", worst)
	}
	// and it must use most of what it was given, or the knob lies the other way
	if worst < 0.85 {
		t.Fatalf("the drift only reaches %.4f of its range", worst)
	}
}

// Both drifts must be of the same character. Walking a lattice line makes one
// lane weaker than the field and shaped unlike it, which showed up as a
// sideways wander plainly smaller than the vertical one.
func TestBothLanesBehaveAlike(t *testing.T) {
	var sd [2]float64
	var peak [2]float32
	const n = 400000
	for lane := 0; lane < 2; lane++ {
		var sum, sumsq float64
		for i := 0; i < n; i++ {
			a, b := wander(float64(i)*0.05, 1)
			v := a
			if lane == 1 {
				v = b
			}
			sum += float64(v)
			sumsq += float64(v) * float64(v)
			if m := float32(math.Abs(float64(v))); m > peak[lane] {
				peak[lane] = m
			}
		}
		mean := sum / n
		sd[lane] = math.Sqrt(sumsq/n - mean*mean)
	}
	if r := sd[0] / sd[1]; r < 0.75 || r > 1.33 {
		t.Fatalf("the two drifts differ in size: sd %.4f and %.4f", sd[0], sd[1])
	}
	if r := peak[0] / peak[1]; r < 0.7 || r > 1.43 {
		t.Fatalf("the two drifts differ in reach: %.4f and %.4f", peak[0], peak[1])
	}
}

// Up and across must not be the same signal, or the camera slides along one
// diagonal instead of wandering.
func TestTheTwoDriftsAreIndependent(t *testing.T) {
	var sx, sy, sxy, sxx, syy float64
	const n = 200000
	for i := 0; i < n; i++ {
		a, b := wander(float64(i)*0.05, 1)
		sx += float64(a)
		sy += float64(b)
		sxy += float64(a) * float64(b)
		sxx += float64(a) * float64(a)
		syy += float64(b) * float64(b)
	}
	r := (n*sxy - sx*sy) / math.Sqrt((n*sxx-sx*sx)*(n*syy-sy*sy))
	if math.Abs(r) > 0.2 {
		t.Fatalf("the two drifts correlate at %.4f", r)
	}
}

// Smooth, or the camera shakes instead of drifting. The step between frames
// must stay small at the pace the panel actually offers.
func TestWanderIsSmooth(t *testing.T) {
	const frame = 1.0 / 60
	for _, rate := range []float32{0.05, 0.09, 0.5, 2} {
		var worst float32
		var pa, pb float32
		for i := 0; i < 200000; i++ {
			a, b := wander(float64(i)*frame, rate)
			if i > 0 {
				for _, d := range [2]float32{a - pa, b - pb} {
					if m := float32(math.Abs(float64(d))); m > worst {
						worst = m
					}
				}
			}
			pa, pb = a, b
		}
		// at one unit a second the field moves 1/60 of a cell a frame, and
		// the gradient cannot carry it much past that
		if limit := rate * frame * 4; worst > limit {
			t.Fatalf("rate %v jumps %.5f in a frame, past %.5f", rate, worst, limit)
		}
	}
}

// Noise is not random: it is continuous, and that is the whole reason for it.
func TestNoiseIsContinuous(t *testing.T) {
	for _, at := range []float32{0, 0.5, 1, 17.31, -3.7, 128.25} {
		a := perlin2(at, laneAcross)
		b := perlin2(at+1e-4, laneAcross)
		if d := math.Abs(float64(a - b)); d > 1e-3 {
			t.Fatalf("at %v the field jumps %.5f over a step of 1e-4", at, d)
		}
	}
}

// It must be the same wander on every machine and in every run, or nothing
// about it can be tuned.
func TestNoiseIsDeterministic(t *testing.T) {
	a, b := wander(12.345, 0.09)
	c, d := wander(12.345, 0.09)
	if a != c || b != d {
		t.Fatal("the drift is not repeatable within a run")
	}
	// the table must be a real shuffle, not the identity
	var same int
	for i := 0; i < 256; i++ {
		if perm[i] == i {
			same++
		}
	}
	if same > 8 {
		t.Fatalf("%d of 256 entries were left in place: the table is barely shuffled", same)
	}
	// and a permutation, not a mapping with holes
	seen := map[int]bool{}
	for i := 0; i < 256; i++ {
		seen[perm[i]] = true
	}
	if len(seen) != 256 {
		t.Fatalf("the table covers %d of 256 values", len(seen))
	}
}

// The field is centred, so the camera wanders about where it was put rather
// than settling to one side of it.
func TestWanderIsCentred(t *testing.T) {
	var sa, sb float64
	const n = 500000
	for i := 0; i < n; i++ {
		a, b := wander(float64(i)*0.05, 1)
		sa += float64(a)
		sb += float64(b)
	}
	for _, m := range [2]float64{sa / n, sb / n} {
		if math.Abs(m) > 0.02 {
			t.Fatalf("the drift sits %.4f off centre", m)
		}
	}
}
