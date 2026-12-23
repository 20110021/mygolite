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
	// helped tells that a frame drawn since skipped did not queue, and
	// often counts the refreshes left out shortly after each other.
	helped bool
	often  int
	// cost is how long the last frame held back took to draw.
	cost time.Duration
}

const (
	// paceAgain is the least time between two refreshes left out, and
	// paceUnhelped where the last did not help, as frames wait for
	// something else: what moves must not suffer for it.
	paceAgain    = 250 * time.Millisecond
	paceUnhelped = time.Second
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
		queued := waited > period*9/4 && now.Sub(presented) < 8*period
		if !queued && presented.After(p.skipped) {
			p.helped = true
		}
		again := paceAgain
		if !p.helped {
			again = paceUnhelped
		}
		if since := now.Sub(p.skipped); queued && presented.After(p.skipped) && since > again {
			// Once in a while, as whatever else the machine does delays
			// a frame, is nothing: the next do well drawn late.
			if p.often++; since > 2*paceAgain {
				p.often = 0
			}
			if !p.skipped.IsZero() && !p.helped && since < 2*paceUnhelped || p.often >= 3 {
				p.early, p.often = now.Add(paceEarly), 0
			}
			p.skipped, p.helped = now, false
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
