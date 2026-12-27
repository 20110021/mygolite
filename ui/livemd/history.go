package livemd

import (
	"bytes"
	"crypto/sha256"
	"encoding/binary"
	"hash/crc32"
	"unicode/utf8"

	"github.com/egoist/mygo/internal/rope"
)

// The steps of undo and redo may outlive the document: the app keeps them
// beside what else it knows of a file, and gives them to the document it makes
// of the file later. A step is kept as what it takes to go through it from the
// text next to it, back from the text as it is: undo's have what they took
// away, and redo's what they are to put back.

// historyMark starts a history, and names how it is written.
const historyMark = "livemd history 1\n"

// historyEnd is how long the checksum at the end of a history is.
const historyEnd = crc32.Size

// hop is a step as a history has it: the runes from start to end of the text
// on one side of it are with on the other, which size bytes are long.
type hop struct {
	start, end int
	with       string
	size       int
	// selBefore and selAfter are the step's.
	selBefore, selAfter [2]int
}

// History returns the steps of undo and redo for the app to keep, or nil
// without any: the latest ones, as many as fit in limit bytes. SetHistory
// takes them. They hold text that is no longer in the document.
func (d *Document) History(limit int) []byte {
	d.track()
	sum := d.text.sum()
	b := append([]byte(historyMark), sum[:]...)
	b = append(b, 0)
	if d.format.crlf {
		b[len(b)-1] = 1
	}
	// Each list ends with a 0, where another step has a 1.
	limit -= len(b) + 2 + historyEnd
	none := true
	add := func(h hop, text source, end int) bool {
		a, z := text.byteOf(h.start), text.byteOf(end)
		was := len(b)
		b = h.appendHeader(append(b, 1), z-a)
		if limit -= len(b) - was + (z - a); limit < 0 {
			b = b[:was]
			return false
		}
		b = append(b, rope.TextOf(text.text).Slice(a, z)...)
		none = false
		return true
	}
	for i := len(d.undo) - 1; i >= 0; i-- {
		s := &d.undo[i]
		if !add(hop{s.start, s.newEnd, "", s.before.size(), s.selBefore, s.selAfter}, s.before, s.oldEnd) {
			break
		}
	}
	b = append(b, 0)
	for i := len(d.redo) - 1; i >= 0 && limit >= 0; i-- {
		s := &d.redo[i]
		if !add(hop{s.start, s.oldEnd, "", s.after.size(), s.selBefore, s.selAfter}, s.after, s.newEnd) {
			break
		}
	}
	if none {
		return nil
	}
	b = append(b, 0)
	return binary.LittleEndian.AppendUint32(b, crc32.ChecksumIEEE(b))
}

// SetHistory has the document take back and redo what History returned, in
// place of its own steps, and reports whether it does. It does not if the text
// is another than it was then, or h is damaged: the document stays as it is.
func (d *Document) SetHistory(h []byte) bool {
	rest, ok := bytes.CutPrefix(h, []byte(historyMark))
	if !ok || len(rest) < sha256.Size+1+historyEnd {
		return false
	}
	at := len(h) - historyEnd
	if binary.LittleEndian.Uint32(h[at:]) != crc32.ChecksumIEEE(h[:at]) {
		return false
	}
	if sum := d.text.sum(); !bytes.Equal(rest[:sha256.Size], sum[:]) {
		return false
	}
	r := &hopReader{b: rest[sha256.Size+1 : len(rest)-historyEnd]}
	undo, ok := r.steps(d.text, func(s *undoStep, from, to source, h hop) {
		s.before, s.after = to, from
		s.newEnd, s.oldEnd = h.end, h.start+utf8.RuneCountInString(h.with)
	})
	if !ok {
		return false
	}
	redo, ok := r.steps(d.text, func(s *undoStep, from, to source, h hop) {
		s.before, s.after = from, to
		s.oldEnd, s.newEnd = h.end, h.start+utf8.RuneCountInString(h.with)
	})
	if !ok || len(r.b) > 0 {
		return false
	}
	d.lock()
	defer d.unlock()
	d.undo, d.redo = undo, redo
	if d.text.ParagraphCount() == 1 {
		// The file could not say how its lines ended.
		d.format.crlf = rest[sha256.Size] == 1
	}
	d.coalesce, d.join = false, false
	return true
}

func (h hop) appendHeader(b []byte, size int) []byte {
	for _, n := range [...]int{h.start, h.end - h.start, h.size, h.selBefore[0], h.selBefore[1], h.selAfter[0], h.selAfter[1], size} {
		b = binary.AppendUvarint(b, uint64(n))
	}
	return b
}

// hopReader reads what is left of a history.
type hopReader struct {
	b   []byte
	bad bool
}

func (r *hopReader) int() int {
	n, k := binary.Uvarint(r.b)
	if k <= 0 || n > 1<<40 {
		r.bad = true
		return 0
	}
	r.b = r.b[k:]
	return int(n)
}

func (r *hopReader) hop() hop {
	h := hop{start: r.int()}
	h.end = h.start + r.int()
	h.size = r.int()
	h.selBefore = [2]int{r.int(), r.int()}
	h.selAfter = [2]int{r.int(), r.int()}
	n := r.int()
	if r.bad || n > len(r.b) {
		r.bad = true
		return hop{}
	}
	h.with, r.b = string(r.b[:n]), r.b[n:]
	return h
}

// steps reads a list of steps, which goes from the text at on, and returns
// them with the one at the text last. set has a step go between two texts.
func (r *hopReader) steps(at source, set func(s *undoStep, from, to source, h hop)) ([]undoStep, bool) {
	var steps []undoStep
	for {
		more := r.int()
		if r.bad || more > 1 || more == 1 && len(steps) == maxUndo {
			return nil, false
		}
		if more == 0 {
			break
		}
		h := r.hop()
		if r.bad || h.end > at.Len() {
			return nil, false
		}
		to := at.replace(h.start, h.end, h.with)
		if to.size() != h.size {
			return nil, false
		}
		s := undoStep{start: h.start, selBefore: h.selBefore, selAfter: h.selAfter}
		set(&s, at, to, h)
		steps = append(steps, s)
		at = to
	}
	for i, j := 0, len(steps)-1; i < j; i, j = i+1, j-1 {
		steps[i], steps[j] = steps[j], steps[i]
	}
	return steps, true
}

// size returns how many bytes the text has, and sum what tells it from
// others.
func (t source) size() int { return rope.Sum(t.text).Bytes }

func (t source) sum() (sum [sha256.Size]byte) {
	h := sha256.New()
	rope.WriteTo(t.text, h)
	h.Sum(sum[:0])
	return sum
}
