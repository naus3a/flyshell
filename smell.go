package main

// Files -> smells.
//
//	first 64K -> hash every 4 bytes into one bin per ORN type
//	          -> how unusual is each bin, compared with the average file?
//	          -> keep the strongest few -> Hz
//
// Files that share a lot of 4-byte runs share bins, so they smell alike.

import (
	"bufio"
	"compress/gzip"
	"fmt"
	"io"
	"io/fs"
	"math"
	"math/rand"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
	"syscall"
)

const (
	bite      = 64 << 10  // never read more than this from one file
	pheromone = "ORN_DA1" // reserved for droppings, files never smell of it
)

// ornTypes finds the odor channels in one of flybrain's label files.
// Sorted, so a file always lands on the same channels.
func ornTypes(path string) ([]string, error) {
	f, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	var r io.Reader = f
	if strings.HasSuffix(path, ".gz") {
		z, err := gzip.NewReader(f)
		if err != nil {
			return nil, err
		}
		defer z.Close()
		r = z
	}
	re := regexp.MustCompile(`\bORN_\w+`)
	seen := map[string]bool{}
	sc := bufio.NewScanner(r)
	sc.Buffer(nil, 1<<20)
	for sc.Scan() {
		if !strings.Contains(sc.Text(), "ORN_") {
			continue
		}
		for _, t := range re.FindAllString(sc.Text(), -1) {
			if t != pheromone {
				seen[t] = true
			}
		}
	}
	if err := sc.Err(); err != nil {
		return nil, err
	}
	var out []string
	for t := range seen {
		out = append(out, t)
	}
	sort.Strings(out)
	if len(out) < 2 {
		return nil, fmt.Errorf("%s: no ORN_* types in there", path)
	}
	return out, nil
}

// sniff reads what a place smells of: a file's first bytes, or a directory's
// entry names. Anything else (fifo, device, socket) is refused, and opening
// never blocks.
func sniff(path string) ([]byte, error) {
	f, err := os.OpenFile(path, os.O_RDONLY|syscall.O_NONBLOCK, 0)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	st, err := f.Stat()
	if err != nil {
		return nil, err
	}
	switch {
	case st.Mode().IsRegular():
		return io.ReadAll(io.LimitReader(f, bite))
	case st.IsDir():
		names, err := f.Readdirnames(4096)
		if err != nil && err != io.EOF {
			return nil, err
		}
		sort.Strings(names)
		return []byte(strings.Join(names, "\n")), nil
	}
	return nil, fmt.Errorf("%s: not a regular file or directory", path)
}

// profile is the share of 4-byte runs that falls in each bin.
func profile(b []byte, bins int) []float64 {
	p := make([]float64, bins)
	if len(b) < 4 {
		return p
	}
	n := len(b) - 3
	for i := 0; i < n; i++ {
		h := uint32(2166136261) // FNV-1a
		for _, c := range b[i : i+4] {
			h = (h ^ uint32(c)) * 16777619
		}
		h ^= h >> 15 // FNV's low bits alone are lumpy
		p[h%uint32(bins)]++
	}
	for i := range p {
		p[i] /= float64(n)
	}
	return p
}

// average is what a typical file on this system smells like.
type average struct{ mean, sd []float64 }

func flat(bins int) *average {
	a := &average{make([]float64, bins), make([]float64, bins)}
	for i := range a.mean {
		a.mean[i], a.sd[i] = 1/float64(bins), 1/float64(bins)
	}
	return a
}

func learnAverage(root string, bins, limit int) (*average, int, error) {
	sum, sq := make([]float64, bins), make([]float64, bins)
	if r, err := filepath.EvalSymlinks(root); err == nil {
		root = r
	}
	// reservoir sampling: every file under root is equally likely to be picked
	var paths []string
	found := 0
	rng := rand.New(rand.NewSource(1)) // same files in, same average out
	err := filepath.WalkDir(root, func(p string, d fs.DirEntry, err error) error {
		if err != nil {
			if p == root {
				return err
			}
			return nil // unreadable corners are fine
		}
		if p == "/proc" || p == "/sys" || p == "/dev" {
			return filepath.SkipDir
		}
		if !d.Type().IsRegular() {
			return nil
		}
		found++
		if len(paths) < limit {
			paths = append(paths, p)
		} else if k := rng.Intn(found); k < limit {
			paths[k] = p
		}
		return nil
	})
	if err != nil {
		return nil, 0, err
	}
	n := 0
	for _, p := range paths {
		b, err := sniff(p)
		if err != nil || len(b) < 64 {
			continue
		}
		n++
		for i, v := range profile(b, bins) {
			sum[i] += v
			sq[i] += v * v
		}
	}
	if n < 20 {
		return nil, n, fmt.Errorf("%s: only %d usable files, need at least 20", root, n)
	}
	a := &average{make([]float64, bins), make([]float64, bins)}
	for i := range sum {
		m := sum[i] / float64(n)
		a.mean[i] = m
		a.sd[i] = math.Sqrt(math.Max(sq[i]/float64(n)-m*m, 1e-12))
	}
	return a, n, nil
}

func (a *average) write(w io.Writer, types []string) {
	for i, t := range types {
		fmt.Fprintf(w, "%s %g %g\n", t, a.mean[i], a.sd[i])
	}
}

func readAverage(path string, types []string) (*average, error) {
	f, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	a := flat(len(types))
	i := 0
	for sc := bufio.NewScanner(f); sc.Scan(); i++ {
		var t string
		var m, s float64
		if _, err := fmt.Sscan(sc.Text(), &t, &m, &s); err != nil || i >= len(types) || t != types[i] || s <= 0 {
			return nil, fmt.Errorf("%s: line %d doesn't match the ORN types, rebuild it with -average", path, i+1)
		}
		a.mean[i], a.sd[i] = m, s
	}
	if i != len(types) {
		return nil, fmt.Errorf("%s: incomplete, rebuild it with -average", path)
	}
	return a, nil
}

type odor struct {
	channel string
	hz      float64
}

// smell turns bytes into the few channels that stand out most, strongest first.
func smell(b []byte, types []string, a *average, top int, maxHz float64) []odor {
	var out []odor
	if len(b) < 4 {
		return nil // too small to smell of anything
	}
	for i, v := range profile(b, len(types)) {
		if z := (v - a.mean[i]) / a.sd[i]; z > 0 {
			out = append(out, odor{types[i], z})
		}
	}
	sort.SliceStable(out, func(x, y int) bool { return out[x].hz > out[y].hz })
	if len(out) > top {
		out = out[:top]
	}
	for i := len(out) - 1; i >= 0; i-- { // the strongest gets maxHz, the rest in proportion
		out[i].hz = maxHz * out[i].hz / out[0].hz
	}
	return out
}
