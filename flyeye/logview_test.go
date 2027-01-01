package main

import (
	"fmt"
	"strings"
	"testing"
)

// Nothing may be lost to wrapping, and nothing may stay too long.
func TestWrapKeepsEverythingAndFits(t *testing.T) {
	cases := []string{
		"2450 lay /tmp/lay/world/logs 1 here 1 total",
		"2550 egg /tmp/lay/world 338 of 1955 synapses, mother b0b7f01b",
		"0 wake /tmp/sbx/_sandbox 9 around",
		"1200 taste /tmp/sbx/_sandbox/code/shell/nvm.sh",
		"short",
		"",
		strings.Repeat("a", 200), // nothing to break on at all
		"/" + strings.Repeat("verylongsegment", 12), // a path with no spaces
		strings.Repeat("ab ", 40),
	}
	for _, in := range cases {
		for _, max := range []int{4, 10, 30, 80, 500} {
			got := wrap(in, max, nil)
			if in == "" {
				if len(got) != 1 || got[0] != "" {
					t.Fatalf("an empty line gave %q", got)
				}
				continue
			}
			for _, ln := range got {
				if len(ln) > max {
					t.Fatalf("max=%d: %q is %d long", max, ln, len(ln))
				}
			}
			// every character survives, bar the spaces eaten at a break
			want := strings.ReplaceAll(in, " ", "")
			joined := strings.ReplaceAll(strings.Join(got, ""), " ", "")
			if joined != want {
				t.Fatalf("max=%d: wrapping %q lost or gained text:\n got %q\nwant %q",
					max, in, joined, want)
			}
		}
	}
}

// A line that fits must not be touched at all.
func TestWrapLeavesShortLinesAlone(t *testing.T) {
	for _, in := range []string{"a", "0 wake x", strings.Repeat("x", 30)} {
		got := wrap(in, 30, nil)
		if len(got) != 1 || got[0] != in {
			t.Fatalf("%q became %q", in, got)
		}
	}
}

// Breaking a path at a slash reads better than breaking mid-name, so it must
// prefer one when there is one in reach.
func TestWrapPrefersABreakPoint(t *testing.T) {
	got := wrap("1200 taste /tmp/sbx/_sandbox/code/shell/nvm.sh", 30, nil)
	if len(got) < 2 {
		t.Fatalf("a 45 character line was not broken: %q", got)
	}
	for _, ln := range got[1:] {
		if ln == "" {
			t.Fatal("wrapping produced an empty continuation")
		}
	}
	// the break is on a space or a slash, not in the middle of a word
	first := got[0]
	rest := got[1]
	if !strings.HasSuffix(first, "taste") && !strings.HasPrefix(rest, "/") {
		t.Fatalf("broke mid-word: %q then %q", first, rest)
	}
}

// ---- what she said, kept ----

func TestLogTailNewestLast(t *testing.T) {
	s := newState()
	for i := 0; i < 5; i++ {
		s.say(fmt.Sprintf("line %d", i))
	}
	got := s.logTail(3, nil)
	want := []string{"line 2", "line 3", "line 4"}
	for i := range want {
		if got[i] != want[i] {
			t.Fatalf("tail is %q, want %q", got, want)
		}
	}
	if n := len(s.logTail(99, nil)); n != 5 {
		t.Fatalf("asking for more than there is gave %d, want 5", n)
	}
	if n := len(s.logTail(0, nil)); n != 0 {
		t.Fatalf("asking for none gave %d", n)
	}
	if n := len(newState().logTail(10, nil)); n != 0 {
		t.Fatalf("an empty log gave %d lines", n)
	}
}

