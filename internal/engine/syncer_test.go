package engine

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"leap-sync/internal/model"
	"leap-sync/internal/platform"
	"leap-sync/internal/store"
)

func openTestStore(t *testing.T) *store.Store {
	t.Helper()
	st, err := store.Open(filepath.Join(t.TempDir(), "state.db"))
	if err != nil {
		t.Fatalf("open store: %v", err)
	}
	t.Cleanup(func() { _ = st.Close() })
	return st
}

func writeFile(t *testing.T, p, content string, mtime time.Time) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(p, []byte(content), 0o644); err != nil {
		t.Fatal(err)
	}
	if !mtime.IsZero() {
		if err := os.Chtimes(p, mtime, mtime); err != nil {
			t.Fatal(err)
		}
	}
}

func readFile(t *testing.T, p string) string {
	t.Helper()
	b, err := os.ReadFile(p)
	if err != nil {
		t.Fatalf("read %s: %v", p, err)
	}
	return string(b)
}

func TestFolderPass1AndPass2Convergence(t *testing.T) {
	st := openTestStore(t)
	src := t.TempDir()
	tgt1 := t.TempDir()
	tgt2 := t.TempDir()

	writeFile(t, filepath.Join(src, "from_src.txt"), "hello", time.Now())
	writeFile(t, filepath.Join(tgt2, "from_t2.txt"), "world", time.Now())

	rule, err := st.UpsertRule(model.SyncRule{
		Name:       "docs",
		Type:       model.RuleFolder,
		SourcePath: src,
		Enabled:    true,
		Targets: []model.SyncTarget{
			{Label: "T1", TargetPath: tgt1, Enabled: true},
			{Label: "T2", TargetPath: tgt2, Enabled: true},
		},
	})
	if err != nil {
		t.Fatal(err)
	}

	syncer := &Syncer{Store: st, Roots: platform.CloudRoots{}}
	if err := syncer.SyncRule(rule, SyncOptions{}); err != nil {
		t.Fatal(err)
	}

	// Single cycle must converge all three locations.
	for _, dir := range []string{src, tgt1, tgt2} {
		if got := readFile(t, filepath.Join(dir, "from_src.txt")); got != "hello" {
			t.Fatalf("%s/from_src.txt = %q, want hello", dir, got)
		}
		if got := readFile(t, filepath.Join(dir, "from_t2.txt")); got != "world" {
			t.Fatalf("%s/from_t2.txt = %q, want world", dir, got)
		}
	}
}

func TestFaultIsolationMissingMarker(t *testing.T) {
	st := openTestStore(t)
	src := t.TempDir()
	tgt1 := t.TempDir()
	tgt2 := t.TempDir()

	writeFile(t, filepath.Join(src, "a.txt"), "v1", time.Now())

	rule, err := st.UpsertRule(model.SyncRule{
		Name:       "isolated",
		Type:       model.RuleFolder,
		SourcePath: src,
		Enabled:    true,
		Targets: []model.SyncTarget{
			{Label: "OfflineDrive", TargetPath: tgt1, Enabled: true, MarkerInitialized: true},
			{Label: "HealthyDrive", TargetPath: tgt2, Enabled: true},
		},
	})
	if err != nil {
		t.Fatal(err)
	}

	syncer := &Syncer{Store: st, Roots: platform.CloudRoots{}}
	if err := syncer.SyncRule(rule, SyncOptions{}); err != nil {
		t.Fatal(err)
	}

	updated, _, err := st.GetRule(rule.ID)
	if err != nil {
		t.Fatal(err)
	}
	var offlineStatus, healthyStatus model.TargetStatus
	for _, tgt := range updated.Targets {
		if tgt.Label == "OfflineDrive" {
			offlineStatus = tgt.Status
		} else {
			healthyStatus = tgt.Status
		}
	}
	if offlineStatus != model.StatusOffline {
		t.Fatalf("OfflineDrive status = %s, want offline", offlineStatus)
	}
	if healthyStatus != model.StatusIdle {
		t.Fatalf("HealthyDrive status = %s, want idle", healthyStatus)
	}
	if got := readFile(t, filepath.Join(tgt2, "a.txt")); got != "v1" {
		t.Fatalf("HealthyDrive should still sync, got %q", got)
	}
	if _, err := os.Stat(filepath.Join(tgt1, "a.txt")); !os.IsNotExist(err) {
		t.Fatalf("OfflineDrive should have been skipped")
	}
}

