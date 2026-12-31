// flyshell — a body for flybrain, living in a Unix system.
//
// So far it only has a nose:
//
//	flyshell -average /usr/share > average.txt   what does a typical file smell like?
//	flyshell -smell a.txt                        flybrain commands for the smell of a.txt
package main

import (
	"flag"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
)

const labelFile = "consolidated_cell_types.csv.gz"

// findBrain looks for the flybrain executable where flyworld does: in our own
// folder, then ../flybrain/flybrain, then $PATH. Symlinks are resolved, because
// flybrain's data files sit next to the real executable.
func findBrain() (string, error) {
	var try []string
	if exe, err := os.Executable(); err == nil {
		if exe, err = filepath.EvalSymlinks(exe); err == nil {
			d := filepath.Dir(exe)
			try = append(try, filepath.Join(d, "flybrain"), filepath.Join(d, "..", "flybrain", "flybrain"))
		}
	}
	if p, err := exec.LookPath("flybrain"); err == nil {
		try = append(try, p)
	}
	for _, p := range try {
		// a folder called flybrain doesn't count
		if st, err := os.Stat(p); err == nil && st.Mode().IsRegular() && st.Mode()&0o111 != 0 {
			return filepath.EvalSymlinks(p)
		}
	}
	return "", fmt.Errorf("no flybrain here, in ../flybrain or on $PATH (is it built?)")
}

func die(err error) {
	fmt.Fprintln(os.Stderr, "flyshell:", err)
	os.Exit(1)
}

