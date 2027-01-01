// The readout beside a file.
//
// Everything she knows about a file is the handful of odour channels it set
// off, so that is what stands next to it: the name, then the channels as
// index and strength pairs, two to a row. Indices in one colour, strengths in
// the other, since a flush carries one colour and the two want telling apart.
//
// A file she has not tasted shows its name and nothing else. The panel is a
// record of where she has actually been, not a reading of the filesystem.
package main

// panelCols is the width of the column, in characters. A hex row is exactly
// this wide, and the name is clipped to match, so every panel is one tidy
// column that fits between neighbouring marks on a ring.
const panelCols = 11

// clip shortens a name to the column, keeping the end, since the extension
// and what comes before it say more than the beginning of a long name.
//
// The marker is a plain tilde. The atlas holds printable ASCII and nothing
// else, so an ellipsis would be three bytes of which only the first would be
// drawn, as whatever glyph that byte happens to land on.
func clip(s string, cols int) string {
	if len(s) <= cols {
		return s
	}
	if cols <= 1 {
		return s[:cols]
	}
	return "~" + s[len(s)-cols+1:]
}

// panelHexRows is how many rows of channels a full readout has: flyshell
// sends at most -top of them, eight by default, two to a row. The panel keeps
// room for all of them whether or not they have arrived, so the name does not
// move when they do.
const panelHexRows = 4

// panelRows is what the panel shows for a file: its name, then its channels.
func panelRows(name string, sm smelled) []string {
	rows := make([]string, 0, 1+len(sm.rows))
	rows = append(rows, clip(name, panelCols))
	return append(rows, sm.rows...)
}

// hexRun walks the two-character groups of a hex row, calling f with each
// group's offset in characters and whether it holds a channel index. The
// groups alternate: index, strength, index, strength.
func hexRun(row string, f func(at int, idx bool)) {
	for i, g := 0, 0; i+2 <= len(row); i, g = i+3, g+1 {
		f(i, g%2 == 0)
	}
}

// reveal holds the one readout that is showing, and brings it in and out.
//
// Only the file she is attending to gets a panel. Showing every file at once
// overlaps on most rings and costs more than everything else in the picture
// put together; and she only ever knows one file at a time anyway.
//
// A change is two moves, not one: the old panel closes, then the new one
// opens. Cutting straight from one to the other loses the beat, and with her
// attention moving every few hundred milliseconds the beat is most of what
// you see.
type reveal struct {
	at   string  // the panel that is showing
	want string  // the panel that should be
	t    float32 // 0 closed, 1 open
}

// step advances the reveal. secs is how long a full open or close takes.
func (rv *reveal) step(want string, dt, secs float32) {
	rv.want = want
	if secs <= 0 { // no time to take: be there
		rv.at = want
		rv.t = 1
		if want == "" {
			rv.t = 0
		}
		return
	}

	if rv.at != rv.want {
		if rv.t > 0 {
			rv.t -= dt / secs
			if rv.t > 0 {
				return // still closing what was there
			}
		}
		// closed, so take the new one and open it in this same frame: coming
		// from nothing must not cost a frame of doing nothing
		rv.t, rv.at = 0, rv.want
	}
	if rv.at == "" {
		rv.t = 0
		return
	}
	if rv.t < 1 {
		rv.t += dt / secs
		if rv.t > 1 {
			rv.t = 1
		}
	}
}

// showing is the panel to draw and how far open it is, or false for none.
func (rv *reveal) showing() (string, float32, bool) {
	if rv.at == "" || rv.t <= 0 {
		return "", 0, false
	}
	return rv.at, ease(rv.t), true
}
