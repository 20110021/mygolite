//go:build darwin && !ios

package mygo

import (
	"github.com/egoist/mygo/internal/darwin"
	"github.com/egoist/mygo/internal/platform"
)

func newBackend() platform.Backend { return darwin.New() }

func systemFileManager() platform.FileManager { return darwin.FileManager{} }

func enableNotificationSenders() { darwin.EnableNotificationSenders() }

func notificationSendersSupported(b platform.Backend) bool {
	db, ok := b.(*darwin.Backend)
	return ok && darwin.NotificationSendersSupported(db)
}

func linkNotificationImages() { darwin.LinkNotificationImages() }

func linkMenuIcons() { darwin.LinkMenuIcons() }

func linkTrayFileDrop() { darwin.LinkTrayFileDrop() }

var launchExecutable = darwin.LaunchExecutable
