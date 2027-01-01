package main

import (
	"math"
	"strings"
	"testing"
)

// aimAt must make forward point exactly at the target.
func TestAimAt(t *testing.T) {
	for _, target := range []vec3{
		{10, 0, 0}, {0, 0, -10}, {-7, 3, 2}, {4, -9, -6}, {0, 5, 0.001},
	} {
		c := &camera{pos: vec3{1, 2, 3}}
		want := target.sub(c.pos).norm()
		c.aimAt(target)
		got := c.forward()
		if math.Abs(float64(got.x-want.x)) > 1e-4 ||
			math.Abs(float64(got.y-want.y)) > 1e-4 ||
			math.Abs(float64(got.z-want.z)) > 1e-4 {
			t.Fatalf("aiming at %+v gave forward %+v, want %+v", target, got, want)
		}
	}
}

func TestAimAtItselfDoesNothing(t *testing.T) {
	c := &camera{pos: vec3{1, 2, 3}, yaw: 0.4, pitch: -0.2}
	c.aimAt(c.pos)
	if c.yaw != 0.4 || c.pitch != -0.2 {
		t.Fatal("aiming at its own position moved the camera")
	}
}

// Standing in a folder and facing one of its entries: level, and Y up.
func TestPerchIsLevelAndUpright(t *testing.T) {
	c := defaults()
	s := buildScene(deepTree(), c, nil)

	for _, d := range s.discs {
		for _, m := range d.marks {
			eye, target, ok := perchFor(s, d.n.path, m.name, float32(c.Lift))
			if !ok {
				t.Fatalf("%s is drawn but has no perch", d.n.path)
			}
			cam := &camera{pos: eye}
			cam.aimAt(target)

			if math.Abs(float64(cam.pitch)) > 1e-4 {
				t.Fatalf("%s facing %s: pitch is %v, want level",
					d.n.name, m.name, cam.pitch)
			}
			// the up vector is the Y axis, exactly
			up := cam.right().cross(cam.forward())
			if !near(up.x, 0) || !near(up.y, 1) || !near(up.z, 0) {
				t.Fatalf("%s facing %s: up is %+v, want (0,1,0)", d.n.name, m.name, up)
			}
			// and it is looking out of the middle at that entry
			f := cam.forward()
			if !near(f.y, 0) {
				t.Fatalf("%s facing %s: forward is not horizontal: %+v", d.n.name, m.name, f)
			}
			toMark := m.at.sub(eye).norm()
			if f.dot(toMark) < 0.9999 {
				t.Fatalf("%s is not looking at %s", d.n.name, m.name)
			}
		}
	}
}

func TestPerchStandsAtTheCentre(t *testing.T) {
	c := defaults()
	s := buildScene(deepTree(), c, nil)
	d := s.discs[0]
	eye, _, ok := perchFor(s, d.n.path, "", float32(c.Lift))
	if !ok {
		t.Fatal("no perch")
	}
	if !near(eye.x, d.centre.x) || !near(eye.z, d.centre.z) {
		t.Fatalf("the eye is at (%v, %v), want the centre (%v, %v)",
			eye.x, eye.z, d.centre.x, d.centre.z)
	}
	if !near(eye.y, d.centre.y+float32(c.Lift)) {
		t.Fatalf("the eye is at y=%v, want the ring's height %v",
			eye.y, d.centre.y+float32(c.Lift))
	}
}

// Somewhere not drawn means the camera stays above everything.
func TestPerchRefusesWhatIsNotDrawn(t *testing.T) {
	c := defaults()
	tr := deepTree()
	s := buildScene(tr, c, nil)

	for _, place := range []string{
		tr.root.path,            // the nest root has no disc of its own
		"/r/alpha/one/leaf.txt", // a file is not a folder
		"/somewhere/else",
		"",
	} {
		if _, _, ok := perchFor(s, place, "", float32(c.Lift)); ok {
			t.Fatalf("%q was given a perch", place)
		}
	}
}

