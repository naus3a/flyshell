// A skyline of distant verticals, baked once.
//
// The want is something standing in the fog, so that looking at a file with
// nothing behind it is not a look into flat black. What makes it cheap is
// that a vertical line far enough away has a screen position that depends on
// one thing only: the compass bearing the eye looks along. Not on where the
// camera stands, not on its height, not on its pitch. So the whole skyline is
// a function of a single angle, and a function of a single angle is a row of
// numbers.
//
// It is baked into a strip indexed by bearing. The shader reads one sample
// and is done, so the cost is the same for eight verticals or eight hundred,
// and the distribution can be as elaborate as it likes because nothing about
// it is paid for twice.
//
// The verticals have no height in here, and that is deliberate. A line at
// that distance runs the full way up the picture; giving it a top would make
// it a tree standing on a horizon, which leaves a bare band across the top of
// the frame. All that varies between them is where they stand and how
// strongly they show.
//
// The price is parallax: these stand at no particular distance, so they do
// not shift as she walks, which is how a thing at the far end of the fog
// ought to behave anyway.
package main

import "github.com/go-gl/gl/v3.3-core/gl"

// Bins across the full turn.
//
// This is set by the thinnest line that has to survive, not by taste. The
// frame is about 92 degrees wide at a 60-degree vertical field, so on a
// 1920-pixel screen one pixel is near enough 0.048 of a degree. At 8192 bins
// a bin is 0.044 of a degree: a shade finer than a pixel, which is what it
// takes to hold a line a pixel wide. The 2048 this started at was nearly four
// times too coarse, and no amount of turning the width down would have made a
// thin line out of it. The strip is 32 KB either way.
const skyBins = 8192

// bakeSkyline lays out the verticals and returns the strip: one strength a
// bin, nothing else.
//
// They come in clumps rather than spread evenly. Evenly spaced verticals read
// as a comb or, once they touch, as a single wavering band; what says
// distance is a few knots of them with real emptiness between.
//
// Everything is drawn from a hash of the seed, so the same skyline stands
// there every run. An installation whose horizon was rearranged each night
// would be a different piece every night.
func bakeSkyline(clumps, per int, spread, wide float32, seed uint64) []float32 {
	out := make([]float32, skyBins)
	if clumps <= 0 || per <= 0 {
		return out
	}
	if wide <= 0 {
		wide = 0.01
	}
	if spread < 0 {
		spread = 0
	}

	perDeg := float32(skyBins) / 360
	width := wide * perDeg // the half width of one vertical, in bins
	if width < 0.6 {
		width = 0.6 // thinner than this and a bin cannot hold it
	}

	draw := func(i, j int) func(uint) float32 {
		h := seed*0x9E3779B97F4A7C15 + uint64(i)*0xBF58476D1CE4E5B9 +
			uint64(j)*0x94D049BB133111EB
		h ^= h >> 31
		h *= 0xD6E8FEB86659FD93
		h ^= h >> 29
		const span = 1 << 20
		return func(shift uint) float32 {
			return float32((h>>shift)&(span-1)) / float32(span)
		}
	}

	for i := 0; i < clumps; i++ {
		u := draw(i, 0)
		centre := u(0) * skyBins

		for j := 0; j < per; j++ {
			v := draw(i, j+1)

			// gathered about the clump's middle rather than filling it, so
			// a clump has a dense heart and thins out at its edges
			off := (v(0) + v(20) + v(40) - 1.5) / 1.5 * spread * perDeg
			at := centre + off

			// how brightly it shows is the only thing that varies, and it
			// is what keeps a flat strip from reading as a printed pattern
			strength := 0.25 + 0.75*v(20)*v(20)

			// A kernel that stops, rather than a bell that trails off.
			// With a bell the width you set is a sigma, and how wide the
			// line actually looks depends on where you decide it has
			// faded out -- which made a line meant to be a pixel wide
			// come out six. Here the setting is the half width itself and
			// the line ends where it says it ends.
			reach := int(width) + 1
			for d := -reach; d <= reach; d++ {
				b := ((int(at)+d)%skyBins + skyBins) % skyBins
				f := (float32(d) - (at - float32(int(at)))) / width
				if f < 0 {
					f = -f
				}
				if f >= 1 {
					continue
				}
				out[b] += strength * (1 - f*f*(3-2*f)) // smooth to the edge
			}
		}
	}

	// No smoothing pass. The kernel is already soft to its edge, and the
	// card's own filtering between bins does the last of it; a blur on top
	// put a bin back on either side of every line, which at this width is
	// most of the line. There is no seam to smooth out either: the kernel
	// is laid down through the wrap.
	return out
}

// uploadSkyline hands the strip to the card as a picture one row tall that
// wraps, so a bearing past the end of it simply comes round again.
//
// A row of a flat picture rather than a proper one-dimensional texture: both
// are in this version of OpenGL and they cost the same, but the flat one is
// the path every driver cares about, and it is also the one that survives if
// any of this ever has to run somewhere without the one-dimensional kind.
func (g *glow) uploadSkyline(s []float32) {
	if g.skyTex == 0 {
		gl.GenTextures(1, &g.skyTex)
	}
	gl.BindTexture(gl.TEXTURE_2D, g.skyTex)
	gl.TexImage2D(gl.TEXTURE_2D, 0, gl.R32F, skyBins, 1, 0,
		gl.RED, gl.FLOAT, gl.Ptr(s))
	gl.TexParameteri(gl.TEXTURE_2D, gl.TEXTURE_MIN_FILTER, gl.LINEAR)
	gl.TexParameteri(gl.TEXTURE_2D, gl.TEXTURE_MAG_FILTER, gl.LINEAR)
	gl.TexParameteri(gl.TEXTURE_2D, gl.TEXTURE_WRAP_S, gl.REPEAT)
	gl.TexParameteri(gl.TEXTURE_2D, gl.TEXTURE_WRAP_T, gl.CLAMP_TO_EDGE)
}
