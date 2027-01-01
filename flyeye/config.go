// Settings, and the file they live in.
//
// Order of authority: the defaults below, then config.json if it is there,
// then any flag actually given on the command line. So the file is what you
// tuned last, and a flag is a deliberate override of it for one run.
package main

import (
	"encoding/json"
	"flag"
	"fmt"
	"os"
)

type config struct {
	Nav        bool    `json:"nav"`
	Speed      float64 `json:"speed"`
	Look       float64 `json:"look"`
	Fov        float64 `json:"fov"`
	Text       float64 `json:"text"`
	MinRadius  float64 `json:"min_radius"`
	PerElem    float64 `json:"per_elem"`
	Pad        float64 `json:"pad"`
	Jitter     float64 `json:"jitter"`
	Area       bool    `json:"area"`
	Lift       float64 `json:"lift"`
	Tri        float64 `json:"tri"`
	FileText   float64 `json:"file_text"`
	Step       float64 `json:"step"`
	Pilot      bool    `json:"pilot"`
	Glide      float64 `json:"glide"`
	Travel     float64 `json:"travel"`
	Egg        float64 `json:"egg"`
	Third      bool    `json:"third"`
	Body       float64 `json:"body"`
	CamBack    float64 `json:"cam_back"`
	CamOver    float64 `json:"cam_over"`
	CamLead    float64 `json:"cam_lead"`
	Drift      float64 `json:"drift"`
	DriftRate  float64 `json:"drift_speed"`
	OrbitSlow  float64 `json:"orbit_slow"`
	OrbitFast  float64 `json:"orbit_fast"`
	LineWidth  float64 `json:"line_width"`
	Glow       float64 `json:"glow"`
	Blur       float64 `json:"blur"`
	Rounds     float64 `json:"rounds"`
	Gap        float64 `json:"gap"`
	Tree       float64 `json:"tree"`
	Log        float64 `json:"log"`
	Bg         float64 `json:"bg"`
	BgSpread   float64 `json:"bg_spread"`
	Horizon    float64 `json:"horizon"`
	Haze       float64 `json:"haze"`
	Trees      float64 `json:"trees"`
	TreeCount  float64 `json:"tree_count"`
	TreeClumps float64 `json:"tree_clumps"`
	TreeSpread float64 `json:"tree_spread"`
	TreeWide   float64 `json:"tree_wide"`
	TreeSeed   float64 `json:"tree_seed"`
	Fog        float64 `json:"fog"`
	Hex        float64 `json:"hex"`
	Reveal     float64 `json:"reveal"`
	Shade      float64 `json:"shade"`
}

func defaults() config {
	return config{
		Nav:       false, // nothing moves until it is asked for
		Speed:     40,
		Look:      0.0022,
		Fov:       60,
		Text:      2.2,
		MinRadius: 2,
		PerElem:   1,
		Pad:       0.35,
		Jitter:    0.6,
		Area:      false,
		Lift:      1.2,
		Tri:       1.1,
		FileText:  1.1,
		Step:      4,    // must exceed lift + gap, or a line down has no room
		Pilot:     true, // she flies it; navigation takes the controls back
		Glide:     0.5,  // seconds to turn from one entry of a ring to another
		Travel:    1.0,  // seconds to travel from one folder to another
		Egg:       0.35, // radius of one egg
		Third:     true, // watch her from behind rather than through her eyes
		Body:      0.9,  // base to tip
		CamBack:   3.2,  // how far behind her the camera sits
		CamOver:   1.1,  // and how far above
		CamLead:   0.8,  // how far ahead of her it looks, which drops her in frame
		Drift:     0.45, // how far the camera wanders from where it sits
		DriftRate: 0.09, // and how fast, in field units a second
		OrbitSlow: 0.02, // slowest orbit, in turns a second
		OrbitFast: 0.06, // fastest orbit, in turns a second
		LineWidth: 2.5,  // pixels across, for the circles and the lines down
		Glow:      0.75, // how much of the blurred frame is laid underneath
		Blur:      2.0,  // texels per tap, in the half size glow buffer
		Rounds:    2,    // how many times the two blur passes are run
		// where the line down stops, above the middle of the ".." below it.
		// It has to clear the triangle and the name above that, which at the
		// sizes here comes to tri/2 + file text * 1.2, or about 1.9: this
		// leaves a little air over that.
		Gap:        2.2,
		Tree:       12,   // type size of the tree down the left; 0 hides it
		Log:        12,   // type size of her log down the right; 0 hides it
		Bg:         1,    // how much of the ground gradient is laid down; 0 is flat black
		BgSpread:   1.4,  // how quickly it falls off toward the corners
		Horizon:    0.35, // how bright the haze at eye level is; 0 is none
		Haze:       0.12, // how tall the band is, as a slope of the view ray
		Trees:      0.8,  // how strongly the distant verticals show; 0 is none
		TreeClumps: 45,   // knots of verticals round the turn
		TreeCount:  4,    // verticals in each knot
		TreeSpread: 2.5,  // how wide a knot is, in degrees
		TreeWide:   0.05, // half width of one vertical, in degrees: about a pixel
		TreeSeed:   7,    // change it and a different skyline stands there
		// the distance at which things are half hidden, in world units; 0
		// leaves the far end of the tree as bright as the near
		Fog:    200,
		Hex:    1.1,  // world height of a line in the readout beside a file
		Reveal: 0.12, // seconds for a readout to open, and to close again
		Shade:  0.7,  // how opaque the readout's backing is; 0 leaves it bare
	}
}

