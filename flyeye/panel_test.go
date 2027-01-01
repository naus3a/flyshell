package main

import (
	"strings"
	"testing"
)

// The column must be exactly as wide as a hex row, whatever the name.
func TestClipToTheColumn(t *testing.T) {
	for _, in := range []string{
		"a", "nvm.sh", "autocmd.txt", "pg_recvlogical.1.gz", "createuser.1.gz",
		strings.Repeat("x", 200),
	} {
		got := clip(in, panelCols)
		if len(got) > panelCols {
			t.Fatalf("%q clipped to %q, %d wide", in, got, len(got))
		}
		if len(in) <= panelCols && got != in {
			t.Fatalf("%q fits but was changed to %q", in, got)
		}
		// the end is what is kept: an extension says more than a prefix
		if len(in) > panelCols && !strings.HasSuffix(got, in[len(in)-panelCols+1:]) {
			t.Fatalf("%q kept the wrong end: %q", in, got)
		}
		// and every byte must be one the atlas can draw: it holds printable
		// ASCII only, so a multi-byte marker would come out as nonsense
		for i := 0; i < len(got); i++ {
			if got[i] < 32 || got[i] > 126 {
				t.Fatalf("%q clipped to %q, which holds byte %d at %d",
					in, got, got[i], i)
			}
		}
	}
	// a hex row is exactly the column, so nothing is ever clipped from one
	if len("1C FF 35 D6") != panelCols {
		t.Fatalf("a hex row is %d wide, the column is %d",
			len("1C FF 35 D6"), panelCols)
	}
}

// Reading a profile must give whole rows of two pairs, in order.
func TestReadSmell(t *testing.T) {
	s := newState()
	s.chanAt = map[string]int{"VA3": 28, "VM7d": 53, "DC1": 6, "VM1": 44,
		"DA2": 2, "D": 0, "VA7l": 32, "DL5": 15}

	got := s.readSmell("VA3=100,VM7d=84,DC1=78,VM1=59,DA2=53,D=44,VA7l=39,DL5=33")
	want := []string{"1C FF 35 D6", "06 C7 2C 96", "02 87 00 70", "20 63 0F 54"}
	if len(got.rows) != len(want) {
		t.Fatalf("%d rows, want %d: %q", len(got.rows), len(want), got.rows)
	}
	for i := range want {
		if got.rows[i] != want[i] {
			t.Fatalf("row %d is %q, want %q", i, got.rows[i], want[i])
		}
		if len(got.rows[i]) != panelCols {
			t.Fatalf("row %d is %d wide, want %d", i, len(got.rows[i]), panelCols)
		}
	}

	// the strength is spread over the whole byte, so the peak is FF not 64
	if !strings.HasPrefix(got.rows[0], "1C FF") {
		t.Fatalf("the strongest channel reads %q, want a full byte", got.rows[0][:5])
	}
}

// A file that smelled of nothing, and one with an odd number of channels.
func TestReadSmellEdges(t *testing.T) {
	s := newState()
	s.chanAt = map[string]int{"D": 0, "VA3": 28, "DC1": 6}

	for _, in := range []string{"-", ""} {
		if got := s.readSmell(in); len(got.rows) != 0 {
			t.Fatalf("%q gave %q, want nothing", in, got.rows)
		}
	}
	// one channel makes a short row rather than a padded one
	if got := s.readSmell("VA3=100"); len(got.rows) != 1 || got.rows[0] != "1C FF" {
		t.Fatalf("one channel gave %q", got.rows)
	}
	// three channels fill one row and start a second
	got := s.readSmell("VA3=100,DC1=50,D=25")
	if len(got.rows) != 2 || got.rows[1] != "00 40" {
		t.Fatalf("three channels gave %q", got.rows)
	}
	// a name the K line does not know is dropped, not guessed at
	if got := s.readSmell("NOPE=100,VA3=50"); len(got.rows) != 1 || got.rows[0] != "1C 80" {
		t.Fatalf("an unknown channel gave %q", got.rows)
	}
}

