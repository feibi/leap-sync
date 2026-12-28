package platform

import (
	"os"
	"path/filepath"
	"testing"
)

func TestFoldAndExpandPath(t *testing.T) {
	roots := CloudRoots{
		Home:     filepath.Join(string(os.PathSeparator), "Users", "alice"),
		OneDrive: filepath.Join(string(os.PathSeparator), "Users", "alice", "Library", "CloudStorage", "OneDrive-Personal"),
		GDrive:   filepath.Join(string(os.PathSeparator), "Users", "alice", "Library", "CloudStorage", "GoogleDrive-alice", "My Drive"),
		ICloud:   filepath.Join(string(os.PathSeparator), "Users", "alice", "Library", "Mobile Documents", "com~apple~CloudDocs"),
	}

	cases := []struct {
		raw      string
		portable string
	}{
		{filepath.Join(roots.OneDrive, "docs", "note.md"), "{{ONEDRIVE}}/docs/note.md"},
		{filepath.Join(roots.GDrive, "cfg"), "{{GDRIVE}}/cfg"},
		{filepath.Join(roots.ICloud, "sync"), "{{ICLOUD}}/sync"},
		{filepath.Join(roots.Home, ".config", "app.json"), "{{HOME}}/.config/app.json"},
		{roots.OneDrive, "{{ONEDRIVE}}"},
	}

	for _, tc := range cases {
		folded := FoldPath(tc.raw, roots)
		if folded != tc.portable {
			t.Fatalf("FoldPath(%q) = %q, want %q", tc.raw, folded, tc.portable)
		}
		expanded := ExpandPath(folded, roots)
		if filepath.Clean(expanded) != filepath.Clean(tc.raw) {
			t.Fatalf("ExpandPath(%q) = %q, want %q", folded, expanded, tc.raw)
		}
	}
}

func TestCheckFolderTargetAnchor(t *testing.T) {
	dir := t.TempDir()

	created, err := CheckFolderTarget(dir, false, true)
	if err != nil {
		t.Fatalf("first init failed: %v", err)
	}
	if !created {
		t.Fatalf("expected marker file to be created")
	}

	created, err = CheckFolderTarget(dir, true, false)
	if err != nil {
		t.Fatalf("expected marker present to pass: %v", err)
	}
	if created {
		t.Fatalf("marker already existed")
	}

	if err := os.Remove(filepath.Join(dir, MarkerFileName)); err != nil {
		t.Fatal(err)
	}
	if _, err := CheckFolderTarget(dir, true, false); err == nil {
		t.Fatalf("expected error when initialized target loses anchor file")
	}
}
