//go:build windows && (amd64 || arm64)

package mygo

import (
	"github.com/egoist/mygo/internal/platform"
	win "github.com/egoist/mygo/internal/windows"
)

func newBackend() platform.Backend { return win.New() }

func systemFileManager() platform.FileManager { return win.FileManager{Post: postMain} }

func linkNotificationImages() { win.LinkNotificationImages() }

func linkMenuIcons() { win.LinkMenuIcons() }

func linkThumbBars() { win.LinkThumbBars() }

func linkBadges() { win.LinkBadges() }

func launchExecutable(path string, options platform.LaunchOptions, done func(error)) {
	done(win.LaunchExecutable(path, options))
}