// She can face the way back out, and that must aim at the way back out.
func TestFacingDotDot(t *testing.T) {
	c := defaults()
	s := buildScene(deepTree(), c, nil)

	var inner *disc
	for _, d := range s.discs {
		if d.parent != nil && len(d.marks) > 1 {
			inner = d
			break
		}
	}
	if inner == nil {
		t.Skip("no nested folder")
	}
	eye, target, ok := perchFor(s, inner.n.path, "..", float32(c.Lift))
	if !ok {
		t.Fatal("no perch")
	}
	if target != inner.contact {
		t.Fatalf("facing .. looks at %+v, want the contact point %+v", target, inner.contact)
	}
	// which is to say: back toward the folder above
	cam := &camera{pos: eye}
	cam.aimAt(target)
	toParent := vec3{inner.parent.centre.x - eye.x, 0, inner.parent.centre.z - eye.z}.norm()
	if cam.forward().dot(toParent) < 0.9 {
		t.Fatal("facing .. does not look back toward the folder above")
	}
}

// An empty folder has nothing on its ring; it must still face outward.
func TestEmptyFolderFacesOutward(t *testing.T) {
	c := defaults()
	root := &node{name: "r", path: "/r", dir: true}
	hollow := &node{name: "hollow", path: "/r/hollow", dir: true, parent: root, depth: 1}
	root.children = append(root.children, hollow)
	sub := &node{name: "sub", path: "/r/hollow/sub", dir: true, parent: hollow, depth: 2}
	hollow.children = append(hollow.children, sub)

	s := buildScene(&tree{root: root}, c, nil)
	d := s.byPath["/r/hollow/sub"]
	if d == nil || len(d.marks) != 1 { // only ".."
		t.Fatalf("expected a folder holding nothing but the way back: %+v", d)
	}
	// facing something that is not there falls back to the ring, which here
	// is only ".."; so check the truly empty case directly
	d.marks = nil
	eye, target, ok := perchFor(s, "/r/hollow/sub", "", float32(c.Lift))
	if !ok {
		t.Fatal("no perch")
	}
	if !near(target.y, eye.y) {
		t.Fatal("an empty folder is not looked at level")
	}
	away := target.sub(eye).norm()
	back := d.contact.sub(eye).norm()
	if away.dot(back) > -0.9 {
		t.Fatalf("an empty folder does not face away from the way back: %v", away.dot(back))
	}
}

// ---- end to end, from her own words ----

func TestPilotFromATickStream(t *testing.T) {
	c := defaults()
	tr := deepTree()
	s := buildScene(tr, c, nil)

	st := newState()
	st.read(strings.NewReader(strings.Join([]string{
		"R /r",
		"K ORN_A,ORN_B",
		"P 100 /r/alpha",
		"C note.txt",
		"C one",
		"C three",
		"C two",
		"T 150 0.10 0 0 0 0 0 0 0 two",
		"150 taste /r/alpha/note.txt",
		"T 200 0.20 0 0 0 0 0 0 0 note.txt",
	}, "\n")))

	v := st.snapshot()
	if v.place != "/r/alpha" {
		t.Fatalf("place is %q", v.place)
	}
	if v.facing != "note.txt" {
		t.Fatalf("facing is %q, want note.txt", v.facing)
	}

	eye, target, ok := perchFor(s, v.place, v.facing, float32(c.Lift))
	if !ok {
		t.Fatal("she is in a folder that is drawn, but got no perch")
	}
	d := s.byPath["/r/alpha"]
	want, found := d.markNamed("note.txt")
	if !found {
		t.Fatal("note.txt is not on alpha's ring")
	}
	if target != want.at {
		t.Fatalf("looking at %+v, want note.txt at %+v", target, want.at)
	}

	cam := &camera{pos: eye}
	cam.aimAt(target)
	if math.Abs(float64(cam.pitch)) > 1e-4 {
		t.Fatalf("not level: pitch %v", cam.pitch)
	}

	// and when she walks in somewhere else, the camera goes with her
	st.read(strings.NewReader(strings.Join([]string{
		"P 300 /r/alpha/two",
		"C deeper",
		"C leaf.txt",
		"C ..",
		"T 350 0.30 0 0 0 0 0 0 0 deeper",
	}, "\n")))
	v = st.snapshot()
	eye2, target2, ok := perchFor(s, v.place, v.facing, float32(c.Lift))
	if !ok {
		t.Fatalf("no perch for %s", v.place)
	}
	if eye2 == eye {
		t.Fatal("she moved but the camera did not")
	}
	inner := s.byPath["/r/alpha/two"]
	if !near(eye2.x, inner.centre.x) || !near(eye2.z, inner.centre.z) {
		t.Fatal("the camera is not standing in the folder she walked into")
	}
	if m, found := inner.markNamed("deeper"); !found || target2 != m.at {
		t.Fatal("the camera is not looking at what she is facing")
	}
}

// ---- easing ----

