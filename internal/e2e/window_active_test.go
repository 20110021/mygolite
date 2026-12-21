//go:build !js

package e2e

import (
	"testing"

	"github.com/egoist/mygo"
)

// TestMaterialFollowsActive checks the state of macOS's materials: a
// window's follows whether it is active, as AppKit's sidebars do, while
// panels, flyouts and a window SetActiveAppearance keeps active keep
// theirs active, floating over whatever app is in front.
func TestMaterialFollowsActive(t *testing.T) {
	const follows, active = 0, 1 // NSVisualEffectState
	w := newWindow(t, mygo.WindowOptions{Width: 300, Height: 200, Vibrancy: mygo.VibrancySidebar, Transparent: true})
	state, ok := materialState(w)
	if !ok {
		t.Skip("the state of materials is macOS's")
	}
	if state != follows {
		t.Errorf("a window's material in state %d, want %d", state, follows)
	}
	panel := newWindow(t, mygo.WindowOptions{Width: 300, Height: 200, Panel: true, Vibrancy: mygo.VibrancyHUD, Transparent: true})
	fl := mygo.NewFlyout(mygo.FlyoutOptions{Parent: w, Anchor: mygo.Rectangle{X: 10, Y: 10}, Width: 200, Height: 120, Vibrancy: mygo.VibrancyPopover})
	defer fl.Destroy()
	for name, x := range map[string]*mygo.Window{"panel": panel, "flyout": fl} {
		if state, _ := materialState(x); state != active {
			t.Errorf("a %s's material in state %d, want %d", name, state, active)
		}
	}
	w.SetActiveAppearance(true)
	if state, _ := materialState(w); state != active {
		t.Errorf("kept active: state %d, want %d", state, active)
	}
	w.SetActiveAppearance(false)
	if state, _ := materialState(w); state != follows {
		t.Errorf("no longer kept active: state %d, want %d", state, follows)
	}
}