// loadConfig reads path over the defaults. A missing file is not a problem;
// a malformed one is, and says so rather than being quietly ignored.
func loadConfig(path string) (config, bool, error) {
	c := defaults()
	b, err := os.ReadFile(path)
	if os.IsNotExist(err) {
		return c, false, nil
	}
	if err != nil {
		return c, false, err
	}
	if err := json.Unmarshal(b, &c); err != nil {
		return defaults(), false, fmt.Errorf("%s: %w", path, err)
	}
	return c, true, nil
}

func (c config) save(path string) error {
	b, err := json.MarshalIndent(c, "", "\t")
	if err != nil {
		return err
	}
	return os.WriteFile(path, append(b, '\n'), 0o644)
}

// fromFlags applies only the flags the user actually typed, so an untouched
// flag never overwrites what the file says.
func (c *config) fromFlags(set map[string]any) {
	flag.Visit(func(f *flag.Flag) {
		p, ok := set[f.Name]
		if !ok {
			return
		}
		switch v := p.(type) {
		case *float64:
			switch f.Name {
			case "speed":
				c.Speed = *v
			case "look":
				c.Look = *v
			case "fov":
				c.Fov = *v
			case "text":
				c.Text = *v
			case "min-radius":
				c.MinRadius = *v
			case "per-elem":
				c.PerElem = *v
			case "pad":
				c.Pad = *v
			case "jitter":
				c.Jitter = *v
			case "lift":
				c.Lift = *v
			case "tri":
				c.Tri = *v
			case "file-text":
				c.FileText = *v
			case "step":
				c.Step = *v
			case "glide":
				c.Glide = *v
			case "travel":
				c.Travel = *v
			case "egg":
				c.Egg = *v
			case "body":
				c.Body = *v
			case "cam_back":
				c.CamBack = *v
			case "cam_over":
				c.CamOver = *v
			case "cam_lead":
				c.CamLead = *v
			case "drift":
				c.Drift = *v
			case "drift_speed":
				c.DriftRate = *v
			case "orbit_slow":
				c.OrbitSlow = *v
			case "orbit_fast":
				c.OrbitFast = *v
			case "line-width":
				c.LineWidth = *v
			case "glow":
				c.Glow = *v
			case "blur":
				c.Blur = *v
			case "rounds":
				c.Rounds = *v
			case "gap":
				c.Gap = *v
			case "tree":
				c.Tree = *v
			case "log":
				c.Log = *v
			case "bg":
				c.Bg = *v
			case "bg-spread":
				c.BgSpread = *v
			case "horizon":
				c.Horizon = *v
			case "haze":
				c.Haze = *v
			case "trees":
				c.Trees = *v
			case "tree-count":
				c.TreeCount = *v
			case "tree-clumps":
				c.TreeClumps = *v
			case "tree-spread":
				c.TreeSpread = *v
			case "tree-wide":
				c.TreeWide = *v
			case "tree-seed":
				c.TreeSeed = *v
			case "fog":
				c.Fog = *v
			case "hex":
				c.Hex = *v
			case "reveal":
				c.Reveal = *v
			case "shade":
				c.Shade = *v
			}
		case *bool:
			switch f.Name {
			case "area":
				c.Area = *v
			case "pilot":
				c.Pilot = *v
			case "nav":
				c.Nav = *v
			case "third":
				c.Third = *v
			}
		}
	})
}
