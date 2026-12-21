//go:build darwin && !ios && mygo_appstore

package darwin

// appStore reports a build for the Mac App Store.
const appStore = true

func cornerWindowClass(cls string) string { return cls }
func (*window) invalidateCorners()        {}

// Empty selectors make respondsTo take the public fallback.
const (
	selCornerRadii  = ""
	selCornerRadius = ""
)

// AppKit's.
const (
	spiWantsKeyDownForEvent   = ""
	spiCornerRadius           = ""
	spiSetForceMainAppearance = ""
	spiHasActiveAppearance    = ""
	spiHighlightItem          = ""

	spiBusyButClickableCursor               = ""
	spiWaitCursor                           = ""
	spiHelpCursor                           = ""
	spiZoomInCursor                         = ""
	spiZoomOutCursor                        = ""
	spiCellCursor                           = ""
	spiWindowResizeNorthWestSouthEastCursor = ""
	spiWindowResizeNorthEastSouthWestCursor = ""
)
