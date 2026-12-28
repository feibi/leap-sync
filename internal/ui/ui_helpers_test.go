package ui

import (
	"bytes"
	"testing"
	"time"

	"leap-sync/internal/model"
	"leap-sync/internal/platform"
)

func TestTrayIconIsValidPNG(t *testing.T) {
	data := TrayIcon()
	pngMagic := []byte{0x89, 'P', 'N', 'G', '\r', '\n', 0x1a, '\n'}
	if !bytes.HasPrefix(data, pngMagic) {
		t.Fatalf("TrayIcon() did not return a valid PNG (len=%d)", len(data))
	}
}

func TestClassifyCloudType(t *testing.T) {
	roots := platform.CloudRoots{
		Home:     "/Users/demo",
		OneDrive: "/Users/demo/Library/CloudStorage/OneDrive-Personal",
		GDrive:   "/Users/demo/Library/CloudStorage/GoogleDrive-me/My Drive",
		ICloud:   "/Users/demo/Library/Mobile Documents/com~apple~CloudDocs",
	}
	cases := []struct {
		label string
		path  string
		want  CloudKind
	}{
		{"备份A", roots.OneDrive + "/notes", CloudOneDrive},
		{"备份B", roots.GDrive + "/notes", CloudGDrive},
		{"备份C", roots.ICloud + "/notes", CloudICloud},
		{"My OneDrive", "/Volumes/ext/od", CloudOneDrive},
		{"Google Drive", "/Volumes/ext/gd", CloudGDrive},
		{"iCloud 同步", "/Volumes/ext/ic", CloudICloud},
		{"NAS", "/Volumes/nas/share", CloudLocal},
	}
	for _, tc := range cases {
		if got := classifyCloudType(tc.label, tc.path, roots); got != tc.want {
			t.Errorf("classifyCloudType(%q, %q) = %q, want %q", tc.label, tc.path, got, tc.want)
		}
	}
}

func TestFilteredLogsByCloudLevelAndSearch(t *testing.T) {
	roots := platform.CloudRoots{
		OneDrive: "/od",
		GDrive:   "/gd",
		ICloud:   "/ic",
	}
	rules := []model.SyncRule{
		{
			ID:   "r1",
			Name: "dotfiles",
			Type: model.RuleFolder,
			Targets: []model.SyncTarget{
				{ID: "t1", Label: "OneDrive", TargetPath: "/od/dotfiles", Enabled: true},
				{ID: "t2", Label: "Google Drive", TargetPath: "/gd/dotfiles", Enabled: true},
				{ID: "t3", Label: "NAS", TargetPath: "/nas/dotfiles", Enabled: true},
			},
		},
	}
	now := time.Now()
	logs := []model.SyncLogEntry{
		{ID: 1, RuleID: "r1", TargetID: "t1", Level: model.LogInfo, Message: "synced a.txt", CreatedAt: now},
		{ID: 2, RuleID: "r1", TargetID: "t2", Level: model.LogWarn, Message: "offline skipped", CreatedAt: now},
		{ID: 3, RuleID: "r1", TargetID: "t3", Level: model.LogError, Message: "permission denied", CreatedAt: now},
		{ID: 4, RuleID: "", TargetID: "", Level: model.LogInfo, Message: "scheduler started", CreatedAt: now},
	}

	gotOD := filteredLogs(logs, rules, roots, 0, CloudOneDrive, "")
	if len(gotOD) != 1 || gotOD[0].ID != 1 {
		t.Fatalf("expected only log 1 for OneDrive, got %+v", gotOD)
	}
	gotGDWarn := filteredLogs(logs, rules, roots, 2, CloudGDrive, "offline")
	if len(gotGDWarn) != 1 || gotGDWarn[0].ID != 2 {
		t.Fatalf("expected only log 2 for GDrive warn+search, got %+v", gotGDWarn)
	}
	gotLocal := filteredLogs(logs, rules, roots, 3, CloudLocal, "")
	if len(gotLocal) != 1 || gotLocal[0].ID != 3 {
		t.Fatalf("expected only log 3 for Local error, got %+v", gotLocal)
	}
	gotAll := filteredLogs(logs, rules, roots, 0, CloudAll, "")
	if len(gotAll) != 4 {
		t.Fatalf("expected all 4 logs, got %d", len(gotAll))
	}
}

