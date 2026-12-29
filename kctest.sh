#!/bin/sh
# Do similar files feel similar to the fly?
#
#   ./kctest.sh a.txt a-edited.txt something-else.bin
#
# Each file is smelled twice by a rested brain. The table compares which Kenyon
# cells (the fly's "which smell is this" neurons) fired, and how much:
# 1 = same pattern, 0 = nothing in common. The diagonal is a file against
# itself, so it shows how much is just noise: nothing can score above it.
#
# Environment: FLYBRAIN, FLYSHELL  executables
#              BRAIN_ARGS         flybrain flags, default "-kill ALLN" (see readme)
#              SMELL_ARGS         extra flyshell flags, e.g. "-hz 60 -top 6"
#              ON, OFF            ms of smell, ms of rest after it
set -eu
here=$(cd "$(dirname "$0")" && pwd)
FLYSHELL=${FLYSHELL:-$here/flyshell}
if [ -z "${FLYBRAIN:-}" ]; then # same search as flyshell: here, sibling, $PATH
	for FLYBRAIN in "$here/flybrain" "$here/../flybrain/flybrain" "$(command -v flybrain || true)"; do
		[ -f "$FLYBRAIN" ] && [ -x "$FLYBRAIN" ] && break
	done
fi
[ -f "$FLYBRAIN" ] && [ -x "$FLYBRAIN" ] || { echo "no flybrain here, in ../flybrain or on \$PATH" >&2; exit 1; }
BRAIN_ARGS=${BRAIN_ARGS--kill ALLN -kill APL&right}
ON=${ON:-500} OFF=${OFF:-500}
[ $# -ge 2 ] || { echo "usage: $0 file file [file...]" >&2; exit 2; }

tmp=$(mktemp -d)
trap 'rm -rf "$tmp"' EXIT

i=0
for f in "$@"; do
	i=$((i + 1))
	"$FLYSHELL" -hz "${HZ:-300}" ${SMELL_ARGS:-} -smell "$f" >"$tmp/$i"
	[ "$(wc -l <"$tmp/$i")" -gt 1 ] || { echo "$f has no smell" >&2; exit 1; }
	echo "$i = $f"
done
for round in 1 2; do
	for k in $(seq $i); do
		cat "$tmp/$k"
		echo "wait $ON"
		echo 'stim \bORN_ 0'
		echo "wait $OFF"
	done
done >"$tmp/script"

# without -q flybrain prints every spike: "<t_ms> <root_id> <label>"
"$FLYBRAIN" $BRAIN_ARGS -script "$tmp/script" -top 0 2>"$tmp/err" >"$tmp/spikes" || {
	cat "$tmp/err" >&2; exit 1; }
grep 'realtime' "$tmp/err" || true

awk -v n=$i -v len=$((ON + OFF)) '
/[ ]KC/ {
	s = int(($1 - 0.05) / len)          # which trial
	if (!((s, $2) in c)) { cells[s]++; ids[$2] }
	c[s, $2]++; spikes[s]++
}
function sim(a, b,   k, x, y, xy, xx, yy) {
	for (k in ids) { x = c[a, k]; y = c[b, k]; xy += x*y; xx += x*x; yy += y*y }
	return xx && yy ? xy / sqrt(xx * yy) : 0
}
END {
	printf "\nKenyon cells firing (round 1 / 2):\n"
	for (i = 0; i < n; i++) printf "%4d: %d / %d cells, %d / %d spikes\n", i+1, cells[i], cells[i+n], spikes[i], spikes[i+n]
	printf "\nsimilarity:\n    "
	for (j = 0; j < n; j++) printf "%6d", j+1
	print ""
	for (i = 0; i < n; i++) {
		printf "%4d", i+1
		for (j = 0; j < n; j++) printf "%6.2f", i == j ? sim(i, i+n) : (sim(i, j+n) + sim(j, i+n)) / 2
		print ""
	}
}' "$tmp/spikes"