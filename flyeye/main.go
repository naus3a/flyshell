// flyeye draws the tick stream flyshell prints: a tracker pattern for the
// present and a minimap for everything she has done.
//
//	flyshell -nest ./sandbox -tick | flyeye
//
// The pattern ticks once per 50 ms brain window. Its columns are whatever lies
// around her in the place she is standing, so they hold still while she is
// there and are replaced when she walks, the way a tracker starts a new
// pattern. The minimap is the whole tree at one character per directory, dark
// where she has never been, and it only ever accumulates.
package main

import (
	"bufio"
	"flag"
	"fmt"
	"io/fs"
	"os"
	"os/exec"
	"os/signal"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"syscall"
	"time"
)

const (
	unknown = iota // never mentioned
	seen           // she has stood next to it
	visited        // she has stood in it
	nested         // eggs
	clutch         // several eggs
)

var glyph = []rune{'·', ':', '○', '●', '◉'}

const (
	dim   = "\033[90m"
	pale  = "\033[37m"
	note  = "\033[36m"
	hot   = "\033[33m"
	flash = "\033[1;7m"
	off   = "\033[0m"
)

type eye struct {
	w, h, mapH int
	plain      bool

	root    string
	dirs    []string       // every directory, depth first
	at      map[string]int // directory -> index
	state   []int
	hereIdx int

	place  string
	ring   []string
	facing string
	eggs   map[string]int

	chans      []string
	chIdx      map[string]int
	levL, levR []int

	pattern     int
	lastPattern string
	row         int
	verb        string
	started     time.Time
	brainMs     float64
}

// walk lays the tree out depth first, so a subtree is a run of neighbouring
// cells and a clutch shows up as a patch rather than as scattered dots.
func (e *eye) walk(root string) {
	e.root, e.at = root, map[string]int{}
	e.dirs = nil
	filepath.WalkDir(root, func(p string, d fs.DirEntry, err error) error {
		if err != nil {
			return nil
		}
		if !d.IsDir() {
			return nil
		}
		if len(e.dirs) > 20000 {
			return filepath.SkipAll
		}
		e.at[p] = len(e.dirs)
		e.dirs = append(e.dirs, p)
		return nil
	})
	e.state = make([]int, len(e.dirs))
	e.hereIdx = -1
}

func (e *eye) mark(path string, s int) {
	if i, ok := e.at[path]; ok && s > e.state[i] {
		e.state[i] = s
	}
}

// cells folds the directories into the width of the box, keeping the strongest
// state in each cell so one egg in a crowded tree is never invisible.
func (e *eye) cells(n int) ([]int, int) {
	out := make([]int, n)
	here := -1
	if len(e.dirs) == 0 {
		return out, here
	}
	// a tree that fits keeps one cell each and stays a compact block; only a
	// tree bigger than the box gets folded, strongest state per cell
	fold := func(i int) int {
		if len(e.dirs) <= n {
			return i
		}
		return i * n / len(e.dirs)
	}
	for i, s := range e.state {
		if c := fold(i); s > out[c] {
			out[c] = s
		}
	}
	if e.hereIdx >= 0 {
		here = fold(e.hereIdx)
	}
	return out, here
}

// setChannels fixes the order of the spectrum once, so a place always lights
// the same cells and a revisit rhymes with its own earlier rows.
func (e *eye) setChannels(list string) {
	e.chans = strings.Split(list, ",")
	e.chIdx = map[string]int{}
	for i, c := range e.chans {
		e.chIdx[c] = i
	}
	e.levL = make([]int, len(e.chans))
	e.levR = make([]int, len(e.chans))
}

func (e *eye) levels(list string, into []int) {
	for i := range into {
		into[i] = 0
	}
	if list == "-" {
		return
	}
	for _, kv := range strings.Split(list, ",") {
		name, hz, ok := strings.Cut(kv, "=")
		if !ok {
			continue
		}
		if i, known := e.chIdx[name]; known {
			into[i], _ = strconv.Atoi(hz)
		}
	}
}

