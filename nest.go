package main

// The egg decision.
//
// A gravid fly does not just drop eggs: she searches a site for seconds to
// minutes while a signal in her oviposition descending neurons drifts up and
// down with how good the place is, and lays when it crosses a threshold
// (Vijayan et al. 2023). Nothing a file can smell of reaches those neurons in
// this connectome, so the rise is ours, fed by the two learned mushroom-body
// outputs that do reach the body:
//
//	MBON05  "this place will do", the rise
//	MBON20  "move on", which inhibits DNp42 and so reaches the body
//
// Both are learned: punishment depresses them (see cond.sh), so a smell that
// once meant pain fills the signal more slowly afterwards. Neither is an
// oviposition neuron, and the connectome does not say they mean this. They are
// readouts chosen because they carry enough spikes to decide with, and both
// can be re-pointed with -nest-group and -leave-group.
//
// Everything else here is the fly's own wiring: DNa02 steers, and what she
// smells is whatever lies to her left and right.

import (
	"bufio"
	"bytes"
	"compress/gzip"
	"crypto/sha256"
	"encoding/base64"
	"encoding/binary"
	"encoding/hex"
	"fmt"
	"io"
	"math"
	"math/rand"
	"os"
	"os/exec"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"time"
)

// watched groups, in order. flybrain reports them in the order they were added,
// so the last one closes a window.
func (c nestCfg) groups() [][2]string {
	return [][2]string{
		{"turnL", `DNa02&left`},
		{"turnR", `DNa02&right`},
		{"leave", c.leaveSel},
		{"nest", c.nestSel},
		{"kc", `\bKC`},                             // not read by the body, but the display lives on it
		{"eat", `ingestion_motor|proboscis_motor`}, // last: it closes the window
	}
}

type nestCfg struct {
	root, mem           string
	lay                 bool
	eggs, windows       int
	hz                  float64
	top                 int
	turnGain            float64
	turnSign            float64
	straight, bored     int
	sight               int
	levels              int
	gestation           int
	eggShare            float64
	eggSegments         int
	nestGain, leaveGain float64
	leak                float64
	sideScale           float64
	tick                bool
	pheroHz             float64
	pheroFull           int
	nestSel, leaveSel   string
	log                 bool
	brainArgs           []string
}

type fly struct {
	cfg   nestCfg
	types []string
	avg   *average

	in   io.WriteCloser
	out  *bufio.Scanner
	cmd  *exec.Cmd
	said []string // the commands currently in force, so unchanged smells are not resent

	here    string   // directory she stands in
	ring    []string // what is around her, including ".."
	heading int
	turn    float64 // leftover steering, in ring steps
	held    int     // windows since the heading last changed
	ticks   int     // windows in this place
	seen    int     // entries in this place, before her sight cut it down
	ovi     float64 // the rise to threshold, 1 = lay
	laid    int

	lastT  float64
	clutch []*pending
	done   bool
	hub    *hub              // anything watching the socket
	smells map[string][]odor // path -> smell, so she doesn't re-read every window
}

// launch starts flybrain with the watches this body reads.
func launch(brain string, cfg nestCfg) (*fly, error) {
	args := append([]string{"-live", "-q", "-learn", "-window", "50"}, cfg.brainArgs...)
	if cfg.mem != "" {
		args = append(args, "-memory", cfg.mem)
	}
	for _, g := range cfg.groups() {
		args = append(args, "-watch", g[0]+"="+g[1])
	}
	cmd := exec.Command(brain, args...)
	cmd.Stderr = os.Stderr
	in, err := cmd.StdinPipe()
	if err != nil {
		return nil, err
	}
	out, err := cmd.StdoutPipe()
	if err != nil {
		return nil, err
	}
	if err := cmd.Start(); err != nil {
		return nil, err
	}
	return &fly{cfg: cfg, cmd: cmd, in: in, out: bufio.NewScanner(out),
		smells: map[string][]odor{}}, nil
}

// stop ends her. flybrain runs forever in live mode, so it gets an interrupt,
// which is also what makes it write its memories out.
func (f *fly) stop() {
	f.in.Close()
	if f.cmd.Process != nil {
		f.cmd.Process.Signal(os.Interrupt)
	}
	done := make(chan struct{})
	go func() { f.cmd.Wait(); close(done) }()
	select {
	case <-done:
	case <-time.After(10 * time.Second): // it is saving, or it is stuck
		f.cmd.Process.Kill()
		<-done
	}
}

