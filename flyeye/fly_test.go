package main

import (
	"math"
	"testing"
)

// The whole point of the split: reading the camera off her may not move her.
// If it ever did, the easing would feed back into itself and the motion
// would no longer be the motion it was before the camera was taken out.
func TestTheCameraDoesNotMoveHer(t *testing.T) {
	her := &camera{pos: vec3{3, 4, 5}, yaw: 1.1, pitch: -0.3}
	before := *her
	for i := 0; i < 50; i++ {
		overShoulder(her, follow{back: 3.2, over: 1.1, lead: 0.8, drift: 0.4, rate: 0.2, aspect: 1.5}, float64(i)*0.1)
		bodyLines(her, 0.9)
	}
	if *her != before {
		t.Fatalf("her node changed from %+v to %+v", before, *her)
	}
}

// Behind and above, and looking at her: the three things "over the shoulder"
// has to mean.
func TestOverShoulderSitsBehindAndLooksAtHer(t *testing.T) {
	for _, yaw := range []float32{0, 1, 2.5, -2, math.Pi} {
		for _, pitch := range []float32{0, 0.5, -0.5} {
			her := &camera{pos: vec3{10, 2, -7}, yaw: yaw, pitch: pitch}
			c := overShoulder(her, follow{back: 3, over: 1}, 0)

			// behind: the offset runs against her heading, which is taken
			// flat so that the lift is a lift at any pitch
			flat := (&camera{yaw: yaw}).forward()
			d := c.pos.sub(her.pos)
			if along := d.dot(flat); along > -1e-3 {
				t.Fatalf("yaw=%v pitch=%v: the camera is %v along her heading, want behind",
					yaw, pitch, along)
			}
			// above
			if d.y <= 0 {
				t.Fatalf("yaw=%v pitch=%v: the camera is %v above her", yaw, pitch, d.y)
			}
			// and pointed at her
			want := her.pos.sub(c.pos).norm()
			got := c.forward()
			if got.dot(want) < 0.9999 {
				t.Fatalf("yaw=%v pitch=%v: looking %+v, want %+v", yaw, pitch, got, want)
			}
		}
	}
}

// Lead is what keeps her low in the frame rather than dead centre: the
// camera looks past her, at where she is going.
func TestLeadLooksPastHer(t *testing.T) {
	her := &camera{pos: vec3{0, 0, 0}, yaw: 0}
	none := overShoulder(her, follow{back: 3, over: 1}, 0)
	lead := overShoulder(her, follow{back: 3, over: 1, lead: 2}, 0)
	if none.pos != lead.pos {
		t.Fatal("leading moved the camera; it may only change where it looks")
	}
	if lead.pitch <= none.pitch {
		t.Fatalf("leading did not raise the aim: %v then %v", none.pitch, lead.pitch)
	}
	// it aims ahead of her, not at her
	at := her.pos.add(her.forward().scale(2))
	want := at.sub(lead.pos).norm()
	if lead.forward().dot(want) < 0.9999 {
		t.Fatal("the lead aim does not point where she is headed")
	}
}

// A negative pull-back is how you get round in front of her, and it must
// still be looking at her when it does.
func TestNegativeBackFacesHer(t *testing.T) {
	her := &camera{pos: vec3{0, 0, 0}, yaw: 0.7, pitch: 0.2}
	c := overShoulder(her, follow{back: -4, over: 1}, 0)
	if along := c.pos.sub(her.pos).dot(her.forward()); along <= 0 {
		t.Fatalf("the camera is %v along her facing, want in front", along)
	}
	want := her.pos.sub(c.pos).norm()
	if c.forward().dot(want) < 0.9999 {
		t.Fatal("from the front it is not looking back at her")
	}
}

// Standing exactly on her leaves the angles alone rather than producing a
// frame with no direction in it.
func TestZeroOffsetDoesNotDegenerate(t *testing.T) {
	her := &camera{pos: vec3{1, 2, 3}, yaw: 0.4, pitch: -0.1}
	c := overShoulder(her, follow{}, 0)
	if c.pos != her.pos {
		t.Fatalf("the camera moved to %+v", c.pos)
	}
	f := c.forward()
	if math.IsNaN(float64(f.x)) || math.IsNaN(float64(f.y)) || math.IsNaN(float64(f.z)) {
		t.Fatalf("the frame degenerated: %+v", f)
	}
}

// ---- the body ----

// Eight edges: four round the base, four up to the tip.
func TestBodyIsAClosedPyramid(t *testing.T) {
	her := &camera{pos: vec3{0, 0, 0}, yaw: 0}
	segs := bodyLines(her, 2)
	if len(segs) != 8 {
		t.Fatalf("%d edges, want 8", len(segs))
	}
	// every corner is used three times: two base edges and one to the tip
	count := map[vec3]int{}
	for _, s := range segs {
		count[s[0]]++
		count[s[1]]++
	}
	var tips int
	for p, n := range count {
		switch n {
		case 3: // a base corner
		case 4: // the tip, once per base corner
			tips++
		default:
			t.Fatalf("%+v is used %d times", p, n)
		}
	}
	if tips != 1 {
		t.Fatalf("%d tips, want 1", tips)
	}
}

