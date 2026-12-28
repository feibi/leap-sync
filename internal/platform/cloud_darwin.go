//go:build darwin

package platform

import (
	"os"
	"path/filepath"
	"strings"
)

// DetectCloudRoots scans standard macOS CloudStorage and iCloud Drive locations.
func DetectCloudRoots() CloudRoots {
	home, _ := os.UserHomeDir()
	roots := CloudRoots{Home: home}
	if home == "" {
		return roots
	}

	cloudStorage := filepath.Join(home, "Library", "CloudStorage")
	if entries, err := os.ReadDir(cloudStorage); err == nil {
		for _, e := range entries {
			if !e.IsDir() {
				continue
			}
			name := e.Name()
			full := filepath.Join(cloudStorage, name)
			if roots.OneDrive == "" && strings.HasPrefix(name, "OneDrive-") {
				roots.OneDrive = full
			}
			if roots.GDrive == "" && strings.HasPrefix(name, "GoogleDrive-") {
				for _, sub := range []string{"我的云端硬盘", "My Drive"} {
					candidate := filepath.Join(full, sub)
					if info, err := os.Stat(candidate); err == nil && info.IsDir() {
						roots.GDrive = candidate
						break
					}
				}
			}
		}
	}

	icloud := filepath.Join(home, "Library", "Mobile Documents", "com~apple~CloudDocs")
	if info, err := os.Stat(icloud); err == nil && info.IsDir() {
		roots.ICloud = icloud
	}
	return roots
}