// The tick stream, one line per 50 ms window, for flyeye or anything else:
//
//	R <root>
//	K <ch>,<ch>,...              every odor channel, in a fixed order
//	P <t_ms> <path>              a new place, followed by one C line per entry
//	C <entry>
//	T <t_ms> <rise> <turnL> <turnR> <nest> <leave> <kc> <ch=hz,...> <facing>
//
// Event lines (<t_ms> <verb> <path> ...) are printed either way, so the same
// stream reads as a log. Entry names may hold anything but a newline; the
// channel list never holds a space.
func (f *fly) tickPlace(t float64) {
	if !f.cfg.tick {
		return
	}
	f.emit("P %.0f %s\n", t, f.here)
	for _, e := range f.ring {
		f.emit("C %s\n", e)
	}
}

func (f *fly) tickWindow(t float64, g map[string]int) {
	if !f.cfg.tick {
		return
	}
	// the two antennae separately: the difference between them is what steers
	side := map[string][]string{"left": {}, "right": {}}
	for _, c := range f.said {
		var sel, rate string
		if _, err := fmt.Sscanf(c, "stim %s %s", &sel, &rate); err != nil || rate == "0" {
			continue
		}
		names, s, ok := strings.Cut(sel, "&")
		if !ok {
			continue
		}
		for _, n := range strings.Split(names, "|") {
			n = strings.TrimSuffix(strings.TrimPrefix(n, `\bORN_`), `\b`)
			side[s] = append(side[s], n+"="+rate)
		}
	}
	for _, s := range []string{"left", "right"} {
		if len(side[s]) == 0 {
			side[s] = []string{"-"}
		}
	}
	f.emit("T %.0f %.3f %d %d %d %d %d %s %s %s\n", t, f.ovi,
		g["turnL"], g["turnR"], g["nest"], g["leave"], g["kc"],
		strings.Join(side["left"], ","), strings.Join(side["right"], ","), f.facing())
}

func (f *fly) say(format string, a ...any) {
	fmt.Fprintf(f.in, format+"\n", a...)
}

// window reads one 50 ms report, keyed by group name.
func (f *fly) window() (map[string]int, float64, bool) {
	got := map[string]int{}
	t := 0.0
	gs := f.cfg.groups()
	last := gs[len(gs)-1][0]
	for f.out.Scan() {
		x := strings.Fields(f.out.Text())
		if len(x) != 4 || x[0] != "W" {
			continue
		}
		t, _ = strconv.ParseFloat(x[1], 64)
		n, _ := strconv.Atoi(x[3])
		got[x[2]] = n
		if x[2] == last {
			return got, t, true
		}
	}
	return got, t, false
}

// smell reads what a path smells of, once.
// scent writes a smell the way the T line writes the ambient one: the short
// channel names, as the K line lists them, and whole numbers. A reader that
// can parse one can parse the other.
func scent(os []odor) string {
	if len(os) == 0 {
		return "-" // she smelled nothing, which the T line also says with a dash
	}
	parts := make([]string, 0, len(os))
	for _, o := range os {
		parts = append(parts, fmt.Sprintf("%s=%.0f",
			strings.TrimPrefix(o.channel, "ORN_"), o.hz))
	}
	return strings.Join(parts, ",")
}

func (f *fly) smell(path string) []odor {
	if s, ok := f.smells[path]; ok {
		return s
	}
	var s []odor
	if b, err := sniff(path); err == nil {
		s = smell(b, f.types, f.avg, f.cfg.top, f.cfg.hz)
	}
	if len(f.smells) > 1000 { // a cache, not a memory
		f.smells = map[string][]odor{}
	}
	f.smells[path] = s
	return s
}

