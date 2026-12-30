# flyeye

What flyshell is doing, in OpenGL.

    go mod tidy
    go build
    flyshell -nest ./sandbox -tick | ./flyeye
    ./flyeye -replay session.tick -speed 8

Escape or Q closes it.

## This pass

Only where she is in the tree: the root dimmed, the place she stands in with a
red mark beside her, what she faces, the last thing she did, her ring down the
left, and the counters against the right edge. One type size throughout —
hierarchy comes from weight and position, not from scale. The brain, the nest and
the smells come next.

## Shape

| file | |
|---|---|
| `main.go` | the window, the loop, and `paint()` — the only place the look lives |
| `draw.go` | one shader, one texture, one buffer; text and rectangles both |
| `font.go` | rasterising a face into an atlas |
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

**Real type, rasterised once.** Glyphs are rendered at the size they will be
drawn, into one texture, and sampled at whole-pixel positions with nearest
filtering — so they are exactly as sharp as the rasteriser made them, never
scaled or resampled. Go Mono and Go Regular are built into the binary, so
there is nothing to install: `-font mono`, `-font regular`, or the path of any
TTF or OTF. `-size` is in points, and on a retina screen the glyphs are
rasterised at the real pixel size so they stay sharp at the size asked for.

**Two vertex buffers rather than one interleaved,** so every attribute starts
at offset zero. That avoids `gl.PtrOffset`, which go-gl has deprecated, and
`VertexAttribPointerWithOffset`, which older versions do not have.