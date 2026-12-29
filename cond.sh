#!/bin/sh
# Does punishment teach her to answer a smell differently?
#
#   ./cond.sh bad.txt good.txt
#
# One fly is punished on the first smell and never on the second. Her memory is
# saved, and then two fresh flies are asked about both smells: one carrying that
# memory, one naive. If the learning does anything, the punished smell's answer
# changes more than the control's.
#
# It is done this way because the obvious test does not work. Probing one fly
# before and after training compares a cold brain with a warm one: with no
# punishment at all, that comparison still showed the punished smell rising by
# a third. Every probe here starts from a warmed brain, and the only difference
# between the two flies is the memory.
#
# Punishment is dopamine straight into PPL1, as labs do with light: in the
# FlyWire data bitter taste does not reach PPL1 strongly enough to teach
# anything (check yours with: stim bitter 100, wait 1000, count PPL1).
#
# Environment: FLYBRAIN, FLYSHELL  executables
#              BRAIN_ARGS         flybrain flags, default "-kill ALLN -kill APL&right"
#              HZ                 smell gain (default 300)
#              TRIALS             punishment pairings (default 8)
#              DOPAMINE           PPL1 rate while training, Hz (default 50)
#              WARMUP             ms of brain time before any probe (default 2000)
#              KEEP               write the trained memory here and leave it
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
HZ=${HZ:-300} TRIALS=${TRIALS:-8} DOPAMINE=${DOPAMINE:-50} WARMUP=${WARMUP:-2000}
[ $# -eq 2 ] || { echo "usage: $0 <file to punish> <control file>" >&2; exit 2; }

tmp=$(mktemp -d)
trap 'rm -rf "$tmp"' EXIT
mem=${KEEP:-$tmp/trained.mem}
"$FLYSHELL" -hz "$HZ" -smell "$1" >"$tmp/bad"
"$FLYSHELL" -hz "$HZ" -smell "$2" >"$tmp/good"
for n in bad good; do
	[ "$(wc -l <"$tmp/$n")" -gt 1 ] || { echo "no smell in that file" >&2; exit 1; }
done
echo "punished: $1"
echo "control : $2"

# one fly, punished on the first smell
{
	echo "wait $WARMUP"
	i=0
	while [ $((i += 1)) -le "$TRIALS" ]; do
		cat "$tmp/bad"
		echo "stim PPL1 $DOPAMINE"
		echo 'wait 1500'
		echo 'stim \bORN_ 0'
		echo 'stim PPL1 0'
		echo 'wait 800'
	done
	echo "save $mem"
	echo 'wait 300'
} >"$tmp/train"
"$FLYBRAIN" $BRAIN_ARGS -learn -script "$tmp/train" -q -top 0 2>"$tmp/err" >/dev/null || { cat "$tmp/err" >&2; exit 1; }
grep -E 'realtime' "$tmp/err" || true
[ -s "$mem" ] || { echo "she saved no memory" >&2; exit 1; }
echo "learned: $(( $(wc -l <"$mem") - 1 )) synapses"

# two fresh flies, both warm, asked about both smells
{
	echo "wait $WARMUP"
	for n in bad good; do
		echo reset
		echo 'wait 200'
		cat "$tmp/$n"
		echo 'wait 1000'
		echo 'count MBON'
		echo 'count DNa02'
		echo 'stim \bORN_ 0'
		echo 'wait 400'
	done
} >"$tmp/probe"
ask() { "$FLYBRAIN" $BRAIN_ARGS -learn $1 -script "$tmp/probe" -q -top 0 2>/dev/null | awk '{printf "%s ", $4}'; }
set -- $(ask ""); naive_b=$1 naive_bd=$2 naive_g=$3 naive_gd=$4
cp "$mem" "$tmp/carry.mem" # so the probe cannot alter the original
set -- $(ask "-memory $tmp/carry.mem"); got_b=$1 got_bd=$2 got_g=$3 got_gd=$4

pc() { [ "$2" -eq 0 ] && echo "   -  " || awk -v a="$1" -v b="$2" 'BEGIN{printf "%+6.1f%%", 100*(a-b)/b}'; }
printf '\n%-12s %10s %10s   %8s %8s\n' '' 'punished' 'control' 'DNa02 p' 'DNa02 c'
printf '%-12s %10s %10s   %8s %8s\n' naive "$naive_b" "$naive_g" "$naive_bd" "$naive_gd"
printf '%-12s %10s %10s   %8s %8s\n' carrying "$got_b" "$got_g" "$got_bd" "$got_gd"
printf '%-12s %10s %10s   %8s %8s\n' change "$(pc "$got_b" "$naive_b")" "$(pc "$got_g" "$naive_g")" \
	"$(pc "$got_bd" "$naive_bd")" "$(pc "$got_gd" "$naive_gd")"
echo
echo "the punished column should move more than the control; one run is not a result"