package main

import (
	"os"
	"path/filepath"
	"testing"
)

func openUI() *ui {
	c := defaults()
	u := newUI(&c, "/tmp/does-not-matter.json")
	u.px = 13
	u.open = true
	return u
}

// clicking at the centre of row i
func (u *ui) clickRow(i int) bool {
	x, y, w, h := u.fieldRect(i)
	u.mx, u.my = float64(x+w/2), float64(y+h/2)
	return u.click()
}

func (u *ui) rowOf(name string) int {
	for i, it := range u.items {
		if it.name == name {
			return i
		}
	}
	panic("no row " + name)
}

// No two rows may share screen space, or a click would be ambiguous.
func TestRowsDoNotOverlap(t *testing.T) {
	u := openUI()
	type box struct{ x, y, w, h float32 }
	var boxes []box
	for i := range u.items {
		x, y, w, h := u.fieldRect(i)
		boxes = append(boxes, box{x, y, w, h})
	}
	sx, sy, sw, sh := u.saveRect()
	boxes = append(boxes, box{sx, sy, sw, sh})

	for i := range boxes {
		for j := i + 1; j < len(boxes); j++ {
			a, b := boxes[i], boxes[j]
			if a.x < b.x+b.w && b.x < a.x+a.w && a.y < b.y+b.h && b.y < a.y+a.h {
				t.Fatalf("rows %d and %d overlap: %+v %+v", i, j, a, b)
			}
		}
	}
	// and everything must sit inside the panel it is drawn on
	for i, b := range boxes {
		if b.x < u.originX() || b.y < u.originY() ||
			b.x+b.w > u.originX()+u.panelW() || b.y+b.h > u.originY()+u.panelH() {
			t.Fatalf("row %d escapes the panel: %+v", i, b)
		}
	}
}

func TestClosedPanelIgnoresClicks(t *testing.T) {
	u := openUI()
	u.open = false
	if u.clickRow(u.rowOf("speed")) {
		t.Fatal("a closed panel consumed a click")
	}
	if u.focus != -1 {
		t.Fatal("a closed panel took focus")
	}
}

func TestEditAFloat(t *testing.T) {
	u := openUI()
	row := u.rowOf("jitter")
	if !u.clickRow(row) {
		t.Fatal("clicking the field did not land")
	}
	if u.focus != row {
		t.Fatalf("focus is %d, want %d", u.focus, row)
	}
	if !u.editing() {
		t.Fatal("not editing after a click")
	}
	// what is already there is offered for editing
	if u.buf != "0.6" {
		t.Fatalf("buffer starts as %q, want 0.6", u.buf)
	}
	u.buf = ""
	for _, c := range "0.25" {
		u.typed(c)
	}
	u.commit()
	if u.cfg.Jitter != 0.25 {
		t.Fatalf("jitter is %v, want 0.25", u.cfg.Jitter)
	}
	if u.editing() {
		t.Fatal("still editing after commit")
	}
	if !u.dirty {
		t.Fatal("a layout setting changed without asking for a rebuild")
	}
}

func TestRefusesNonsense(t *testing.T) {
	u := openUI()
	before := u.cfg.Speed
	u.clickRow(u.rowOf("speed"))
	u.buf = ""
	for _, c := range "12..x" {
		u.typed(c) // x is not accepted at all
	}
	if u.buf != "12.." {
		t.Fatalf("buffer is %q, want 12.. (letters refused)", u.buf)
	}
	u.commit()
	if u.cfg.Speed != before {
		t.Fatalf("speed changed to %v on unparseable input", u.cfg.Speed)
	}
	if !u.bad || u.note == "" {
		t.Fatal("nothing was said about the bad value")
	}
	if u.focus < 0 {
		t.Fatal("focus was dropped on a bad value, losing what was typed")
	}
}

