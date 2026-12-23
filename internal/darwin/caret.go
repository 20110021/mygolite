//go:build darwin && !ios

package darwin

import (
	"time"

	"github.com/egoist/mygo/internal/platform"
)

// caretLayer is the caret Core Animation draws over a surface: fill, in
// clip, the part of it that shows. The window server fades it.
type caretLayer struct {
	clip, fill id
	serial     uint64
}

var _ platform.CaretSurface = (*surface)(nil)

// CaretSupported implements platform.CaretSurface.
func (s *surface) CaretSupported() bool { return true }

// PlaceCaret implements platform.CaretSurface.
func (s *surface) PlaceCaret(p *platform.CaretPlacement) {
	withPool(func() {
		tx := class("CATransaction")
		send(tx, "begin")
		defer send(tx, "commit")
		send(tx, "setDisableActions:", 1)
		k := &s.caret
		if p == nil {
			if k.clip != 0 {
				send(k.clip, "removeFromSuperlayer")
				release(k.fill)
				release(k.clip)
				*k = caretLayer{}
			}
			return
		}
		root := send(s.view, "layer")
		if k.clip == 0 {
			k.clip = send(send(class("CALayer"), "alloc"), "init")
			k.fill = send(send(class("CALayer"), "alloc"), "init")
			send(k.clip, "setMasksToBounds:", 1)
			// Above the renderer's layer, whenever that is made.
			msgSetFloat(k.clip, sel("setZPosition:"), 1)
			send(k.clip, "addSublayer:", uintptr(k.fill))
			send(root, "addSublayer:", uintptr(k.clip))
		}
		// From the top, whichever way the view's layer counts.
		y := p.Clip.Y
		fy := p.Frame.Y - p.Clip.Y
		if !sendBool(root, "contentsAreFlipped") {
			y = msgRect(root, sel("bounds")).Size.Height - p.Clip.Y - p.Clip.H
			fy = p.Clip.Y + p.Clip.H - p.Frame.Y - p.Frame.H
		}
		msgSetRect(k.clip, sel("setFrame:"), NSRect{Origin: NSPoint{p.Clip.X, y}, Size: NSSize{p.Clip.W, p.Clip.H}})
		msgSetRect(k.fill, sel("setFrame:"), NSRect{Origin: NSPoint{p.Frame.X - p.Clip.X, fy}, Size: NSSize{p.Frame.W, p.Frame.H}})
		msgSetFloat(k.fill, sel("setCornerRadius:"), p.Radius)
		send(k.fill, "setBackgroundColor:", uintptr(send(nsColor(p.Color), "CGColor")))
		if k.serial != p.Serial {
			k.serial = p.Serial
			breathe(k.fill, p)
		}
	})
}

// breathe has the window server fade layer as p says, from now.
func breathe(layer id, p *platform.CaretPlacement) {
	const key = "mygo.breath"
	send(layer, "removeAnimationForKey:", uintptr(nsString(key)))
	cycle := p.Lit + p.Fade + p.Dark + p.Fade
	if p.Cycles <= 0 || cycle <= 0 {
		return
	}
	number := func(v float64) id { return msgFloatID(class("NSNumber"), sel("numberWithDouble:"), v) }
	at := func(d time.Duration) id { return number(d.Seconds() / cycle.Seconds()) }
	ease := func(name string) id {
		return send(class("CAMediaTimingFunction"), "functionWithName:", uintptr(nsString(name)))
	}
	a := send(class("CAKeyframeAnimation"), "animationWithKeyPath:", uintptr(nsString("opacity")))
	send(a, "setValues:", uintptr(nsArray(number(1), number(1), number(0), number(0), number(1))))
	send(a, "setKeyTimes:", uintptr(nsArray(number(0), at(p.Lit), at(p.Lit+p.Fade), at(p.Lit+p.Fade+p.Dark), number(1))))
	still, soft := ease("linear"), ease("easeInEaseOut")
	send(a, "setTimingFunctions:", uintptr(nsArray(still, soft, still, soft)))
	msgSetFloat(a, sel("setDuration:"), cycle.Seconds())
	msgSetFloat32(a, sel("setRepeatCount:"), float32(p.Cycles))
	if respondsTo(a, "setPreferredFrameRateRange:") {
		// A thin line fades as smoothly at 30 frames a second, for which
		// the window server composes half as often, or a quarter.
		msgSetRateRange(a, sel("setPreferredFrameRateRange:"), caFrameRateRange{Minimum: 15, Maximum: 30, Preferred: 30})
	}
	send(layer, "addAnimation:forKey:", uintptr(a), uintptr(nsString(key)))
}
