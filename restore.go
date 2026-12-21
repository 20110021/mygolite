package mygo

import (
	"os"
	"path/filepath"
	"time"

	"github.com/egoist/mygo/internal/keepstate"
)

// What OnSaveState gives goes in a file of the app's, which the next launch
// reads and removes unless the host says it was not ended by the system.

func restorationFile() (string, error) {
	dir, err := App.Path(PathUserData)
	if err != nil {
		return "", err
	}
	return filepath.Join(dir, "restoration.state"), nil
}

// inDevelopment reports whether mygo dev runs the app, which it restarts as the
// code changes: the app comes back as it was, as hot restart keeps it.
func inDevelopment() bool { return launchedByDev() }

// keepStateInDevelopment keeps what the app gives every second, as mygo dev ends
// the app without a word.
func (a *Application) keepStateInDevelopment() {
	if !inDevelopment() {
		return
	}
	a.mu.Lock()
	if a.keepingState {
		a.mu.Unlock()
		return
	}
	a.keepingState = true
	a.mu.Unlock()
	a.WhenReady(func() {
		go func() {
			for range time.Tick(time.Second) {
				if !postMain(a.writeState) {
					return
				}
			}
		}()
	})
}

// writeState keeps what the app gives, under mygo dev.
func (a *Application) writeState() {
	a.mu.Lock()
	save := a.saveState
	a.mu.Unlock()
	if save == nil {
		return
	}
	if !inDevelopment() {
		return
	}
	data := save()
	path, err := restorationFile()
	if err != nil {
		return
	}
	if len(data) == 0 {
		os.Remove(path)
		return
	}
	if os.MkdirAll(filepath.Dir(path), 0o755) != nil {
		return
	}
	tmp := path + ".tmp"
	if os.WriteFile(tmp, data, 0o600) == nil {
		os.Rename(tmp, path)
	}
}

// restoredState reads what was kept, once.
func restoredState() []byte {
	needsApp("App.RestoredState")
	path, err := restorationFile()
	if err != nil {
		return nil
	}
	if !inDevelopment() {
		return nil
	}
	data, err := os.ReadFile(path)
	if err != nil {
		return nil
	}
	return data
}

// KeepState has the app come back with v as it was, across the restarts of mygo
// dev and as the system ends the app in the background: v, a pointer, is written
// down whole as it goes, unexported fields and all, and read back as the app is
// ready. Call it before App.WhenReady opens the windows, once:
//
//	a := &app{tab: 0}
//	mygo.KeepState(a)
//
// A view's state of signals (ui.Signal) is kept as the values they hold, read back
// into the signals v has as it is ready, before the views read them; a nil signal
// stays nil.
//
// It keeps data. Functions, channels, interfaces, the standard library's structs
// but time.Time, and pointers to other packages' types stay as the program makes
// them, and so does a slice or a map of elements that hold any of those. What the
// change of the code gave another type stays as made. A pointer met a second time,
// as a list's link back, comes back nil: it keeps data, not a graph.
//
// It reads v on the main thread: change v there too, as views do, through
// Window.Update from other goroutines. A map changed on another goroutine as it
// reads would end the program, as Go does with any such map. For more control, use
// OnSaveState and RestoredState.
//
// A function, not a method of App, so that apps that don't use it don't have it.
func KeepState(v any) {
	App.OnSaveState(func() []byte {
		data, err := keepstate.Encode(v)
		if err != nil {
			return nil
		}
		return data
	})
	App.WhenReady(func() {
		if data := App.RestoredState(); data != nil {
			keepstate.Decode(data, v)
		}
	})
}
