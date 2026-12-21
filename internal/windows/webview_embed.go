//go:build windows && (amd64 || arm64)

package windows

import (
	"encoding/binary"
	"math"
	"slices"
	"unsafe"

	"github.com/egoist/mygo/internal/platform"
)

// EmbedView places native composition visuals below the transparent
// regions in the surface frames.
var (
	procDCompositionCreateDevice2 = systemDLL("dcomp.dll").NewProc("DCompositionCreateDevice2")

	iidIDXGISwapChain1 = guid("790a45f7-0d42-4876-983a-0a55cfe6f4aa")
)

// Vtable indices, from dcomp.h.
const (
	dcompVisualSetTransform     = 8  // IDCompositionVisual: the overload taking a D2D_MATRIX_3X2_F
	dcompVisualSetEffect        = 10 // IDCompositionVisual
	dcompVisualSetClipObject    = 13 // the overload taking an IDCompositionClip
	dcompVisualSetClip          = 14 // the overload taking a D2D_RECT_F
	dcompVisualAddVisual        = 16
	dcompVisualRemoveVisual     = 17
	dcompDevCreateRectangleClip = 24 // IDCompositionDevice
	dcompDevCreateEffectGroup   = 23 // IDCompositionDevice

	// IDCompositionEffectGroup: the overload taking a float, after the one
	// taking an animation. The group's opacity blends the sub-tree of the
	// visual it is set on with what is behind it.
	dcompEffectGroupSetOpacity = 4

	// IDCompositionRectangleClip: the overloads taking a float, each after
	// the one taking an animation; the corners' radii, x then y, from the
	// top-left, then the top-right, the bottom-left and the bottom-right.
	rectClipSetLeft          = 4
	rectClipSetTop           = 6
	rectClipSetRight         = 8
	rectClipSetBottom        = 10
	rectClipSetTopLeftRadius = 12
)

// webLayer is the tree of a surface's embedded views: a DirectComposition
// target on the surface's window that is not topmost, on a device of its
// own without a rendering device, which no GPU reset takes away.
type webLayer struct {
	dcomp, target, root uintptr
}

func newWebLayer(hwnd uintptr) (*webLayer, error) {
	if err := procDCompositionCreateDevice2.Find(); err != nil {
		return nil, err
	}
	l := &webLayer{}
	hr, _, _ := procDCompositionCreateDevice2.Call(0, uintptr(unsafe.Pointer(&iidIDCompositionDevice)), uintptr(unsafe.Pointer(&l.dcomp)))
	if failed(hr) {
		return nil, hresultError("DCompositionCreateDevice2", hr)
	}
	if hr := comCall(l.dcomp, dcompDevCreateTargetForHwnd, hwnd, 0, uintptr(unsafe.Pointer(&l.target))); failed(hr) {
		l.free()
		return nil, hresultError("IDCompositionDevice::CreateTargetForHwnd", hr)
	}
	if hr := comCall(l.dcomp, dcompDevCreateVisual, uintptr(unsafe.Pointer(&l.root))); failed(hr) {
		l.free()
		return nil, hresultError("IDCompositionDevice::CreateVisual", hr)
	}
	if hr := comCall(l.target, dcompTargetSetRoot, l.root); failed(hr) {
		l.free()
		return nil, hresultError("IDCompositionTarget::SetRoot", hr)
	}
	return l, nil
}

func (l *webLayer) visual() uintptr {
	var v uintptr
	comCall(l.dcomp, dcompDevCreateVisual, uintptr(unsafe.Pointer(&v)))
	return v
}

// effectGroup makes an effect group, whose opacity fades the sub-tree of
// the visual it is set on over what is behind it.
func (l *webLayer) effectGroup() uintptr {
	var g uintptr
	comCall(l.dcomp, dcompDevCreateEffectGroup, uintptr(unsafe.Pointer(&g)))
	return g
}

func (l *webLayer) commit() { comCall(l.dcomp, dcompDevCommit) }

func (l *webLayer) free() {
	for _, p := range []*uintptr{&l.root, &l.target, &l.dcomp} {
		release(*p)
		*p = 0
	}
}

// translate moves a visual by x, y pixels.
func translate(visual uintptr, x, y float32) { place(visual, x, y, 1, 1) }

// place scales a visual by sx, sy, then moves it by x, y pixels.
func place(visual uintptr, x, y, sx, sy float32) {
	m := [6]float32{sx, 0, 0, sy, x, y} // D2D_MATRIX_3X2_F
	comCall(visual, dcompVisualSetTransform, uintptr(unsafe.Pointer(&m)))
}

