# flyeye

What flyshell is doing, in OpenGL.

    go mod tidy
    go build
    flyshell -nest ./sandbox -tick | ./flyeye
    ./flyeye -replay session.tick -speed 8

Escape or Q closes it.

## This pass

Only where she is in the tree: the root dimmed, the place she stands in large
with a red mark beside her, what she faces, the last thing she did, her ring
down the left, and the counters against the right edge. The brain, the nest and
the smells come next.

## Shape

| file | |
|---|---|
| `main.go` | the window, the loop, and `paint()` — the only place the look lives |
| `draw.go` | one shader, one texture, one buffer; text and rectangles both |
| `font.go` | the atlas |
| `font_table.go` | a 5x7 glyph for every printable character, as a picture |
| `feed.go` | reading the tick stream, and keeping the socket attached |

## Choices

**OpenGL 3.3 core**, not Vulkan. It is the one thing that runs unchanged on
Linux and on an Intel Mac with nothing in between: Apple froze its OpenGL at
4.1 and MoltenVK, the Vulkan path for Intel Macs, is now deprecated in favour
of a layer aimed at Apple Silicon. The cost is no compute shaders.

**Everything is a quad sampling the glyph atlas**, rectangles included, because
one cell of the atlas is filled in solid. Each call uploads its own geometry,
which at a few dozen strings a frame costs nothing and keeps `draw.go` short
enough to read in one sitting.

**The font is a picture, not a table.** Editing a letterform means editing the
dots in `font_table.go`. There is one line per character in ASCII order and the
character itself is not written down, because one of them is a backtick and
that would close the string.

**Nearest filtering, integer scales.** Glyph pixels land on screen pixels, so
nothing is ever soft. `-scale` sets how many screen pixels one glyph pixel
becomes; left alone it picks a size from the screen height.

**Two vertex buffers rather than one interleaved,** so every attribute starts
at offset zero. That avoids `gl.PtrOffset`, which go-gl has deprecated, and
`VertexAttribPointerWithOffset`, which older versions do not have.