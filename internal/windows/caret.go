//go:build windows && (amd64 || arm64)

package windows

import (
	"log"
	"math"
	"sync"
	"time"
	"unsafe"

	"github.com/ebitengine/purego"

	"github.com/egoist/mygo/internal/platform"
)

// The text caret at rest shows over the surface through DirectComposition,
// which fades it out and in: the window draws no frame for it. It is there
// only while the caret rests, on a target of its own above the renderer's
// swap chain. A window whose frames show through DirectComposition
// themselves has its one target taken, and its content blinks the caret.

// Vtable indices, from dcomp.h and dcompanimation.h. An overload taking an
// animation comes before the one taking a float.
const (
	dcompDevCreateAnimation             = 25 // IDCompositionDevice
	dcompEffectGroupSetOpacityAnimation = 3  // IDCompositionEffectGroup
	dcompAnimAddCubic                   = 5  // IDCompositionAnimation
	dcompAnimAddRepeat                  = 7
	dcompAnimEnd                        = 8
)

// caretVisual is the caret DirectComposition shows over a surface: fill, in
// clip, the part of it that shows, faded by effect.
type caretVisual struct {
	dev                                 *composition // that made the rest, nil while none shows
	target, clip, fill, effect, surface uintptr
	look                                caretLook
	serial                              uint64
	// p is where the content has it, nil for nowhere.
	p *platform.CaretPlacement
	// failed tells that it could not show: the content draws it.
	failed bool
}

// caretLook is what the caret's pixels depend on, in pixels.
type caretLook struct {
	w, h, radius float64
	color        platform.Color
}

var _ platform.CaretSurface = (*surface)(nil)

// CaretSupported implements platform.CaretSurface.
func (s *surface) CaretSupported() bool {
	return !s.restingCaret.failed && !s.w.closed && !s.viaComposition() && s.w.b.composition() != nil
}

// PlaceCaret implements platform.CaretSurface.
func (s *surface) PlaceCaret(p *platform.CaretPlacement) {
	k := &s.restingCaret
	k.p = p
	if p == nil {
		k.free()
		return
	}
	dev := s.w.b.composition()
	if dev != nil {
		err := k.show(dev, s.hwnd, float64(s.dpi())/96)
		if err == nil {
			return
		}
		k.free()
		if dev.lost() {
			s.w.b.loseComposition(err) // which places it again (recompose)
			return
		}
		log.Printf("mygo: cannot show the caret through DirectComposition: %v", err)
	}
	// The frames left it out: they draw again, with it.
	k.p, k.failed = nil, true
	s.w.b.post(func() {
		if !s.w.closed {
			s.send(platform.SurfaceEvent{Kind: platform.SurfaceRenew})
		}
	})
}

// show puts the caret where k.p says, scale pixels to a DIP, on the window
// hwnd, and starts its fading anew if it came to rest since.
func (k *caretVisual) show(dev *composition, hwnd uintptr, scale float64) error {
	p, fresh := k.p, false
	if k.dev != dev {
		k.free()
		if err := k.create(dev, hwnd); err != nil {
			return err
		}
		fresh = true
	}
	px := func(v float64) float64 { return math.Round(v*scale*4) / 4 }
	look := caretLook{w: px(p.Frame.W), h: px(p.Frame.H), radius: p.Radius * scale, color: p.Color}
	if k.surface == 0 || look != k.look {
		if err := k.draw(dev, look); err != nil {
			return err
		}
	}
	cx, cy := float32(px(p.Clip.X)), float32(px(p.Clip.Y))
	translate(k.clip, cx, cy)
	clipVisual(k.clip, float32(px(p.Clip.X+p.Clip.W))-cx, float32(px(p.Clip.Y+p.Clip.H))-cy)
	translate(k.fill, float32(px(p.Frame.X))-cx, float32(px(p.Frame.Y))-cy)
	if fresh || k.serial != p.Serial {
		k.serial = p.Serial
		if err := k.breathe(dev); err != nil {
			return err
		}
	}
	if hr := comCall(dev.dcomp, dcompDevCommit); failed(hr) {
		return hresultError("IDCompositionDevice::Commit", hr)
	}
	return nil
}

func (k *caretVisual) create(dev *composition, hwnd uintptr) error {
	k.dev = dev
	if hr := comCall(dev.dcomp, dcompDevCreateTargetForHwnd, hwnd, 1, uintptr(unsafe.Pointer(&k.target))); failed(hr) {
		return hresultError("IDCompositionDevice::CreateTargetForHwnd", hr)
	}
	for _, v := range []*uintptr{&k.clip, &k.fill} {
		if hr := comCall(dev.dcomp, dcompDevCreateVisual, uintptr(unsafe.Pointer(v))); failed(hr) {
			return hresultError("IDCompositionDevice::CreateVisual", hr)
		}
	}
	if hr := comCall(dev.dcomp, dcompDevCreateEffectGroup, uintptr(unsafe.Pointer(&k.effect))); failed(hr) {
		return hresultError("IDCompositionDevice::CreateEffectGroup", hr)
	}
	if hr := comCall(k.fill, dcompVisualSetEffect, k.effect); failed(hr) {
		return hresultError("IDCompositionVisual::SetEffect", hr)
	}
	if hr := comCall(k.clip, dcompVisualAddVisual, k.fill, 1, 0); failed(hr) {
		return hresultError("IDCompositionVisual::AddVisual", hr)
	}
	if hr := comCall(k.target, dcompTargetSetRoot, k.clip); failed(hr) {
		return hresultError("IDCompositionTarget::SetRoot", hr)
	}
	return nil
}