func TestEaseEndpointsAndShape(t *testing.T) {
	if ease(0) != 0 || ease(1) != 1 {
		t.Fatalf("ease does not start at 0 and end at 1: %v, %v", ease(0), ease(1))
	}
	if ease(-5) != 0 || ease(9) != 1 {
		t.Fatal("ease is not clamped outside 0..1")
	}
	if !near(ease(0.5), 0.5) {
		t.Fatalf("ease(0.5) = %v, want 0.5", ease(0.5))
	}
	// it must never overshoot, and never go backwards
	prev := float32(-1)
	for i := 0; i <= 100; i++ {
		u := float32(i) / 100
		e := ease(u)
		if e < 0 || e > 1 {
			t.Fatalf("ease(%v) = %v, outside 0..1", u, e)
		}
		if e < prev {
			t.Fatalf("ease went backwards at %v", u)
		}
		prev = e
	}
	// slow at both ends is the whole point: the first and last tenth must
	// cover less ground than the middle tenth
	first := ease(0.1) - ease(0)
	middle := ease(0.55) - ease(0.45)
	lastBit := ease(1) - ease(0.9)
	if first >= middle || lastBit >= middle {
		t.Fatalf("not eased: ends %v and %v against middle %v", first, lastBit, middle)
	}
	if !near(first, lastBit) {
		t.Fatalf("not symmetric: %v in, %v out", first, lastBit)
	}
}

func TestWrapNearTakesTheShortWay(t *testing.T) {
	const deg = math.Pi / 180
	for _, tc := range []struct{ ref, target, wantDelta float32 }{
		{170 * deg, -170 * deg, 20 * deg},  // across the back
		{-170 * deg, 170 * deg, -20 * deg}, // and the other way
		{0, 10 * deg, 10 * deg},
		{0, 350 * deg, -10 * deg},
		{0, math.Pi, math.Pi},
	} {
		got := wrapNear(tc.target, tc.ref) - tc.ref
		if math.Abs(float64(got-tc.wantDelta)) > 1e-5 {
			t.Fatalf("from %.0f to %.0f turned %.1f degrees, want %.1f",
				tc.ref/deg, tc.target/deg, got/deg, tc.wantDelta/deg)
		}
		if math.Abs(float64(got)) > math.Pi+1e-6 {
			t.Fatalf("turned %.1f degrees, more than half a circle", got/deg)
		}
		// and it must still name the same direction
		if d := math.Mod(math.Abs(float64(wrapNear(tc.target, tc.ref)-tc.target)), 2*math.Pi); d > 1e-5 && math.Abs(d-2*math.Pi) > 1e-5 {
			t.Fatalf("wrapNear changed the angle, not just its winding")
		}
	}
}

func TestGlideLandsExactly(t *testing.T) {
	cam := &camera{pos: vec3{0, 0, 0}, yaw: 0, pitch: 0}
	var g glide
	to := vec3{10, 5, -20}
	g.retarget(cam, to, 1.2, -0.3, 0.5, 0.5)

	// part way there it is between the two, not at either
	g.step(cam, 0.25)
	if cam.pos == (vec3{0, 0, 0}) || cam.pos == to {
		t.Fatalf("half way through the camera is at %+v", cam.pos)
	}
	if g.done() {
		t.Fatal("the move reports finished half way through")
	}

	// and it finishes exactly on the mark, not near it
	for i := 0; i < 100; i++ {
		g.step(cam, 0.05)
	}
	if cam.pos != to {
		t.Fatalf("landed at %+v, want %+v", cam.pos, to)
	}
	if !near(cam.yaw, 1.2) || !near(cam.pitch, -0.3) {
		t.Fatalf("landed facing %v / %v, want 1.2 / -0.3", cam.yaw, cam.pitch)
	}
	if !g.done() {
		t.Fatal("the move does not report finished")
	}
}

func TestGlideTakesTheShortWayRound(t *testing.T) {
	const deg = math.Pi / 180
	cam := &camera{yaw: 170 * deg}
	var g glide
	g.retarget(cam, cam.pos, -170*deg, 0, 0.5, 0.5)

	// every step of the way it must stay on the near side; it must not sweep
	// back through zero
	for i := 0; i < 10; i++ {
		g.step(cam, 0.05)
		if cam.yaw < 165*deg {
			t.Fatalf("after %d steps yaw is %.1f degrees: it went the long way",
				i+1, cam.yaw/deg)
		}
	}
}