func main() {
	smellOf := flag.String("smell", "", "print the smell of this file or directory as flybrain commands, and exit")
	avgOf := flag.String("average", "", "sample the files under this directory, print their average smell, and exit")
	avgFile := flag.String("avg", "average.txt", "average smell to compare against (made with -average)")
	limit := flag.Int("n", 5000, "most files to sample with -average")
	labels := flag.String("labels", "", "flybrain label file that lists the ORN types (default: "+labelFile+" next to flybrain)")
	nest := flag.String("nest", "", "live in this directory tree: smell it, walk it, lay eggs")
	lay := flag.Bool("lay", true, "write eggs (a ."+"eggs file per place); on by default, kept so older commands still parse")
	noLay := flag.Bool("nolay", false, "do not write eggs: announce them and leave the tree untouched")
	gestation := flag.Int("gestation", 200, "windows an egg waits for her memory before being written without it")
	eggShare := flag.Float64("egg-share", 0.25, "fraction of what she has learned that goes into one egg")
	eggSegments := flag.Int("egg-segments", 3, "contiguous runs that fraction is taken in")
	windows := flag.Int("windows", 400, "brain windows to live for (50 ms each)")
	eggsMax := flag.Int("eggs", 0, "stop after this many eggs (0 = until -windows runs out)")
	mem := flag.String("memory", "", "passed to flybrain: what she learned survives between runs")
	brainArgs := flag.String("brain-args", "-kill ALLN -kill APL&right", "extra flybrain flags (see the readme on these two lesions)")
	turnGain := flag.Float64("turn-gain", 0.06, "ring steps per DNa02 spike of difference")
	hatchMode := flag.Bool("hatch", false, "merge the egg files named after the flags into a memory on stdout, newest egg winning")
	eggFrom := flag.String("egg-from", "", "mint one egg from this memory file, to stdout")
	eggAge := flag.Float64("egg-age", 0, "age in seconds to stamp on a minted egg")
	eggSeed := flag.Int64("egg-seed", 1, "which fragment a minted egg gets")
	tick := flag.Bool("tick", false, "also print the machine-readable tick stream, for flyeye")
	listenAt := flag.String("listen", "", "also publish the tick stream on this Unix socket, so renderers can come and go (implies -tick)")
	logTicks := flag.Bool("log", false, "print every window to stderr: place, what she faces, the rise")
	turnSign := flag.Float64("turn-sign", 1, "flip to -1 if she spins on the spot")
	straight := flag.Int("straight", 4, "windows held on one heading before she walks into it")
	sight := flag.Int("sight", 16, "entries she can take in at once; a bigger place is perceived as a window around where she came in (0 = all of it)")
	bored := flag.Int("bored", 120, "windows in one place before she goes back up")
	pheroHz := flag.Float64("phero-hz", 120, "how strongly a nest smells of fly (ORN_DA1), at full strength")
	pheroFull := flag.Int("phero-full", 5, "eggs in a place before its smell stops growing")
	levels := flag.Int("levels", 3, "rate steps a smell is rounded to; fewer means fewer commands and a fresher smell")
	sideScale := flag.Float64("side-gain", 0.5, "how strongly what lies beside her smells, against the place itself")
	nestSel := flag.String("nest-group", "MBON05", "neurons whose firing fills the egg decision")
	leaveSel := flag.String("leave-group", "MBON20", "neurons whose firing empties it")
	nestGain := flag.Float64("nest-gain", 0.15, "rise per MBON33 spike (this place will do)")
	leaveGain := flag.Float64("leave-gain", 0.15, "fall per MBON20 spike (move on)")
	leak := flag.Float64("leak", 0.05, "fall per window regardless, so a dull place never fills")
	side := flag.String("side", "", "left or right: one antenna only")
	top := flag.Int("top", 8, "channels per smell")
	hz := flag.Float64("hz", 100, "rate of the strongest channel")
	flag.Parse()

	if *hatchMode {
		eggs, err := readEggs(flag.Args())
		if err != nil {
			die(err)
		}
		syn, mothers := hatch(eggs, os.Stdout)
		fmt.Fprintf(os.Stderr, "# hatched %d eggs from %d mother(s): %d synapses\n", len(eggs), mothers, syn)
		return
	}
	if *eggFrom != "" {
		if err := mintEgg(*eggFrom, *eggAge, *eggShare, *eggSegments, *eggSeed, os.Stdout); err != nil {
			die(err)
		}
		return
	}

	n := 0
	for _, s := range []string{*smellOf, *avgOf, *nest} {
		if s != "" {
			n++
		}
	}
	if n != 1 {
		fmt.Fprintln(os.Stderr, "flyshell: give one of -smell <path>, -average <dir>, -nest <dir>")
		flag.Usage()
		os.Exit(2)
	}
	suffix := ""
	switch *side {
	case "":
	case "left", "right":
		suffix = "&" + *side
	default:
		die(fmt.Errorf("-side must be left or right"))
	}
	brain, err := findBrain()
	if err != nil && (*labels == "" || *nest != "") {
		die(err)
	}
	if *labels == "" {
		*labels = filepath.Join(filepath.Dir(brain), labelFile)
	}
	types, err := ornTypes(*labels)
	if err != nil {
		die(err)
	}

	if *avgOf != "" {
		a, n, err := learnAverage(*avgOf, len(types), *limit)
		if err != nil {
			die(err)
		}
		a.write(os.Stdout, types)
		fmt.Fprintf(os.Stderr, "# averaged %d files over %d channels\n", n, len(types))
		return
	}

	a, err := readAverage(*avgFile, types)
	if os.IsNotExist(err) {
		fmt.Fprintf(os.Stderr, "# no %s, comparing against a flat smell (make one with -average)\n", *avgFile)
		a = flat(len(types))
	} else if err != nil {
		die(err)
	}
	if *nest != "" {
		root, err := filepath.Abs(*nest)
		if err != nil {
			die(err)
		}
		if root, err = filepath.EvalSymlinks(root); err != nil { // compared against on every step
			die(err)
		}
		if st, err := os.Stat(root); err != nil || !st.IsDir() {
			die(fmt.Errorf("%s is not a directory to live in", *nest))
		}
		f, err := launch(brain, nestCfg{
			root: root, mem: *mem, lay: *lay && !*noLay, eggs: *eggsMax, windows: *windows,
			hz: *hz, top: *top, turnGain: *turnGain, turnSign: *turnSign,
			straight: *straight, bored: *bored, sight: *sight, levels: *levels, gestation: *gestation, eggShare: *eggShare, eggSegments: *eggSegments, nestGain: *nestGain,
			leaveGain: *leaveGain, leak: *leak, log: *logTicks, tick: *tick || *listenAt != "",
			nestSel: *nestSel, leaveSel: *leaveSel, sideScale: *sideScale, pheroHz: *pheroHz, pheroFull: *pheroFull, brainArgs: strings.Fields(*brainArgs),
		})
		if err != nil {
			die(err)
		}
		if *listenAt != "" {
			if f.hub, err = listen(*listenAt); err != nil {
				die(err)
			}
			defer os.Remove(*listenAt)
			fmt.Fprintf(os.Stderr, "# watching on %s\n", *listenAt)
		}
		f.types, f.avg = types, a
		err = f.live()
		f.stop()
		if err != nil {
			die(err)
		}
		return
	}

	b, err := sniff(*smellOf)
	if err != nil {
		die(err)
	}
	// first clear the previous smell, then set the new one
	fmt.Printf("stim \\bORN_%s 0\n", suffix)
	for _, o := range smell(b, types, a, *top, *hz) {
		fmt.Printf("stim \\b%s\\b%s %.0f\n", o.channel, suffix, o.hz)
	}
}
