//go:build darwin

package metal

import (
	"sync"
	"time"

	"github.com/ebitengine/purego"
	"github.com/ebitengine/purego/objc"
)

// shownTimes notes how long the last frame the display showed waited for
// it since it was presented, which tells how many frames queue for the
// display (Renderer.Shown). Metal calls the block on a thread of its own.
type shownTimes struct {
	block objc.Block

	mu        sync.Mutex
	presented map[uint64]presentedAt // by drawable, until shown
	last      presentedAt
	waited    time.Duration
}

// presentedAt is when a frame was presented, on Go's clock and on the
// display's, in seconds.
type presentedAt struct {
	at   time.Time
	host float64
}

var (
	shownOnce sync.Once
	mediaTime func() float64
	msgTime   func(obj id, sel uintptr) float64
)

// presenting notes that drawable is about to be presented.
func (t *shownTimes) presenting(drawable id) {
	shownOnce.Do(func() {
		h, err := purego.Dlopen("/System/Library/Frameworks/QuartzCore.framework/QuartzCore", purego.RTLD_GLOBAL|purego.RTLD_NOW)
		if err == nil {
			purego.RegisterFunc(&msgTime, msgSend)
			purego.RegisterLibFunc(&mediaTime, h, "CACurrentMediaTime")
		}
	})
	if mediaTime == nil || !respondsTo(drawable, "addPresentedHandler:") {
		return
	}
	if t.block == 0 {
		t.presented = map[uint64]presentedAt{}
		t.block = objc.NewBlock(func(_ objc.Block, d objc.ID) {
			t.shown(uint64(send(id(d), "drawableID")), msgTime(id(d), uintptr(sel("presentedTime"))))
		})
	}
	n := uint64(send(drawable, "drawableID"))
	t.mu.Lock()
	t.presented[n] = presentedAt{time.Now(), mediaTime()}
	t.mu.Unlock()
	send(drawable, "addPresentedHandler:", uintptr(t.block))
}

// shown notes that the display showed drawable n at host, or never, for 0.
func (t *shownTimes) shown(n uint64, host float64) {
	t.mu.Lock()
	defer t.mu.Unlock()
	p, ok := t.presented[n]
	delete(t.presented, n)
	if ok && host > 0 && p.at.After(t.last.at) {
		t.last, t.waited = p, time.Duration((host-p.host)*float64(time.Second))
	}
}

func (t *shownTimes) release() {
	if t.block != 0 {
		t.block.Release()
		t.block = 0
	}
}

// Shown returns when the last frame the display showed was presented, and
// how long it then waited for the display; zero before any.
func (r *Renderer) Shown() (presented time.Time, waited time.Duration) {
	r.shown.mu.Lock()
	defer r.shown.mu.Unlock()
	return r.shown.last.at, r.shown.waited
}