// shade is a channel's rate as one character. A smell is eight channels at
// once, so the strip shows the chord the top note hides.
func shade(hz int) (rune, string) {
	switch {
	case hz <= 0:
		return '·', dim
	case hz < 34:
		return '░', note
	case hz < 67:
		return '▒', note
	case hz < 90:
		return '▓', note
	}
	return '█', hot
}

func (e *eye) strip(b *strings.Builder, row int, tag string, lev []int) {
	fmt.Fprintf(b, "\033[%d;1H%s%s%s", row, dim, tag, off)
	for _, hz := range lev {
		g, c := shade(hz)
		fmt.Fprintf(b, "%s%c%s", c, g, off)
	}
	b.WriteString("\033[K")
}

func (e *eye) drawMap() {
	if e.plain {
		return
	}
	in := e.w - 2
	rows := e.mapH - 2
	if in < 4 || rows < 1 {
		return
	}
	cs, here := e.cells(in * rows)
	var b strings.Builder
	b.WriteString("\033[s") // the pattern below must not move
	name := e.root
	if len(name) > e.w-28 && e.w > 34 {
		name = "…" + name[len(name)-(e.w-29):]
	}
	head := fmt.Sprintf("┌─ %s ", name)
	tail := fmt.Sprintf(" %s · %.0fs fly · %.2fx ─┐", e.clock(), e.brainMs/1000, e.speed())
	fill := e.w - len([]rune(head)) - len([]rune(tail))
	if fill < 0 {
		fill = 0
	}
	fmt.Fprintf(&b, "\033[1;1H%s%s%s%s%s", dim, head, strings.Repeat("─", fill), tail, off)
	for r := 0; r < rows; r++ {
		fmt.Fprintf(&b, "\033[%d;1H%s│%s", r+2, dim, off)
		for c := 0; c < in; c++ {
			i := r*in + c
			g := glyph[cs[i]]
			switch {
			case i == here:
				fmt.Fprintf(&b, "%s%c%s", flash, g, off)
			case cs[i] == unknown:
				fmt.Fprintf(&b, "%s%c%s", dim, g, off)
			case cs[i] >= nested:
				fmt.Fprintf(&b, "%s%c%s", hot, g, off)
			default:
				fmt.Fprintf(&b, "%s%c%s", pale, g, off)
			}
		}
		fmt.Fprintf(&b, "%s│%s", dim, off)
	}
	fmt.Fprintf(&b, "\033[%d;1H%s└%s┘%s", e.mapH, dim, strings.Repeat("─", in), off)
	if len(e.chans) > 0 {
		e.strip(&b, e.mapH+1, " L ", e.levL)
		e.strip(&b, e.mapH+2, " R ", e.levR)
	}
	b.WriteString("\033[u")
	os.Stdout.WriteString(b.String())
}

func (e *eye) clock() string {
	d := time.Since(e.started)
	return fmt.Sprintf("%d:%02d:%02d", int(d.Hours()), int(d.Minutes())%60, int(d.Seconds())%60)
}

func (e *eye) speed() float64 {
	if s := time.Since(e.started).Seconds(); s > 0 {
		return e.brainMs / 1000 / s
	}
	return 0
}

// line prints into the scrolling region under the map.
func (e *eye) line(s string) {
	if e.plain {
		fmt.Println(s)
		return
	}
	fmt.Printf("\033[%d;1H%s\033[K\r\n", e.h, s)
}

// colw divides the width between her surroundings and the readouts.
func (e *eye) colw() (int, int) {
	spare := e.w - 4 - 6 - 7 - 5 - 5 - 9 // counter, rise, note, brain, turn, verb
	n := len(e.ring)
	if n == 0 {
		return 0, 0
	}
	cw := spare / n
	if cw > 11 {
		cw = 11
	}
	if cw < 4 {
		cw = 4
		if n = spare / cw; n < 1 {
			n = 1
		}
	}
	return cw, n
}

