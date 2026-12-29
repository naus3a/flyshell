#!/bin/sh
# Take the nest out of a tree, so she can start again.
#
#   ./clean.sh /var/log            what is there
#   ./clean.sh -f /var/log         remove it
#
# Only files named exactly .eggs are touched, only under the root given, and
# never through a symlink out of it. It will not run on / or on your home.
set -eu
force=0
case ${1:-} in
-f) force=1; shift ;;
esac
[ $# -eq 1 ] || { echo "usage: $0 [-f] <root>" >&2; exit 2; }

root=$(cd "$1" 2>/dev/null && pwd -P) || { echo "$1: no such directory" >&2; exit 1; }
case $root in
/ | "$HOME") echo "$root is too much to clean out; name the tree she lived in" >&2; exit 1 ;;
esac

n=0 eggs=0
for f in $(find "$root" -xdev -type f -name .eggs -print 2>/dev/null); do
	n=$((n + 1))
	eggs=$((eggs + $(grep -c "^;; laid " "$f" || true)))
	[ $force -eq 1 ] && rm -f "$f"
done

if [ $force -eq 1 ]; then
	echo "removed $eggs eggs in $n nests under $root"
else
	echo "$eggs eggs in $n nests under $root"
	[ $n -eq 0 ] || echo "run again with -f to remove them"
fi