// roundCorners cuts the web view w's visual to the rectangle from 0, 0 to
// width, height pixels, its corners of radii from the top-left clockwise,
// or takes the cut away without radii.
func (w *window) roundCorners(l *webLayer, width, height float32, radii [4]float32) {
	w.roundCornersXY(l, width, height, radii, radii)
}

// roundCornersXY cuts w.webVis in its local space with separate x and y corner
// radii (used when webVis has a non-unit scale, such as an embedded swap chain).
func (w *window) roundCornersXY(l *webLayer, width, height float32, rx, ry [4]float32) {
	if rx == [4]float32{} && ry == [4]float32{} {
		if w.corners != 0 {
			comCall(w.webVis, dcompVisualSetClipObject, 0)
			release(w.corners)
			w.corners = 0
		}
		return
	}
	if w.corners == 0 {
		if failed(comCall(l.dcomp, dcompDevCreateRectangleClip, uintptr(unsafe.Pointer(&w.corners)))) {
			w.corners = 0
			return
		}
		comCall(w.webVis, dcompVisualSetClipObject, w.corners)
	}
	c := w.corners
	comCallFloat32(c, rectClipSetLeft, 0)
	comCallFloat32(c, rectClipSetTop, 0)
	comCallFloat32(c, rectClipSetRight, width)
	comCallFloat32(c, rectClipSetBottom, height)
	// The setters' order goes around by the bottom-left first.
	order := [4]int{0, 1, 3, 2}
	for i, idx := range order {
		comCallFloat32(c, rectClipSetTopLeftRadius+4*i, rx[idx])   // x
		comCallFloat32(c, rectClipSetTopLeftRadius+4*i+2, ry[idx]) // y
	}
}

// clipVisual clips a visual to its rectangle from 0, 0 to w, h pixels.
func clipVisual(visual uintptr, w, h float32) {
	r := [4]float32{0, 0, w, h} // D2D_RECT_F: left, top, right, bottom
	comCall(visual, dcompVisualSetClip, uintptr(unsafe.Pointer(&r)))
}

// ensureWebLayer makes the DirectComposition layer of the surface, the first
// view shown through it needing one.
func (s *surface) ensureWebLayer() error {
	if s.layer != nil {
		return nil
	}
	l, err := newWebLayer(s.hwnd)
	if err != nil {
		return err
	}
	s.layer = l
	if !s.w.noRedirect {
		// The frames show through DirectComposition from now on, over
		// the web views, with their alpha: the content makes its
		// renderer again (Native), and frames drawn in memory go
		// through the compositor.
		s.send(platform.SurfaceEvent{Kind: platform.SurfaceRenew})
		procInvalidateRectW.Call(s.hwnd, 0, 0)
	}
	return nil
}

// Composition visuals have no keyboard input.
func (*window) TabInto(bool) {}

// PlaceWebViews shows the window's web views where the content shows
// them, in its paint order under the surface's frames, and hides the
// others.
func (s *surface) PlaceWebViews(views []platform.WebViewPlacement) {
	if s.w.closed || s.layer == nil {
		return
	}
	var shown []*window
	for _, p := range views {
		if v, ok := p.WebView.(*window); ok && v.host == s.w && !v.closed {
			v.placement = p
			v.placement.Covers = nil
			shown = append(shown, v)
		}
	}
	if !slices.Equal(shown, s.stacked) {
		// The visuals of those shown, in the order painted.
		comCall(s.layer.root, dcompVisualRemoveAllVisuals)
		prev := uintptr(0)
		for _, v := range shown {
			comCall(s.layer.root, dcompVisualAddVisual, v.clipVis, 1, prev)
			prev = v.clipVis
		}
		s.stacked = shown
	}
	for _, v := range s.w.webViews {
		v.placeEmbedded()
	}
	s.layer.commit()
}

const dcompVisualRemoveAllVisuals = 18

// dxgiSwapChain1GetDesc1 is the vtable slot for IDXGISwapChain1::GetDesc1
// (IUnknown 0..2, IDXGIObject 3..6, IDXGIDeviceSubObject 7, IDXGISwapChain 8..17, GetDesc1 18).
const dxgiSwapChain1GetDesc1 = 18

