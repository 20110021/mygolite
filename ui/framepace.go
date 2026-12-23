package ui

import (
	"time"

	"github.com/egoist/mygo/internal/pacing"
)

// Frames that follow each other come as fast as the display shows them, so
// one too many, as the first of a motion drawn between two refreshes,
// stays queued for the display as long as they go on, and all that is
// typed meanwhile shows a refresh late. framePace leaves a refresh out
// once the display tells that frames queue, and otherwise has paced frames
// draw halfway to the next refresh, which still shows them as soon, with
// the input that came until then.

// shownRenderer is a GPU renderer that knows when frames were shown.
type shownRenderer interface {
	// Shown returns when the last frame the display showed was
	// presented, and how long it then waited for the display.
	Shown() (presented time.Time, waited time.Duration)
}

type framePace struct {
	// seen is when the last frame looked at was presented; skipped when a
	// refresh was last left out, and early until when frames draw at the
	// refresh, as those drawn later came too late for it.
	seen, skipped, early time.Time
	// cost is how long the last frame held back took to draw.
	cost time.Duration
}

const (
	// paceAgain is the least time between two refreshes left out: where
	// that does not help, as frames wait for something else, what moves
	// must not suffer for it.
	paceAgain = time.Second
	// paceEarly is how long frames draw at the refresh for once they came
	// too late.
	paceEarly = 2 * time.Second
)

// hold returns how long a paced frame asked for now waits, with period
// between refreshes and the last frame shown presented at presented, which
// waited for the display.
func (p *framePace) hold(now time.Time, period time.Duration, presented time.Time, waited time.Duration) time.Duration {
	if presented.IsZero() {
		return 0
	}
	if presented.After(p.seen) {
		p.seen = presented
		// Drawn at a refresh, a frame shows two later at most.
		if waited > period*9/4 && now.Sub(presented) < 8*period &&
			presented.After(p.skipped) && now.Sub(p.skipped) > paceAgain {
			if !p.skipped.IsZero() && now.Sub(p.skipped) < 2*paceAgain {
				p.early = now.Add(paceEarly)
			}
			p.skipped = now
			return period * 3 / 2
		}
	}
	if p.cost > period/4 || now.Before(p.early) {
		p.cost -= p.cost / 16 // to try again in a while
		return 0
	}
	return period / 2
}

// holdPaced has the paced frame asked for at wait as framePace says, and
// reports whether it does.
func (h *windowHost) holdPaced(w displayWaiter, d *displayWait, at time.Time) bool {
	r, ok := h.gpu.(shownRenderer)
	hz := h.conn.Surface.RefreshRate()
	if !ok || hz <= 0 || pacing.Uncapped {
		return false
	}
	presented, waited := r.Shown()
	hold := d.pace.hold(time.Now(), time.Duration(float64(time.Second)/hz), presented, waited)
	if hold <= 0 {
		return false
	}
	d.holds++
	n, post := d.holds, h.conn.Post
	d.waiting, d.on, d.at = true, w, at
	time.AfterFunc(hold, func() {
		post(func() {
			// Another frame may have drawn what this one would.
			if !d.waiting || d.holds != n || h.detached {
				return
			}
			if h.gpu == nil || d.on != h.waiter() || w.Ready(d.wake) {
				start := time.Now()
				d.ready()
				d.pace.cost = time.Since(start)
			}
		})
	})
	return true
}
