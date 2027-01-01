package main

import (
	"strings"
	"testing"
)

// asText draws the rows the way the lines will, so the branch bookkeeping can
// be read and compared. A vertical at a column becomes "|", a tee "+-", a
// corner "\-": exactly the decisions draw() makes, in characters.
func (tv *treeView) asText() string {
	var b strings.Builder
	for _, rw := range tv.rows {
		cols := make([]string, rw.depth)
		for i := 0; i < rw.depth-1; i++ {
			if rw.lastOf[i] {
				cols[i] = "   "
			} else {
				cols[i] = "|  "
			}
		}
		if rw.depth > 0 {
			if rw.last() {
				cols[rw.depth-1] = "\\- "
			} else {
				cols[rw.depth-1] = "+- "
			}
		}
		b.WriteString(strings.Join(cols, ""))
		b.WriteString(rw.n.name)
		if rw.n.dir && rw.depth > 0 {
			b.WriteString("/")
		}
		b.WriteString("\n")
	}
	return b.String()
}

func TestTreeViewDrawsAClassicTree(t *testing.T) {
	tv := newTreeView(deepTree())
	got := tv.asText()
	want := `r
+- alpha/
|  +- one/
|  |  \- leaf.txt
|  +- three/
|  |  \- leaf.txt
|  +- two/
|  |  +- deeper/
|  |  |  \- bottom.txt
|  |  \- leaf.txt
|  \- note.txt
\- beta/
   +- one/
   |  \- leaf.txt
   +- three/
   |  \- leaf.txt
   +- two/
   |  +- deeper/
   |  |  \- bottom.txt
   |  \- leaf.txt
   \- note.txt
`
	if got != want {
		t.Fatalf("the tree reads:\n%s\nwant:\n%s", got, want)
	}
}

// Siblings must not share a backing array, which is the classic way these
// guides go wrong: one branch overwrites another's.
func TestGuidesAreNotShared(t *testing.T) {
	tv := newTreeView(deepTree())
	for i, a := range tv.rows {
		for j, b := range tv.rows {
			if i == j || len(a.lastOf) == 0 || len(b.lastOf) == 0 {
				continue
			}
			if &a.lastOf[0] == &b.lastOf[0] {
				t.Fatalf("rows %d and %d share their guides", i, j)
			}
		}
	}
	// and every row's guides are exactly as deep as the row
	for _, rw := range tv.rows {
		if len(rw.lastOf) != rw.depth {
			t.Fatalf("%s at depth %d carries %d guides",
				rw.n.name, rw.depth, len(rw.lastOf))
		}
	}
}

func TestEveryNodeGetsARow(t *testing.T) {
	tr := deepTree()
	tv := newTreeView(tr)
	n := 0
	var count func(*node)
	count = func(x *node) {
		n++
		for _, c := range x.children {
			count(c)
		}
	}
	count(tr.root)
	if len(tv.rows) != n {
		t.Fatalf("%d rows for %d nodes", len(tv.rows), n)
	}
	for _, rw := range tv.rows {
		if i, ok := tv.at[rw.n.path]; !ok || tv.rows[i].n != rw.n {
			t.Fatalf("%s cannot be found by path", rw.n.path)
		}
	}
	if newTreeView(nil) == nil || len(newTreeView(nil).rows) != 0 {
		t.Fatal("an empty tree did not give an empty view")
	}
}

func TestFoldersComeFirst(t *testing.T) {
	tv := newTreeView(deepTree())
	for i, rw := range tv.rows {
		if rw.depth == 0 {
			continue
		}
		// within one parent, no folder may follow a file
		for j := i + 1; j < len(tv.rows); j++ {
			o := tv.rows[j]
			if o.depth < rw.depth {
				break
			}
			if o.depth == rw.depth && o.n.parent == rw.n.parent {
				if !rw.n.dir && o.n.dir {
					t.Fatalf("%s (file) comes before %s (folder)", rw.n.name, o.n.name)
				}
			}
		}
	}
}

func TestFollowCentresAndClamps(t *testing.T) {
	tv := newTreeView(deepTree())
	const visible = 7

	// something in the middle ends up in the middle
	mid := tv.rows[len(tv.rows)/2].n.path
	tv.follow(visible, mid)
	if want := float32(tv.at[mid] - visible/2); tv.want != want {
		t.Fatalf("want is %v, expected %v", tv.want, want)
	}

	// the top cannot scroll above zero
	tv.follow(visible, tv.rows[0].n.path)
	if tv.want != 0 {
		t.Fatalf("the first row scrolled to %v, want 0", tv.want)
	}

	// and the bottom cannot scroll past the end
	tv.follow(visible, tv.rows[len(tv.rows)-1].n.path)
	if want := float32(len(tv.rows) - visible); tv.want != want {
		t.Fatalf("the last row scrolled to %v, want %v", tv.want, want)
	}

	// a path that is not there leaves the view alone
	before := tv.want
	tv.follow(visible, "/nowhere")
	if tv.want != before {
		t.Fatal("an unknown path moved the view")
	}

	// the first path that exists wins, so the file beats the folder it is in
	file := tv.rows[len(tv.rows)-1].n.path
	tv.follow(visible, "/nowhere", file, tv.rows[0].n.path)
	if want := float32(len(tv.rows) - visible); tv.want != want {
		t.Fatalf("the file did not take precedence: %v, want %v", tv.want, want)
	}

	// a view taller than the tree never scrolls at all
	tv.follow(len(tv.rows)+10, mid)
	if tv.want != 0 {
		t.Fatalf("a tree that fits scrolled to %v", tv.want)
	}
}

func TestEaseArrives(t *testing.T) {
	tv := newTreeView(deepTree())
	tv.want = 12
	for i := 0; i < 600; i++ {
		tv.ease(1.0 / 60)
	}
	if tv.scroll != 12 {
		t.Fatalf("the view settled at %v, want 12", tv.scroll)
	}
	// and it must not jump there in one frame
	tv.scroll, tv.want = 0, 30
	tv.ease(1.0 / 60)
	if tv.scroll <= 0 || tv.scroll >= 30 {
		t.Fatalf("one frame moved the view to %v: that is a cut, not a scroll", tv.scroll)
	}
}