// sniffAround sets what she smells: the place she is standing in, on both
// antennae, and whatever lies to either side of her heading on that side only.
// The place dominates where they share a channel, which is why the egg
// decision ends up being about the place and not about its neighbours.
// Only rates that changed are sent.
func (f *fly) sniffAround() {
	want := map[string]float64{}
	put := func(side string, o odor, scale float64) {
		sel := `\b` + o.channel + `\b&` + side
		if hz := o.hz * scale; hz > want[sel] {
			want[sel] = hz
		}
	}
	for _, o := range f.smell(f.here) {
		put("left", o, 1)
		put("right", o, 1)
	}
	if o, ok := f.pheromoneAt(f.here); ok { // she is standing in her own nest
		put("left", o, 1)
		put("right", o, 1)
	}
	if n := len(f.ring); n > 0 {
		for side, step := range map[string]int{"left": -1, "right": 1} {
			e := f.ring[((f.heading+step)%n+n)%n]
			p := filepath.Join(f.here, e)
			for _, o := range f.smell(p) {
				put(side, o, f.cfg.sideScale)
			}
			// a nest next door, which is what pulls her back to a good place
			if o, ok := f.pheromoneAt(p); ok {
				put(side, o, f.cfg.sideScale)
			}
		}
	}
	f.send(want)
}

// send puts the smell into the brain, in as few commands as it can.
//
// flybrain takes one command per 50 ms window, so a smell of eight channels on
// two antennae — up to 36 lines with a line per channel — would arrive over
// the next 36 windows, and she would spend most of her life smelling the place
// she had just left. One stim accepts alternated selectors, so channels are
// rounded to a few rates and every channel sharing a rate goes in one command:
// two clears and a handful of lines, whatever the smell.
func (f *fly) send(want map[string]float64) {
	levels := f.cfg.levels
	if levels < 1 {
		levels = 1
	}
	step := f.cfg.hz / float64(levels)
	group := map[string][]string{} // "side hz" -> channels
	for sel, hz := range want {
		name, side, ok := strings.Cut(sel, "&")
		if !ok {
			continue
		}
		q := math.Round(hz/step) * step
		if q <= 0 {
			continue
		}
		k := fmt.Sprintf("%s %.0f", side, q)
		group[k] = append(group[k], name)
	}
	cmds := make([]string, 0, 2*levels+2)
	for _, side := range []string{"left", "right"} {
		cmds = append(cmds, fmt.Sprintf(`stim ORN_&%s 0`, side))
		for i := levels; i >= 1; i-- { // loudest first
			k := fmt.Sprintf("%s %.0f", side, float64(i)*step)
			ch := group[k]
			if len(ch) == 0 {
				continue
			}
			sort.Strings(ch)
			cmds = append(cmds, fmt.Sprintf("stim %s&%s %s", strings.Join(ch, "|"), side, strings.Fields(k)[1]))
		}
	}
	if len(cmds) == len(f.said) { // nothing has changed, so say nothing
		same := true
		for i := range cmds {
			if cmds[i] != f.said[i] {
				same = false
				break
			}
		}
		if same {
			return
		}
	}
	for _, c := range cmds {
		f.say("%s", c)
	}
	f.said = cmds
}

// inside is the confinement, checked on every step rather than assumed. The
// destination is resolved first, so a symlink or a path with .. in it cannot
// name somewhere outside the tree she was given. It compares resolved paths,
// so the one thing it cannot see is a mount inside the tree whose contents
// live elsewhere: the path is genuinely under the root, only the bytes are not.
func (f *fly) inside(p string) bool {
	r, err := filepath.EvalSymlinks(p)
	if err != nil {
		return false
	}
	if r == f.cfg.root {
		return true
	}
	return strings.HasPrefix(r, f.cfg.root+string(filepath.Separator))
}

// look lists what is around her. Symlinks are left alone: following one would
// let her out of the world she was given. In a place with more entries than
// she can take in, she perceives a window of them around where she came in,
// the way a fly in a large space perceives its surroundings and not the space.
func (f *fly) look(from string) {
	var all []string
	ents, err := os.ReadDir(f.here)
	if err == nil {
		for _, e := range ents {
			if e.Name() == eggName {
				continue
			}
			if st, err := os.Lstat(filepath.Join(f.here, e.Name())); err == nil &&
				(st.Mode().IsRegular() || st.IsDir()) {
				all = append(all, e.Name())
			}
		}
	}
	sort.Strings(all)
	f.seen = len(all)
	if n := f.cfg.sight; n > 0 && len(all) > n {
		at := 0
		for i, e := range all {
			if e == from {
				at = i
				break
			}
		}
		start := at - n/2
		if start < 0 {
			start = 0
		}
		if start+n > len(all) {
			start = len(all) - n
		}
		all = all[start : start+n]
	}
	f.ring = all
	if f.here != f.cfg.root {
		f.ring = append(f.ring, "..")
	}
	if f.heading >= len(f.ring) {
		f.heading = 0
	}
}

