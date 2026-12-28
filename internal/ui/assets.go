package ui

import (
	_ "embed"
	"runtime"
	"sync"

	"github.com/egoist/mygo/ui"
)

//go:embed assets/tray_darwin.png
var trayDarwinPNG []byte

//go:embed assets/tray_windows.png
var trayWindowsPNG []byte

//go:embed assets/app_icon.png
var appIconPNG []byte

var (
	appIconOnce   sync.Once
	appIconBitmap *ui.Bitmap
)

// TrayIcon returns the platform-appropriate tray/status-bar icon PNG.
func TrayIcon() []byte {
	if runtime.GOOS == "darwin" {
		return trayDarwinPNG
	}
	return trayWindowsPNG
}

// AppIcon returns the application icon PNG for the Dock / window switcher.
func AppIcon() []byte {
	return appIconPNG
}

// AppIconBitmap lazily decodes the embedded app icon PNG for crisp in-app rendering.
func AppIconBitmap() *ui.Bitmap {
	appIconOnce.Do(func() {
		if bm, err := ui.DecodeBitmap(appIconPNG); err == nil {
			appIconBitmap = bm
		}
	})
	return appIconBitmap
}