// Before the K line arrives nothing can be resolved, and that must not crash
// or invent indices.
func TestSmellBeforeTheChannelOrder(t *testing.T) {
	s := newState()
	if got := s.readSmell("VA3=100,VM7d=84"); len(got.rows) != 0 {
		t.Fatalf("resolved %q with no channel order", got.rows)
	}
}

// The groups in a row must alternate index, strength, index, strength.
func TestHexRunAlternates(t *testing.T) {
	var got []string
	hexRun("1C FF 35 D6", func(off int, idx bool) {
		kind := "val"
		if idx {
			kind = "idx"
		}
		got = append(got, kind+":"+"1C FF 35 D6"[off:off+2])
	})
	want := []string{"idx:1C", "val:FF", "idx:35", "val:D6"}
	if len(got) != len(want) {
		t.Fatalf("%d groups, want %d: %v", len(got), len(want), got)
	}
	for i := range want {
		if got[i] != want[i] {
			t.Fatalf("group %d is %s, want %s", i, got[i], want[i])
		}
	}
	// a short row gives just its one pair
	got = got[:0]
	hexRun("1C FF", func(off int, idx bool) { got = append(got, "x") })
	if len(got) != 2 {
		t.Fatalf("a short row gave %d groups, want 2", len(got))
	}
}

// End to end: a real taste line must reach the panel.
func TestPanelFromATasteLine(t *testing.T) {
	s := newState()
	s.read(strings.NewReader(strings.Join([]string{
		"R /r",
		"K D,DA1,DA2,DA3,DA4l,DA4m,DC1,DC2,DC3,DC4,DL1,DL2d,DL2v,DL3,DL4,DL5," +
			"DM1,DM2,DM3,DM4,DM5,DM6,DP1l,DP1m,V,VA1d,VA1v,VA2,VA3,VA4,VA5,VA6," +
			"VA7l,VA7m,VC1,VC2,VC3,VC3l,VC3m,VC4,VC5,VL1,VL2a,VL2p,VM1,VM2,VM3," +
			"VM4,VM5d,VM5v,VM6l,VM6m,VM6v,VM7d,VM7v",
		"1000 taste /r/etc/passwd VA3=100,VM7d=84,DC1=78,VM1=59,DA2=53,D=44,VA7l=39,DL5=33",
	}, "\n")))

	sm := s.smellOf("/r/etc/passwd")
	want := []string{"1C FF 35 D6", "06 C7 2C 96", "02 87 00 70", "20 63 0F 54"}
	for i := range want {
		if i >= len(sm.rows) || sm.rows[i] != want[i] {
			t.Fatalf("rows are %q, want %q", sm.rows, want)
		}
	}
	// a file she has not tasted has a name and nothing else
	rows := panelRows("unseen.txt", s.smellOf("/r/unseen.txt"))
	if len(rows) != 1 || rows[0] != "unseen.txt" {
		t.Fatalf("an untasted file shows %q", rows)
	}
	// and a tasted one leads with its name
	rows = panelRows("passwd", sm)
	if len(rows) != 5 || rows[0] != "passwd" {
		t.Fatalf("the panel is %q", rows)
	}
}

// ---- one readout at a time ----

func TestRevealOpensAndCloses(t *testing.T) {
	var rv reveal
	const secs, dt = 0.12, 1.0 / 60

	// nothing to show means nothing showing
	rv.step("", dt, secs)
	if _, _, ok := rv.showing(); ok {
		t.Fatal("a readout showed with nothing to show")
	}

	// a target arrives and opens over time, not at once
	rv.step("/a", dt, secs)
	_, open, ok := rv.showing()
	if !ok || open <= 0 || open >= 1 {
		t.Fatalf("one frame opened it to %v: that is a cut, not a reveal", open)
	}
	for i := 0; i < 100; i++ {
		rv.step("/a", dt, secs)
	}
	path, open, _ := rv.showing()
	if path != "/a" || open != 1 {
		t.Fatalf("settled on %q at %v, want /a at 1", path, open)
	}
}