func (f *fly) facing() string {
	if len(f.ring) == 0 {
		return "nothing"
	}
	return f.ring[f.heading]
}

// move puts her in a new place. Coming back up, she faces whatever lies past
// the entry she came out of, so she works her way round instead of walking
// back into the same one forever.
func (f *fly) move(to, from string) {
	f.here = filepath.Clean(to)
	f.turn, f.held, f.ticks = 0, 0, 0
	f.heading = 0
	f.look(from)
	for i, e := range f.ring {
		if from != "" && e == from {
			f.heading = (i + 1) % len(f.ring)
			break
		}
	}
	f.tickPlace(f.lastT)
}

const eggName = ".eggs"

// An egg is laid now and written a little later. There is no command that
// reports her memory, so it has to be saved to a file, and flybrain takes its
// time about it: a second or two, more behind a queue of stimuli. Waiting for
// it would stop her mid-step, so the egg waits instead.
type pending struct {
	tmp   string // where she is writing her memory
	place string // where the egg goes
	t     float64
	n     int
	smell []odor
	size  int64
	waits int
}

// incubate asks for her memory and leaves the egg to be finished.
func (f *fly) incubate(t float64) {
	p := filepath.Join(os.TempDir(), fmt.Sprintf("flyshell-%d-%d.mem", os.Getpid(), f.laid))
	os.Remove(p)
	f.say("save %s", p)
	f.clutch = append(f.clutch, &pending{tmp: p, place: f.here, t: t, n: f.laid,
		smell: append([]odor(nil), f.smell(f.here)...)})
}

// collect finishes any egg whose memory has arrived and stopped growing. An egg
// that waits too long is written anyway, with no memory in it.
func (f *fly) collect(t float64) {
	keep := f.clutch[:0]
	for _, e := range f.clutch {
		st, err := os.Stat(e.tmp)
		switch {
		case err == nil && st.Size() > 0 && st.Size() == e.size:
			b, err := os.ReadFile(e.tmp)
			os.Remove(e.tmp)
			if err != nil {
				b = nil
			}
			f.write(t, e, b)
			continue
		case e.waits > f.cfg.gestation:
			os.Remove(e.tmp)
			f.emit("%.0f amnesia %s egg %d\n", t, e.place, e.n)
			f.write(t, e, nil)
			continue
		}
		if err == nil {
			e.size = st.Size()
		}
		e.waits++
		keep = append(keep, e)
	}
	f.clutch = keep
}

// recombine takes a fraction of what she has learned, in a few contiguous runs
// rather than scattered synapses: the memory file groups by presynaptic cell,
// so a run is a related set and a scattered sample would be noise. No single
// egg carries enough to be her; a clutch of them does.
func recombine(lines []string, share float64, segments int, seed int64) []string {
	if len(lines) == 0 || share <= 0 {
		return nil
	}
	want := int(float64(len(lines)) * share)
	if want < 1 {
		want = 1
	}
	if share >= 1 || want >= len(lines) {
		return lines
	}
	if segments < 1 {
		segments = 1
	}
	run := want / segments
	if run < 1 {
		run, segments = 1, want
	}
	rng := rand.New(rand.NewSource(seed))
	keep := make([]bool, len(lines))
	for i := 0; i < segments; i++ {
		at := rng.Intn(len(lines))
		for j := 0; j < run; j++ {
			keep[(at+j)%len(lines)] = true
		}
	}
	var out []string
	for i, l := range lines {
		if keep[i] {
			out = append(out, l)
		}
	}
	return out
}

// eggsAt counts what has been laid in a place. The file is tiny and she only
// ever asks about three places a window, so it is read rather than cached:
// her own laying has to change what she smells immediately.
func eggsAt(dir string) int {
	b, err := os.ReadFile(filepath.Join(dir, eggName))
	if err != nil {
		return 0
	}
	return bytes.Count(b, []byte(";; laid "))
}

