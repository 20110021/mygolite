package livemd

import (
	"strings"
	"unicode/utf8"
)

// A file another app changes is read again while the user may be reading it.
// Only what changed is replaced, and the caret and what the editors show stay
// with their text, wherever that went.

// Reload takes src as what the document's file holds now. It is no step of
// undo, and clears the history if it changes the text. What is selected stays
// so, and an editor goes on showing the lines it shows, but at the start what
// starts the text now.
func (d *Document) Reload(src string) {
	d.lock()
	defer d.unlock()
	s, f := readFormat(src)
	d.format = f
	old := d.text.String()
	start, end, with := difference(old, s)
	if start == end && with == "" {
		return
	}
	before := d.text
	c := change{start: before.runeAtByte(start), oldEnd: before.runeAtByte(end)}
	c.newEnd = c.start + utf8.RuneCountInString(with)
	d.text = before.replace(c.start, c.oldEnd, with)
	d.changed(c.start, c.oldEnd, c.newEnd)
	d.reloaded = d.version
	d.undo, d.redo = nil, nil
	d.anchor, d.caret = follow(before, d.text, c, d.anchor), follow(before, d.text, c, d.caret)
	d.coalesce, d.join = false, false
}

// difference returns the bytes of old that s has others for, and those. Lines
// that only came or went are whole ones, where they can be.
func difference(old, s string) (start, end int, with string) {
	n := min(len(old), len(s))
	for start < n && old[start] == s[start] {
		start++
	}
	for start > 0 && start < len(old) && !utf8.RuneStart(old[start]) || start > 0 && start < len(s) && !utf8.RuneStart(s[start]) {
		start--
	}
	tail := 0
	for tail < n-start && old[len(old)-1-tail] == s[len(s)-1-tail] {
		tail++
	}
	for tail > 0 && !utf8.RuneStart(old[len(old)-tail]) {
		tail--
	}
	end = len(old) - tail
	with = s[start : len(s)-tail]
	// Where the line after starts as those that came or went do, what the
	// texts share ends within a line: "b\n  " after the spaces of "  c",
	// rather than "  b\n" before them, which is the same.
	part := with
	if with == "" {
		part = old[start:end]
	} else if start < end {
		return start, end, with
	}
	if at := strings.LastIndexByte(part, '\n') + 1; at > 0 && strings.HasSuffix(old[:start], part[at:]) {
		k := len(part) - at
		start, end = start-k, end-k
		if with != "" {
			with = part[at:] + part[:at]
		}
	}
	return start, end, with
}

// follow returns where rune i of old is in now, which c made of it: with its
// line, if that is still there, or near it. The start stays the start.
func follow(old, now source, c change, i int) int {
	if i == 0 {
		return 0
	}
	p := old.paraAt(i)
	from, to := old.paraAt(c.start), old.paraAt(c.oldEnd)
	first, last := from, now.paraAt(c.newEnd)
	if p >= from && p <= to && (from < to || first < last) {
		q, same := followLine(old, now, p, from, to, first, last)
		if same {
			return now.paraStart(q) + i - old.paraStart(p)
		}
		if i > c.start && i < c.oldEnd {
			return now.paraStart(q)
		}
	}
	switch {
	case i <= c.start:
		return i
	case i >= c.oldEnd:
		return i + c.newEnd - c.oldEnd
	}
	return min(i, c.newEnd)
}

// followNear is how many lines from one that is gone are looked at for one
// that is still there.
const followNear = 100

// followLine returns which of the lines first to last of now is line p of
// old's lines from to to, which they came for, and whether it is one of the
// same text, rather than near where it was.
func followLine(old, now source, p, from, to, first, last int) (int, bool) {
	at := map[string][]int{}
	for q := first; q <= last; q++ {
		if s, _ := now.line(q); !isBlank(s) {
			at[s] = append(at[s], q)
		}
	}
	for k := 0; k <= followNear; k++ {
		for _, near := range [...]int{p + k, p - k} {
			if near < from || near > to {
				continue
			}
			s, _ := old.line(near)
			best := -1
			for _, q := range at[s] {
				if want := first + near - from; best < 0 || abs(q-want) < abs(best-want) {
					best = q
				}
			}
			if best >= 0 {
				return max(first, min(best+p-near, last)), near == p
			}
		}
	}
	return first + (p-from)*(last-first)/max(to-from, 1), false
}
