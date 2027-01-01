# flyshell

A body for [flybrain](https://github.com/naus3a/flybrain) whose world is a Unix system. Go standard library only.

So far it only has a nose: it turns files into smells, as flybrain commands.

## Try it

flybrain is looked up in flyshell's own folder, then in `../flybrain/flybrain`, then on `$PATH`, like flyworld does. The FlyWire files sit next to flybrain as usual.

    go build
    ./flyshell -average /usr > average.txt     # what does a typical file here smell like?
    ./flyshell -smell some.txt                 # its smell, as `stim` lines
    ./kctest.sh a.txt a-edited.txt other.bin  # do similar files feel similar to the fly?
    ./cond.sh bad.txt ok.txt                  # can it learn to dislike one of them?
    ./mksandbox.sh                             # a small tree to develop against
    ./flyshell -nest ./_sandbox -log          # let her live there and lay eggs
    go build -o flyeye ./flyeye                # the display
    ./flyshell -nest ./sandbox -tick | ./flyeye

`-average` and `-smell` only read, at most 64K per file. Fifos, devices and sockets are refused.

## How a file gets a smell

    first 64K -> hash every 4 bytes into one bin per ORN type
              -> how far is each bin above the average file?
              -> strongest 8 -> Hz (the strongest gets 100)

- A directory smells of its entry names.
- `ORN_DA1` is left out: it is a real fly pheromone, kept for droppings.
- The first line of output clears the previous smell.
- `average.txt` belongs to one system. Rebuild it when you move, and expect learned smells to change with it.

## Two lesions, and why

In a full connectome model any smell ignites the antennal lobe: its excitatory local neurons (`ALLN`) feed each other in a loop, about half of all Kenyon cells fire whatever the smell, and it keeps going after the smell stops. Every file then feels the same and nothing can be learned from it. `-kill ALLN` cuts the loop.

That leaves the Kenyon cells too quiet to drive the MBONs at all. Removing the mushroom body's global brake brings them back. Killing **one** `APL` rather than both is the default, since one hemisphere keeps its gain control: at 300 Hz that gives 4,697 Kenyon cell spikes against 8,445 with both gone, and MBONs still fire. Smells stay distinct, but less so than with the brake intact: two unrelated files scored 0.11-0.39 instead of 0.08.

Both are lesions, not biology, and they throw away the gain control real flies use to tell strong smells from weak ones. `kctest.sh` and `cond.sh` use both by default; run them with `BRAIN_ARGS=` to see the intact brain.

Check your own data. This should print 0:

    printf 'stim ORN_DM1 50\nwait 300\nstim . 0\nwait 500\nreset\nwait 500\ncount KC\n' |
      ../flybrain/flybrain -script - -q -top 0

## Gain

A file's smell lands on whichever odor channels stand out, and those are often small glomeruli of 20-40 neurons. At `-hz 100` that is too little to reach the MBONs, so the tests default to `HZ=300`. Below about 200 the MBONs stay quiet.

## Nesting

`-nest <dir>` starts flybrain as a child process and gives her a place to live. She stands in a directory, the entries around her are her ring, and what lies to either side of her heading reaches the matching antenna. `DNa02` steers, so which way she turns is the connectome's doing. Nothing is followed outside the tree: symlinks are left alone and `..` stops at the root.

Egg-laying is the trace she leaves. A real gravid fly searches a site for seconds to minutes while a signal in her oviposition descending neurons drifts up and down with how good the place is, and lays when it crosses a threshold (Vijayan et al. 2023, Nature). Nothing a file can smell of reaches those neurons in this connectome — 54 odor channels, taste, touch, sound and temperature all leave `oviDNa` and `oviDNb` silent — so the rise is ours:

    rise += (nest-gain x MBON05 - leave-gain x MBON20 - leak) x 0.05
    rise >= 1  ->  lay an egg, then dip to -0.2 while the next is readied

`MBON05` and `MBON20` are mushroom body outputs, not egg neurons, and the wiring does not say they mean this. They were picked because they carry enough spikes to decide with. They are also the neurons punishment depresses — but see below: that depression does not reach their firing, so the rise is about where she is and not about what she has learned. Re-point them with `-nest-group` and `-leave-group`.

She writes eggs by default; `-nolay` announces them and leaves the tree
untouched. Either way the decision is emitted as `lay`, and only an egg that
reached the disk is emitted as `egg`. Events go to stdout, one per line:

    2150 lay /tmp/world/logs 1
    7700 lay /tmp/world/src/deep 3

A tasted file says what it smelled of, in the same notation the tick stream
uses for the ambient smell and an egg label uses for its place:

    1000 taste /tmp/world/etc/passwd VA3=100,VM7d=84,DC1=78,VM1=59,DA2=53,D=44,VA7l=39,DL5=33

Short channel names as the `K` line lists them, strongest first, the strongest
always 100, and a bare `-` when a file smelled of nothing at all. At most
`-top` of them.

`-log` adds a line per window on stderr with the rise, which is the thing worth watching.

## What is in an egg

An egg is a specimen label and a fragment of what she had learned by the time she laid it. It is appended to a `.eggs` file in the place she laid it, since a clutch belongs to a nest.

```
;; flyshell egg
;; laid 2026-12-28T19:03:35Z at /var/log/nginx
;; mother 61a142c8  egg 1  age 2s
;; smell DP1l=100 VM6v=60 DC3=58 VM5d=52 VC1=52 DC2=51 VM1=47 VL2a=44
;; carries 141 of 572 synapses in 3 segments
H4sIAAAAAAAC/4RYza6cSarc+1msFhABBE/TutKdRa/c8vj9NSpb486sKaqW51TEB8Ffkvn3
```

The payload opens with ordinary tools, which is the point of an artefact meant to travel:

    sed -n '/^[^;]/p' .eggs | base64 -d | gunzip

**The mother line drifts.** It is a hash of her whole memory at the moment of laying, so siblings from one clutch share it and an egg can be told from one she laid an hour later. She has no genome to be known by — every fly starts from the same connectome and naive — so her identity is her experience and nothing else.

**An egg carries a recombined fragment, not a copy.** `-egg-share` of her changed synapses go in, taken in `-egg-segments` contiguous runs rather than scattered. The memory file is grouped by presynaptic cell and the grouping is stable, so a run is one Kenyon cell's synapses and the ones next to it: an actual piece of a memory. A scattered sample would be noise. No single egg is enough to be her; a clutch of them is.

Since she starts naive, an early egg is nearly empty and a later one carries a life. Two eggs from one run:

    141 of 572 synapses
    273 of 1096 synapses

At 2 to 4 KB each, that is small enough to hand out.

**Nothing she read goes in.** The smell is a hash and cannot be turned back into a file, which is what makes an egg safe to let travel; raw bytes from a real system would not be.

**Smells have to reach her.** flybrain takes one command per 50 ms window. A smell of eight channels across two antennae is up to 36 commands, which would arrive over the next 36 windows: she would spend her life smelling the place she had left. One `stim` accepts alternated selectors, so channels are rounded to `-levels` rates and everything sharing a rate goes in one command — two clears and a handful of lines, whatever the smell. Before this, `MBON05` fired 0.10 spikes a window in nest mode; after it, 4.67, and the nest signal finally exceeds the leave signal. Fewer levels means fewer commands and a fresher smell.

**Laying does not stop her.** flybrain has no command that reports its memory, so it has to write it to a file, and it takes a second or more — longer behind a queue of stimuli. So the egg is laid now and written when her memory arrives, a few windows later, which is what the second event line reports:

    6250 lay /var/log/nginx 1 here 3 total
    6250 egg /var/log/nginx 276 of 1115 synapses, mother 535526d7

An egg whose memory never arrives within `-gestation` windows is written anyway, with none in it, and reported as `amnesia`.

## What hatching does

The brain is deterministic: two identical runs give identical event streams, byte for byte. So a fly carrying a memory can be run beside a naive one in the same tree, and any difference between them is the memory and nothing else.

It is. Same tree, same fly, 190 windows, `-leak 0`:

```
carrying   synapses   eggs laid at            where
naive             -   3100 5200 7300 9400     src  etc  src  etc
1 egg           110   3000 5050 7250 9150     .    etc  src  .
3 eggs          315   3100 5150 7350 9300     src  etc  src  etc
12 eggs         485   3200 5250 7400 9400     src  etc  src  etc
her mother      506   3100 5100 7350 9350     src  etc  src  etc
```

Every fly carrying anything diverges from the naive one. The effect is a shift of 50 to 250 ms in when she commits — one to three percent of her life — reached by the rise accumulating a bias no probe could resolve.

**A fragment is not a diluted memory. It is a different one.** The fly carrying a single egg nested in different places; the ones carrying three, twelve, or her mother's whole memory kept the naive pattern and only shifted its timing. A partial inheritance is an incoherent one — some synapses of a memory depressed and not the rest — and it deviates more than a complete inheritance does. The damaged inheritance is the one you can see.

One run per clutch, and the brain is chaotic enough that the direction of a single shift means little. What is solid is that the memory changes what she does, and that one egg did not behave like a quarter of a mother.

## Clearing a nest

    ./clean.sh /var/log        what is there
    ./clean.sh -f /var/log     remove it

Only files named exactly `.eggs` are touched, only under the root you name, and it refuses `/` and your home directory.

## The nest smells of fly

`ORN_DA1` detects a real fly pheromone (cVA) and is kept out of every file smell, so a nest is the one thing in this world that smells of fly. A place's eggs put it on both antennae while she stands there, and on one antenna when the nest is next door. It saturates at `-phero-full` eggs, or she would never leave her first clutch.

**The wiring will not let it attract her.** `stim ORN_DA1 300` drives `MBON20` (33 spikes) and `MBON30` (16) and leaves `MBON05` at zero, so with the default readouts her own nest feeds the *leave* signal: it pushes her on rather than drawing her back. That is not wrong — real cVA repels at high concentration and attracts at low — but the attracting half is not reachable from these two neurons.

Measured, the effect is small either way: over 320 windows, `-phero-hz 0` gave 7 eggs across 4 places and `-phero-hz 300` gave 8 across 5. Slightly more spread, nothing you could call behaviour. Getting a real pull back to a good place means finding neurons `ORN_DA1` excites that also reach the body, and pointing `-nest-group` at those.

A tour of a small tree: 18 walks, 18 returns, 27 files tasted, 5 eggs in 5 different places, each carrying that place's smell. An empty directory has no entry names, so it smells of nothing and its egg is bare.

## Her world is a real one

`./mksandbox.sh` builds a small tree to develop against: around 27 directories and 90 files cut to 64K each, under 2 MB, copied from whatever your system has. It is shaped to exercise her rather than to be a world — rings of three to nine so the pattern columns stay readable, varied filenames because a directory smells of its entry names, near-identical twins so a revisit rhymes, already-compressed files that taste of nothing, a `locked/` she cannot read, an `empty/`, four levels of depth, and a symlink to `/etc` she must ignore. It is called `_sandbox` because the Go tooling skips directories starting with an underscore, and otherwise `go mod tidy` walks into `locked/` and stops. It works on macOS and Linux: each kind of material has several candidate sources and it takes the first that exists.

For the piece itself, point `-nest` at a real tree. A directory of copied sample files is a terrarium: the piece is a fly in a working system, so give her logs that are being written, documentation, an archive, a library.

**She stays in the tree, and it is checked rather than assumed.** The root is resolved at startup, and every step resolves its destination and tests it against that root, so no symlink and no path containing `..` can name somewhere outside. `..` is not in her ring at the root, and symlinks never enter her ring anywhere — she cannot name a path at all, only pick from what is around her. A step that would leave prints `edge` and does not happen. The one case the check cannot see is a mount inside the tree whose contents live elsewhere: the path is genuinely under the root, only the bytes are not. There is deliberately no filesystem-boundary check, so a network mount inside her tree is hers to walk.

During development that is the whole fence: choose a root, run her as yourself, and she will not get out of it.

For an exhibition, give her **her own unprivileged user** instead, with no group memberships, and let the system's own permissions be her world. Then nothing about her limits is drawn by us: `EACCES` is the real machine saying no rather than a simulated wall, and she nests only where she is actually allowed to write, which is what `barren` reports. Eggs are the one irreversible thing she does, so bear in mind that a `.eggs` file appears in `git status`, propagates in a synced folder and is public under a web root.

**Sight.** Every ring entry costs her a turn step, so a directory of a thousand files would take her the better part of a day to look around once. `-sight` caps what she can take in: a larger place is perceived as a window of entries around where she came in, and she leaves it when `-bored` runs out rather than searching it exhaustively. A fly in a large space perceives its surroundings, not the space. `wake` and the events report both numbers when her sight cut a place down:

    0 wake /usr/bin 16 of 908 around

`-sight 0` gives her all of it.

## Letting things watch her

    flyshell -nest /srv/world -listen /tmp/fly.sock

The tick stream still goes to stdout, so `| tee`, `| grep` and a pipe into
anything keep working. `-listen` also publishes it on a Unix socket, which buys
three things a pipe cannot:

- **A renderer can come and go.** Closing flyeye forty times an hour costs her
  nothing. Down a pipe, her stdout closes and she dies with it, taking a warm
  brain and an unsaved memory with her.
- **A client arriving late is told where she is.** It gets the root, the
  channel order and her current place with its ring before anything else, so it
  draws her immediately instead of waiting for her to move.
- **Several things can watch at once** — a renderer, a plotter, a synth.

A client that stops reading is dropped rather than waited for: nothing watching
her is allowed to stall her. `-listen` implies `-tick`.

## Watching her: flyeye

`-tick` adds a machine-readable stream to stdout, and `flyeye` draws it. Two displays, with different jobs: a tracker pattern for the present, a minimap for everything she has done.

```
┌─ /srv/world ──────────────────────── 0:00:30 · 4s fly · 0.12x ─┐
│●○○○○○○·························································│
└────────────────────────────────────────────────────────────────┘
 L ░···▒··█··········░·······▒▒····▒·▒▒░·▒····▒···░░·▒··░·
 R ░···▒··█··········░·······▒▒····▒·▒▒░·▒····▒···░░·▒··░·
── src/deep ───────────────────────────────────────────── pat 0b ──
    transport. ..          rise  smell  brain turn
000 █          ·           █▄░░ DC2    ▰▱▱ ◂1   walk
001 █          ·           █▄░░ DC2    ▰▱▱ ◂2
002 █          ·           █▅░░ DC2    ▰▰▱ ◂2
003 █          ·           █▆░░ DC2    ▰▰▰ ◂2
004 ·          █           ██░░ DC2    ▰▰▰ ◂2   taste transport.go
 ♦ egg 1 in /srv/world/src/deep
```

One row per 50 ms brain window, numbered within its own pattern so two visits to the same place can be compared at a glance. The columns are whatever lies around her, so they hold still while she is in a place and are replaced when she walks, the way a tracker starts a new pattern — her path lives in the headers instead of in columns that shift under you. `█` is what she faces, `●` a place with eggs, and the marker sliding sideways is `DNa02` steering her.

The two strips under the map are her antennae: one cell per odor channel in a fixed order, shaded by rate, left above right. A smell is eight channels at once, so this is the chord that the single `smell` column hides, and because the order never changes the same place lights the same cells — a revisit rhymes with its own earlier rows. The order comes from flyshell as a `K` line at startup. The sides look alike most of the time: the place she stands in reaches both antennae at full strength and only her neighbours differ, which is also why a ring of two entries gives two identical strips.

The readouts are the decision: `rise` is the egg signal filling, `smell` the loudest odor channel (which is why the channel names read like tracker notes — they are four characters and there are 54 of them), `brain` the whole mushroom body's Kenyon cell chatter, `turn` the left-minus-right difference that moves the marker. Row numbers are hex, and every sixteenth brightens: one second of her time is twenty rows.

The minimap is the tree laid out depth first at one character per directory, so a subtree is a run of neighbouring cells and a clutch is a patch rather than scattered dots. `·` unknown, `:` passed by, `○` stood in, `●` eggs, `◉` several, and her position is the one cell in reverse video, moving every window so the slow half and the fast half stay visibly coupled. It is walked once at startup, so the layout never shifts and unvisited places simply stay dark. A tree too big for the box folds, strongest state per cell.

Piped rather than shown on a terminal, flyeye prints the same rows without the screen, so `| tee` gets you a score you can replay. The stream itself is plain text and documented at the top of `nest.go`, so a plotter or a synth can read it instead.

## Flags

| Flag | Default | |
|---|---|---|
| `-smell` | | file or directory to smell |
| `-average` | | directory to sample for the average smell |
| `-n` | 5000 | most files to sample |
| `-avg` | `average.txt` | average to compare against; without one, a flat smell |
| `-labels` | next to flybrain | label file listing the ORN types |
| `-side` | both | `left` or `right`: one antenna only |
| `-top` | 8 | channels per smell |
| `-hz` | 100 | rate of the strongest channel |
| `-nest` | | directory tree to live in |
| `-nolay` | off | announce eggs without writing them |
| `-windows` | 400 | brain windows to live for (50 ms each) |
| `-eggs` | 0 | stop after this many eggs |
| `-memory` | | passed to flybrain, so what she learns survives |
| `-brain-args` | `-kill ALLN -kill APL&right` | the two lesions above |
| `-nest-group`, `-leave-group` | `MBON05`, `MBON20` | the two readouts |
| `-nest-gain`, `-leave-gain`, `-leak` | 0.15, 0.15, 0.05 | the rise; `-leak 0` makes it a pure integrator |
| `-turn-gain`, `-turn-sign` | 0.06, +1 | steering; flip the sign if she spins on the spot |
| `-straight` | 4 | windows held on one heading before she walks into it |
| `-egg-share`, `-egg-segments` | 0.25, 3 | how much of her memory an egg carries, in how many runs |
| `-gestation` | 200 | windows an egg waits for her memory before being written without it |
| `-sight` | 16 | entries she can take in at once (0 = all) |
| `-bored` | 120 | windows in one place before she goes back up |
| `-phero-hz`, `-phero-full` | 120, 5 | how strongly a nest smells, and at how many eggs it stops growing |
| `-levels` | 3 | rate steps a smell is rounded to |
| `-side-gain` | 0.5 | how strongly her neighbours smell against the place itself |
| `-log` | off | a line per window on stderr |

## Pain, and what learning does not do

In this FlyWire data bitter taste does not reach the punishment dopamine neurons: `stim bitter 100` for a second gives `PPL1` zero spikes. The path exists but is three weak hops. So `cond.sh` injects dopamine directly (`stim PPL1 50`), as labs do with light, and in flyshell an `EACCES` will have to do the same.

**The learning is real, and no single probe can see it.** Punishment depresses the right synapses, they persist, and they reload: after training, `MBON30` sits at 74-80% of naive and `MBON05` at 77-87%, against 100% in a fly that was never punished. But asking a warmed brain about the punished smell with that memory loaded and without it gives the same answer, within noise, both in total MBON spikes and in the spikes of the very neurons that learned. Integrated over several exposures it shows as a one to two percent bias, no more.

Two things explain it. Her memory of one smell **saturates**: dopamine only depresses synapses of Kenyon cells that the smell had just activated, and the same smell activates the same cells, so eight pairings and twenty-four pairings both leave about 530 changed synapses out of 21,438. And `-kill APL` — the lesion that makes MBONs fire at all — removes the sparseness that would make those 530 a meaningful share of an MBON's drive. The memory is confined to the correct small set of synapses, and the readout is swamped by everything else.

That bias is small enough to be invisible per probe and large enough to matter, because the rise integrates it over hundreds of windows. See what hatching does, below: it changes her behaviour.

Earlier versions of this file claimed otherwise, on the strength of a before-and-after test that had no control. Probing one fly before training and again after compares a cold brain with a warm one: with `TRIALS=0`, no punishment at all, that test still showed the punished smell rising by a third. `cond.sh` now warms up first and compares two fresh flies that differ only in the memory they carry.