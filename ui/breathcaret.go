package ui

import (
	"time"

	"github.com/egoist/mygo/internal/platform"
	"github.com/egoist/mygo/internal/scene"
	"github.com/egoist/mygo/style"
)

// Breath is how a caret at rest fades out and in (Painter.Caret). It shows
// for Rest after the last change, then goes through Cycles of showing for
// Lit, fading out over Fade, staying out for Dark and fading in over Fade
// again, and stays shown after the last.
type Breath struct {
	Rest, Lit, Fade, Dark time.Duration
	Cycles                int
}

// caretOverlap is how long a caret handed to the system is drawn in the
// frames too: the two reach the screen each on its own, and without it the
// caret would miss a refresh when the frame without it comes first.
const caretOverlap = 60 * time.Millisecond

// caretHost is the side of a window's host whose system draws a caret over
// the surface and fades it, without frames of the window.
type caretHost interface {
	breathesCaret() bool
	placeCaret(p *platform.CaretPlacement)
}

func (h *windowHost) breathesCaret() bool {
	s, ok := h.conn.Surface.(platform.CaretSurface)
	return ok && s.CaretSupported()
}

func (h *windowHost) placeCaret(p *platform.CaretPlacement) {
	if s, ok := h.conn.Surface.(platform.CaretSurface); ok {
		s.PlaceCaret(p)
	}
}

// caretLayer is the window's caret that Painter.Caret drew last.
type caretLayer struct {
	at     nodeID
	gen    uint32
	rect   scene.Rect
	radius float32
	color  style.Color
	breath Breath
	since  time.Time // when it came to rest there
	reset  time.Time // Painter.Caret's since
	serial uint64    // of the rests: each starts the breath anew
	// layered says the system is to show it, and covered that something
	// the frame painted later lies over it, which the system's would
	// cover: then the frames show it, still.
	layered, covered bool
	placed           *platform.CaretPlacement
}

// BreathesCaret reports whether the system fades the caret Painter.Caret
// draws (macOS and Windows), unless the desktop asks for less motion. Where it does
// not, what draws the caret blinks it.
func (c *Context) BreathesCaret() bool { return c.e.breathesCaret() }

func (e *engine) breathesCaret() bool {
	h, ok := e.host.(caretHost)
	return ok && !e.reduceMotion && h.breathesCaret()
}

// Caret draws the window's text caret, r, its corners rounded by radius, from a Draw
// function. While it
// moves, and for b.Rest from since, when it last changed otherwise, the
// frames show it, together with the text around it. Then, where
// Context.BreathesCaret, the system draws it over the window and fades it
// as b says, for which the window draws no frame.
func (p *Painter) Caret(r Rect, c style.Color, radius float32, since time.Time, b Breath) {
	e, px := p.e, p.caretBox(r)
	if p.at == 0 || p.copying || p.layerOf != 0 || p.xf.Set || p.opacity != 1 || px.Empty() || !e.breathesCaret() {
		p.caretFill(px, c, radius)
		return
	}
	if e.caret == nil {
		e.caret = &caretLayer{}
	}
	k, now := e.caret, p.Now()
	c = e.theme.Resolve(c)
	if gen := e.n(p.at).gen; k.at != p.at || k.gen != gen || k.rect != px || k.radius != radius || k.color != c || k.breath != b || !k.reset.Equal(since) {
		*k = caretLayer{at: p.at, gen: gen, rect: px, radius: radius, color: c, breath: b, since: now, reset: since, serial: k.serial + 1, covered: k.covered, placed: k.placed}
	}
	rested := now.Sub(k.since)
	k.layered = rested >= b.Rest && !k.covered
	show := c
	switch {
	case k.covered:
	case rested < b.Rest:
		p.RepaintAfter(b.Rest - rested)
	case rested < b.Rest+caretOverlap:
		p.RepaintAfter(b.Rest + caretOverlap - rested)
	default:
		show = style.Transparent
	}
	p.caretFill(px, show, radius)
	p.s.Ops[len(p.s.Ops)-1].Caret = true
}

// CaretMark draws r as Caret does, and leaves it to the frames: a caret
// that fades where it was, as the window's is elsewhere already.
func (p *Painter) CaretMark(r Rect, c style.Color, radius float32) {
	p.caretFill(p.caretBox(r), c, radius)
}

// caretBox returns r in pixels. It starts on a whole pixel and is as wide
// as asked, to half a pixel, wherever it is: snapped, a width between two
// would come and go.
func (p *Painter) caretBox(r Rect) scene.Rect {
	px := p.snap(r)
	px.W = max(round(r.W*p.scale*2)/2, 1)
	return px
}

