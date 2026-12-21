//go:build linux && !android && (amd64 || arm64 || loong64) && !android

package mygo

import (
	"github.com/egoist/mygo/internal/linux"
	"github.com/egoist/mygo/internal/platform"
)

func newBackend() platform.Backend { return linux.New() }

func systemFileManager() platform.FileManager { return linux.FileManager{} }

func linkNotificationImages() { linux.LinkNotificationImages() }

func linkMenuIcons() { linux.LinkMenuIcons() }

func linkTrays() { linux.LinkTrays() }

func launchExecutable(path string, options platform.LaunchOptions, done func(error)) {
	done(linux.LaunchExecutable(path, options))
}
