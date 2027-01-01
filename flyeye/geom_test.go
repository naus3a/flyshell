package main

import (
	"math"
	"testing"
)

// A mirror of the horizon arithmetic in bgFrag, so the one thing that cannot
// be compiled here can at least be reasoned about numerically. If the shader
// changes, change this with it: they are two copies of one idea, and the
// tests below are only worth anything while they agree.
func bgHorizonAt(c *camera, ndcX, ndcY, tanHalf, aspect, haze float32) (band, under float32) {
	fwd, right := c.forward(), c.right()
	up := right.cross(fwd)
	dir := fwd.
		add(right.scale(ndcX * tanHalf * aspect)).
		add(up.scale(ndcY * tanHalf)).
		norm()

	h := dir.y
	band = float32(math.Exp(-float64(h*h) / math.Max(float64(haze*haze), 1e-6)))
	under = smoothstep(0, -haze*2, h) * 0.35
	return
}

func smoothstep(edge0, edge1, x float32) float32 {
	t := (x - edge0) / (edge1 - edge0)
	if t < 0 {
		t = 0
	}
	if t > 1 {
		t = 1
	}
	return t * t * (3 - 2*t)
}

const (
	testTanHalf = 0.57735 // tan(30 degrees), a 60-degree vertical field
	testAspect  = 16.0 / 9
	testHaze    = 0.12
)

// The whole point of reading the ray rather than the screen: the haze has to
// sit at eye level and lie down flat, whatever height the camera watches from.
func TestHorizonSitsAtEyeLevel(t *testing.T) {
	for _, height := range []float32{0, 5, -20, 300} {
		c := &camera{pos: vec3{0, height, 0}} // level, looking down -Z
		// dead centre is exactly level, so the band is at its brightest
		mid, _ := bgHorizonAt(c, 0, 0, testTanHalf, testAspect, testHaze)
		if mid < 0.999 {
			t.Fatalf("at height %v the middle of the frame reads %v, want 1", height, mid)
		}
		// and it stays bright all the way across, rather than bowing
		for _, x := range []float32{-1, -0.5, 0.5, 1} {
			side, _ := bgHorizonAt(c, x, 0, testTanHalf, testAspect, testHaze)
			if math.Abs(float64(side-mid)) > 0.02 {
				t.Fatalf("at height %v the band reads %v at x=%v but %v at the middle: it bows",
					height, side, x, mid)
			}
		}
	}
}

// It has to tip with her, or it is a sticker on the lens.
func TestHorizonTipsWithThePitch(t *testing.T) {
	// pitched up, eye level lies below the middle of the frame; pitched
	// down, above it. So as she lowers her gaze the horizon rises.
	prev := float32(-2)
	for _, pitch := range []float32{0.5, 0.25, 0, -0.25, -0.5} {
		c := &camera{pitch: pitch}
		var best, bestY float32 = -1, 0
		for i := -100; i <= 100; i++ {
			y := float32(i) / 100
			b, _ := bgHorizonAt(c, 0, y, testTanHalf, testAspect, testHaze)
			if b > best {
				best, bestY = b, y
			}
		}
		if best < 0.99 {
			t.Fatalf("pitch %v: the band never reaches the frame (best %v)", pitch, best)
		}
		if bestY <= prev {
			t.Fatalf("pitch %v put the horizon at %v, which is not above %v: it does not tip",
				pitch, bestY, prev)
		}
		prev = bestY
	}
}

// Looking straight down there is no horizon in the frame at all, and the band
// must simply be absent rather than smeared over everything.
func TestHorizonLeavesTheFrameWhenSheLooksDown(t *testing.T) {
	c := &camera{pitch: -math.Pi/2 + 0.01}
	for _, y := range []float32{-1, -0.5, 0, 0.5, 1} {
		b, _ := bgHorizonAt(c, 0, y, testTanHalf, testAspect, testHaze)
		if b > 0.1 {
			t.Fatalf("looking straight down the band still reads %v at y=%v", b, y)
		}
	}
}

// Under the line is lighter than over it: the world is down there.
func TestUnderTheLineIsLighter(t *testing.T) {
	c := &camera{}
	below, belowU := bgHorizonAt(c, 0, -0.9, testTanHalf, testAspect, testHaze)
	above, aboveU := bgHorizonAt(c, 0, 0.9, testTanHalf, testAspect, testHaze)
	if belowU <= aboveU {
		t.Fatalf("below reads %v and above %v: no difference", belowU, aboveU)
	}
	if below+belowU <= above+aboveU {
		t.Fatal("the sky is not darker than the ground")
	}
}

// The band's height has to answer to its knob.
func TestHazeSetsTheHeight(t *testing.T) {
	c := &camera{}
	width := func(haze float32) float32 {
		var lo, hi float32 = 2, -2
		for i := -200; i <= 200; i++ {
			y := float32(i) / 200
			if b, _ := bgHorizonAt(c, 0, y, testTanHalf, testAspect, haze); b > 0.5 {
				lo, hi = minF32(lo, y), maxF32(hi, y)
			}
		}
		return hi - lo
	}
	thin, fat := width(0.06), width(0.24)
	if thin <= 0 || fat <= thin {
		t.Fatalf("haze 0.06 spans %v and 0.24 spans %v", thin, fat)
	}
	// and a haze of nought must not divide by it
	if b, _ := bgHorizonAt(c, 0, 0.5, testTanHalf, testAspect, 0); math.IsNaN(float64(b)) {
		t.Fatal("a haze of nought produced NaN")
	}
}

// Turning it off has to leave exactly the background that was there before,
// which is how it stays judgeable against the old look.
func TestHorizonOffIsTheOldBackground(t *testing.T) {
	// the shader guards the whole block on uHorizon > 0, so the test is that
	// the guard is still there and still reads that way
	src := bgFrag
	if !contains(src, "if (uHorizon > 0.0) {") {
		t.Fatal("the horizon is no longer guarded on its own strength")
	}
	if !contains(src, "vec3 col = core * vign;") {
		t.Fatal("the ground gradient is no longer the base the horizon adds to")
	}
}

func contains(s, sub string) bool {
	for i := 0; i+len(sub) <= len(s); i++ {
		if s[i:i+len(sub)] == sub {
			return true
		}
	}
	return false
}
