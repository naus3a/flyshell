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
	s := buildScene(deepTree(), c)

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
	s := buildScene(deepTree(), c)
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
	s := buildScene(tr, c)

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
	s := buildScene(deepTree(), c)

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

	s := buildScene(&tree{root: root}, c)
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
	s := buildScene(tr, c)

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
