package main

// Reading what flyshell says.
//
// The tick stream is the text one documented at the top of flyshell's nest.go:
//
//	R <root>
//	K <ch>,<ch>,...
//	P <t_ms> <path>      a new place, then one C line per entry
//	C <entry>
//	T <t_ms> <rise> <turnL> <turnR> <nest> <leave> <kc> <chL> <chR> <facing>
//	<t_ms> <verb> <path> ...
//
// It arrives either on standard input, so `flyshell -nest ... -tick | flyeye`
// works, or from the socket flyshell opens with -listen, which is the one to
// use while working: she keeps living in her own terminal and her brain stays
// warm however many times this gets restarted. Down a pipe, closing this
// window closes her stdout and kills her.

import (
	"bufio"
	"fmt"
	"io"
	"net"
	"os"
	"strconv"
	"strings"
	"sync"
	"time"
)

// view is what the renderer sees: a copy with no lock in it, so paint() can
// never block the reader.
type view struct {
	root    string
	place   string
	ring    []string
	facing  string
	rise    float64
	brainMs float64
	ticks   int
	verb    string
	alive   bool
	eggVer  int // bumped per egg, so the drawing is rebuilt only when it must be
}

type state struct {
	mu sync.Mutex

	root    string
	place   string
	ring    []string
	facing  string
	rise    float64
	brainMs float64
	ticks   int
	verb    string
	eggs    map[string]int
	eggVer  int
	alive   bool // still receiving

	// what she has said lately, for the log down the right. Only the lines
	// meant to be read go in here: the machine-readable stream would drown
	// them, since it speaks twenty times a second.
	log  []logLine
	logN int // how many have ever arrived, so the newest can be found

	// the channel order from the K line, and what she has smelled in each
	// file she has tasted. A file has no entry until she tastes it.
	chanAt map[string]int
	smells map[string]smelled
}

func newState() *state {
	return &state{
		eggs:   map[string]int{},
		chanAt: map[string]int{},
		smells: map[string]smelled{},
		alive:  true,
	}
}

// snapshot copies what the renderer needs, so the draw never holds the lock.
func (s *state) snapshot() view {
	s.mu.Lock()
	defer s.mu.Unlock()
	return view{root: s.root, place: s.place, facing: s.facing, rise: s.rise,
		brainMs: s.brainMs, ticks: s.ticks, verb: s.verb, alive: s.alive,
		eggVer: s.eggVer,
		ring:   append([]string(nil), s.ring...)}
}

// read consumes the stream until it ends.
func (s *state) read(r io.Reader) {
	in := bufio.NewScanner(r)
	in.Buffer(make([]byte, 1<<20), 1<<20)

	for in.Scan() {
		f := strings.Fields(in.Text())
		if len(f) == 0 {
			continue
		}
		s.mu.Lock()
		switch f[0] {
		case "R":
			if len(f) > 1 {
				s.root = strings.Join(f[1:], " ")
			}
		case "K":
			// the channel order, which turns a name into the index the hex
			// panel shows. It arrives before any taste, since the socket
			// sends it in the preface.
			if len(f) > 1 {
				for i, n := range strings.Split(f[1], ",") {
					s.chanAt[n] = i
				}
			}
		case "P":
			if len(f) > 2 {
				s.place = strings.Join(f[2:], " ")
				s.ring = s.ring[:0]
			}
		case "C":
			if len(f) > 1 {
				s.ring = append(s.ring, strings.Join(f[1:], " "))
			}
		case "T":
			if len(f) >= 11 {
				s.brainMs, _ = strconv.ParseFloat(f[1], 64)
				s.rise, _ = strconv.ParseFloat(f[2], 64)
				s.facing = strings.Join(f[10:], " ")
				s.ticks++
			}
		default:
			if len(f) > 2 {
				s.verb = f[1]
				s.say(in.Text())
				// "lay" is the decision; "egg" is the one that reached the
				// disk and can be found there, which is what gets drawn
				if f[1] == "egg" {
					s.eggs[f[2]]++
					s.eggVer++
				}
				// a tasted file says what it smelled of, which is the only
				// thing she ever knows about it
				if f[1] == "taste" && len(f) > 3 {
					s.smells[f[2]] = s.readSmell(f[3])
				}
			}
		}
		s.alive = true
		s.mu.Unlock()
	}

	s.mu.Lock()
	s.alive = false
	s.mu.Unlock()
}

// follow keeps a socket attached. It waits for the fly to appear, reads until
// she goes away, and waits again — so this can be started before her, and
// survives her being restarted.
func (s *state) follow(path string) {
	for {
		c, err := net.Dial("unix", path)
		if err == nil {
			s.read(c)
			c.Close()
		}
		s.mu.Lock()
		s.alive = false
		s.mu.Unlock()
		time.Sleep(500 * time.Millisecond)
	}
}

// start begins listening, whichever way was asked for.
func (s *state) start(socket string) error {
	if socket != "" {
		go s.follow(socket)
		return nil
	}
	st, err := os.Stdin.Stat()
	if err == nil && st.Mode()&os.ModeCharDevice != 0 {
		return fmt.Errorf("nothing to watch; either\n" +
			"  flyshell -nest <dir> -listen /tmp/fly.sock   then   flyeye -connect /tmp/fly.sock\n" +
			"or pipe her straight in\n" +
			"  flyshell -nest <dir> -tick | flyeye")
	}
	go s.read(os.Stdin)
	return nil
}

