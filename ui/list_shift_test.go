package ui

import (
	"math"
	"testing"
	"time"
)

// shiftList is a list of rows as high as their items say, in a view 400
// high, whose rows glide as asked.
type shiftList struct {
	*laMoveList
	high map[int]float32 // 40 when not set
	rows map[int]Element
}

func newShiftList(t *testing.T, n int) *shiftList {
	m := &shiftList{&laMoveList{t: t, ids: NewSignalFunc(ints(n), nil)}, map[int]float32{}, map[int]Element{}}
	m.tt = NewTester(func() {
		m.l = List(m.ids, self, func(id int, r ListRow) {
			m.rows[id] = r.Element().Measure(func(w, _ float32) (float32, float32) {
				if h := m.high[id]; h > 0 {
					return w, h
				}
				return w, 40
			})
		}).Style(laFlat).RowStyle(laFlat)
	}, 300, 400)
	return m
}

func (m *shiftList) set(id int, h float32) {
	m.high[id] = h
	m.rows[id].Relayout()
}

func (m *shiftList) glide() {
	m.l.GlideRows(Animation{Spring: SpringOptions{Duration: 240 * time.Millisecond, Precision: 0.1}}, 100)
}

// steps checks that the row of item id goes from y0 to y1 step by step,
// setting off in this frame.
func (m *shiftList) steps(id int, y0, y1 float32) {
	m.t.Helper()
	was := y0
	for k := range 6 {
		y := m.at(id)
		if (y-was)*(y1-y0) <= 0 || (y1-y)*(y1-y0) <= 0 {
			m.t.Fatalf("frame %d: item %d shows at %v, after %v, on its way from %v to %v", k, id, y, was, y0, y1)
		}
		if top, bottom := m.covered(); !top || !bottom {
			m.t.Fatalf("frame %d: the rows cover the top %v, the bottom %v", k, top, bottom)
		}
		was = y
		m.tt.Advance(16 * time.Millisecond)
	}
	m.tt.Advance(time.Second)
	if y := m.at(id); y != y1 {
		m.t.Fatalf("item %d came to rest at %v, want %v", id, y, y1)
	}
}

func TestGlideRowsAsOneGrows(t *testing.T) {
	m := newShiftList(t, 100)
	m.glide()
	m.set(2, 80)
	m.tt.Frame()
	m.steps(5, 200, 240)
	// Once: what grows later is there at once.
	m.set(2, 40)
	m.tt.Frame()
	if y := m.at(5); y != 200 {
		t.Errorf("not asked to glide, item 5 shows at %v, want 200", y)
	}
	m.tt.Advance(time.Second)
	// Up, with rows coming into view from below.
	m.set(2, 120)
	m.tt.Frame()
	m.glide()
	m.set(2, 40)
	m.tt.Frame()
	m.steps(5, 280, 200)
}

func TestGlideRowsWithAScroll(t *testing.T) {
	m := newShiftList(t, 100)
	m.l.ScrollBy(2000)
	m.tt.Frame()
	y := m.at(55)
	// A row comes after item 58, and the list scrolls by as much: those
	// above it go up, and it comes with them.
	ids := append(append(ints(59), 1000), ints(100)[59:]...)
	m.glide()
	m.ids.Set(ids)
	m.l.ScrollBy(40)
	m.tt.Frame()
	if a, b := m.at(58), m.at(1000); math.Abs(float64(b-a-40)) > 0.01 {
		t.Errorf("the new row shows %v below the one it comes after, want 40", b-a)
	}
	if got := m.at(59); got != 360 {
		t.Errorf("the row after it shows at %v, want 360, where it was", got)
	}
	m.steps(55, y, y-40)
}

func TestGlideRowsNoFurtherThanAsked(t *testing.T) {
	m := newShiftList(t, 100)
	m.glide()
	m.set(2, 160)
	m.tt.Frame()
	if y := m.at(1); y != 40 {
		t.Errorf("item 1 shows at %v, want 40", y)
	}
	if y := m.at(5); y != 320 {
		t.Errorf("item 5 shows at %v, want 320 at once", y)
	}
	m.tt.Advance(time.Second)
	m.tt.SetReduceMotion(true)
	m.glide()
	m.set(2, 100)
	m.tt.Frame()
	if y := m.at(5); y != 260 {
		t.Errorf("asked for less motion, item 5 shows at %v, want 260 at once", y)
	}
}

// A second change on the way goes on from where the rows show.
func TestGlideRowsGoOn(t *testing.T) {
	m := newShiftList(t, 100)
	was := m.at(5)
	for k := range 4 {
		m.glide()
		m.set(2, float32(80+40*k))
		for range 3 {
			m.tt.Frame()
			y := m.at(5)
			if y <= was || y-was > 25 {
				t.Fatalf("change %d: item 5 went from %v to %v", k, was, y)
			}
			if top, bottom := m.covered(); !top || !bottom {
				t.Fatalf("change %d: the rows cover the top %v, the bottom %v", k, top, bottom)
			}
			was = y
		}
	}
}

// Where some rows are to go too far, those that are not go at once too: they
// would show over each other.
func TestGlideRowsAllOrNone(t *testing.T) {
	m := newShiftList(t, 100)
	m.l.ScrollBy(2000)
	m.tt.Frame()
	ids := append(ints(55), 1000, 1001, 1002, 1003)
	ids = append(ids, ints(100)[55:]...)
	m.glide()
	m.ids.Set(ids)
	m.l.ScrollBy(120) // up by 120, too far, and down by 40
	m.tt.Frame()
	if a, b := m.at(54), m.at(55); b-a != 200 {
		t.Errorf("the rows after those that came show %v below those before them, want 200", b-a)
	}
}

// A row that items come before is shown where they put it, not where it was.
func TestRevealAsRowsComeBefore(t *testing.T) {
	m := newShiftList(t, 100)
	m.l.ScrollBy(2000)
	m.tt.Frame()
	if y := m.at(59); y != 360 {
		t.Fatalf("row 59 shows at %v, want 360, the last in view", y)
	}
	m.ids.Set(append(append(ints(59), 1000), ints(100)[59:]...))
	m.l.Reveal(60, 0, 40)
	m.tt.Frame()
	if y := m.at(59); y != 360 {
		t.Errorf("with a row before it, it shows at %v, want 360", y)
	}
}
