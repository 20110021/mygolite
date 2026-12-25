//go:build windows && (amd64 || arm64)

package windows

import (
	"unsafe"

	"github.com/egoist/mygo/internal/platform"
)

// While the user writes in a text input, the pointer hides until it moves,
// as over Windows' own ones, where the user wants it (Mouse Properties >
// Hide pointer while typing): it would cover what they write.

const (
	spiGetMouseVanish = 0x1020
	vkDelete          = 0x2E
)

// hidesPointer reports whether the user wants the pointer hidden while they
// type.
func hidesPointer() bool {
	var on int32
	r, _, _ := procSystemParametersInfoW.Call(spiGetMouseVanish, 0, uintptr(unsafe.Pointer(&on)), 0)
	return r != 0 && on != 0
}

// writesChar reports whether the character c of a WM_CHAR writes in a text
// input or deletes there: Backspace, Tab, Enter and Ctrl+Backspace come as
// control characters, as shortcuts do.
func writesChar(c uint16) bool {
	return c >= 0x20 || c == '\b' || c == '\t' || c == '\r'
}

// typed hides the pointer over the surface, as the user writes.
func (s *surface) typed() {
	if s.typing || !s.input.Active || !cursorOver(s.hwnd) || !hidesPointer() {
		return
	}
	s.typing = true
	procGetCursorPos.Call(uintptr(unsafe.Pointer(&s.typedAt)))
	procSetCursor.Call(0)
}

// pointerShape is the cursor to show over the surface: none from when the
// user writes until the pointer moves. Windows tells of moves where there
// was none too, as when a window goes from under the pointer.
func (s *surface) pointerShape() uintptr {
	if s.typing {
		var at point
		procGetCursorPos.Call(uintptr(unsafe.Pointer(&at)))
		if at == s.typedAt {
			return cursorHandle(platform.CursorNone)
		}
		s.typing = false
	}
	return cursorHandle(s.cursor)
}

// showPointer has the pointer show again, once it moved or, with now,
// whether or not it did.
func (s *surface) showPointer(now bool) {
	if !s.typing {
		return
	}
	if now {
		s.typing = false
	}
	if h := s.pointerShape(); !s.typing && cursorOver(s.hwnd) {
		procSetCursor.Call(h)
	}
}