func TestSingleFileRuleSync(t *testing.T) {
	st := openTestStore(t)
	srcFile := filepath.Join(t.TempDir(), "override.json")
	tgt1File := filepath.Join(t.TempDir(), "override.json")
	tgt2File := filepath.Join(t.TempDir(), "override.json")

	base := time.Now().Add(-time.Minute)
	writeFile(t, srcFile, `{"v":1}`, base)

	rule, err := st.UpsertRule(model.SyncRule{
		Name:       "sparkle-override",
		Type:       model.RuleFile,
		SourcePath: srcFile,
		Enabled:    true,
		Targets: []model.SyncTarget{
			{Label: "T1", TargetPath: tgt1File, Enabled: true},
			{Label: "T2", TargetPath: tgt2File, Enabled: true},
		},
	})
	if err != nil {
		t.Fatal(err)
	}

	syncer := &Syncer{Store: st, Roots: platform.CloudRoots{}}
	if err := syncer.SyncRule(rule, SyncOptions{}); err != nil {
		t.Fatal(err)
	}
	if readFile(t, tgt1File) != `{"v":1}` || readFile(t, tgt2File) != `{"v":1}` {
		t.Fatalf("initial single-file sync failed")
	}

	// Update target 2 -> Pass 1 updates source, Pass 2 updates target 1.
	writeFile(t, tgt2File, `{"v":2}`, time.Now())
	rule, _, _ = st.GetRule(rule.ID)
	if err := syncer.SyncRule(rule, SyncOptions{}); err != nil {
		t.Fatal(err)
	}
	for _, p := range []string{srcFile, tgt1File, tgt2File} {
		if got := readFile(t, p); got != `{"v":2}` {
			t.Fatalf("%s = %q, want v2", p, got)
		}
	}
}

func TestSingleFileRuleWithTargetDirAndDirectionalLogs(t *testing.T) {
	st := openTestStore(t)
	srcFile := filepath.Join(t.TempDir(), "override.yaml")
	tgt1Dir := t.TempDir()
	tgt2Dir := t.TempDir()

	base := time.Now().Add(-time.Minute)
	writeFile(t, srcFile, "v: 1\n", base)

	rule, err := st.UpsertRule(model.SyncRule{
		Name:       "sparkle-dir-mode",
		Type:       model.RuleFile,
		SourcePath: srcFile,
		Enabled:    true,
		Targets: []model.SyncTarget{
			{Label: "OneDrive", TargetPath: tgt1Dir, Enabled: true},
			{Label: "Google Drive", TargetPath: tgt2Dir, Enabled: true},
		},
	})
	if err != nil {
		t.Fatal(err)
	}

	syncer := &Syncer{Store: st, Roots: platform.CloudRoots{}}
	if err := syncer.SyncRule(rule, SyncOptions{}); err != nil {
		t.Fatal(err)
	}

	t1File := filepath.Join(tgt1Dir, "override.yaml")
	t2File := filepath.Join(tgt2Dir, "override.yaml")
	if readFile(t, t1File) != "v: 1\n" || readFile(t, t2File) != "v: 1\n" {
		t.Fatalf("expected source filename preserved inside target dirs")
	}

	// Modify in Google Drive (target 2) -> must pull to local and fan out to OneDrive (target 1).
	writeFile(t, t2File, "v: 2\n", time.Now())
	rule, _, _ = st.GetRule(rule.ID)
	if err := syncer.SyncRule(rule, SyncOptions{}); err != nil {
		t.Fatal(err)
	}
	for _, p := range []string{srcFile, t1File, t2File} {
		if got := readFile(t, p); got != "v: 2\n" {
			t.Fatalf("%s = %q, want v: 2", p, got)
		}
	}

	logs, err := st.ListLogs("all", 20)
	if err != nil {
		t.Fatal(err)
	}
	sawPull := false
	sawFanout := false
	for _, l := range logs {
		if strings.Contains(l.Message, "Google Drive → 本地，拉取") {
			sawPull = true
		}
		if strings.Contains(l.Message, "本地 → OneDrive，推送") && strings.Contains(l.Message, "源自 Google Drive") {
			sawFanout = true
		}
	}
	if !sawPull || !sawFanout {
		t.Fatalf("expected both pull and fanout logs, sawPull=%v sawFanout=%v logs=%+v", sawPull, sawFanout, logs)
	}
}

