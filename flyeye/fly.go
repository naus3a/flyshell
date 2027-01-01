// The fly's own body, and the camera that follows it.
//
// Until now the camera was the fly: where she stood was where you looked
// from, and she had no form at all. That spent the one thing worth seeing.
// She is a brain with a connectome behind her, and none of it could be shown
// while she was the hole in the middle of the picture.
//
// So the thing the feed drives is no longer the camera. It is a node: a
// position and a facing, moved exactly as the camera used to be moved, by
// the same perches and the same easing. The body is drawn at its origin and
// the camera hangs behind it. Both are read off the node, neither drives it,
// which is what keeps the motion identical to what it was.
package main

import "github.com/go-gl/gl/v3.3-core/gl"

// up completes the node's frame, the same way view() builds its own, so the
// body is squared to the world the camera sees rather than to a second
// convention that could drift from it.
func (c *camera) up() vec3 { return c.right().cross(c.forward()) }

// overShoulder is the camera as a child of the node: pulled back behind her
// and lifted, then turned to look at her, or at a point ahead of her when
// lead is given, which drops her low in the frame and puts the folder she is
// walking into above her.
//
// Turning to look, rather than copying her angles, is what stops the lift
// from tipping her out of the bottom of the picture as it grows.
//
// The pull-back runs along her heading with the pitch taken out, not along
// her gaze. Along the gaze, looking up drags the camera underneath her by
// back x sin(pitch), which swallows the lift whole and then some, and the
// one knob that should mean a height stops meaning one. Flat, it is a
// height. The lead still follows her gaze: it is where she is going.
func overShoulder(n *camera, back, over, lead float32) camera {
	flat := (&camera{yaw: n.yaw}).forward()
	c := camera{pos: n.pos.sub(flat.scale(back)).add(vec3{0, over, 0})}
	c.aimAt(n.pos.add(n.forward().scale(lead)))
	return c
}

// bodyLines is a wireframe pyramid lying along the way she faces, point
// first: four edges round the base and four running up to the tip. A
// placeholder, but a directed one, so it is obvious at a glance which way
// she is turned and when she turns.
//
// size is the length from base to tip; the base is a square of that same
// measure across, which keeps one knob in the panel instead of two.
func bodyLines(n *camera, size float32) [][2]vec3 {
	if size <= 0 {
		return nil
	}
	f, r, u := n.forward(), n.right(), n.up()
	half := size / 2

	tip := n.pos.add(f.scale(half))
	mid := n.pos.sub(f.scale(half))

	// the base corners, in order round the square so consecutive pairs are
	// its edges
	var base [4]vec3
	for i, s := range [4][2]float32{{+1, +1}, {-1, +1}, {-1, -1}, {+1, -1}} {
		base[i] = mid.add(r.scale(s[0] * half)).add(u.scale(s[1] * half))
	}

	out := make([][2]vec3, 0, 8)
	for i := range base {
		out = append(out, [2]vec3{base[i], base[(i+1)%4]})
		out = append(out, [2]vec3{base[i], tip})
	}
	return out
}

// setBody uploads the body for this frame. She moves, so unlike the rings
// and the lines this cannot be built once; it is eight segments, which is
// nothing to hand over again each frame.
func (r *renderer) setBody(n *camera, size float32) {
	r.verts = r.verts[:0]
	for _, seg := range bodyLines(n, size) {
		r.line(seg[0], seg[1])
	}
	r.body.upload(r.verts, gl.DYNAMIC_DRAW)
	r.verts = r.verts[:0]
}