// The point has to lead, or the placeholder says nothing about which way she
// is turned, which is the one thing it is for.
func TestBodyPointsTheWaySheFaces(t *testing.T) {
	for _, yaw := range []float32{0, 1.3, -2.2, 3} {
		for _, pitch := range []float32{0, 0.6, -0.6} {
			her := &camera{pos: vec3{4, -1, 2}, yaw: yaw, pitch: pitch}
			const size = 2
			segs := bodyLines(her, size)

			// the tip is the corner shared by four edges
			count := map[vec3]int{}
			for _, s := range segs {
				count[s[0]]++
				count[s[1]]++
			}
			var tip vec3
			for p, n := range count {
				if n == 4 {
					tip = p
				}
			}
			want := her.pos.add(her.forward().scale(size / 2))
			if d := tip.sub(want); d.dot(d) > 1e-6 {
				t.Fatalf("yaw=%v pitch=%v: the tip is at %+v, want %+v",
					yaw, pitch, tip, want)
			}
			// and she straddles her own body rather than trailing it: the
			// base sits half a length behind her, the tip half ahead, so
			// the node is on the axis in the middle
			var base vec3
			for _, s := range segs {
				base = base.add(s[0]) // every edge starts at a base corner
			}
			base = base.scale(1.0 / 8)
			wantBase := her.pos.sub(her.forward().scale(size / 2))
			if d := base.sub(wantBase); d.dot(d) > 1e-6 {
				t.Fatalf("yaw=%v pitch=%v: the base is centred at %+v, want %+v",
					yaw, pitch, base, wantBase)
			}
			if d := base.add(tip).scale(0.5).sub(her.pos); d.dot(d) > 1e-6 {
				t.Fatalf("yaw=%v pitch=%v: she is not on her own axis", yaw, pitch)
			}
		}
	}
}

// Her body must not stretch or shear as she turns: the camera frame it is
// built from is square, so every edge keeps its length whatever she faces.
func TestBodyKeepsItsShapeAsSheTurns(t *testing.T) {
	var want []float32
	for _, yaw := range []float32{0, 0.9, 2.0, -1.4, 3.1} {
		for _, pitch := range []float32{0, 0.7, -1.2, 1.5} {
			her := &camera{pos: vec3{0, 0, 0}, yaw: yaw, pitch: pitch}
			var got []float32
			for _, s := range bodyLines(her, 1.7) {
				d := s[1].sub(s[0])
				got = append(got, float32(math.Sqrt(float64(d.dot(d)))))
			}
			if want == nil {
				want = got
				continue
			}
			for i := range got {
				if math.Abs(float64(got[i]-want[i])) > 1e-4 {
					t.Fatalf("yaw=%v pitch=%v: edge %d is %v long, want %v",
						yaw, pitch, i, got[i], want[i])
				}
			}
		}
	}
}

func TestNoBodyAtZeroSize(t *testing.T) {
	her := &camera{}
	if segs := bodyLines(her, 0); segs != nil {
		t.Fatalf("%d edges at size zero", len(segs))
	}
	if segs := bodyLines(her, -1); segs != nil {
		t.Fatalf("%d edges at a negative size", len(segs))
	}
}

// The node's own up has to agree with the one view() builds, or her body is
// squared to a different world than the one on screen.
func TestNodeUpMatchesTheViewMatrix(t *testing.T) {
	for _, yaw := range []float32{0, 1.1, -2.6} {
		for _, pitch := range []float32{0, 0.8, -0.4} {
			c := &camera{yaw: yaw, pitch: pitch}
			m := c.view()
			got := c.up()
			for i, v := range [3]float32{m[1], m[5], m[9]} {
				if d := [3]float32{got.x, got.y, got.z}[i] - v; math.Abs(float64(d)) > 1e-5 {
					t.Fatalf("yaw=%v pitch=%v: up %+v disagrees with the view matrix",
						yaw, pitch, got)
				}
			}
		}
	}
}

// ---- the drift ----

// The drift moves the camera, never what it looks at: that is what makes it
// parallax rather than a pan, and it keeps the thing she faces still in frame.
func TestDriftDoesNotMoveTheAim(t *testing.T) {
	her := &camera{pos: vec3{2, 1, -3}, yaw: 0.8, pitch: -0.2}
	f := follow{back: 3.2, over: 1.1, lead: 0.8, drift: 0.5, rate: 0.3, aspect: 16.0 / 9}
	target := her.pos.add(her.forward().scale(f.lead))

	for i := 0; i < 400; i++ {
		c := overShoulder(her, f, float64(i)*0.05)
		want := target.sub(c.pos).norm()
		if c.forward().dot(want) < 0.9999 {
			t.Fatalf("at frame %d the camera is not looking at the fixed point", i)
		}
	}
}