// eggCounts is what she has laid since this started watching, by place. It is
// added to what was already on disk when the tree was walked, so restarting
// this window counts the same eggs once.
func (s *state) eggCounts() map[string]int {
	s.mu.Lock()
	defer s.mu.Unlock()
	out := make(map[string]int, len(s.eggs))
	for k, v := range s.eggs {
		out[k] = v
	}
	return out
}

// logCap is how much of her talk is kept. The window shows far less; the rest
// is headroom so a burst is not lost between frames.
const logCap = 512

func (s *state) say(line string) {
	l := newLogLine(line)
	if len(s.log) < logCap {
		s.log = append(s.log, l)
	} else {
		s.log[s.logN%logCap] = l
	}
	s.logN++
}

// logTail copies the newest n lines, oldest first, into dst. The buffer is
// reused so that drawing every frame allocates nothing.
func (s *state) logTail(n int, dst []logLine) []logLine {
	s.mu.Lock()
	defer s.mu.Unlock()
	dst = dst[:0]
	if n <= 0 || len(s.log) == 0 {
		return dst
	}
	have := len(s.log)
	if n > have {
		n = have
	}
	if have < logCap { // not yet wrapped round
		return append(dst, s.log[have-n:]...)
	}
	for i := n; i > 0; i-- {
		dst = append(dst, s.log[(s.logN-i)%logCap])
	}
	return dst
}

// logLine is one of her lines with its fields already located.
//
// Every line she says has the same shape:
//
//	<t_ms> <verb> <path> [the rest]
//
// Finding the three spaces once, when the line arrives, costs nothing; doing
// it again for every line in every frame would be sixty times a second for
// information that never changes.
type logLine struct {
	text       string
	s1, s2, s3 int  // the first three spaces, or the end of the line
	trouble    bool // a verb that means she was refused something
}

func newLogLine(text string) logLine {
	l := logLine{text: text}
	l.s1 = space(text, 0)
	l.s2 = space(text, l.s1+1)
	l.s3 = space(text, l.s2+1)
	if l.s1 < len(text) {
		switch text[l.s1+1 : min(l.s2, len(text))] {
		case "edge", "bitter", "barren":
			l.trouble = true
		}
	}
	return l
}

func space(s string, from int) int {
	if from >= len(s) {
		return len(s)
	}
	if i := strings.IndexByte(s[from:], ' '); i >= 0 {
		return from + i
	}
	return len(s)
}

// bucket says which colour the byte at i belongs to: 0 the time, 1 the verb,
// 2 the path, 3 whatever follows. A verb that means she was refused
// something goes to 4 instead, so the refusals stand out from the rest.
func (l logLine) bucket(i int) int {
	switch {
	case i < l.s1:
		return 0
	case i < l.s2:
		if l.trouble {
			return 4
		}
		return 1
	case i < l.s3:
		return 2
	}
	return 3
}

func min(a, b int) int {
	if a < b {
		return a
	}
	return b
}

// smelled is what she found in one file, already laid out as the rows the
// panel shows. Rendering it once, when the taste arrives, keeps the drawing
// free of any parsing at all.
type smelled struct {
	tasted bool     // she has smelled this file, whatever came of it
	rows   []string // "1C FF 35 D6": two channel and strength pairs a row
}

// hexPairs is how many pairs go on one row of the panel.
const hexPairs = 2

// readSmell turns "VA3=100,VM7d=84,..." into those rows. The channel becomes
// its index in the K line, and the strength is spread over the whole byte:
// as emitted it only ever reaches 100, which would leave most of the range
// unused and read as a mistake to anyone who knows hex.
func (s *state) readSmell(list string) smelled {
	if list == "-" || list == "" {
		// she tasted it and it smelled of nothing: under four bytes, or
		// nothing above the average. Not the same as never having tasted it.
		return smelled{tasted: true}
	}
	out := smelled{tasted: true}
	var row []byte
	n := 0
	for _, part := range strings.Split(list, ",") {
		name, rate, ok := strings.Cut(part, "=")
		if !ok {
			continue
		}
		idx, known := s.chanAt[name]
		if !known {
			continue // the K line has not arrived yet
		}
		v, err := strconv.Atoi(rate)
		if err != nil {
			continue
		}
		if len(row) > 0 {
			row = append(row, ' ')
		}
		row = append(row, hexByte(idx)...)
		row = append(row, ' ')
		row = append(row, hexByte((v*255+50)/100)...) // rounded, not truncated
		if n++; n%hexPairs == 0 {
			out.rows = append(out.rows, string(row))
			row = row[:0]
		}
	}
	if len(row) > 0 {
		out.rows = append(out.rows, string(row))
	}
	return out
}

func hexByte(v int) []byte {
	if v < 0 {
		v = 0
	}
	if v > 255 {
		v = 255
	}
	const digits = "0123456789ABCDEF"
	return []byte{digits[v>>4], digits[v&15]}
}

// smellOf is what she found in a file, or nothing if she has not tasted it.
func (s *state) smellOf(path string) smelled {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.smells[path]
}

// smellCount is how many files she has tasted, for deciding when the panels
// need rebuilding.
func (s *state) smellCount() int {
	s.mu.Lock()
	defer s.mu.Unlock()
	return len(s.smells)
}
