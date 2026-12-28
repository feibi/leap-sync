package engine

import (
	"fmt"
	"path"
	"path/filepath"
	"strings"
	"time"

	"leap-sync/internal/model"
)

var DefaultIgnorePatterns = []string{
	".DS_Store",
	"._*",
	".leap-sync-marker",
	"*.icloud",
	".tmp.*",
	"*.tmp",
	"desktop.ini",
	"Thumbs.db",
	"~*",
	"*.unison.*",
}

// FileMeta holds filesystem metadata plus lazily computed SHA-256 hash.
type FileMeta struct {
	Size      int64
	ModTimeMS int64
	SHA256    string
}

type ActionKind string

const (
	ActionNoop         ActionKind = "noop"
	ActionCopyToTarget ActionKind = "copy_to_target"
	ActionCopyToSource ActionKind = "copy_to_source"
	ActionDeleteTarget ActionKind = "delete_target"
	ActionDeleteSource ActionKind = "delete_source"
	ActionRecordBase   ActionKind = "record_base" // zero-copy snapshot write
	ActionRemoveBase   ActionKind = "remove_base" // both deleted
	ActionConflict     ActionKind = "conflict"
)

type PlannedAction struct {
	RelPath      string
	Kind         ActionKind
	Winner       string // "source" or "target" for ActionConflict
	SourceMeta   *FileMeta
	TargetMeta   *FileMeta
	Base         *model.SnapshotEntry
	HashResolved bool
}

// HashFunc lazily computes SHA-256 for a relative path on the given side ("source" or "target").
type HashFunc func(side, relPath string) (string, error)

// ShouldIgnore checks whether relPath matches any default or custom ignore pattern.
func ShouldIgnore(relPath string, extra []string) bool {
	base := path.Base(filepath.ToSlash(relPath))
	for _, pat := range DefaultIgnorePatterns {
		if matchPattern(pat, base) {
			return true
		}
	}
	for _, pat := range extra {
		pat = strings.TrimSpace(pat)
		if pat == "" {
			continue
		}
		if matchPattern(pat, base) || matchPattern(pat, filepath.ToSlash(relPath)) {
			return true
		}
	}
	return false
}

func matchPattern(pattern, name string) bool {
	matched, err := path.Match(pattern, name)
	if err != nil {
		return strings.EqualFold(pattern, name)
	}
	return matched
}

// PlanThreeWay compares base snapshot, current source state, and current target state.
// Pure planning logic with lazy SHA-256 hashing via hashFn.
func PlanThreeWay(
	base map[string]model.SnapshotEntry,
	source map[string]FileMeta,
	target map[string]FileMeta,
	hashFn HashFunc,
) ([]PlannedAction, error) {
	keys := make(map[string]struct{}, len(base)+len(source)+len(target))
	for k := range base {
		keys[k] = struct{}{}
	}
	for k := range source {
		keys[k] = struct{}{}
	}
	for k := range target {
		keys[k] = struct{}{}
	}

	var actions []PlannedAction
	for rel := range keys {
		b, hasBase := base[rel]
		s, hasSrc := source[rel]
		t, hasTgt := target[rel]

		var bPtr *model.SnapshotEntry
		var sPtr, tPtr *FileMeta
		if hasBase {
			bc := b
			bPtr = &bc
		}
		if hasSrc {
			sc := s
			sPtr = &sc
		}
		if hasTgt {
			tc := t
			tPtr = &tc
		}

		act, err := decideOne(rel, bPtr, sPtr, tPtr, hashFn)
		if err != nil {
			return nil, err
		}
		if act.Kind != ActionNoop {
			actions = append(actions, act)
		}
	}
	return actions, nil
}