// A new destination mid-move continues from where it has got to.
func TestRetargetMidMoveDoesNotSnapBack(t *testing.T) {
	cam := &camera{}
	var g glide
	g.retarget(cam, vec3{100, 0, 0}, 0, 0, 0.5, 0.5)
	g.step(cam, 0.25)
	midway := cam.pos

	g.retarget(cam, vec3{0, 100, 0}, 0, 0, 0.5, 0.5)
	if g.fromPos != midway {
		t.Fatalf("the new move starts from %+v, want where it had got to, %+v",
			g.fromPos, midway)
	}
	// one small step must not jump away from where it was
	g.step(cam, 0.01)
	if d := cam.pos.sub(midway); d.dot(d) > 1 {
		t.Fatalf("the camera jumped on retarget: %+v to %+v", midway, cam.pos)
	}
}

// Asking for the perch it is already heading to must not restart the move,
// which is what happens on every frame she holds still.
func TestRetargetToTheSamePlaceIsIgnored(t *testing.T) {
	cam := &camera{}
	var g glide
	to := vec3{3, 4, 5}
	g.retarget(cam, to, 0.7, -0.1, 0.5, 0.5)
	g.step(cam, 0.2)
	at := cam.pos

	for i := 0; i < 5; i++ {
		g.retarget(cam, to, 0.7, -0.1, 0.5, 0.5) // same perch, over and over
	}
	if g.fromPos != (vec3{}) || g.t == 0 {
		t.Fatal("asking for the same perch restarted the move")
	}
	g.step(cam, 0.0001)
	if d := cam.pos.sub(at); d.dot(d) > 0.01 {
		t.Fatal("the camera moved when nothing changed")
	}
}

func TestGlideOfZeroSnaps(t *testing.T) {
	cam := &camera{}
	var g glide
	to := vec3{1, 2, 3}
	g.retarget(cam, to, 0.5, 0.25, 0, 0)
	g.step(cam, 0.016)
	if cam.pos != to || !near(cam.yaw, 0.5) || !near(cam.pitch, 0.25) {
		t.Fatalf("a glide of zero did not snap: %+v", cam.pos)
	}
}

// Taking the controls by hand and giving them back must not rewind.
func TestClearedGlideStartsFromWhereYouLeftIt(t *testing.T) {
	cam := &camera{}
	var g glide
	to := vec3{50, 0, 0}
	g.retarget(cam, to, 0, 0, 0.5, 0.5)
	g.step(cam, 0.25)

	g.clear() // navigation switched on
	cam.pos = vec3{-9, 9, -9}
	g.step(cam, 10) // must do nothing at all
	if cam.pos != (vec3{-9, 9, -9}) {
		t.Fatalf("a cleared move still drove the camera to %+v", cam.pos)
	}

	g.retarget(cam, to, 0, 0, 0.5, 0.5) // navigation switched off again
	if g.fromPos != (vec3{-9, 9, -9}) {
		t.Fatalf("the move resumed from %+v, not from where it was left", g.fromPos)
	}
}

// Turning on the spot and travelling between folders take their own times.
func TestTurningAndTravellingDiffer(t *testing.T) {
	const turn, travel = 0.5, 1.0
	cam := &camera{}
	var g glide

	// the first move is an arrival, which is travel
	g.retarget(cam, vec3{10, 0, 0}, 0, 0, turn, travel)
	if g.dur != travel {
		t.Fatalf("arriving took %v, want the travel time %v", g.dur, travel)
	}
	for i := 0; i < 200; i++ {
		g.step(cam, 1.0/60)
	}

	// only the aim changes: she is looking at another entry of the same ring
	g.retarget(cam, vec3{10, 0, 0}, 1.2, 0, turn, travel)
	if g.dur != turn {
		t.Fatalf("turning on the spot took %v, want the turn time %v", g.dur, turn)
	}
	for i := 0; i < 200; i++ {
		g.step(cam, 1.0/60)
	}

	// the eye moves: she has walked into another folder
	g.retarget(cam, vec3{40, -4, 9}, 1.2, 0, turn, travel)
	if g.dur != travel {
		t.Fatalf("walking into a folder took %v, want the travel time %v", g.dur, travel)
	}

	// and asking for the perch it is already heading to still does nothing
	before := g.t
	g.retarget(cam, vec3{40, -4, 9}, 1.2, 0, turn, travel)
	if g.t != before {
		t.Fatal("asking for the same perch restarted the move")
	}
}