func TestCancelKeepsTheOldValue(t *testing.T) {
	u := openUI()
	before := u.cfg.Fov
	u.clickRow(u.rowOf("fov"))
	u.buf = "999"
	u.cancel()
	if u.cfg.Fov != before {
		t.Fatalf("fov changed to %v after cancelling", u.cfg.Fov)
	}
	if u.editing() {
		t.Fatal("still editing after cancel")
	}
}

func TestBoolsToggleOnClick(t *testing.T) {
	u := openUI()
	row := u.rowOf("navigation")
	if u.cfg.Nav {
		t.Fatal("navigation should start off")
	}
	u.clickRow(row)
	if !u.cfg.Nav {
		t.Fatal("clicking navigation did not switch it on")
	}
	if !u.navDirty {
		t.Fatal("switching navigation did not ask for the cursor to follow")
	}
	if u.editing() {
		t.Fatal("a bool took keyboard focus")
	}
	u.clickRow(row)
	if u.cfg.Nav {
		t.Fatal("clicking again did not switch it off")
	}

	// area is a layout setting as well as a bool
	u.dirty = false
	u.clickRow(u.rowOf("area"))
	if !u.dirty {
		t.Fatal("area changed without asking for a rebuild")
	}
}

func TestTabWalksTheFloats(t *testing.T) {
	u := openUI()
	u.clickRow(u.rowOf("speed"))
	u.next()
	if u.items[u.focus].name != "look" {
		t.Fatalf("tab went to %q, want look", u.items[u.focus].name)
	}
	// tabbing off the end lets go
	for i := 0; i < len(u.items)+2; i++ {
		u.next()
	}
	if u.editing() {
		t.Fatal("tab did not let go at the end")
	}
}

func TestSaveButtonWrites(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "config.json")
	c := defaults()
	u := newUI(&c, path)
	u.px, u.open = 13, true

	c.Jitter, c.Nav, c.Fov = 0.9, true, 72

	x, y, w, h := u.saveRect()
	u.mx, u.my = float64(x+w/2), float64(y+h/2)
	if !u.click() {
		t.Fatal("the save button did not take the click")
	}
	if u.bad {
		t.Fatalf("save complained: %s", u.note)
	}

	back, found, err := loadConfig(path)
	if err != nil || !found {
		t.Fatalf("reading it back: found=%v err=%v", found, err)
	}
	if back.Jitter != 0.9 || !back.Nav || back.Fov != 72 {
		t.Fatalf("round trip lost values: %+v", back)
	}
	if back != c {
		t.Fatalf("round trip differs:\n got %+v\nwant %+v", back, c)
	}
}

// On a retina screen the cursor arrives in points and the panel is in pixels.
func TestHitTestScalesWithDPI(t *testing.T) {
	const dpi = 2.0
	c := defaults()
	u := newUI(&c, "/tmp/x.json")
	u.px, u.open = float32(13*dpi), true

	row := u.rowOf("pad")
	x, y, w, h := u.fieldRect(row)
	// the window-point position a user would click, scaled as main.go does
	px, py := float64(x+w/2)/dpi, float64(y+h/2)/dpi
	u.mx, u.my = px*dpi, py*dpi
	if !u.click() || u.focus != row {
		t.Fatal("the scaled cursor missed the field")
	}
	// and the unscaled position must miss, which is the bug being guarded
	u.cancel()
	u.mx, u.my = px, py
	u.click()
	if u.focus == row {
		t.Fatal("an unscaled cursor hit the field, so the guard proves nothing")
	}
}

// ---- settings ----

func TestMissingConfigIsFine(t *testing.T) {
	c, found, err := loadConfig(filepath.Join(t.TempDir(), "nope.json"))
	if err != nil || found {
		t.Fatalf("found=%v err=%v", found, err)
	}
	if c != defaults() {
		t.Fatal("a missing file did not leave the defaults alone")
	}
}

func TestBrokenConfigComplains(t *testing.T) {
	path := filepath.Join(t.TempDir(), "config.json")
	os.WriteFile(path, []byte("{not json"), 0o644)
	if _, _, err := loadConfig(path); err == nil {
		t.Fatal("a malformed file was accepted")
	}
}

