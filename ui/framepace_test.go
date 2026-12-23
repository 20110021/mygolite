package ui

import (
	"testing"
	"time"

	"github.com/egoist/mygo/internal/platform"
)

// TestFramePaceEmptiesTheQueue plays a display that shows one frame a
// refresh, in turn, and checks that a frame too many leaves the queue, and
// that frames then draw halfway to the next refresh.
func TestFramePaceEmptiesTheQueue(t *testing.T) {
	const T = time.Second / 60
	var p framePace
	start := time.Now()
	type shown struct{ presented, at time.Time }
	var queue []shown
	last := start // when the last frame shows
	present := func(at time.Time) {
		// Two refreshes on from the one before it, or after the last.
		n := at.Sub(start)/T + 2
		s := start.Add(n * T)
		if !s.After(last) {
			s = last.Add(T)
		}
		last = s
		queue = append(queue, shown{at, s})
	}
	present(start.Add(T / 3)) // drawn at once, and another at the tick
	present(start.Add(T / 2))
	busy, skips := start, 0
	var waited time.Duration
	for i := 1; i < 240; i++ {
		now := start.Add(time.Duration(i) * T)
		if now.Before(busy) {
			continue
		}
		var seen shown
		for _, s := range queue {
			if !s.at.After(now) {
				seen = s
			}
		}
		hold := p.hold(now, T, seen.presented, seen.at.Sub(seen.presented))
		if hold > T {
			skips++
		}
		busy = now.Add(hold)
		present(busy)
		waited = last.Sub(busy)
	}
	if skips != 1 || waited > T*8/5 {
		t.Errorf("left out %d refreshes, the last frame waited %v; want 1, and 1.5 refreshes", skips, waited)
	}
}

// TestFramePaceLeavesSlowFrames checks that frames slow to draw are not
// held back, and that where leaving refreshes out does not help, few are.
func TestFramePaceLeavesSlowFrames(t *testing.T) {
	const T = time.Second / 60
	now := time.Now()
	p := framePace{cost: T / 2}
	if d := p.hold(now, T, now.Add(-2*T), 3*T/2); d != 0 {
		t.Errorf("a slow frame held %v", d)
	}
	p = framePace{}
	skips := 0
	for i := range 600 {
		at := now.Add(time.Duration(i) * T)
		if p.hold(at, T, at.Add(-3*T), 3*T) > T {
			skips++
		}
	}
	if skips > 10 {
		t.Errorf("left out %d refreshes in 10 s", skips)
	}
}

type shownGPU struct{ waitingGPU }

func (g *shownGPU) Shown() (time.Time, time.Duration) { return time.Now(), time.Second / 40 }

// TestPacedFrameHeld checks that a paced frame held back draws once, or
// not at all when another drew meanwhile.
func TestPacedFrameHeld(t *testing.T) {
	g := &shownGPU{waitingGPU{ready: true}}
	newGPU = func(platform.SurfaceNative) (gpuRenderer, error) { return g, nil }
	t.Cleanup(func() { newGPU = newGPURenderer })
	s := &pacedSurface{}
	h, frame, paced := pacedHost(t, s, nil)
	t.Setenv("MYGO_GPU", "")
	s.h = h
	posted := make(chan func(), 4)
	h.conn.Post = func(fn func()) { posted <- fn }
	frame()
	paced()
	paced()
	if g.frames != 1 {
		t.Fatalf("held: %d frames, want 1", g.frames)
	}
	(<-posted)()
	if g.frames != 2 || s.now != 1 {
		t.Fatalf("after the hold: %d frames, %d now", g.frames, s.now)
	}
	h.wait.pace.cost = 0
	paced()
	frame()
	(<-posted)()
	if g.frames != 3 || s.now != 1 {
		t.Fatalf("drawn meanwhile: %d frames, %d now", g.frames, s.now)
	}
}
