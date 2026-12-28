package engine

import (
	"testing"
	"time"

	"leap-sync/internal/model"
)

func TestPlanThreeWayMatrix(t *testing.T) {
	hashCalls := 0
	hashes := map[string]string{}
	hashFn := func(side, rel string) (string, error) {
		hashCalls++
		return hashes[side+":"+rel], nil
	}

	base := map[string]model.SnapshotEntry{
		"unchanged.txt":     {RelPath: "unchanged.txt", Size: 10, ModTimeMS: 100, SHA256: "h-same"},
		"src_mod.txt":       {RelPath: "src_mod.txt", Size: 10, ModTimeMS: 100, SHA256: "h-old"},
		"tgt_mod.txt":       {RelPath: "tgt_mod.txt", Size: 10, ModTimeMS: 100, SHA256: "h-old"},
		"src_del.txt":       {RelPath: "src_del.txt", Size: 10, ModTimeMS: 100, SHA256: "h-old"},
		"tgt_del.txt":       {RelPath: "tgt_del.txt", Size: 10, ModTimeMS: 100, SHA256: "h-old"},
		"both_del.txt":      {RelPath: "both_del.txt", Size: 10, ModTimeMS: 100, SHA256: "h-old"},
		"src_del_t_mod.txt": {RelPath: "src_del_t_mod.txt", Size: 10, ModTimeMS: 100, SHA256: "h-old"},
		"both_same.txt":     {RelPath: "both_same.txt", Size: 10, ModTimeMS: 100, SHA256: "h-old"},
		"both_conflict.txt": {RelPath: "both_conflict.txt", Size: 10, ModTimeMS: 100, SHA256: "h-old"},
	}

	src := map[string]FileMeta{
		"new_src.txt":       {Size: 5, ModTimeMS: 200},
		"new_same.txt":      {Size: 5, ModTimeMS: 200},
		"new_conflict.txt":  {Size: 5, ModTimeMS: 300},
		"unchanged.txt":     {Size: 10, ModTimeMS: 100},
		"src_mod.txt":       {Size: 12, ModTimeMS: 200},
		"tgt_mod.txt":       {Size: 10, ModTimeMS: 100},
		"tgt_del.txt":       {Size: 10, ModTimeMS: 100},
		"both_same.txt":     {Size: 15, ModTimeMS: 250},
		"both_conflict.txt": {Size: 15, ModTimeMS: 250},
	}

	tgt := map[string]FileMeta{
		"new_tgt.txt":       {Size: 7, ModTimeMS: 200},
		"new_same.txt":      {Size: 5, ModTimeMS: 210},
		"new_conflict.txt":  {Size: 5, ModTimeMS: 200},
		"unchanged.txt":     {Size: 10, ModTimeMS: 100},
		"src_mod.txt":       {Size: 10, ModTimeMS: 100},
		"tgt_mod.txt":       {Size: 14, ModTimeMS: 200},
		"src_del.txt":       {Size: 10, ModTimeMS: 100},
		"src_del_t_mod.txt": {Size: 20, ModTimeMS: 300},
		"both_same.txt":     {Size: 15, ModTimeMS: 260},
		"both_conflict.txt": {Size: 16, ModTimeMS: 400},
	}

	hashes["source:new_src.txt"] = "h-ns"
	hashes["target:new_tgt.txt"] = "h-nt"
	hashes["source:new_same.txt"] = "h-eq"
	hashes["target:new_same.txt"] = "h-eq"
	hashes["source:new_conflict.txt"] = "h-c1"
	hashes["target:new_conflict.txt"] = "h-c2"
	hashes["source:src_mod.txt"] = "h-sm"
	hashes["target:tgt_mod.txt"] = "h-tm"
	hashes["target:src_del_t_mod.txt"] = "h-keep"
	hashes["source:both_same.txt"] = "h-bs"
	hashes["target:both_same.txt"] = "h-bs"
	hashes["source:both_conflict.txt"] = "h-bc1"
	hashes["target:both_conflict.txt"] = "h-bc2"

	actions, err := PlanThreeWay(base, src, tgt, hashFn)
	if err != nil {
		t.Fatalf("PlanThreeWay failed: %v", err)
	}

	got := map[string]PlannedAction{}
	for _, a := range actions {
		got[a.RelPath] = a
	}

	expect := map[string]ActionKind{
		"new_src.txt":       ActionCopyToTarget,
		"new_tgt.txt":       ActionCopyToSource,
		"new_same.txt":      ActionRecordBase,
		"new_conflict.txt":  ActionConflict,
		"src_mod.txt":       ActionCopyToTarget,
		"tgt_mod.txt":       ActionCopyToSource,
		"src_del.txt":       ActionDeleteTarget,
		"tgt_del.txt":       ActionDeleteSource,
		"both_del.txt":      ActionRemoveBase,
		"src_del_t_mod.txt": ActionCopyToSource,
		"both_same.txt":     ActionRecordBase,
		"both_conflict.txt": ActionConflict,
	}

	if _, ok := got["unchanged.txt"]; ok {
		t.Fatalf("unchanged.txt should be noop and omitted")
	}
	for rel, want := range expect {
		act, ok := got[rel]
		if !ok {
			t.Fatalf("missing action for %s (want %s)", rel, want)
		}
		if act.Kind != want {
			t.Fatalf("%s: got %s, want %s", rel, act.Kind, want)
		}
	}
	if got["new_conflict.txt"].Winner != "source" {
		t.Fatalf("new_conflict winner = %s, want source", got["new_conflict.txt"].Winner)
	}
	if got["both_conflict.txt"].Winner != "target" {
		t.Fatalf("both_conflict winner = %s, want target", got["both_conflict.txt"].Winner)
	}
	if hashCalls == 0 {
		t.Fatalf("expected lazy hash calls for changed files")
	}
}

func TestCircuitBreaker(t *testing.T) {
	var actions []PlannedAction
	for i := 0; i < 20; i++ {
		actions = append(actions, PlannedAction{Kind: ActionDeleteTarget})
	}
	res := CheckCircuitBreaker(actions, 30, 20, 0.5)
	if !res.Triggered || res.Side != "target" || res.PlannedDelete != 20 {
		t.Fatalf("expected circuit breaker trigger, got %+v", res)
	}
	resLowRatio := CheckCircuitBreaker(actions, 100, 20, 0.5)
	if resLowRatio.Triggered {
		t.Fatalf("ratio 0.2 should not trigger 0.5 threshold")
	}
}

func TestShouldIgnore(t *testing.T) {
	for _, p := range []string{".DS_Store", "sub/._file", ".leap-sync-marker", "foo.icloud", ".tmp.123", "a.tmp", "desktop.ini", "Thumbs.db", "~$doc", "x.unison.tmp"} {
		if !ShouldIgnore(p, nil) {
			t.Fatalf("expected %q to be ignored", p)
		}
	}
	if !ShouldIgnore("build/out.bin", []string{"*.bin"}) {
		t.Fatalf("expected custom ignore *.bin to match")
	}
	if ShouldIgnore("notes/todo.md", []string{"*.bin"}) {
		t.Fatalf("did not expect todo.md to be ignored")
	}
}

func TestConflictCopyPath(t *testing.T) {
	ts := time.Date(2026, 12, 25, 14, 30, 5, 0, time.Local)
	got := ConflictCopyPath("/a/b/config.yaml", ts)
	want := "/a/b/config (conflict_2026-12-25_143005).yaml"
	if got != want {
		t.Fatalf("ConflictCopyPath = %q, want %q", got, want)
	}
}
