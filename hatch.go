package main

// Hatching: eggs back into a memory.
//
// A clutch is not a snapshot. Eggs are laid at different times from different
// mind-states, so the same synapse can appear in several eggs with the weight
// it had on each of those days. Merging therefore goes by age, newest winning,
// and what comes out is a reading of her history rather than a copy of her: an
// egg from her first hour says a synapse was once touched, not what it had
// become by her last. Only eggs laid near the end describe her near the end.

import (
	"bufio"
	"bytes"
	"compress/gzip"
	"encoding/base64"
	"fmt"
	"io"
	"os"
	"sort"
	"strings"
)

type fragment struct {
	mother string
	age    float64
	n      int
	syn    []string // "pre,post,ratio"
}

// readEggs pulls every egg out of the nest files it is given.
func readEggs(paths []string) ([]fragment, error) {
	var out []fragment
	for _, p := range paths {
		f, err := os.Open(p)
		if err != nil {
			return nil, err
		}
		var cur *fragment
		sc := bufio.NewScanner(f)
		sc.Buffer(make([]byte, 1<<20), 1<<24)
		for sc.Scan() {
			line := sc.Text()
			switch {
			case line == ";; flyshell egg":
				cur = &fragment{mother: "unknown"}
			case cur == nil:
			case strings.HasPrefix(line, ";; mother "):
				fmt.Sscanf(line, ";; mother %s egg %d age %fs", &cur.mother, &cur.n, &cur.age)
			case strings.HasPrefix(line, ";;"), line == "":
			default: // the payload, and the end of this egg
				syn, err := unpack(line)
				if err != nil {
					return nil, fmt.Errorf("%s: egg %d: %w", p, cur.n, err)
				}
				cur.syn = syn
				out = append(out, *cur)
				cur = nil
			}
		}
		f.Close()
		if err := sc.Err(); err != nil {
			return nil, err
		}
	}
	if len(out) == 0 {
		return nil, fmt.Errorf("no eggs in there")
	}
	return out, nil
}

func unpack(payload string) ([]string, error) {
	raw, err := base64.StdEncoding.DecodeString(strings.TrimSpace(payload))
	if err != nil {
		return nil, err
	}
	z, err := gzip.NewReader(bytes.NewReader(raw))
	if err != nil {
		return nil, err
	}
	b, err := io.ReadAll(z)
	if err != nil {
		return nil, err
	}
	var syn []string
	for _, l := range strings.Split(strings.TrimRight(string(b), "\n"), "\n") {
		if l != "" && !strings.HasPrefix(l, "pre_") {
			syn = append(syn, l)
		}
	}
	return syn, nil
}

// hatch merges a clutch into a memory file, newest egg winning where they
// disagree about a synapse.
func hatch(eggs []fragment, w io.Writer) (synapses, mothers int) {
	type held struct {
		ratio string
		age   float64
	}
	best := map[string]held{}
	seen := map[string]bool{}
	for _, e := range eggs {
		seen[e.mother] = true
		for _, s := range e.syn {
			i := strings.LastIndex(s, ",")
			if i < 0 {
				continue
			}
			key, ratio := s[:i], s[i+1:]
			if h, ok := best[key]; !ok || e.age >= h.age {
				best[key] = held{ratio, e.age}
			}
		}
	}
	keys := make([]string, 0, len(best))
	for k := range best {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	bw := bufio.NewWriter(w)
	fmt.Fprintln(bw, "pre_root_id,post_root_id,ratio")
	for _, k := range keys {
		fmt.Fprintf(bw, "%s,%s\n", k, best[k].ratio)
	}
	bw.Flush()
	return len(keys), len(seen)
}

// mintEgg writes one egg from a memory file, for making editions and for
// testing what a fragment can still do.
func mintEgg(memPath string, age float64, share float64, segments int, seed int64, w io.Writer) error {
	mem, err := os.ReadFile(memPath)
	if err != nil {
		return err
	}
	f := &fly{cfg: nestCfg{eggShare: share, eggSegments: segments}}
	e := &pending{place: memPath, t: age * 1000, n: int(seed)}
	var b bytes.Buffer
	f.render(e, mem, seed, &b)
	_, err = w.Write(b.Bytes())
	return err
}
