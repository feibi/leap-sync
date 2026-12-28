package store

import (
	"path/filepath"
	"testing"

	"leap-sync/internal/model"
	"leap-sync/internal/platform"
)

func TestPortableExportImportRoundtrip(t *testing.T) {
	macRoots := platform.CloudRoots{
		Home:     "/Users/alice",
		OneDrive: "/Users/alice/Library/CloudStorage/OneDrive-Personal",
		GDrive:   "/Users/alice/Library/CloudStorage/GoogleDrive-alice/My Drive",
		ICloud:   "/Users/alice/Library/Mobile Documents/com~apple~CloudDocs",
	}

	st1, err := Open(filepath.Join(t.TempDir(), "s1.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer st1.Close()

	_, err = st1.UpsertRule(model.SyncRule{
		Name:       "dotfiles",
		Type:       model.RuleFolder,
		SourcePath: filepath.Join(macRoots.Home, ".config", "app"),
		Enabled:    true,
		Targets: []model.SyncTarget{
			{Label: "OneDrive", TargetPath: filepath.Join(macRoots.OneDrive, "app"), Enabled: true},
			{Label: "iCloud", TargetPath: filepath.Join(macRoots.ICloud, "app"), Enabled: true},
		},
	})
	if err != nil {
		t.Fatal(err)
	}

	exported, err := st1.ExportPortable(macRoots)
	if err != nil {
		t.Fatal(err)
	}
	if len(exported.Rules) != 1 {
		t.Fatalf("expected 1 rule, got %d", len(exported.Rules))
	}
	if exported.Rules[0].SourcePath != "{{HOME}}/.config/app" {
		t.Fatalf("folded source = %q", exported.Rules[0].SourcePath)
	}
	foldedTargets := map[string]string{}
	for _, tgt := range exported.Rules[0].Targets {
		foldedTargets[tgt.Label] = tgt.TargetPath
	}
	if foldedTargets["OneDrive"] != "{{ONEDRIVE}}/app" {
		t.Fatalf("folded OneDrive = %q", foldedTargets["OneDrive"])
	}
	if foldedTargets["iCloud"] != "{{ICLOUD}}/app" {
		t.Fatalf("folded iCloud = %q", foldedTargets["iCloud"])
	}

	st2, err := Open(filepath.Join(t.TempDir(), "s2.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer st2.Close()

	winLikeRoots := platform.CloudRoots{
		Home:     "/Users/bob",
		OneDrive: "/mnt/onedrive",
		GDrive:   "/mnt/gdrive",
		ICloud:   "/mnt/icloud",
	}
	if err := st2.ImportPortable(exported, winLikeRoots); err != nil {
		t.Fatal(err)
	}
	rules, err := st2.ListRules()
	if err != nil || len(rules) != 1 {
		t.Fatalf("import failed: len=%d err=%v", len(rules), err)
	}
	if rules[0].SourcePath != filepath.Join(winLikeRoots.Home, ".config", "app") {
		t.Fatalf("expanded source = %q", rules[0].SourcePath)
	}
	expandedTargets := map[string]string{}
	for _, tgt := range rules[0].Targets {
		expandedTargets[tgt.Label] = tgt.TargetPath
	}
	if expandedTargets["OneDrive"] != filepath.Join(winLikeRoots.OneDrive, "app") {
		t.Fatalf("expanded OneDrive = %q", expandedTargets["OneDrive"])
	}
	if expandedTargets["iCloud"] != filepath.Join(winLikeRoots.ICloud, "app") {
		t.Fatalf("expanded iCloud = %q", expandedTargets["iCloud"])
	}
}