func (e *eye) header() {
	e.pattern++
	e.row = 0 // rows count within a pattern, so two visits can be compared
	cw, n := e.colw()
	name := strings.TrimPrefix(strings.TrimPrefix(e.place, e.root), "/")
	if name == "" {
		name = filepath.Base(e.root)
	}
	head := fmt.Sprintf("── %s ", name)
	tail := fmt.Sprintf(" pat %02x ──", e.pattern)
	fill := e.w - len([]rune(head)) - len([]rune(tail))
	if fill < 0 {
		fill = 0
	}
	e.line(dim + head + strings.Repeat("─", fill) + tail + off)
	var b strings.Builder
	b.WriteString(dim + "    ")
	for i, s := range e.ring {
		if i >= n {
			break
		}
		b.WriteString(fmt.Sprintf("%-*.*s", cw, cw-1, s))
	}
	b.WriteString(" rise  smell  brain turn" + off)
	e.line(b.String())
}

func bar(x float64) string {
	const n = 4
	if x < 0 {
		return dim + "────" + off
	}
	eighths := int(x * n * 8)
	var b strings.Builder
	c := note
	if x >= 1 {
		c = flash
	} else if x > 0.7 {
		c = hot
	}
	b.WriteString(c)
	for i := 0; i < n; i++ {
		switch k := eighths - i*8; {
		case k >= 8:
			b.WriteRune('█')
		case k <= 0:
			b.WriteRune('░')
		default:
			b.WriteRune([]rune(" ▁▂▃▄▅▆▇")[k])
		}
	}
	b.WriteString(off)
	return b.String()
}

// meter is the whole brain's Kenyon cell chatter, the one thing on screen that
// moves every window whatever she is doing.
func meter(kc int) string {
	const n = 3
	x := float64(kc) / 300
	if x > 1 {
		x = 1
	}
	var b strings.Builder
	b.WriteString(dim)
	for i := 0; i < n; i++ {
		switch k := int(x*n*8) - i*8; {
		case k >= 8:
			b.WriteRune('▰')
		case k <= 0:
			b.WriteRune('▱')
		default:
			b.WriteRune('▰')
		}
	}
	b.WriteString(off)
	return b.String()
}

func top(list string) string {
	if list == "-" || list == "" {
		return "─"
	}
	first, _, _ := strings.Cut(list, ",")
	name, _, _ := strings.Cut(first, "=")
	return name
}

func (e *eye) tick(f []string) {
	if len(f) < 11 { // T t rise turnL turnR nest leave kc chL chR facing
		return
	}
	e.brainMs, _ = strconv.ParseFloat(f[1], 64)
	e.levels(f[8], e.levL)
	e.levels(f[9], e.levR)
	rise, _ := strconv.ParseFloat(f[2], 64)
	e.facing = strings.Join(f[10:], " ")
	cw, n := e.colw()

	var b strings.Builder
	num := fmt.Sprintf("%03x ", e.row)
	if e.row%20 == 0 { // one second of her time
		b.WriteString(pale + num + off)
	} else {
		b.WriteString(dim + num + off)
	}
	for i, s := range e.ring {
		if i >= n {
			break
		}
		g, c := "·", dim
		if s == e.facing {
			g, c = "█", note
		} else if e.eggs[filepath.Join(e.place, s)] > 0 {
			g, c = "●", hot
		}
		b.WriteString(c + fmt.Sprintf("%-*s", cw, g) + off)
	}
	kc, _ := strconv.Atoi(f[7])
	tl, _ := strconv.Atoi(f[3])
	tr, _ := strconv.Atoi(f[4])
	turn := ""
	switch d := tl - tr; {
	case d > 0:
		turn = fmt.Sprintf("%s◂%-3d%s", note, d, off)
	case d < 0:
		turn = fmt.Sprintf("%s▸%-3d%s", note, -d, off)
	default:
		turn = dim + " ·  " + off
	}
	fmt.Fprintf(&b, " %s %s%-6.6s%s %s %s", bar(rise), note, top(f[8]), off, meter(kc), turn)
	if e.verb != "" {
		fmt.Fprintf(&b, " %s%s%s", pale, e.verb, off)
		e.verb = ""
	}
	e.line(b.String())
	e.row++
	e.drawMap()
}