func TestBuildActivityBarsAndCloudHealth(t *testing.T) {
	roots := platform.CloudRoots{OneDrive: "/od", GDrive: "/gd"}
	rules := []model.SyncRule{
		{
			ID:      "r1",
			Name:    "docs",
			Type:    model.RuleFolder,
			Enabled: true,
			Targets: []model.SyncTarget{
				{ID: "t1", Label: "OneDrive", TargetPath: "/od/docs", Enabled: true, Status: model.StatusIdle},
				{ID: "t2", Label: "Google Drive", TargetPath: "/gd/docs", Enabled: true, Status: model.StatusOffline},
			},
		},
		{
			ID:      "r2",
			Name:    "sparkle",
			Type:    model.RuleFile,
			Enabled: true,
			Targets: []model.SyncTarget{
				{ID: "t3", Label: "OneDrive", TargetPath: "/od/sparkle", Enabled: true, Status: model.StatusIdle},
			},
		},
	}
	logs := []model.SyncLogEntry{
		{ID: 1, RuleID: "r1"},
		{ID: 2, RuleID: "r1"},
		{ID: 3, RuleID: "r2"},
	}

	bars, total, empty := buildActivityBars(rules, logs, 0)
	if empty || total != 3 || len(bars) != 2 {
		t.Fatalf("unexpected bars result: total=%d empty=%v len=%d", total, empty, len(bars))
	}
	if !bars[0].active || bars[0].ruleID != "r1" || bars[0].count != 2 {
		t.Fatalf("expected r1 to be active top bar, got %+v", bars[0])
	}

	// Single-file filter
	fBars, fTotal, fEmpty := buildActivityBars(rules, logs, 2)
	if fEmpty || fTotal != 1 || len(fBars) != 1 || fBars[0].ruleID != "r2" {
		t.Fatalf("unexpected single-file bars: %+v total=%d empty=%v", fBars, fTotal, fEmpty)
	}

	health := buildCloudHealthStats(rules, roots)
	if len(health) != 3 {
		t.Fatalf("expected 3 primary cloud entries (no unused local), got %d", len(health))
	}
	if !health[0].detected || health[0].state != "all_ok" || health[0].healthy != 2 || health[0].total != 2 {
		t.Fatalf("expected OneDrive state=all_ok 2/2, got %+v", health[0])
	}
	if health[1].state != "warn" || health[1].warn != 1 || health[1].healthy != 0 {
		t.Fatalf("expected GDrive state=warn warn=1 healthy=0, got %+v", health[1])
	}
	if health[2].state != "unbound" || health[2].total != 0 {
		t.Fatalf("expected iCloud state=unbound, got %+v", health[2])
	}
	if cloudKindShortLabel(CloudGDrive) != "Google Drive" {
		t.Fatalf("expected Google Drive without abbreviation, got %q", cloudKindShortLabel(CloudGDrive))
	}
}

func TestCustomPresetsQuickChoicesFilterAndDefaultDir(t *testing.T) {
	dropboxRoot := t.TempDir()
	presets := []model.CustomCloudPreset{
		{ID: "preset-onedrive", Name: "OneDrive", RootPath: "/od", IconKey: "onedrive"},
		{ID: "preset-gdrive", Name: "Google Drive", RootPath: "/gd", IconKey: "gdrive"},
		{ID: "preset-icloud", Name: "iCloud Drive", RootPath: "/ic", IconKey: "icloud"},
		{ID: "p-db", Name: "Dropbox", RootPath: dropboxRoot, IconKey: "dropbox"},
		{ID: "p-nas", Name: "群晖 NAS", RootPath: "/Volumes/nas", IconKey: "nas"},
	}
	roots := platform.CloudRoots{OneDrive: "/od", GDrive: "/gd", ICloud: "/ic"}
	u := &AppUI{Roots: roots}

	inline, more := u.buildDriveQuickChoices(presets)
	if len(inline) != 3 || len(more) != 2 {
		t.Fatalf("expected 3 inline and 2 overflow choices, got %d inline / %d more", len(inline), len(more))
	}
	if more[0].label != "Dropbox" {
		t.Fatalf("expected Dropbox first in overflow, got %q", more[0].label)
	}

	// Default dialog directory should resolve to the preset's root path.
	dir := resolveTargetDefaultDir(targetFormRow{label: "Dropbox", defaultRoot: dropboxRoot}, roots, presets)
	if dir != dropboxRoot {
		t.Fatalf("expected defaultRoot %q, got %q", dropboxRoot, dir)
	}

	rules := []model.SyncRule{{
		ID:   "r1",
		Name: "notes",
		Targets: []model.SyncTarget{
			{ID: "t-db", Label: "Dropbox", TargetPath: dropboxRoot + "/notes", Enabled: true},
			{ID: "t-od", Label: "OneDrive", TargetPath: "/od/notes", Enabled: true},
		},
	}}
	logs := []model.SyncLogEntry{
		{ID: 1, RuleID: "r1", TargetID: "t-db", Level: model.LogInfo, Message: "Dropbox → 本地"},
		{ID: 2, RuleID: "r1", TargetID: "t-od", Level: model.LogInfo, Message: "本地 → OneDrive"},
	}
	got := filteredLogsWithPresets(logs, rules, roots, presets, 0, presetCloudKind("p-db"), "")
	if len(got) != 1 || got[0].ID != 1 {
		t.Fatalf("expected only Dropbox log, got %+v", got)
	}
}