// caretFill fills r, in pixels.
func (p *Painter) caretFill(r scene.Rect, c style.Color, radius float32) {
	c = p.e.theme.Resolve(c)
	op := p.newOp()
	op.Kind, op.Rect, op.Radii, op.Continuous, op.Color = scene.OpFill, r, p.radii(radius), continuousCorners, sceneColor(c)
	op.Wide = p.wide(c, style.Color{}, style.Color{})
	p.added(op)
}

// placeCaret tells the system where the frame painted, s, shows the caret,
// or that it does not.
func (e *engine) placeCaret(s *scene.Scene) {
	k := e.caret
	if k == nil {
		return
	}
	var place *platform.CaretPlacement
	if clip, covered, ok := caretIn(s); ok {
		if covered != k.covered {
			k.covered = covered
			if e.alive(k.at, k.gen) {
				e.mark(k.at, dirtyPaint)
			}
		}
		if clip = clip.Intersect(k.rect); k.layered && !covered && !clip.Empty() {
			// The surface's DIPs, which the content's zoom is not in.
			d := s.Scale
			if s.Zoom > 0 {
				d /= s.Zoom
			}
			if d <= 0 {
				d = 1
			}
			zoom := s.Zoom
			if zoom <= 0 {
				zoom = 1
			}
			dips := func(r scene.Rect) platform.RectF {
				return platform.RectF{X: float64(r.X / d), Y: float64(r.Y / d), W: float64(r.W / d), H: float64(r.H / d)}
			}
			place = &platform.CaretPlacement{Serial: k.serial, Frame: dips(k.rect), Clip: dips(clip), Radius: float64(k.radius * zoom),
				Color: platform.Color{R: k.color.R, G: k.color.G, B: k.color.B, A: k.color.A},
				Lit:   k.breath.Lit, Fade: k.breath.Fade, Dark: k.breath.Dark, Cycles: k.breath.Cycles}
		}
	}
	if place == nil && k.placed == nil || place != nil && k.placed != nil && *place == *k.placed {
		return
	}
	k.placed = place
	if h, ok := e.host.(caretHost); ok {
		h.placeCaret(place)
	}
}

// caretIn finds the caret in s: the part of the frame its clips leave it,
// and whether something painted after it lies over it.
func caretIn(s *scene.Scene) (clip scene.Rect, covered, ok bool) {
	at := -1
	for i := len(s.Ops) - 1; i >= 0; i-- {
		if s.Ops[i].Caret {
			at = i
			break
		}
	}
	if at < 0 {
		return clip, false, false
	}
	clips := []scene.Rect{{W: float32(s.Width), H: float32(s.Height)}}
	for i := range s.Ops {
		op := &s.Ops[i]
		top := clips[len(clips)-1]
		switch {
		case op.Kind == scene.OpPushClip:
			clips = append(clips, top.Intersect(op.Transform.Bounds(op.Rect)))
		case op.Kind == scene.OpPopClip:
			if len(clips) > 1 {
				clips = clips[:len(clips)-1]
			}
		case i == at:
			clip = top
		case i > at && opOver(s, op, top.Intersect(s.Ops[at].Rect)):
			return clip, true, true
		}
	}
	return clip, false, true
}

// opOver reports whether op paints in r.
func opOver(s *scene.Scene, op *scene.Op, r scene.Rect) bool {
	if r.Empty() {
		return false
	}
	over := func(b scene.Rect, m scene.Affine) bool { return !op.Transform.Bounds(m.Bounds(b)).Intersect(r).Empty() }
	switch op.Kind {
	case scene.OpFill:
		if op.Paint == scene.PaintSolid && op.Color.A == 0 {
			if !scene.HasBorder(op.Border) || op.BorderColor.A == 0 {
				return false
			}
			// A border alone, as a focus ring's, shows along its edges.
			b, w := op.Rect, op.Border
			in := scene.Rect{X: b.X + w[3], Y: b.Y + w[0], W: b.W - w[1] - w[3], H: b.H - w[0] - w[2]}
			if !op.Transform.Set && in.Intersect(r) == r {
				return false
			}
		}
	case scene.OpGlyphs:
		for _, g := range s.Glyphs[op.Start:op.End] {
			if over(scene.Rect{X: g.X, Y: g.Y, W: max(g.W, float32(g.UW)), H: max(g.H, float32(g.VH))}, g.Transform) {
				return true
			}
		}
		return false
	}
	// A shadow counts where it is cast: it shows around what covers more.
	return over(op.Rect, scene.Affine{})
}
