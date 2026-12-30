#!/bin/sh
# Build a small tree for her to live in while you work on her.
#
#   ./mksandbox.sh
#
# The name starts with an underscore on purpose. The Go tooling skips
# directories beginning with _ or . , and without that `go mod tidy` and
# `go build ./...` walk into the locked/ directory this makes on purpose and
# stop with a permission error.
#
# Not a world for the finished piece — that belongs in a real tree. This one is
# shaped to exercise her: enough directories for the minimap to show structure,
# rings of four to eight so the pattern columns stay readable, varied filenames
# because a directory smells of its entry names, and a few places that are
# deliberately awkward.
#
# Files are copied from whatever your system has and cut to 64K, which is all
# she ever reads, so the whole thing lands well under 10 MB. Works on macOS and
# Linux: each kind of material has several candidate sources and it takes the
# first that exists, then says what it found.
set -eu
root=${1:-_sandbox}
[ -e "$root" ] && { echo "$root already exists; remove it or name another" >&2; exit 1; }

say() { printf '  %-22s %s\n' "$1" "$2"; }

# first_dir <glob>...  -> the first candidate that exists and holds files
first_dir() {
	for d in "$@"; do
		for e in $d; do
			[ -d "$e" ] && [ -n "$(ls -A "$e" 2>/dev/null)" ] && { echo "$e"; return 0; }
		done
	done
	return 1
}

# take <src> <name-pattern> <count> <dest>  -> copy up to count files, cut to 64K
take() {
	src=$1 pat=$2 n=$3 dest=$4
	[ -d "$src" ] || return 0
	mkdir -p "$dest"
	got=0
	# every third match, so the names vary instead of all starting with "a"
	# -L because man pages and the like are often symlinks into another tree
	for f in $(find -L "$src" -maxdepth 2 -type f -name "$pat" 2>/dev/null | awk 'NR%3==1' | head -"$n"); do
		[ -r "$f" ] || continue
		head -c 65536 "$f" >"$dest/$(basename "$f")" 2>/dev/null || continue
		got=$((got + 1))
	done
	echo "$got"
}

mkdir -p "$root"
echo "building $root"

# prose: man pages, split across several directories so the minimap has shape
man=$(first_dir /usr/share/man/man1 /usr/share/man/man8) || man=
if [ -n "$man" ]; then
	total=0
	for s in reading writing plumbing counting sorting naming waiting; do
		c=$(take "$man" '*.1*' 6 "$root/prose/$s")
		total=$((total + c))
	done
	say prose "$total files from $man"
else
	say prose "no man pages found, skipped"
fi

# long varied text: vim's own documentation is ideal and ships with both
docs=$(first_dir '/usr/share/vim/vim*/doc' /usr/share/doc/bash /usr/share/doc) || docs=
if [ -n "$docs" ]; then
	total=0
	for s in guide reference changes; do
		c=$(take "$docs" '*.txt' 8 "$root/docs/$s")
		total=$((total + c))
	done
	say docs "$total files from $docs"
else
	say docs "nothing found, skipped"
fi

# code: several languages, so the smells differ between sibling directories
for pair in "c:*.h" "shell:*.sh" "lisp:*.el" "python:*.py"; do
	lang=${pair%%:*} pat=${pair#*:}
	case $lang in
	c) src=$(first_dir /usr/include /usr/local/include) || src= ;;
	shell) src=$(first_dir /usr/share/tcsh/examples /etc/profile.d /usr/share/bash-completion) || src= ;;
	lisp) src=$(first_dir '/usr/share/emacs/*/lisp' '/Applications/Emacs.app/Contents/Resources/lisp') || src= ;;
	python) src=$(first_dir '/usr/lib/python3*' '/Library/Developer/CommandLineTools/Library/Frameworks/Python3.framework/Versions/*/lib/python3*') || src= ;;
	esac
	[ -n "$src" ] || continue
	c=$(take "$src" "$pat" 7 "$root/code/$lang")
	[ "$c" -gt 0 ] && say "code/$lang" "$c files from $src"
done

# twins: near-identical neighbours, so a revisit rhymes in the Kenyon cell strip
twin=$(find "$root" -type f -size +8k 2>/dev/null | head -1 || true)
if [ -n "$twin" ]; then
	mkdir -p "$root/twins"
	cp "$twin" "$root/twins/original"
	sed 's/the/teh/g' "$twin" >"$root/twins/near-copy" 2>/dev/null || cp "$twin" "$root/twins/near-copy"
	tail -c 20000 "$twin" >"$root/twins/half"
	say twins "three versions of $(basename "$twin")"
fi

# words: one dictionary cut into pieces, all smelling alike
words=$(first_dir /usr/share/dict) || words=
src=""
if [ -n "$words" ] && [ -f "$words/words" ]; then
	src=$words/words
else # no dictionary, so slice the longest text already copied
	src=$(find "$root" -type f -size +30k 2>/dev/null | head -1 || true)
fi
if [ -n "$src" ]; then
	mkdir -p "$root/words"
	i=0
	while [ $i -lt 5 ]; do
		tail -c $((60000 + i * 20000)) "$src" | head -c 20000 >"$root/words/part$i"
		i=$((i + 1))
	done
	say words "5 overlapping slices of $(basename "$src")"
fi

# tasteless: already compressed, so the byte statistics are flat and she tastes
# almost nothing — a real place in her world that smells of nothing
mkdir -p "$root/tasteless"
got=0
for f in $(find -L /usr/share /usr/lib -maxdepth 3 -type f \( -name '*.gz' -o -name '*.png' -o -name '*.zip' -o -name '*.jpg' \) 2>/dev/null | awk 'NR%7==1' | head -5); do
	head -c 65536 "$f" >"$root/tasteless/$(basename "$f")" 2>/dev/null && got=$((got + 1))
done
say tasteless "$got compressed files"

# shape: depth for the pattern headers, and two awkward places
mkdir -p "$root/deep/one/two/three/four"
[ -n "$man" ] && take "$man" '*.1*' 2 "$root/deep/one/two/three/four" >/dev/null
mkdir -p "$root/empty"
mkdir -p "$root/locked"
cp "$(find "$root" -type f | head -1)" "$root/locked/" 2>/dev/null || true
chmod 000 "$root/locked"
# a symlink that resolves outside the tree, so confinement is actually exercised.
# it points at a disposable sibling, never at real system files: her own filter
# holds, but find -L, grep -R and editor indexers would happily follow it.
outside="${root}_outside"
mkdir -p "$outside"
printf 'if she reads this, confinement failed.\n' > "$outside/trespass.txt"
ln -s "$(cd "$outside" && pwd)" "$root/OUTSIDE"
say shape "deep/, empty/, locked/ (chmod 000), OUTSIDE -> ${outside##*/}/"

dirs=$(find "$root" -type d | wc -l | tr -d ' ')
files=$(find "$root" -type f 2>/dev/null | wc -l | tr -d ' ')
echo
echo "$dirs directories, $files files, $(du -sh "$root" 2>/dev/null | cut -f1)"
echo
echo "next:"
echo "  ./flyshell -average $root > average.txt"
echo "  ./flyshell -nest $root -listen /tmp/fly.sock"
echo "  ./flyeye/flyeye -connect /tmp/fly.sock"
echo
echo "remove it with: chmod 755 $root/locked && rm -rf $root"
case $root in
_* | .*) ;;
*) echo
	echo "note: $root does not start with _ or . , so the Go tooling will walk"
	echo "      into $root/locked and stop with a permission error. Rename it." ;;
esac