func TestDeletedDirectoriesRegression(t *testing.T) {
	t.Run("folder target deleted skips safely without deleting source or sibling", func(t *testing.T) {
		st := openTestStore(t)
		src := t.TempDir()
		tgt1 := t.TempDir()
		tgt2 := t.TempDir()
		writeFile(t, filepath.Join(src, "keep.txt"), "safe", time.Now())

		rule, err := st.UpsertRule(model.SyncRule{
			Name: "del-tgt", Type: model.RuleFolder, SourcePath: src, Enabled: true,
			Targets: []model.SyncTarget{
				{Label: "Target1", TargetPath: tgt1, Enabled: true},
				{Label: "Target2", TargetPath: tgt2, Enabled: true},
			},
		})
		if err != nil {
			t.Fatal(err)
		}
		syncer := &Syncer{Store: st, Roots: platform.CloudRoots{}}
		if err := syncer.SyncRule(rule, SyncOptions{}); err != nil {
			t.Fatal(err)
		}

		// Delete target1 completely.
		if err := os.RemoveAll(tgt1); err != nil {
			t.Fatal(err)
		}
		rule, _, _ = st.GetRule(rule.ID)
		if err := syncer.SyncRule(rule, SyncOptions{}); err != nil {
			t.Fatal(err)
		}

		if got := readFile(t, filepath.Join(src, "keep.txt")); got != "safe" {
			t.Fatalf("source should be untouched, got %q", got)
		}
		if got := readFile(t, filepath.Join(tgt2, "keep.txt")); got != "safe" {
			t.Fatalf("healthy sibling target should be untouched, got %q", got)
		}
		updated, _, _ := st.GetRule(rule.ID)
		for _, tgt := range updated.Targets {
			if tgt.Label == "Target1" && tgt.Status != model.StatusOffline {
				t.Fatalf("deleted target status = %s, want offline", tgt.Status)
			}
			if tgt.Label == "Target2" && tgt.Status != model.StatusIdle {
				t.Fatalf("sibling target status = %s, want idle", tgt.Status)
			}
		}
	})

	t.Run("folder target deleted and recreated empty fails anchor check", func(t *testing.T) {
		st := openTestStore(t)
		src := t.TempDir()
		tgt := t.TempDir()
		writeFile(t, filepath.Join(src, "keep.txt"), "safe", time.Now())

		rule, err := st.UpsertRule(model.SyncRule{
			Name: "recreate-tgt", Type: model.RuleFolder, SourcePath: src, Enabled: true,
			Targets: []model.SyncTarget{{Label: "T", TargetPath: tgt, Enabled: true}},
		})
		if err != nil {
			t.Fatal(err)
		}
		syncer := &Syncer{Store: st, Roots: platform.CloudRoots{}}
		_ = syncer.SyncRule(rule, SyncOptions{})

		_ = os.RemoveAll(tgt)
		if err := os.MkdirAll(tgt, 0o755); err != nil {
			t.Fatal(err)
		}
		rule, _, _ = st.GetRule(rule.ID)
		_ = syncer.SyncRule(rule, SyncOptions{})

		if got := readFile(t, filepath.Join(src, "keep.txt")); got != "safe" {
			t.Fatalf("source wiped after empty recreate: %q", got)
		}
		updated, _, _ := st.GetRule(rule.ID)
		if updated.Targets[0].Status != model.StatusOffline {
			t.Fatalf("expected offline on missing anchor, got %s", updated.Targets[0].Status)
		}
	})

	t.Run("folder source deleted marks targets error and preserves target files", func(t *testing.T) {
		st := openTestStore(t)
		src := t.TempDir()
		tgt := t.TempDir()
		writeFile(t, filepath.Join(src, "keep.txt"), "safe", time.Now())

		rule, err := st.UpsertRule(model.SyncRule{
			Name: "del-src", Type: model.RuleFolder, SourcePath: src, Enabled: true,
			Targets: []model.SyncTarget{{Label: "T", TargetPath: tgt, Enabled: true}},
		})
		if err != nil {
			t.Fatal(err)
		}
		syncer := &Syncer{Store: st, Roots: platform.CloudRoots{}}
		_ = syncer.SyncRule(rule, SyncOptions{})

		_ = os.RemoveAll(src)
		rule, _, _ = st.GetRule(rule.ID)
		if err := syncer.SyncRule(rule, SyncOptions{}); err == nil {
			t.Fatalf("expected error when source folder deleted")
		}
		if got := readFile(t, filepath.Join(tgt, "keep.txt")); got != "safe" {
			t.Fatalf("target file should remain untouched, got %q", got)
		}
		updated, _, _ := st.GetRule(rule.ID)
		if updated.Targets[0].Status != model.StatusError {
			t.Fatalf("expected error status when source deleted, got %s", updated.Targets[0].Status)
		}
	})

	t.Run("single-file target dir deleted marks offline and keeps source", func(t *testing.T) {
		st := openTestStore(t)
		srcFile := filepath.Join(t.TempDir(), "override.yaml")
		tgtDir := t.TempDir()
		writeFile(t, srcFile, "v: 1\n", time.Now())

		rule, err := st.UpsertRule(model.SyncRule{
			Name: "del-file-tgtdir", Type: model.RuleFile, SourcePath: srcFile, Enabled: true,
			Targets: []model.SyncTarget{{Label: "OneDrive", TargetPath: tgtDir, Enabled: true}},
		})
		if err != nil {
			t.Fatal(err)
		}
		syncer := &Syncer{Store: st, Roots: platform.CloudRoots{}}
		_ = syncer.SyncRule(rule, SyncOptions{})

		_ = os.RemoveAll(tgtDir)
		rule, _, _ = st.GetRule(rule.ID)
		_ = syncer.SyncRule(rule, SyncOptions{})

		if got := readFile(t, srcFile); got != "v: 1\n" {
			t.Fatalf("source file should be untouched, got %q", got)
		}
		updated, _, _ := st.GetRule(rule.ID)
		if updated.Targets[0].Status != model.StatusOffline {
			t.Fatalf("expected offline when single-file target dir deleted, got %s", updated.Targets[0].Status)
		}
	})
}

