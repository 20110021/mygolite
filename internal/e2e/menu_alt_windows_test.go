//go:build windows

package e2e

import (
	"testing"

	"github.com/egoist/mygo"
	win "github.com/egoist/mygo/internal/windows"
)

// Alt alone leaves the menus of a window's own menu bar, as Win32 has them
// leave: MyGo keeps it open only in the popups it shows itself, not in the
// dropdowns Windows opens from the bar.
func TestMenuBarClosesOnAlt(t *testing.T) {
	prev := mygo.App.Menu()
	defer mygo.App.SetMenu(prev)
	mygo.App.SetMenu(mygo.NewMenu([]*mygo.MenuItem{{Label: "App", Submenu: []*mygo.MenuItem{{Label: "Item"}}}}))
	w := newWindow(t, mygo.WindowOptions{Title: "Alt in the bar", Width: 400, Height: 300})
	eventually(t, "the menu bar on the window", func() bool { shown, _ := menuBarShown(w); return shown })
	if !openMenus(w, 0) {
		t.Skip("the window cannot come to the front, where the keyboard types")
	}
	defer closeMenus() // whatever failed: the menus' loop would hold the tests after
	// openMenus enters the bar from another goroutine: a key typed before
	// its loop starts goes to the window, or to its page, not to the bar.
	eventually(t, "the keyboard in the menu bar", func() bool { return inMenuLoop(w) })
	// A Down in the bar opens its first menu, a menu of Windows'. The page,
	// another process's window, would read some of the keys typed in the
	// menus, had the bar not taken the keyboard from it.
	mygo.RunOnMain(func() { win.TestPressKeys(0x28) }) // VK_DOWN
	eventually(t, "the first menu of the bar open", func() bool { menus, _ := popupMenus(); return len(menus) > 0 })
	mygo.RunOnMain(func() { win.TestPressKeys(0x12) }) // VK_MENU
	eventually(t, "Alt to close the menu of the bar", func() bool { menus, _ := popupMenus(); return len(menus) == 0 })
}