// A change must close the old before opening the new, never cut between them.
func TestRevealSwapsInTwoMoves(t *testing.T) {
	var rv reveal
	const secs, dt = 0.12, 1.0 / 60
	for i := 0; i < 100; i++ {
		rv.step("/a", dt, secs)
	}

	// while it closes, it is still the old one
	sawOld := false
	for i := 0; i < 200; i++ {
		rv.step("/b", dt, secs)
		p, _, ok := rv.showing()
		if ok && p == "/a" {
			sawOld = true
		}
		if ok && p == "/b" {
			break
		}
	}
	if !sawOld {
		t.Fatal("the old readout vanished without closing")
	}
	// and it ends up fully open on the new one
	for i := 0; i < 100; i++ {
		rv.step("/b", dt, secs)
	}
	p, open, ok := rv.showing()
	if !ok || p != "/b" || open != 1 {
		t.Fatalf("ended on %q at %v, want /b at 1", p, open)
	}
}

// Her attention going away must close the readout rather than leave it up.
func TestRevealClosesWhenAttentionGoes(t *testing.T) {
	var rv reveal
	const secs, dt = 0.12, 1.0 / 60
	for i := 0; i < 100; i++ {
		rv.step("/a", dt, secs)
	}
	for i := 0; i < 200; i++ {
		rv.step("", dt, secs)
	}
	if _, _, ok := rv.showing(); ok {
		t.Fatal("the readout stayed up after she looked away")
	}
}

func TestRevealOfZeroSnaps(t *testing.T) {
	var rv reveal
	rv.step("/a", 1.0/60, 0)
	p, open, ok := rv.showing()
	if !ok || p != "/a" || open != 1 {
		t.Fatalf("a reveal of zero gave %q at %v", p, open)
	}
	rv.step("", 1.0/60, 0)
	if _, _, ok := rv.showing(); ok {
		t.Fatal("a reveal of zero did not close")
	}
}

// The name must sit in the same place whether or not the channels have
// arrived, or it jumps the moment she tastes the file.
func TestTitleDoesNotMove(t *testing.T) {
	// the row index of the name is what decides where it is drawn, and the
	// block reserves room for a full readout either way
	empty := panelRows("passwd", smelled{tasted: true})
	full := panelRows("passwd", smelled{tasted: true, rows: []string{
		"1C FF 35 D6", "06 C7 2C 96", "02 87 00 70", "20 63 0F 54"}})

	if empty[0] != full[0] {
		t.Fatalf("the name differs: %q against %q", empty[0], full[0])
	}
	if len(full) != 1+panelHexRows {
		t.Fatalf("a full readout is %d rows, the panel reserves %d",
			len(full), 1+panelHexRows)
	}
	// the reserve must match what flyshell can send: -top 8, two to a row
	if panelHexRows*hexPairs < 8 {
		t.Fatalf("room for %d channels, flyshell sends up to 8",
			panelHexRows*hexPairs)
	}
}

// Never tasted and tasted-but-silent are different facts and must stay so.
func TestSilentIsNotUnknown(t *testing.T) {
	s := newState()
	s.chanAt = map[string]int{"VA3": 28}

	unknown := s.smellOf("/never/seen")
	if unknown.tasted {
		t.Fatal("a file she has not tasted is marked tasted")
	}

	// flyshell says "-" for a file that smelled of nothing at all
	s.smells["/tiny"] = s.readSmell("-")
	silent := s.smellOf("/tiny")
	if !silent.tasted {
		t.Fatal("a file she tasted is not marked tasted")
	}
	if len(silent.rows) != 0 {
		t.Fatalf("a silent file has rows: %q", silent.rows)
	}
	if unknown.tasted == silent.tasted {
		t.Fatal("unknown and silent cannot be told apart")
	}
}