func TestSeedDefaultPresetsFromExistingRules(t *testing.T) {
	roots := platform.CloudRoots{
		OneDrive: "/Users/demo/Library/CloudStorage/OneDrive-Personal",
	}
	rules := []model.SyncRule{
		{
			ID:   "r1",
			Name: "dotfiles",
			Type: model.RuleFolder,
			Targets: []model.SyncTarget{
				{ID: "t1", Label: "OneDrive", TargetPath: "/Users/demo/Library/CloudStorage/OneDrive-Personal/dotfiles"},
				{ID: "t2", Label: "Google Drive", TargetPath: "/Volumes/GD/My Drive/dotfiles"},
				{ID: "t3", Label: "iCloud Drive", TargetPath: "/Users/demo/iCloud/dotfiles"},
			},
		},
	}
	cfg := model.DefaultSettings()
	if !seedDefaultPresetsIfNeeded(rules, roots, &cfg) {
		t.Fatalf("expected seeding to run on first init")
	}
	if !cfg.PresetsInitialized || len(cfg.CustomClouds) != 3 {
		t.Fatalf("expected 3 seeded unified presets, got init=%v count=%d (%+v)", cfg.PresetsInitialized, len(cfg.CustomClouds), cfg.CustomClouds)
	}
	if cfg.CustomClouds[1].RootPath != "/Volumes/GD/My Drive" || cfg.CustomClouds[1].IconKey != "gdrive" {
		t.Fatalf("unexpected seeded Google Drive preset: %+v", cfg.CustomClouds[1])
	}
	// Must not re-seed after initialization even if user deletes all presets.
	cfg.CustomClouds = nil
	if seedDefaultPresetsIfNeeded(rules, roots, &cfg) {
		t.Fatalf("should not re-seed once PresetsInitialized is true")
	}
}

func TestSystemLogSeparationAndPresetUsage(t *testing.T) {
	now := time.Now()
	logs := []model.SyncLogEntry{
		{ID: 1, Level: model.LogInfo, Message: "[dotfiles] 本地 → OneDrive，推送变更 2 项", CreatedAt: now},
		{ID: 2, Level: model.LogInfo, Message: "[系统] 编辑预设网盘「OneDrive → OD」，已同步更新 1 条规则（2 个目标）", CreatedAt: now},
		{ID: 3, Level: model.LogWarn, Message: "[系统] 删除同步规则「old」", CreatedAt: now},
	}

	syncOnly := filteredSyncLogsOnly(logs, nil, platform.CloudRoots{}, nil, 0, CloudAll, "")
	if len(syncOnly) != 1 || syncOnly[0].ID != 1 {
		t.Fatalf("expected only sync log 1, got %+v", syncOnly)
	}
	sysOnly := filteredSystemLogs(logs, 0, "")
	if len(sysOnly) != 2 {
		t.Fatalf("expected 2 system logs, got %d", len(sysOnly))
	}
	cat, clean := systemLogDisplay(sysOnly[0])
	if cat != "预设" || clean != "编辑预设网盘「OneDrive → OD」，已同步更新 1 条规则（2 个目标）" {
		t.Fatalf("unexpected system log display: cat=%q clean=%q", cat, clean)
	}
	cat2, _ := systemLogDisplay(sysOnly[1])
	if cat2 != "规则" {
		t.Fatalf("expected category 规则, got %q", cat2)
	}

	p := model.CustomCloudPreset{ID: "p1", Name: "Dropbox", RootPath: "/db", IconKey: "dropbox"}
	rules := []model.SyncRule{
		{ID: "r1", Name: "notes", Targets: []model.SyncTarget{{Label: "Dropbox", TargetPath: "/db/notes"}, {Label: "Dropbox", TargetPath: "/db/notes-bak"}}},
		{ID: "r2", Name: "docs", Targets: []model.SyncTarget{{Label: "OneDrive", TargetPath: "/od/docs"}}},
	}
	rc, tc := countPresetUsage(rules, p)
	if rc != 1 || tc != 2 {
		t.Fatalf("expected 1 rule / 2 targets using Dropbox, got %d / %d", rc, tc)
	}
}