func (w *window) placeEmbedded() {
	s := w.host.surface
	if s == nil {
		return
	}
	k := float64(s.dpi()) / 96
	px := func(v float64) float32 { return float32(math.Round(v * k)) }
	f, c := w.placement.Frame, w.placement.Clip
	cx, cy := px(c.X), px(c.Y)
	fx, fy := px(f.X), px(f.Y)
	clipVisual(w.clipVis, px(c.X+c.W)-cx, px(c.Y+c.H)-cy)
	translate(w.clipVis, cx, cy)
	// The placement's opacity fades the page itself, over what is behind
	// the window too, as a flyout over a parent left live: an effect group
	// composes the clip visual's sub-tree, the page, to a surface of its
	// own, blended by its opacity with what is behind it.
	if o := w.placement.Opacity; o < 1 {
		if w.effect == 0 {
			w.effect = s.layer.effectGroup()
		}
		if w.effect != 0 {
			comCallFloat32(w.effect, dcompEffectGroupSetOpacity, float32(o))
			comCall(w.clipVis, dcompVisualSetEffect, w.effect)
		}
	} else if w.effect != 0 {
		comCall(w.clipVis, dcompVisualSetEffect, 0)
	}
	// The page lays out at its size, which its visual shows scaled to its
	// frame, if a transform of the content scales it.
	width, height := px(f.X+f.W)-fx, px(f.Y+f.H)-fy
	at, scale := [2]float32{fx, fy}, [2]float32{1, 1}
	// Foreign composition content (such as an IDXGISwapChain1) is scaled
	// from its physical buffer size to the element's physical rect.
	if bw, bh := w.contentSize(); bw > 0 && bh > 0 {
		scale = [2]float32{width / float32(bw), height / float32(bh)}
	}
	var radii [4]float32
	for i, r := range w.placement.Radii {
		radii[i] = float32(r * k)
	}
	place(w.webVis, at[0]-cx, at[1]-cy, scale[0], scale[1])
	if scale[0] > 0 && scale[1] > 0 {
		var rx, ry [4]float32
		for i, r := range radii {
			rx[i] = r / scale[0]
			ry[i] = r / scale[1]
		}
		w.roundCornersXY(s.layer, width/scale[0], height/scale[1], rx, ry)
		return
	}
	w.roundCorners(s.layer, width, height, radii)
}

// contentSize returns the pixel size of the content (an IDXGISwapChain1) shown
// in webVis, or 0 when the content is not a swap chain or cannot be queried.
func (w *window) contentSize() (int32, int32) {
	if w.content == 0 {
		return 0, 0
	}
	sc1 := queryInterface(w.content, &iidIDXGISwapChain1)
	if sc1 == 0 {
		return 0, 0
	}
	defer release(sc1)
	// DXGI_SWAP_CHAIN_DESC1 is 48 bytes on both 32-bit and 64-bit Windows;
	// its first two UINT fields are Width and Height.
	var desc [48]byte
	if failed(comCall(sc1, dxgiSwapChain1GetDesc1, uintptr(unsafe.Pointer(&desc[0])))) {
		return 0, 0
	}
	return int32(binary.LittleEndian.Uint32(desc[0:4])), int32(binary.LittleEndian.Uint32(desc[4:8]))
}

// top returns the window that shows w: its host for a web view.
func (w *window) top() *window {
	if w.host != nil {
		return w.host
	}
	return w
}

// closeWebView closes a web view: by Close, or as its window closes.
func (w *window) closeWebView() {
	if w.closed {
		return
	}
	w.closed = true
	h := w.host
	s := h.surface
	if w.content != 0 {
		if w.webVis != 0 {
			comCall(w.webVis, dcompVisualSetContent, 0)
		}
		release(w.content)
		w.content = 0
	}
	if s != nil {
		if i := slices.Index(s.stacked, w); i >= 0 && s.layer != nil {
			comCall(s.layer.root, dcompVisualRemoveVisual, w.clipVis)
			s.stacked = slices.Delete(slices.Clone(s.stacked), i, i+1)
			s.layer.commit()
		}
	}
	release(w.corners)
	release(w.webVis)
	release(w.clipVis)
	release(w.effect)
	w.corners, w.webVis, w.clipVis, w.effect = 0, 0, 0, 0
	h.webViews = slices.DeleteFunc(h.webViews, func(v *window) bool { return v == w })
}

// closeWebViews closes the web views of a window that closes, and frees
// the tree that held them.
func (w *window) closeWebViews() {
	for len(w.webViews) > 0 {
		w.webViews[len(w.webViews)-1].closeWebView()
	}
	if s := w.surface; s != nil && s.layer != nil {
		s.layer.free()
		s.layer = nil
	}
}
