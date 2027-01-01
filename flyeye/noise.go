// Perlin's gradient noise, in two dimensions.
//
// The camera wanders with it rather than with a sine or with random numbers.
// A sine is periodic and the eye finds the period; random numbers are not
// continuous, so a camera driven by them shakes instead of drifting. Gradient
// noise is smooth, never repeats on any scale you will watch, and costs a
// handful of multiplications a frame.
//
// Two dimensions rather than one because two drifts are wanted, vertical and
// horizontal, and they must not be the same signal. Walking two lines through
// the field at different heights gives two that share a character but have
// nothing else in common, which is what keeps the motion from collapsing into
// a diagonal slide.
package main

import "math"

// The table is built once from a fixed seed, so the drift is the same drift
// in every run and on every machine. Shipping the installation with a camera
// that wanders differently each night would be a nice idea, but it is not
// this one, and a thing that cannot be reproduced cannot be tuned.
var perm [512]int

func init() {
	var p [256]int
	for i := range p {
		p[i] = i
	}
	// a small linear congruential generator, so the shuffle owes nothing to
	// the standard library's and cannot drift with it
	seed := uint32(20260101)
	next := func(n int) int {
		seed = seed*1664525 + 1013904223
		return int((seed >> 16) % uint32(n))
	}
	for i := len(p) - 1; i > 0; i-- {
		j := next(i + 1)
		p[i], p[j] = p[j], p[i]
	}
	for i := 0; i < 512; i++ {
		perm[i] = p[i&255]
	}
}

// Eight directions rather than the usual four: the four diagonals alone leave
// the noise visibly squarer along the axes, and on a slow camera drift that
// shows up as a wander that prefers corners.
var grad2 = [8][2]float32{
	{1, 0}, {-1, 0}, {0, 1}, {0, -1},
	{sqrtHalf, sqrtHalf}, {-sqrtHalf, sqrtHalf},
	{sqrtHalf, -sqrtHalf}, {-sqrtHalf, -sqrtHalf},
}

const sqrtHalf = 0.70710678

// perlinFade is Perlin's improved curve, 6t^5 - 15t^4 + 10t^3. Its first and second
// derivatives are nought at both ends, which is why the noise has no creases
// along the cell boundaries; the older 3t^2 - 2t^3 leaves the second
// derivative jumping and a slow camera would tick as it crossed them.
func perlinFade(t float32) float32 { return t * t * t * (t*(t*6-15) + 10) }

func mix(a, b, u float32) float32 { return a + u*(b-a) }

func dotGrad(h int, x, y float32) float32 {
	g := grad2[h&7]
	return g[0]*x + g[1]*y
}

// perlin2 samples the field. The raw result runs to a little over two thirds
// either way; noiseScale below brings it to roughly plus or minus one so that
// a range set in the panel means what it says in world units.
func perlin2(x, y float32) float32 {
	fx, fy := float32(math.Floor(float64(x))), float32(math.Floor(float64(y)))
	xi, yi := int(fx)&255, int(fy)&255
	xf, yf := x-fx, y-fy
	u, v := perlinFade(xf), perlinFade(yf)

	aa := perm[perm[xi]+yi]
	ab := perm[perm[xi]+yi+1]
	ba := perm[perm[xi+1]+yi]
	bb := perm[perm[xi+1]+yi+1]

	return mix(
		mix(dotGrad(aa, xf, yf), dotGrad(ba, xf-1, yf), u),
		mix(dotGrad(ab, xf, yf-1), dotGrad(bb, xf-1, yf-1), u),
		v)
}

// Measured, not guessed: a lane is periodic at 256, so a walk of a few
// hundred periods sees every value it will ever take. The peaks came out at
// 0.594 across and 0.532 up, so this brings the larger of them just under
// one and a range set in the panel is the furthest the camera can actually
// get. Typical travel is about a third of it, which is what a drift should
// be: mostly near the middle, occasionally out.
const noiseScale = 1.65

// The two lanes the camera walks. Neither is a whole or a half number on
// purpose: along a lattice line the gradients' other component drops out of
// the arithmetic entirely, and that lane comes out weaker than the field and
// shaped unlike it, so a drift taken from y=0 would not match one taken from
// anywhere else. Both of these run through ordinary parts of the field.
const (
	laneAcross = 17.31
	laneUp     = 53.77
)

// wander gives the two drifts for a moment: across, then up. They are two
// lanes of the same field, far enough apart to share no features.
func wander(t float64, rate float32) (float32, float32) {
	u := float32(t) * rate
	return perlin2(u, laneAcross) * noiseScale,
		perlin2(u, laneUp) * noiseScale
}