// Past the cap the buffer wraps, and must still hand back the newest in order.
func TestLogTailAfterWrapping(t *testing.T) {
	s := newState()
	const total = logCap*3 + 17
	for i := 0; i < total; i++ {
		s.say(fmt.Sprintf("line %d", i))
	}
	if len(s.log) != logCap {
		t.Fatalf("the buffer grew to %d, cap is %d", len(s.log), logCap)
	}
	got := s.logTail(5, nil)
	for i, ln := range got {
		want := fmt.Sprintf("line %d", total-5+i)
		if ln != want {
			t.Fatalf("tail[%d] is %q, want %q (full tail %q)", i, ln, want, got)
		}
	}
	// and the whole buffer comes back in order, oldest first
	all := s.logTail(logCap, nil)
	if len(all) != logCap {
		t.Fatalf("asking for the cap gave %d", len(all))
	}
	for i, ln := range all {
		want := fmt.Sprintf("line %d", total-logCap+i)
		if ln != want {
			t.Fatalf("all[%d] is %q, want %q", i, ln, want)
		}
	}
}

// The buffer handed in is reused, so drawing allocates nothing per frame.
func TestLogTailReusesItsBuffer(t *testing.T) {
	s := newState()
	for i := 0; i < 50; i++ {
		s.say(fmt.Sprintf("line %d", i))
	}
	dst := make([]string, 0, 64)
	first := s.logTail(10, dst)
	again := s.logTail(10, first[:0])
	if len(again) != 10 {
		t.Fatalf("the reused buffer gave %d lines", len(again))
	}
	if cap(again) != cap(dst) {
		t.Fatalf("the buffer was replaced rather than reused")
	}
}

// End to end: her real output must reach the log, and the stream she speaks
// to the renderer must not.
func TestOnlyHerWordsReachTheLog(t *testing.T) {
	s := newState()
	s.read(strings.NewReader(strings.Join([]string{
		"R /r",
		"K ORN_A,ORN_B",
		"P 100 /r/alpha",
		"C one",
		"C two",
		"T 150 0.10 0 0 0 0 0 0 0 two",
		"0 wake /r 9 around",
		"1200 taste /r/alpha/note.txt",
		"2450 lay /r/alpha 1 here 1 total",
		"2550 egg /r/alpha 338 of 1955 synapses, mother b0b7f01b",
		"T 200 0.20 0 0 0 0 0 0 0 note.txt",
	}, "\n")))

	got := s.logTail(99, nil)
	if len(got) != 4 {
		t.Fatalf("the log holds %d lines, want the 4 she meant to be read: %q",
			len(got), got)
	}
	for _, ln := range got {
		for _, noise := range []string{"R /r", "K ORN", "P 100", "C one", "T 150", "T 200"} {
			if strings.HasPrefix(ln, noise) {
				t.Fatalf("%q from the machine stream reached the log", ln)
			}
		}
	}
	if !strings.Contains(got[3], "egg") {
		t.Fatalf("the newest line is %q, want the egg", got[3])
	}
	if !strings.Contains(got[0], "wake") {
		t.Fatalf("the oldest line is %q, want the wake", got[0])
	}
}

// The atlas is rasterised at a corrected size so that a line of text is
// exactly as tall as asked, which is what lets it be drawn one texel to one
// pixel instead of being scaled down.
func TestFitSize(t *testing.T) {
	// a face whose lines come out 25% taller than its nominal size
	const ratio = 1.25
	for _, want := range []float64{8, 12, 13, 32, 64} {
		got := fitSize(want, want, want*ratio)
		// rasterising at that size would give a line of got*ratio
		if line := got * ratio; line < want-0.01 || line > want+0.01 {
			t.Fatalf("asking for %v gave size %v, whose line is %v", want, got, line)
		}
	}
	// a face that already fits is left alone
	if got := fitSize(12, 12, 12); got != 12 {
		t.Fatalf("a face that already fits was changed to %v", got)
	}
	// and a broken measurement does not produce a zero or negative size
	for _, bad := range []float64{0, -3} {
		if got := fitSize(12, 12, bad); got != 12 {
			t.Fatalf("line=%v gave size %v, want the size unchanged", bad, got)
		}
	}
}
