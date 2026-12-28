package platform

import (
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"
)

const MarkerFileName = ".leap-sync-marker"

// CloudRoots holds detected local cloud drive roots for path folding/expanding.
type CloudRoots struct {
	Home     string
	OneDrive string
	GDrive   string
	ICloud   string
}

type rootVar struct {
	token string
	path  string
}

func (r CloudRoots) orderedVars() []rootVar {
	vars := []rootVar{
		{"{{ONEDRIVE}}", r.OneDrive},
		{"{{GDRIVE}}", r.GDrive},
		{"{{ICLOUD}}", r.ICloud},
		{"{{HOME}}", r.Home},
	}
	var out []rootVar
	for _, v := range vars {
		if v.path != "" {
			out = append(out, rootVar{token: v.token, path: filepath.Clean(v.path)})
		}
	}
	// Longest path first so nested cloud roots fold before HOME.
	sort.Slice(out, func(i, j int) bool {
		return len(out[i].path) > len(out[j].path)
	})
	return out
}

// FoldPath replaces known platform roots with portable {{VAR}} tokens.
func FoldPath(raw string, roots CloudRoots) string {
	clean := filepath.Clean(raw)
	for _, v := range roots.orderedVars() {
		if clean == v.path {
			return v.token
		}
		prefix := v.path + string(filepath.Separator)
		if strings.HasPrefix(clean, prefix) {
			rel := strings.TrimPrefix(clean, prefix)
			return v.token + "/" + filepath.ToSlash(rel)
		}
	}
	return filepath.ToSlash(clean)
}

// ExpandPath replaces portable {{VAR}} tokens with local platform paths.
func ExpandPath(portable string, roots CloudRoots) string {
	replacements := []rootVar{
		{"{{ONEDRIVE}}", roots.OneDrive},
		{"{{GDRIVE}}", roots.GDrive},
		{"{{ICLOUD}}", roots.ICloud},
		{"{{HOME}}", roots.Home},
	}
	for _, v := range replacements {
		if v.path == "" {
			continue
		}
		if portable == v.token {
			return filepath.Clean(v.path)
		}
		if strings.HasPrefix(portable, v.token+"/") {
			rel := strings.TrimPrefix(portable, v.token+"/")
			return filepath.Join(v.path, filepath.FromSlash(rel))
		}
	}
	return filepath.FromSlash(portable)
}

// CheckFolderTarget validates that a folder target is mounted, readable, and has its marker file.
// When initialize is true and the marker is absent in an existing writable directory, it creates the marker.
func CheckFolderTarget(dir string, initialized bool, initialize bool) (createdMarker bool, err error) {
	info, err := os.Stat(dir)
	if err != nil {
		return false, fmt.Errorf("target dir inaccessible: %w", err)
	}
	if !info.IsDir() {
		return false, fmt.Errorf("target path is not a directory: %s", dir)
	}
	entries, err := os.ReadDir(dir)
	if err != nil {
		return false, fmt.Errorf("target dir unreadable: %w", err)
	}
	_ = entries

	markerPath := filepath.Join(dir, MarkerFileName)
	if _, err := os.Stat(markerPath); err == nil {
		return false, nil
	}
	if initialized && !initialize {
		return false, fmt.Errorf("missing anchor file %s (drive may be unmounted or replaced)", MarkerFileName)
	}
	if err := os.WriteFile(markerPath, []byte("leap-sync-anchor\n"), 0o644); err != nil {
		return false, fmt.Errorf("failed to create anchor file: %w", err)
	}
	return true, nil
}

// CheckFileTarget validates that a file target's parent directory and cloud mount root are accessible.
func CheckFileTarget(filePath string, roots CloudRoots) error {
	parent := filepath.Dir(filePath)
	info, err := os.Stat(parent)
	if err != nil {
		return fmt.Errorf("target parent dir inaccessible: %w", err)
	}
	if !info.IsDir() {
		return fmt.Errorf("target parent is not a directory: %s", parent)
	}
	if _, err := os.ReadDir(parent); err != nil {
		return fmt.Errorf("target parent dir unreadable: %w", err)
	}
	if mountRoot := findOwningCloudRoot(filePath, roots); mountRoot != "" {
		if _, err := os.Stat(mountRoot); err != nil {
			return fmt.Errorf("cloud root unmounted: %w", err)
		}
	}
	return nil
}

func findOwningCloudRoot(p string, roots CloudRoots) string {
	clean := filepath.Clean(p)
	for _, v := range roots.orderedVars() {
		if v.token == "{{HOME}}" {
			continue
		}
		if clean == v.path || strings.HasPrefix(clean, v.path+string(filepath.Separator)) {
			return v.path
		}
	}
	return ""
}
