// Package mygo is a desktop application framework written in pure Go,
// without cgo. Each window displays native UI drawn by package ui.
//
//	mygo.NewWindow(mygo.WindowOptions{Title: "Counter", Content: ui.View(app.view)})
//
// # Threading
//
// The system's UI toolkits (AppKit, GTK, Win32) must be driven from the
// process' main thread. MyGo locks the main goroutine to the main thread
// during package initialization, so App.Run must be called from main().
// Every other function and method in this package is safe to call from any
// goroutine: calls made off the main thread are forwarded to it and wait for
// the result.
//
// Before App.Run, main sets the app up: it adds listeners
// and makes settings, such as Theme.SetSource, which apply once the app
// starts. Calls that need the running app, such as the clipboard, displays
// or dialogs, panic when main makes them before Run; other goroutines wait
// for the app to start.
//
// Event listeners (OnClose, OnFocus, ...) run on the main thread; keep them
// short and move slow work to a goroutine. Methods of bound services run on
// goroutines of their own, one per call, so they may block.
package mygo

import (
	"runtime"

	"github.com/egoist/mygo/internal/appbackend"
	"github.com/egoist/mygo/internal/platform"
)

// Version is the MyGo version.
const Version = "1.0.0-beta.14"

func init() {
	// Cocoa, GTK and Win32 all require the UI to live on the thread that
	// started the process. Keep the main goroutine there.
	runtime.LockOSThread()
}

// backend returns the platform backend, creating it on first use, unless
// package apptest made it the fake one before (appbackend).
func backend() platform.Backend {
	appbackend.Once.Do(func() { appbackend.Backend = newBackend() })
	return appbackend.Backend
}