func decideOne(rel string, base *model.SnapshotEntry, src, tgt *FileMeta, hashFn HashFunc) (PlannedAction, error) {
	act := PlannedAction{
		RelPath:    rel,
		Kind:       ActionNoop,
		SourceMeta: src,
		TargetMeta: tgt,
		Base:       base,
	}

	ensureHash := func(side string, meta *FileMeta) error {
		if meta.SHA256 != "" || hashFn == nil {
			return nil
		}
		h, err := hashFn(side, rel)
		if err != nil {
			return fmt.Errorf("hash %s:%s: %w", side, rel, err)
		}
		meta.SHA256 = h
		act.HashResolved = true
		return nil
	}

	// No base snapshot (first sync or new device alignment).
	if base == nil {
		switch {
		case src != nil && tgt == nil:
			if err := ensureHash("source", src); err != nil {
				return act, err
			}
			act.Kind = ActionCopyToTarget
		case src == nil && tgt != nil:
			if err := ensureHash("target", tgt); err != nil {
				return act, err
			}
			act.Kind = ActionCopyToSource
		case src != nil && tgt != nil:
			if err := ensureHash("source", src); err != nil {
				return act, err
			}
			if err := ensureHash("target", tgt); err != nil {
				return act, err
			}
			if src.SHA256 == tgt.SHA256 {
				act.Kind = ActionRecordBase
			} else {
				act.Kind = ActionConflict
				act.Winner = pickWinner(src, tgt)
			}
		}
		return act, nil
	}

	// Base snapshot exists.
	if src == nil && tgt == nil {
		act.Kind = ActionRemoveBase
		return act, nil
	}

	isChanged := func(side string, meta *FileMeta) (bool, error) {
		if meta == nil {
			return true, nil
		}
		if meta.Size == base.Size && meta.ModTimeMS == base.ModTimeMS {
			meta.SHA256 = base.SHA256
			return false, nil
		}
		// Lazy SHA-256 avoids false conflicts when cloud providers touch mtime.
		if err := ensureHash(side, meta); err != nil {
			return false, err
		}
		if meta.SHA256 == base.SHA256 {
			return false, nil
		}
		return true, nil
	}

	srcChanged, err := isChanged("source", src)
	if err != nil {
		return act, err
	}
	tgtChanged, err := isChanged("target", tgt)
	if err != nil {
		return act, err
	}

	switch {
	case !srcChanged && !tgtChanged:
		if src != nil && tgt != nil && (src.ModTimeMS != base.ModTimeMS || tgt.ModTimeMS != base.ModTimeMS) {
			act.Kind = ActionRecordBase
		}
	case srcChanged && !tgtChanged:
		if src == nil {
			act.Kind = ActionDeleteTarget
		} else {
			act.Kind = ActionCopyToTarget
		}
	case !srcChanged && tgtChanged:
		if tgt == nil {
			act.Kind = ActionDeleteSource
		} else {
			act.Kind = ActionCopyToSource
		}
	default: // both changed
		switch {
		case src == nil && tgt != nil:
			// Never silently drop the side that was edited while the other deleted it.
			act.Kind = ActionCopyToSource
		case src != nil && tgt == nil:
			act.Kind = ActionCopyToTarget
		case src != nil && tgt != nil:
			if src.SHA256 == tgt.SHA256 {
				act.Kind = ActionRecordBase
			} else {
				act.Kind = ActionConflict
				act.Winner = pickWinner(src, tgt)
			}
		}
	}
	return act, nil
}

func pickWinner(src, tgt *FileMeta) string {
	if tgt.ModTimeMS > src.ModTimeMS {
		return "target"
	}
	return "source"
}

// CircuitBreakerResult describes whether a target sync must halt for safety.
type CircuitBreakerResult struct {
	Triggered     bool
	Side          string
	PlannedDelete int
	TotalBase     int
	Ratio         float64
}

// CheckCircuitBreaker halts sync when planned deletions exceed both count and ratio thresholds.
func CheckCircuitBreaker(actions []PlannedAction, totalBase int, minCount int, minRatio float64) CircuitBreakerResult {
	if totalBase <= 0 || minCount <= 0 {
		return CircuitBreakerResult{}
	}
	var delSrc, delTgt int
	for _, a := range actions {
		switch a.Kind {
		case ActionDeleteSource:
			delSrc++
		case ActionDeleteTarget:
			delTgt++
		}
	}
	if r := float64(delTgt) / float64(totalBase); delTgt >= minCount && r >= minRatio {
		return CircuitBreakerResult{
			Triggered:     true,
			Side:          "target",
			PlannedDelete: delTgt,
			TotalBase:     totalBase,
			Ratio:         r,
		}
	}
	if r := float64(delSrc) / float64(totalBase); delSrc >= minCount && r >= minRatio {
		return CircuitBreakerResult{
			Triggered:     true,
			Side:          "source",
			PlannedDelete: delSrc,
			TotalBase:     totalBase,
			Ratio:         r,
		}
	}
	return CircuitBreakerResult{}
}

// ConflictCopyPath produces "name (conflict_YYYY-MM-DD_HHMMSS).ext" in the same directory.
func ConflictCopyPath(fullPath string, now time.Time) string {
	dir := filepath.Dir(fullPath)
	base := filepath.Base(fullPath)
	ext := filepath.Ext(base)
	stem := strings.TrimSuffix(base, ext)
	stamp := now.Format("2006-01-02_150405")
	return filepath.Join(dir, fmt.Sprintf("%s (conflict_%s)%s", stem, stamp, ext))
}
