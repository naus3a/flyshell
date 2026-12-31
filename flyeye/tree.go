// The nest as flyeye holds it: one node per thing she could walk into.
//
// The filter here is deliberately the same one her own eyes use in
// flyshell's look(): regular files and directories, nothing else. Symlinks
// are read with Lstat and dropped, so a link out of the tree is as invisible
// to the picture as it is to her.
package main

import (
	"bytes"
	"fmt"
	"os"
	"path/filepath"
	"sort"
)

// her egg file is furniture, not a thing in the world
const eggName = ".eggs"

type node struct {
	name     string
	path     string
	dir      bool
	size     int64
	eggs     int // records in this folder's .eggs file, counted at startup
	depth    int
	parent   *node
	children []*node
}

type tree struct {
	root    *node
	nodes   int
	dirs    int
	files   int
	deepest int
	clipped bool // the cap stopped the walk short
}

// walk maps the tree under root. cap bounds it, so pointing this at something
// enormous fails visibly instead of hanging.
func walk(root string, cap int) (*tree, error) {
	abs, err := filepath.Abs(root)
	if err != nil {
		return nil, err
	}
	abs, err = filepath.EvalSymlinks(abs)
	if err != nil {
		return nil, err
	}
	st, err := os.Lstat(abs)
	if err != nil {
		return nil, err
	}
	if !st.IsDir() {
		return nil, fmt.Errorf("%s is not a directory", abs)
	}

	t := &tree{root: &node{name: filepath.Base(abs), path: abs, dir: true}}
	t.nodes, t.dirs = 1, 1
	t.descend(t.root, cap)
	return t, nil
}

func (t *tree) descend(n *node, cap int) {
	if n.depth > t.deepest {
		t.deepest = n.depth
	}
	ents, err := os.ReadDir(n.path)
	if err != nil {
		return // unreadable, such as a chmod 000 directory: simply empty
	}
	names := make([]string, 0, len(ents))
	for _, e := range ents {
		if e.Name() == eggName {
			n.eggs = eggsAt(n.path) // her clutch: furniture, never a ring entry
			continue
		}
		names = append(names, e.Name())
	}
	sort.Strings(names)

	for _, name := range names {
		if t.nodes >= cap {
			t.clipped = true
			return
		}
		p := filepath.Join(n.path, name)
		st, err := os.Lstat(p) // Lstat, so a symlink stays a symlink
		if err != nil {
			continue
		}
		if !st.Mode().IsRegular() && !st.IsDir() {
			continue
		}
		c := &node{
			name: name, path: p, dir: st.IsDir(),
			size: st.Size(), depth: n.depth + 1, parent: n,
		}
		n.children = append(n.children, c)
		t.nodes++
		if c.dir {
			t.dirs++
			t.descend(c, cap)
		} else {
			t.files++
		}
	}
}

// find returns the node at an absolute path, for when her position arrives.
func (t *tree) find(path string) *node {
	if t == nil || t.root == nil {
		return nil
	}
	rel, err := filepath.Rel(t.root.path, path)
	if err != nil || rel == ".." || len(rel) > 2 && rel[:3] == "../" {
		return nil
	}
	n := t.root
	if rel == "." {
		return n
	}
	for _, part := range splitPath(rel) {
		var next *node
		for _, c := range n.children {
			if c.name == part {
				next = c
				break
			}
		}
		if next == nil {
			return nil
		}
		n = next
	}
	return n
}

func splitPath(rel string) []string {
	var out []string
	for rel != "" && rel != "." {
		dir, file := filepath.Split(rel)
		if file != "" {
			out = append([]string{file}, out...)
		}
		rel = filepath.Clean(dir)
		if rel == "." || rel == string(filepath.Separator) {
			break
		}
	}
	return out
}

// eggsAt counts the eggs in a folder, the same way flyshell does: one record
// per ";; laid " line in the single .eggs file it appends to. Reading these
// is cheap next to walking the tree, and far more reliable than guessing from
// the file size, since an egg grows with how much she has learned.
func eggsAt(dir string) int {
	b, err := os.ReadFile(filepath.Join(dir, eggName))
	if err != nil {
		return 0
	}
	return bytes.Count(b, []byte(";; laid "))
}