func TestConflictAndResolution(t *testing.T) {
	st := openTestStore(t)
	src := t.TempDir()
	tgt := t.TempDir()

	tOld := time.Date(2026, 1, 1, 10, 0, 0, 0, time.UTC)
	tNew := time.Date(2026, 1, 1, 11, 0, 0, 0, time.UTC)
	writeFile(t, filepath.Join(src, "doc.txt"), "old-source", tOld)
	writeFile(t, filepath.Join(tgt, "doc.txt"), "new-target", tNew)

	rule, err := st.UpsertRule(model.SyncRule{
		Name:       "conflict-test",
		Type:       model.RuleFolder,
		SourcePath: src,
		Enabled:    true,
		Targets:    []model.SyncTarget{{Label: "T", TargetPath: tgt, Enabled: true}},
	})
	if err != nil {
		t.Fatal(err)
	}
	syncer := &Syncer{Store: st, Roots: platform.CloudRoots{}}
	if err := syncer.SyncRule(rule, SyncOptions{}); err != nil {
		t.Fatal(err)
	}

	if got := readFile(t, filepath.Join(src, "doc.txt")); got != "new-target" {
		t.Fatalf("main file should keep newer target, got %q", got)
	}
	conflicts, err := st.ListConflicts(true)
	if err != nil || len(conflicts) != 1 {
		t.Fatalf("expected 1 unresolved conflict, got %d (err=%v)", len(conflicts), err)
	}
	if got := readFile(t, conflicts[0].ConflictPath); got != "old-source" {
		t.Fatalf("conflict copy = %q, want old-source", got)
	}

	if err := syncer.ResolveConflictUseCopy(conflicts[0]); err != nil {
		t.Fatal(err)
	}
	if got := readFile(t, filepath.Join(src, "doc.txt")); got != "old-source" {
		t.Fatalf("after UseCopy, main file = %q, want old-source", got)
	}
	if _, err := os.Stat(conflicts[0].ConflictPath); !os.IsNotExist(err) {
		t.Fatalf("conflict copy should be deleted after resolution")
	}
}

func TestCircuitBreakerAndBypass(t *testing.T) {
	st := openTestStore(t)
	src := t.TempDir()
	tgt := t.TempDir()

	now := time.Now()
	for i := 0; i < 20; i++ {
		writeFile(t, filepath.Join(src, fmt.Sprintf("f%02d.txt", i)), "data", now)
	}

	rule, err := st.UpsertRule(model.SyncRule{
		Name:       "cb-test",
		Type:       model.RuleFolder,
		SourcePath: src,
		Enabled:    true,
		Targets:    []model.SyncTarget{{Label: "T", TargetPath: tgt, Enabled: true}},
	})
	if err != nil {
		t.Fatal(err)
	}
	syncer := &Syncer{Store: st, Roots: platform.CloudRoots{}}
	if err := syncer.SyncRule(rule, SyncOptions{}); err != nil {
		t.Fatal(err)
	}

	// Delete all files on source -> should trip circuit breaker.
	for i := 0; i < 20; i++ {
		_ = os.Remove(filepath.Join(src, fmt.Sprintf("f%02d.txt", i)))
	}
	rule, _, _ = st.GetRule(rule.ID)
	if err := syncer.SyncRule(rule, SyncOptions{}); err != nil {
		t.Fatal(err)
	}
	rule, _, _ = st.GetRule(rule.ID)
	if rule.Targets[0].Status != model.StatusCircuitBreaker {
		t.Fatalf("status = %s, want circuit_breaker", rule.Targets[0].Status)
	}
	if _, err := os.Stat(filepath.Join(tgt, "f00.txt")); err != nil {
		t.Fatalf("target files must remain intact when circuit breaker fires")
	}

	// Bypass should allow deletion to proceed.
	if err := syncer.SyncRule(rule, SyncOptions{BypassTargetID: rule.Targets[0].ID}); err != nil {
		t.Fatal(err)
	}
	rule, _, _ = st.GetRule(rule.ID)
	if rule.Targets[0].Status != model.StatusIdle {
		t.Fatalf("status after bypass = %s, want idle", rule.Targets[0].Status)
	}
	if _, err := os.Stat(filepath.Join(tgt, "f00.txt")); !os.IsNotExist(err) {
		t.Fatalf("expected target file deleted after bypass")
	}
}
