package main

import (
	"fmt"
	"strings"
	"testing"
)

var logCases = []string{
	"0 wake /tmp/sbx/_sandbox 9 around",
	"0 wake /tmp/sbx/_sandbox 9 of 20 around",
	"1200 taste /tmp/sbx/_sandbox/code/shell/nvm.sh 8",
	"2450 lay /tmp/sbx/_sandbox/prose/counting 1 here 1 total",
	"2550 egg /tmp/sbx/_sandbox/prose/counting 338 of 1955 synapses, mother b0b7f01b",
	"3100 back /tmp/sbx/_sandbox/prose",
	"3400 turn /tmp/sbx/_sandbox/prose naming",
	"4000 edge /etc",
	"4100 bitter /tmp/sbx/_sandbox/locked shut",
	"4200 barren /tmp/sbx/_sandbox/locked permission denied",
	"5000 amnesia /tmp/sbx/_sandbox/deep egg 4",
	"6000 spent /tmp/sbx/_sandbox 10 eggs",
	"short",
	"two fields",
	"",
	strings.Repeat("a", 200),
	"/" + strings.Repeat("verylongsegment", 12),
}

// Wrapping must keep every byte, and every fragment must know exactly where
// it came from: the colours are worked out from offsets into the original, so
// a single dropped character would shift every colour after it.
func TestWrapKeepsEveryByteAndItsOffset(t *testing.T) {
	for _, in := range logCases {
		for _, max := range []int{4, 10, 30, 80, 500} {
			got := wrapAt(in, max, nil)

			var joined strings.Builder
			for _, f := range got {
				joined.WriteString(f.text)
				// the offset must address exactly this fragment
				if f.off+len(f.text) > len(in) || in[f.off:f.off+len(f.text)] != f.text {
					t.Fatalf("max=%d: fragment %q claims offset %d in %q",
						max, f.text, f.off, in)
				}
			}
			if joined.String() != in {
				t.Fatalf("max=%d: wrapping %q produced %q",
					max, in, joined.String())
			}
			// ink never exceeds the column; a trailing space costs none
			for _, f := range got {
				if n := len(strings.TrimRight(f.text, " ")); n > max {
					t.Fatalf("max=%d: %q is %d wide", max, f.text, n)
				}
			}
			// and the fragments run in order with no gap
			want := 0
			for _, f := range got {
				if f.off != want {
					t.Fatalf("max=%d: fragment at %d, expected %d", max, f.off, want)
				}
				want += len(f.text)
			}
		}
	}
}

func TestWrapLeavesShortLinesAlone(t *testing.T) {
	for _, in := range []string{"a", "0 wake x", strings.Repeat("x", 30)} {
		got := wrapAt(in, 30, nil)
		if len(got) != 1 || got[0].text != in || got[0].off != 0 {
			t.Fatalf("%q became %+v", in, got)
		}
	}
}

// ---- the fields, found once ----

func TestFieldsAreFound(t *testing.T) {
	l := newLogLine("2550 egg /tmp/x/y 338 of 1955 synapses")
	if l.text[:l.s1] != "2550" {
		t.Fatalf("the time reads %q", l.text[:l.s1])
	}
	if l.text[l.s1+1:l.s2] != "egg" {
		t.Fatalf("the verb reads %q", l.text[l.s1+1:l.s2])
	}
	if l.text[l.s2+1:l.s3] != "/tmp/x/y" {
		t.Fatalf("the path reads %q", l.text[l.s2+1:l.s3])
	}
	if l.text[l.s3+1:] != "338 of 1955 synapses" {
		t.Fatalf("the rest reads %q", l.text[l.s3+1:])
	}
}

// Every byte of every line she can say must land in exactly one bucket, and
// the buckets must follow the fields in order.
func TestEveryByteGetsOneBucket(t *testing.T) {
	for _, in := range logCases {
		l := newLogLine(in)
		prev := -1
		for i := 0; i < len(in); i++ {
			b := l.bucket(i)
			if b < 0 || b > 4 {
				t.Fatalf("%q byte %d went to bucket %d", in, i, b)
			}
			// the time always comes first, and the tail always last
			norm := b
			if norm == 4 {
				norm = 1 // the refusal colour stands in for the verb
			}
			if norm < prev {
				t.Fatalf("%q: bucket went backwards at byte %d (%d after %d)",
					in, i, norm, prev)
			}
			prev = norm
		}
	}
}