// pheromoneAt turns eggs into a smell. ORN_DA1 detects a real fly pheromone
// (cVA) and is kept out of every file smell for exactly this, so a nest is the
// one thing in the world that smells of fly. It saturates: a place with twenty
// eggs does not smell four times as strong as one with five, or she would
// never leave her first clutch.
func (f *fly) pheromoneAt(dir string) (odor, bool) {
	n := eggsAt(dir)
	if n == 0 || f.cfg.pheroHz <= 0 {
		return odor{}, false
	}
	x := float64(n) / float64(max(f.cfg.pheroFull, 1))
	if x > 1 {
		x = 1
	}
	return odor{pheromone, f.cfg.pheroHz * x}, true
}

// lay writes an egg in this place: a specimen label naming where and when and
// whose, then a fragment of what she had learned by then. She starts naive, so
// an early egg is nearly empty and a late one carries a life.
//
// The mother line is a hash of her whole memory at the moment of laying, which
// drifts as she learns: siblings from one clutch share it, and an egg can be
// told from an egg she laid an hour later. She has no genome to be known by —
// every fly starts from the same connectome — so her identity is her
// experience.
//
// The payload reads with ordinary tools:
//
//	sed -n '/^[^;]/p' .eggs | base64 -d | gunzip
//
// It holds changed synapses only, never bytes she read: a smell is a hash and
// cannot be turned back into a file, which is what makes an egg safe to let
// travel. Without -lay the egg is only announced.
func (f *fly) egg(t float64) {
	f.laid++
	f.emit("%.0f lay %s %d here %d total\n", t, f.here, eggsAt(f.here)+1, f.laid)
	if f.cfg.lay {
		f.incubate(t)
	}
}

// write puts the egg in its place, with whatever of her memory arrived.
func (f *fly) write(t float64, e *pending, mem []byte) {
	var b strings.Builder
	carries, of, mother := f.render(e, mem, int64(e.n), &b)

	g, err := os.OpenFile(filepath.Join(e.place, eggName), os.O_APPEND|os.O_CREATE|os.O_WRONLY, 0o644)
	if err != nil { // a place she cannot lay in
		f.emit("%.0f barren %s %v\n", t, e.place, err)
		return
	}
	g.WriteString(b.String())
	g.Close()
	f.emit("%.0f egg %s %d of %d synapses, mother %s\n", t, e.place, carries, of, mother)
}

// render writes the egg itself: the label, then the fragment.
func (f *fly) render(e *pending, mem []byte, extra int64, out io.Writer) (carries, of int, mother string) {
	mother = "unknown"
	segs := 0
	var payload string
	if len(mem) > 0 {
		sum := sha256.Sum256(mem)
		mother = hex.EncodeToString(sum[:4])
		lines := strings.Split(strings.TrimRight(string(mem), "\n"), "\n")
		head := ""
		if len(lines) > 0 && strings.HasPrefix(lines[0], "pre_") {
			head, lines = lines[0], lines[1:]
		}
		of = len(lines)
		seed := int64(binary.BigEndian.Uint32(sum[4:8])) + extra
		kept := recombine(lines, f.cfg.eggShare, f.cfg.eggSegments, seed)
		carries, segs = len(kept), f.cfg.eggSegments
		var raw bytes.Buffer
		if head != "" {
			fmt.Fprintln(&raw, head)
		}
		for _, l := range kept {
			fmt.Fprintln(&raw, l)
		}
		var z bytes.Buffer
		gz, _ := gzip.NewWriterLevel(&z, gzip.BestCompression)
		gz.Write(raw.Bytes())
		gz.Close()
		payload = base64.StdEncoding.EncodeToString(z.Bytes())
	}

	var b strings.Builder
	b.WriteString(";; flyshell egg\n")
	fmt.Fprintf(&b, ";; laid %s at %s\n", time.Now().UTC().Format(time.RFC3339), e.place)
	fmt.Fprintf(&b, ";; mother %s  egg %d  age %.0fs\n", mother, e.n, e.t/1000)
	b.WriteString(";; smell")
	for _, o := range e.smell {
		fmt.Fprintf(&b, " %s=%.0f", strings.TrimPrefix(o.channel, "ORN_"), o.hz)
	}
	b.WriteString("\n")
	fmt.Fprintf(&b, ";; carries %d of %d synapses in %d segments\n", carries, of, segs)
	if payload != "" {
		b.WriteString(payload + "\n")
	}
	b.WriteString("\n")
	io.WriteString(out, b.String())
	return carries, of, mother
}

