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
// It arrives on standard input, so `flyshell -nest ... -tick | flyeye` works,
// and so does `flyeye -replay session.tick`, which is how you work on the look
// without waiting for a brain that runs at a third of real time.

import (
	"bufio"
	"fmt"
	"io"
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
	alive   bool // still receiving
}

func newState() *state {
	return &state{eggs: map[string]int{}, alive: true}
}

// snapshot copies what the renderer needs, so the draw never holds the lock.
func (s *state) snapshot() view {
	s.mu.Lock()
	defer s.mu.Unlock()
	return view{root: s.root, place: s.place, facing: s.facing, rise: s.rise,
		brainMs: s.brainMs, ticks: s.ticks, verb: s.verb, alive: s.alive,
		ring: append([]string(nil), s.ring...)}
}

// read consumes the stream until it ends. Pace is how much brain time to let
// pass per real second; zero means take it as fast as it arrives, which is
// what a live fly wants.
func (s *state) read(r io.Reader, pace float64) {
	in := bufio.NewScanner(r)
	in.Buffer(make([]byte, 1<<20), 1<<20)
	var lastT float64
	var lastWall time.Time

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
			// the channel order; the first pass does not draw smells yet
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
				if f[1] == "lay" {
					s.eggs[f[2]]++
				}
			}
		}
		t := s.brainMs
		s.mu.Unlock()

		// replay pacing: hold each tick for as long as it lasted, divided by pace
		if pace > 0 && f[0] == "T" {
			if !lastWall.IsZero() && t > lastT {
				want := time.Duration((t - lastT) / pace * float64(time.Millisecond))
				if slept := time.Since(lastWall); want > slept {
					time.Sleep(want - slept)
				}
			}
			lastT, lastWall = t, time.Now()
		}
	}

	s.mu.Lock()
	s.alive = false
	s.mu.Unlock()
}

// open decides where the stream comes from.
func open(replay string) (io.Reader, func(), float64, error) {
	if replay != "" {
		f, err := os.Open(replay)
		if err != nil {
			return nil, nil, 0, err
		}
		return f, func() { f.Close() }, 1, nil
	}
	st, err := os.Stdin.Stat()
	if err == nil && st.Mode()&os.ModeCharDevice != 0 {
		return nil, nil, 0, fmt.Errorf("nothing is piped in; try\n" +
			"  flyshell -nest <dir> -tick | flyeye\n" +
			"or work against a recording with\n" +
			"  flyeye -replay session.tick -speed 8")
	}
	return os.Stdin, func() {}, 0, nil
}