func TestPartialConfigKeepsDefaults(t *testing.T) {
	path := filepath.Join(t.TempDir(), "config.json")
	os.WriteFile(path, []byte(`{"jitter": 0.1}`), 0o644)
	c, found, err := loadConfig(path)
	if err != nil || !found {
		t.Fatalf("found=%v err=%v", found, err)
	}
	if c.Jitter != 0.1 {
		t.Fatalf("jitter is %v, want 0.1", c.Jitter)
	}
	if c.Speed != defaults().Speed || c.Fov != defaults().Fov {
		t.Fatal("keys absent from the file did not keep their defaults")
	}
}

// However short the window, every row and the save button must be on screen.
// A panel taller than the window cannot be saved from, which is how this
// started.
func TestPanelFitsAnyWindow(t *testing.T) {
	for _, h := range []float32{2000, 1080, 900, 800, 720, 600, 480} {
		for _, px := range []float32{9, 13, 26} { // 26 is 13 on a retina screen
			c := defaults()
			u := newUI(&c, "/tmp/x.json")
			u.px, u.h, u.open = px, h, true

			for i := 0; i <= len(u.items)+1; i++ {
				x, y := u.slot(i)
				if y+u.rowH() > h {
					t.Fatalf("h=%v px=%v: slot %d runs to %v, past the window",
						h, px, i, y+u.rowH())
				}
				if x < 0 || y < 0 {
					t.Fatalf("h=%v px=%v: slot %d is off the top left", h, px, i)
				}
			}
			// the button in particular
			sx, sy, _, sh := u.saveRect()
			if sy+sh > h || sx < 0 {
				t.Fatalf("h=%v px=%v: the save button is at %v, %v", h, px, sx, sy)
			}
			// and the panel that backs them covers them
			if u.panelH() > h {
				t.Fatalf("h=%v px=%v: the panel is %v tall", h, px, u.panelH())
			}
		}
	}
}

// Rows must still not overlap once they wrap into columns.
func TestColumnsDoNotOverlap(t *testing.T) {
	c := defaults()
	u := newUI(&c, "/tmp/x.json")
	u.px, u.h, u.open = 13, 400, true // short enough to force several columns
	if u.cols() < 2 {
		t.Fatalf("a %v window gave %d column", u.h, u.cols())
	}

	type box struct{ x, y, w, h float32 }
	var boxes []box
	for i := range u.items {
		x, y, w, h := u.fieldRect(i)
		boxes = append(boxes, box{x, y, w, h})
	}
	sx, sy, sw, sh := u.saveRect()
	boxes = append(boxes, box{sx, sy, sw, sh})
	for i := range boxes {
		for j := i + 1; j < len(boxes); j++ {
			a, b := boxes[i], boxes[j]
			if a.x < b.x+b.w && b.x < a.x+a.w && a.y < b.y+b.h && b.y < a.y+a.h {
				t.Fatalf("rows %d and %d overlap across columns: %+v %+v", i, j, a, b)
			}
		}
	}
}

// Clicking must still land on the right row once the rows are in columns.
func TestClickFindsRowsInLaterColumns(t *testing.T) {
	c := defaults()
	u := newUI(&c, "/tmp/x.json")
	u.px, u.h, u.open = 13, 400, true
	if u.cols() < 2 {
		t.Skip("one column")
	}
	// the last knob is certainly not in the first column
	last := len(u.items) - 1
	for i := range u.items {
		if u.items[i].kind != kFloat {
			continue
		}
		last = i
	}
	if x, _ := u.slot(last); x <= u.originX()+u.px {
		t.Skip("the last float is still in the first column")
	}
	if !u.clickRow(last) || u.focus != last {
		t.Fatalf("clicking row %d in a later column missed: focus is %d", last, u.focus)
	}
}