// live is the loop: smell, read the brain, steer, decide.
func (f *fly) live() error {
	if f.cfg.tick {
		f.emit("R %s\n", f.cfg.root)
		ch := []string{strings.TrimPrefix(pheromone, "ORN_")}
		for _, t := range f.types {
			ch = append(ch, strings.TrimPrefix(t, "ORN_"))
		}
		sort.Strings(ch)
		f.emit("K %s\n", strings.Join(ch, ","))
	}
	f.move(f.cfg.root, "")
	around := fmt.Sprint(len(f.ring))
	if f.seen > len(f.ring) {
		around = fmt.Sprintf("%d of %d", len(f.ring), f.seen)
	}
	f.emit("0 wake %s %s around\n", f.here, around)
	for w := 0; w < f.cfg.windows && !f.done; w++ {
		f.sniffAround()
		g, t, ok := f.window()
		if !ok {
			return fmt.Errorf("the brain stopped answering")
		}
		f.lastT = t
		f.collect(t)
		f.ticks++
		f.held++
		f.tickWindow(t, g)
		if f.cfg.log {
			fmt.Fprintf(os.Stderr, "%.0f %s face=%s rise=%.2f nest=%d leave=%d turn=%+d\n",
				t, f.here, f.facing(), f.ovi, g["nest"], g["leave"], g["turnL"]-g["turnR"])
		}

		// steering: left minus right DNa02, in ring steps
		f.turn += f.cfg.turnSign * f.cfg.turnGain * float64(g["turnL"]-g["turnR"])
		if n := len(f.ring); n > 0 && (f.turn >= 1 || f.turn <= -1) {
			step := 1
			if f.turn < 0 {
				step = -1
			}
			f.heading = ((f.heading+step)%n + n) % n
			f.turn, f.held = 0, 0
			f.emit("%.0f turn %s %s\n", t, f.here, f.ring[f.heading])
		}

		// the rise to threshold
		f.ovi += (f.cfg.nestGain*float64(g["nest"]) - f.cfg.leaveGain*float64(g["leave"]) - f.cfg.leak) * 0.05
		if f.ovi < 0 {
			f.ovi = 0
		}
		if f.ovi >= 1 {
			f.egg(t)
			f.ovi = -0.2 // the dip while the next egg is readied
			if f.cfg.eggs > 0 && f.laid >= f.cfg.eggs {
				f.emit("%.0f spent %s %d eggs\n", t, f.here, f.laid)
				f.done = true
			}
		}

		// walking: she enters what she faces once she has held still long enough
		if f.held >= f.cfg.straight && len(f.ring) > 0 {
			f.step(t, f.ring[f.heading])
			continue
		}
		// boredom: nothing here is worth another minute
		if f.ticks >= f.cfg.bored {
			f.step(t, "..")
		}
	}
	for i := 0; len(f.clutch) > 0 && i < 400; i++ { // let the last eggs finish
		time.Sleep(50 * time.Millisecond)
		f.collect(f.lastT)
	}
	return nil
}

// step walks into an entry, if it is somewhere she can be.
func (f *fly) step(t float64, to string) {
	p := filepath.Join(f.here, to)
	if to == ".." {
		if f.here == f.cfg.root || !f.inside(p) {
			return
		}
		f.emit("%.0f back %s\n", t, p)
		f.move(p, filepath.Base(f.here))
		return
	}
	st, err := os.Lstat(p)
	switch {
	case err != nil:
		f.emit("%.0f bitter %s %v\n", t, p, err)
		f.say("stim bitter 100") // it hurts, even if this brain barely feels it
	case st.IsDir():
		if !f.inside(p) { // the edge of her world, and it is checked, not assumed
			f.emit("%.0f edge %s\n", t, p)
			return
		}
		if _, err := os.ReadDir(p); err != nil {
			f.emit("%.0f bitter %s shut\n", t, p)
			return
		}
		f.emit("%.0f walk %s\n", t, p)
		f.move(p, "")
	default:
		// a file is not somewhere to stand. She tastes it and turns away,
		// otherwise she would face it and taste it again forever.
		f.emit("%.0f taste %s %s\n", t, p, scent(f.smell(p)))
		if n := len(f.ring); n > 0 {
			f.heading = (f.heading + 1) % n
		}
		f.turn, f.held = 0, 0
	}
}