func (e *eye) event(f []string) {
	if len(f) < 3 {
		return
	}
	verb, path := f[1], f[2]
	switch verb {
	case "lay":
		e.eggs[e.place]++
		s := nested
		if e.eggs[e.place] > 2 {
			s = clutch
		}
		e.mark(e.place, s)
		e.line(flash + fmt.Sprintf(" ♦ egg %d in %s ", e.eggs[e.place], e.place) + off)
		e.drawMap()
	case "taste":
		e.verb = "taste " + filepath.Base(path)
	case "bitter", "barren":
		e.verb = verb + " " + filepath.Base(path)
	default:
		e.verb = verb
	}
}

func size() (int, int) {
	out, err := exec.Command("stty", "size").Output()
	if err == nil {
		var r, c int
		if _, err := fmt.Sscan(string(out), &r, &c); err == nil && r > 8 && c > 30 {
			return c, r
		}
	}
	return 80, 24
}

func main() {
	mapH := flag.Int("map", 8, "lines for the minimap, including its border")
	plain := flag.Bool("plain", false, "no screen, just the lines (also used when piped)")
	flag.Parse()

	e := &eye{mapH: *mapH, eggs: map[string]int{}, started: time.Now(), hereIdx: -1}
	st, _ := os.Stdout.Stat()
	e.plain = *plain || st.Mode()&os.ModeCharDevice == 0
	e.w, e.h = size()
	if e.mapH > e.h-8 {
		e.mapH = e.h - 8
	}
	if !e.plain {
		fmt.Printf("\033[?1049h\033[?25l\033[2J\033[%d;%dr\033[%d;1H", e.mapH+3, e.h, e.h)
		restore := func() { fmt.Printf("\033[r\033[?25h\033[?1049l") }
		defer restore()
		sig := make(chan os.Signal, 1)
		signal.Notify(sig, os.Interrupt, syscall.SIGTERM)
		go func() { <-sig; restore(); os.Exit(0) }()
	}

	in := bufio.NewScanner(os.Stdin)
	in.Buffer(make([]byte, 1<<20), 1<<20)
	for in.Scan() {
		f := strings.Fields(in.Text())
		if len(f) == 0 {
			continue
		}
		switch f[0] {
		case "R":
			if len(f) > 1 {
				e.walk(strings.Join(f[1:], " "))
				e.drawMap()
			}
		case "K":
			if len(f) > 1 {
				e.setChannels(f[1])
				e.drawMap()
			}
		case "P":
			if len(f) > 2 {
				e.place = strings.Join(f[2:], " ")
				e.ring = nil
				e.mark(e.place, visited)
				e.hereIdx = e.at[e.place]
				if _, ok := e.at[e.place]; !ok {
					e.hereIdx = -1
				}
			}
		case "C":
			if len(f) > 1 {
				s := strings.Join(f[1:], " ")
				e.ring = append(e.ring, s)
				if s != ".." {
					e.mark(filepath.Join(e.place, s), seen)
				}
				if len(e.ring) == 1 {
					sort.SliceStable(e.ring, func(i, j int) bool { return false })
				}
			}
		case "T":
			if e.row == 0 || len(e.ring) > 0 && e.lastPattern != e.place {
				e.lastPattern = e.place
				e.header()
			}
			e.tick(f)
		default:
			e.event(f)
		}
	}
	if !e.plain {
		fmt.Printf("\033[%d;1H", e.h)
	}
}