func (k *caretVisual) draw(dev *composition, look caretLook) error {
	release(k.surface)
	k.surface = 0
	pix, w, h := look.pixels()
	if len(pix) == 0 {
		return nil
	}
	if hr := comCall(dev.dcomp, dcompDevCreateSurface, uintptr(w), uintptr(h), dxgiFormatB8G8R8A8, dxgiAlphaPremultiplied,
		uintptr(unsafe.Pointer(&k.surface))); failed(hr) {
		return hresultError("IDCompositionDevice::CreateSurface", hr)
	}
	if err := dev.upload(k.surface, pix, w, h); err != nil {
		return err
	}
	if hr := comCall(k.fill, dcompVisualSetContent, k.surface); failed(hr) {
		return hresultError("IDCompositionVisual::SetContent", hr)
	}
	k.look = look
	return nil
}

// pixels draws the caret, top-down rows of premultiplied BGRA. It is a few
// pixels wide, so each counts the part of 8 by 8 points in it that lie in
// the caret.
func (l caretLook) pixels() (px []uint32, w, h int32) {
	w, h = int32(math.Ceil(l.w)), int32(math.Ceil(l.h))
	if w <= 0 || h <= 0 {
		return nil, 0, 0
	}
	r := min(max(l.radius, 0), l.w/2, l.h/2)
	in := func(x, y float64) bool {
		if x > l.w || y > l.h {
			return false
		}
		dx, dy := max(r-x, x-(l.w-r), 0), max(r-y, y-(l.h-r), 0)
		return dx*dx+dy*dy <= r*r || dx == 0 || dy == 0
	}
	px = make([]uint32, int(w)*int(h))
	for i := range px {
		n := uint32(0)
		for j := range 64 {
			x := float64(i%int(w)) + (float64(j%8)+0.5)/8
			y := float64(i/int(w)) + (float64(j/8)+0.5)/8
			if in(x, y) {
				n++
			}
		}
		c := l.color
		px[i] = over(rgba{c.R, c.G, c.B, c.A}, (n*255+32)/64, rgba{})
	}
	return px, w, h
}

// breathe has DirectComposition fade the caret as k.p says, from the next
// commit.
func (k *caretVisual) breathe(dev *composition) error {
	p := k.p
	segments := breathing(p)
	if len(segments) == 0 {
		comCallFloat32(k.effect, dcompEffectGroupSetOpacity, 1)
		return nil
	}
	var a uintptr
	if hr := comCall(dev.dcomp, dcompDevCreateAnimation, uintptr(unsafe.Pointer(&a))); failed(hr) {
		return hresultError("IDCompositionDevice::CreateAnimation", hr)
	}
	defer release(a)
	for _, c := range segments {
		if hr := animMethod[func(uintptr, float64, float32, float32, float32, float32) uintptr](a, dcompAnimAddCubic)(a, c.begin.Seconds(), c.k[0], c.k[1], c.k[2], c.k[3]); failed(hr) {
			return hresultError("IDCompositionAnimation::AddCubic", hr)
		}
	}
	cycle := p.Lit + p.Fade + p.Dark + p.Fade
	if p.Cycles > 1 {
		if hr := animMethod[func(uintptr, float64, float64) uintptr](a, dcompAnimAddRepeat)(a, cycle.Seconds(), cycle.Seconds()); failed(hr) {
			return hresultError("IDCompositionAnimation::AddRepeat", hr)
		}
	}
	if hr := animMethod[func(uintptr, float64, float32) uintptr](a, dcompAnimEnd)(a, (cycle * time.Duration(p.Cycles)).Seconds(), 1); failed(hr) {
		return hresultError("IDCompositionAnimation::End", hr)
	}
	if hr := comCall(k.effect, dcompEffectGroupSetOpacityAnimation, a); failed(hr) {
		return hresultError("IDCompositionEffectGroup::SetOpacity", hr)
	}
	return nil
}

// cubic is a part of an animation from begin on: k[0] + k[1]t + k[2]t² +
// k[3]t³, t seconds after it.
type cubic struct {
	begin time.Duration
	k     [4]float32
}

// breathing returns a cycle of the caret's opacity as p has it, eased at
// both ends of each fade, or none if it does not fade.
func breathing(p *platform.CaretPlacement) []cubic {
	if p.Cycles <= 0 || p.Fade <= 0 {
		return nil
	}
	f := p.Fade.Seconds()
	two, three := float32(3/(f*f)), float32(2/(f*f*f))
	return []cubic{
		{0, [4]float32{1}},
		{p.Lit, [4]float32{1, 0, -two, three}},
		{p.Lit + p.Fade, [4]float32{}},
		{p.Lit + p.Fade + p.Dark, [4]float32{0, 0, two, -three}},
	}
}

var animMethods sync.Map // method entry → func of its signature

// animMethod returns method i of obj, whose arguments are floating point
// (comCallFloat).
func animMethod[F any](obj uintptr, i int) F {
	fn := *(*uintptr)(unsafe.Add(native(*(*uintptr)(native(obj))), i*int(unsafe.Sizeof(uintptr(0)))))
	m, ok := animMethods.Load(fn)
	if !ok {
		var call F
		purego.RegisterFunc(&call, fn)
		m, _ = animMethods.LoadOrStore(fn, call)
	}
	return m.(F)
}

// free takes the caret off the window, and its target with it, which has
// the window composed with others while it is there.
func (k *caretVisual) free() {
	if k.dev == nil {
		return
	}
	if k.target != 0 && k.dev.dcomp != 0 {
		comCall(k.target, dcompTargetSetRoot, 0)
		comCall(k.dev.dcomp, dcompDevCommit)
	}
	for _, p := range []*uintptr{&k.surface, &k.effect, &k.fill, &k.clip, &k.target} {
		if *p != 0 {
			release(*p)
			*p = 0
		}
	}
	k.dev = nil
}
