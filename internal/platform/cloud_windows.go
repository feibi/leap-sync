//go:build windows

package platform

import (
	"os"
	"path/filepath"
)

// DetectCloudRoots scans standard Windows OneDrive, Google Drive, and iCloud Drive locations.
func DetectCloudRoots() CloudRoots {
	home, _ := os.UserHomeDir()
	roots := CloudRoots{Home: home}

	for _, envKey := range []string{"OneDrive", "OneDriveConsumer", "OneDriveCommercial"} {
		if val := os.Getenv(envKey); val != "" {
			if info, err := os.Stat(val); err == nil && info.IsDir() {
				roots.OneDrive = val
				break
			}
		}
	}

	for drive := 'C'; drive <= 'Z'; drive++ {
		prefix := string(drive) + `:\`
		for _, name := range []string{"我的云端硬盘", "My Drive"} {
			candidate := filepath.Join(prefix, name)
			if info, err := os.Stat(candidate); err == nil && info.IsDir() {
				roots.GDrive = candidate
				break
			}
		}
		if roots.GDrive != "" {
			break
		}
	}

	if home != "" {
		icloud := filepath.Join(home, "iCloudDrive")
		if info, err := os.Stat(icloud); err == nil && info.IsDir() {
			roots.ICloud = icloud
		}
	}
	return roots
}
