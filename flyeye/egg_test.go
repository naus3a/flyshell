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

func TestEggSpotsStayInsideTheFolder(t *testing.T) {
	const r = 6
	spots := eggSpots("/r/somewhere", 400, r)
	if len(spots) != 400 {
		t.Fatalf("%d spots for 400 eggs", len(spots))
	}
	for _, p := range spots {
		d := math.Sqrt(float64(p.x*p.x + p.y*p.y + p.z*p.z))
		if d > r {
			t.Fatalf("an egg is %.3f from the middle, outside the radius %v", d, r)
		}
	}
}

// They must fill the space around the middle, not lie on the plane.
func TestEggSpotsAreThreeDimensional(t *testing.T) {
	spots := eggSpots("/r/somewhere", 600, 6)
	var lo, hi vec3
	for _, p := range spots {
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
	for _, p := range spots {
		if math.Sqrt(float64(p.x*p.x+p.y*p.y+p.z*p.z)) < 3 {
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
	a := eggSpots("/r/nest", 12, 5)
	b := eggSpots("/r/nest", 12, 5)
	for i := range a {
		if a[i] != b[i] {
			t.Fatalf("egg %d moved between runs", i)
		}
	}
	// a different folder, and a different egg, must land elsewhere
	if c := eggSpots("/r/other", 12, 5); c[0] == a[0] {
		t.Fatal("two folders put their first egg in the same place")
	}
	if a[0] == a[1] {
		t.Fatal("two eggs in one nest share a spot")
	}
	// growing the clutch must not move the eggs already in it
	for i, p := range eggSpots("/r/nest", 20, 5)[:12] {
		if p != a[i] {
			t.Fatalf("laying more moved egg %d", i)
		}
	}
	if eggSpots("/r/nest", 0, 5) != nil {
		t.Fatal("an empty nest produced spots")
	}
}

// In the scene the spots must be about the folder's own middle.
func TestEggsSitAroundTheirFolder(t *testing.T) {
	tr := deepTree()
	var target *node
	var count func(*node)
	count = func(n *node) {
		for _, c := range n.children {
			if c.dir {
				if target == nil {
					target = c
					c.eggs = 9
				}
				count(c)
			}
		}
	}
	count(tr.root)
	if target == nil {
		t.Skip("no folder")
	}

	s := buildScene(tr, defaults(), map[string]int{target.path: 3})
	d := s.byPath[target.path]
	if len(d.eggs) != 12 { // 9 already there plus 3 laid since
		t.Fatalf("%d eggs, want 9 on disk plus 3 laid", len(d.eggs))
	}
	for _, e := range d.eggs {
		v := e.sub(d.centre)
		if dist := math.Sqrt(float64(v.dot(v))); dist > float64(d.radius) {
			t.Fatalf("an egg is %.3f from its folder, radius %v", dist, d.radius)
		}
	}
	// a folder with nothing laid in it has no eggs at all
	for _, other := range s.discs {
		if other.n.path != target.path && len(other.eggs) != 0 {
			t.Fatalf("%s has eggs it was never given", other.n.name)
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