// It has to stay within the range it was given, and actually move.
func TestDriftStaysWithinItsRange(t *testing.T) {
	her := &camera{pos: vec3{0, 0, 0}, yaw: 0.4, pitch: 0.1}
	const d = 0.6
	f := follow{back: 3, over: 1, drift: d, rate: 0.4, aspect: 1}
	base := overShoulder(her, follow{back: 3, over: 1}, 0).pos

	var worst float32
	for i := 0; i < 4000; i++ {
		p := overShoulder(her, f, float64(i)*0.05).pos
		off := p.sub(base)
		if m := float32(math.Sqrt(float64(off.dot(off)))); m > worst {
			worst = m
		}
	}
	if worst > d*1.45 { // at aspect 1 the two are at right angles: up to sqrt(2)
		t.Fatalf("the camera wandered %.3f from a range of %v", worst, d)
	}
	if worst < d*0.5 {
		t.Fatalf("the camera barely moved: %.3f from a range of %v", worst, d)
	}
}

// An even wander: the sideways swing is widened by the frame's shape so that
// one range means one amount of apparent movement, not one of world units.
func TestDriftReadsEvenlyOnBothAxes(t *testing.T) {
	const aspect = 16.0 / 9
	her := &camera{}
	c := defaults()
	f := follow{back: float32(c.CamBack), over: float32(c.CamOver),
		lead: float32(c.CamLead), drift: 0.4, rate: 0.25, aspect: aspect}
	mvp := perspective(float32(c.Fov)*math.Pi/180, aspect, 0.1, 10000)

	far := vec3{0, 0, -120}
	// seeded from the first sample, not from nought: the probe's height
	// never crosses the middle of the frame, so starting the extremes at
	// nought measures the distance to the middle and calls it the travel
	var lx, hx, ly, hy float32
	for i := 0; i < 40000; i++ {
		cam := overShoulder(her, f, float64(i)*0.04)
		m := mvp.mul(cam.view())
		x, y, _, w := apply(m, far)
		if w <= 0 {
			t.Fatal("the probe went behind the camera")
		}
		x, y = x/w, y/w
		if i == 0 {
			lx, hx, ly, hy = x, x, y, y
			continue
		}
		lx, hx = minF32(lx, x), maxF32(hx, x)
		ly, hy = minF32(ly, y), maxF32(hy, y)
	}
	across, up := hx-lx, hy-ly
	if r := float64(across / up); r < 0.7 || r > 1.43 {
		t.Fatalf("the picture moves %.1f%% across and %.1f%% up: uneven",
			across*50, up*50)
	}
}

// The wander runs across the frame, not along the world's axes, so sideways
// stays sideways however she has turned.
func TestDriftIsAcrossTheFrame(t *testing.T) {
	f := follow{back: 3, over: 1, drift: 0.5, rate: 0.4, aspect: 1}
	for _, yaw := range []float32{0, 1.2, -2.4, 3} {
		her := &camera{yaw: yaw}
		base := overShoulder(her, follow{back: 3, over: 1}, 0)
		for i := 1; i < 200; i++ {
			p := overShoulder(her, f, float64(i)*0.07).pos
			// the offset may not push the camera in or out along its view
			if along := p.sub(base.pos).dot(base.forward()); math.Abs(float64(along)) > 1e-4 {
				t.Fatalf("yaw=%v: the drift moved the camera %v along its own view",
					yaw, along)
			}
		}
	}
}

// Nought must mean still, since that is how you turn it off to judge it.
func TestNoDriftHoldsTheCameraStill(t *testing.T) {
	her := &camera{pos: vec3{1, 2, 3}, yaw: 0.6}
	for _, f := range []follow{
		{back: 3, over: 1, drift: 0, rate: 0.4, aspect: 16.0 / 9},
		{back: 3, over: 1, drift: 0.5, rate: 0, aspect: 16.0 / 9},
	} {
		a := overShoulder(her, f, 0)
		b := overShoulder(her, f, 900)
		if a != b {
			t.Fatalf("the camera moved with %+v: %+v then %+v", f, a.pos, b.pos)
		}
	}
}

// Whatever the drift does, she must stay on screen: it may not wander so far
// that the point it is aimed at leaves the frame.
func TestDriftKeepsHerInFrame(t *testing.T) {
	c := defaults()
	her := &camera{pos: vec3{0, 0, 0}, yaw: 0.3, pitch: -0.2}
	f := follow{
		back: float32(c.CamBack), over: float32(c.CamOver), lead: float32(c.CamLead),
		drift: float32(c.Drift), rate: float32(c.DriftRate), aspect: 16.0 / 9,
	}
	mvp := perspective(float32(c.Fov)*math.Pi/180, 16.0/9, 0.1, 10000)
	for i := 0; i < 20000; i++ {
		cam := overShoulder(her, f, float64(i)*0.05)
		x, y, _, w := apply(mvp.mul(cam.view()), her.pos)
		if w <= 0 {
			t.Fatalf("at frame %d she is behind the camera", i)
		}
		if nx, ny := x/w, y/w; math.Abs(float64(nx)) > 0.9 || math.Abs(float64(ny)) > 0.9 {
			t.Fatalf("at frame %d she is at (%.2f, %.2f) of the frame", i, nx, ny)
		}
	}
}