func TestRefusalsGetTheirOwnColour(t *testing.T) {
	for _, in := range []string{
		"4000 edge /etc",
		"4100 bitter /x shut",
		"4200 barren /x permission denied",
	} {
		l := newLogLine(in)
		if !l.trouble {
			t.Fatalf("%q was not marked as a refusal", in)
		}
		if b := l.bucket(l.s1 + 1); b != 4 {
			t.Fatalf("%q: the verb went to bucket %d, want 4", in, b)
		}
	}
	for _, in := range []string{
		"2450 lay /x 1 here 1 total",
		"1200 taste /x 8",
		"3100 back /x",
	} {
		l := newLogLine(in)
		if l.trouble {
			t.Fatalf("%q was marked as a refusal", in)
		}
		if b := l.bucket(l.s1 + 1); b != 1 {
			t.Fatalf("%q: the verb went to bucket %d, want 1", in, b)
		}
	}
}

// A short line must not crash the field finder or read past its end.
func TestShortLinesAreSafe(t *testing.T) {
	for _, in := range []string{"", "a", "a ", "a b", "a b ", "a b c", " ", "  "} {
		l := newLogLine(in)
		if l.s1 > len(in) || l.s2 > len(in) || l.s3 > len(in) {
			t.Fatalf("%q gave spans past its end: %d %d %d", in, l.s1, l.s2, l.s3)
		}
		for i := 0; i < len(in); i++ {
			_ = l.bucket(i)
		}
	}
}

// ---- what she said, kept ----

func TestLogTailNewestLast(t *testing.T) {
	s := newState()
	for i := 0; i < 5; i++ {
		s.say(fmt.Sprintf("%d walk /x", i))
	}
	got := s.logTail(3, nil)
	for i, want := range []string{"2 walk /x", "3 walk /x", "4 walk /x"} {
		if got[i].text != want {
			t.Fatalf("tail[%d] is %q, want %q", i, got[i].text, want)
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

func TestLogTailAfterWrapping(t *testing.T) {
	s := newState()
	const total = logCap*3 + 17
	for i := 0; i < total; i++ {
		s.say(fmt.Sprintf("%d walk /x", i))
	}
	if len(s.log) != logCap {
		t.Fatalf("the buffer grew to %d, cap is %d", len(s.log), logCap)
	}
	all := s.logTail(logCap, nil)
	for i, ln := range all {
		want := fmt.Sprintf("%d walk /x", total-logCap+i)
		if ln.text != want {
			t.Fatalf("all[%d] is %q, want %q", i, ln.text, want)
		}
	}
}

func TestLogTailReusesItsBuffer(t *testing.T) {
	s := newState()
	for i := 0; i < 50; i++ {
		s.say(fmt.Sprintf("%d walk /x", i))
	}
	dst := make([]logLine, 0, 64)
	first := s.logTail(10, dst)
	again := s.logTail(10, first[:0])
	if len(again) != 10 {
		t.Fatalf("the reused buffer gave %d lines", len(again))
	}
	if cap(again) != cap(dst) {
		t.Fatal("the buffer was replaced rather than reused")
	}
}

func TestOnlyHerWordsReachTheLog(t *testing.T) {
	s := newState()
	s.read(strings.NewReader(strings.Join([]string{
		"R /r", "K ORN_A,ORN_B", "P 100 /r/alpha", "C one", "C two",
		"T 150 0.10 0 0 0 0 0 0 0 two",
		"0 wake /r 9 around",
		"1200 taste /r/alpha/note.txt 8",
		"2450 lay /r/alpha 1 here 1 total",
		"2550 egg /r/alpha 338 of 1955 synapses, mother b0b7f01b",
		"T 200 0.20 0 0 0 0 0 0 0 note.txt",
	}, "\n")))

	got := s.logTail(99, nil)
	if len(got) != 4 {
		t.Fatalf("the log holds %d lines, want 4: %v", len(got), got)
	}
	for _, ln := range got {
		for _, noise := range []string{"R /r", "K ORN", "P 100", "C one", "T 1", "T 2"} {
			if strings.HasPrefix(ln.text, noise) {
				t.Fatalf("%q from the machine stream reached the log", ln.text)
			}
		}
	}
	if !strings.Contains(got[3].text, "egg") {
		t.Fatalf("the newest line is %q, want the egg", got[3].text)
	}
}

// The atlas is rasterised at a corrected size so that a line of text is
// exactly as tall as asked, which is what lets it be drawn one texel to one
// pixel instead of being scaled down.
func TestFitSize(t *testing.T) {
	const ratio = 1.25
	for _, want := range []float64{8, 12, 13, 32, 64} {
		got := fitSize(want, want, want*ratio)
		if line := got * ratio; line < want-0.01 || line > want+0.01 {
			t.Fatalf("asking for %v gave size %v, whose line is %v", want, got, line)
		}
	}
	if got := fitSize(12, 12, 12); got != 12 {
		t.Fatalf("a face that already fits was changed to %v", got)
	}
	for _, bad := range []float64{0, -3} {
		if got := fitSize(12, 12, bad); got != 12 {
			t.Fatalf("line=%v gave size %v, want the size unchanged", bad, got)
		}
	}
}
