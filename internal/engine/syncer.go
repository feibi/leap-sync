package engine

import (
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"time"

	"leap-sync/internal/model"
	"leap-sync/internal/platform"
	"leap-sync/internal/store"
)

const singleFileKey = "__file__"

// SyncOptions controls one rule sync invocation.
type SyncOptions struct {
	BypassTargetID string // Allows bypassing circuit breaker once for this target.
}

// Syncer executes fault-isolated 1-to-N bidirectional sync (Pass 1 gather + Pass 2 distribute).
type Syncer struct {
	Store    *store.Store
	Roots    platform.CloudRoots
	OnChange func()
}

func (s *Syncer) notify() {
	if s.OnChange != nil {
		s.OnChange()
	}
}

func (s *Syncer) log(ruleID, targetID string, level model.LogLevel, format string, args ...any) {
	msg := fmt.Sprintf(format, args...)
	_ = s.Store.AppendLog(ruleID, targetID, level, msg)
}

// SyncRule syncs one rule across all enabled targets in Pass 1 (gather) + Pass 2 (distribute).
func (s *Syncer) SyncRule(rule model.SyncRule, opts SyncOptions) error {
	if !rule.Enabled {
		return nil
	}
	settings, err := s.Store.GetSettings()
	if err != nil {
		settings = model.DefaultSettings()
	}

	if err := checkSourceAccessible(rule); err != nil {
		s.log(rule.ID, "", model.LogError, "[%s] 源路径不可访问: %v", rule.Name, err)
		for _, t := range rule.Targets {
			if t.Enabled {
				_ = s.Store.UpdateTargetStatus(t.ID, model.StatusError, "源路径不可访问: "+err.Error(), nil)
			}
		}
		s.notify()
		return err
	}

	type passResult struct {
		target        model.SyncTarget
		healthy       bool
		mutatedSource bool
	}

	results := make([]passResult, 0, len(rule.Targets))
	lastMutatorIdx := -1
	originLabel := ""

	// Pass 1: gather changes from every healthy target into source.
	for _, tgt := range rule.Targets {
		if !tgt.Enabled {
			continue
		}
		bypass := opts.BypassTargetID != "" && opts.BypassTargetID == tgt.ID
		healthy, mutated := s.syncTargetSafe(rule, tgt, settings, bypass, originLabel)
		idx := len(results)
		results = append(results, passResult{
			target:        tgt,
			healthy:       healthy,
			mutatedSource: mutated,
		})
		if mutated {
			lastMutatorIdx = idx
			originLabel = tgt.Label
		}
	}

	// Pass 2: if any target after the first updated source, push updates back to earlier healthy targets.
	if lastMutatorIdx > 0 {
		pass2Origin := results[lastMutatorIdx].target.Label
		for i := 0; i < lastMutatorIdx; i++ {
			if !results[i].healthy {
				continue
			}
			s.syncTargetSafe(rule, results[i].target, settings, false, pass2Origin)
		}
	}

	s.notify()
	return nil
}

func checkSourceAccessible(rule model.SyncRule) error {
	info, err := os.Stat(rule.SourcePath)
	if rule.Type == model.RuleFile {
		if err == nil && info.IsDir() {
			return fmt.Errorf("expected file, got directory: %s", rule.SourcePath)
		}
		if err != nil {
			// Single-file source may not exist yet if pulling from a target; ensure parent dir exists.
			parent := filepath.Dir(rule.SourcePath)
			pinfo, perr := os.Stat(parent)
			if perr != nil || !pinfo.IsDir() {
				return fmt.Errorf("source parent dir inaccessible: %s", parent)
			}
		}
		return nil
	}
	if err != nil {
		return err
	}
	if !info.IsDir() {
		return fmt.Errorf("expected directory, got file: %s", rule.SourcePath)
	}
	_, err = os.ReadDir(rule.SourcePath)
	return err
}

// resolveSingleFileTarget maps a single-file rule's target path to the concrete
// destination file path. If targetPath is a directory (or ends with a path separator),
// the source file's base name is preserved inside that directory. Legacy rules storing
// a full target file path continue to work unchanged.
func resolveSingleFileTarget(sourcePath, targetPath string) string {
	base := filepath.Base(sourcePath)
	if strings.HasSuffix(targetPath, "/") || strings.HasSuffix(targetPath, "\\") {
		return filepath.Join(targetPath, base)
	}
	if info, err := os.Stat(targetPath); err == nil {
		if info.IsDir() {
			return filepath.Join(targetPath, base)
		}
		return targetPath
	} else if os.IsNotExist(err) && filepath.Ext(targetPath) == "" && filepath.Ext(base) != "" {
		return filepath.Join(targetPath, base)
	}
	return targetPath
}

func (s *Syncer) syncTargetSafe(rule model.SyncRule, tgt model.SyncTarget, settings model.AppSettings, bypassBreaker bool, originLabel string) (healthy bool, mutatedSource bool) {
	defer func() {
		if r := recover(); r != nil {
			msg := fmt.Sprintf("同步异常中断: %v", r)
			_ = s.Store.UpdateTargetStatus(tgt.ID, model.StatusError, msg, nil)
			s.log(rule.ID, tgt.ID, model.LogError, "[%s → %s] %s", rule.Name, tgt.Label, msg)
			healthy = false
		}
	}()

	_ = s.Store.UpdateTargetStatus(tgt.ID, model.StatusSyncing, "", nil)
	s.notify()

	effectiveTargetPath := tgt.TargetPath
	if rule.Type == model.RuleFile {
		effectiveTargetPath = resolveSingleFileTarget(rule.SourcePath, tgt.TargetPath)
		if err := platform.CheckFileTarget(effectiveTargetPath, s.Roots); err != nil {
			_ = s.Store.UpdateTargetStatus(tgt.ID, model.StatusOffline, err.Error(), nil)
			s.log(rule.ID, tgt.ID, model.LogWarn, "[%s] %s 目标离线，已跳过: %v", rule.Name, tgt.Label, err)
			return false, false
		}
	} else {
		created, err := platform.CheckFolderTarget(tgt.TargetPath, tgt.MarkerInitialized, !tgt.MarkerInitialized)
		if err != nil {
			_ = s.Store.UpdateTargetStatus(tgt.ID, model.StatusOffline, err.Error(), nil)
			s.log(rule.ID, tgt.ID, model.LogWarn, "[%s] %s 目标离线或缺失锚点，已跳过: %v", rule.Name, tgt.Label, err)
			return false, false
		}
		if created && !tgt.MarkerInitialized {
			_ = s.Store.SetTargetMarkerInitialized(tgt.ID, true)
		}
	}

	var srcMap, tgtMap map[string]FileMeta
	var err error
	if rule.Type == model.RuleFile {
		srcMap, err = scanSingleFile(rule.SourcePath)
		if err == nil {
			tgtMap, err = scanSingleFile(effectiveTargetPath)
		}
	} else {
		srcMap, err = scanFolder(rule.SourcePath, rule.IgnorePatterns)
		if err == nil {
			tgtMap, err = scanFolder(tgt.TargetPath, rule.IgnorePatterns)
		}
	}
	if err != nil {
		_ = s.Store.UpdateTargetStatus(tgt.ID, model.StatusError, err.Error(), nil)
		s.log(rule.ID, tgt.ID, model.LogError, "[%s] %s 扫描失败: %v", rule.Name, tgt.Label, err)
		return false, false
	}

	base, err := s.Store.LoadSnapshots(tgt.ID)
	if err != nil {
		_ = s.Store.UpdateTargetStatus(tgt.ID, model.StatusError, err.Error(), nil)
		s.log(rule.ID, tgt.ID, model.LogError, "[%s] %s 读取快照失败: %v", rule.Name, tgt.Label, err)
		return false, false
	}

	resolvePath := func(side, rel string) string {
		if rule.Type == model.RuleFile {
			if side == "source" {
				return rule.SourcePath
			}
			return effectiveTargetPath
		}
		if side == "source" {
			return filepath.Join(rule.SourcePath, filepath.FromSlash(rel))
		}
		return filepath.Join(tgt.TargetPath, filepath.FromSlash(rel))
	}

	hashFn := func(side, rel string) (string, error) {
		return sha256File(resolvePath(side, rel))
	}

	actions, err := PlanThreeWay(base, srcMap, tgtMap, hashFn)
	if err != nil {
		_ = s.Store.UpdateTargetStatus(tgt.ID, model.StatusError, err.Error(), nil)
		s.log(rule.ID, tgt.ID, model.LogError, "[%s → %s] 比对失败: %v", rule.Name, tgt.Label, err)
		return false, false
	}

	// Sort deterministically for logs and predictable execution.
	sort.Slice(actions, func(i, j int) bool { return actions[i].RelPath < actions[j].RelPath })

	if !bypassBreaker && rule.Type == model.RuleFolder {
		cb := CheckCircuitBreaker(actions, len(base), settings.CircuitBreakerCount, settings.CircuitBreakerRatio)
		if cb.Triggered {
			msg := fmt.Sprintf("熔断保护：%s 侧计划删除 %d/%d 个文件 (%.0f%%)，请确认后放行",
				cb.Side, cb.PlannedDelete, cb.TotalBase, cb.Ratio*100)
			_ = s.Store.UpdateTargetStatus(tgt.ID, model.StatusCircuitBreaker, msg, nil)
			s.log(rule.ID, tgt.ID, model.LogWarn, "[%s → %s] %s", rule.Name, tgt.Label, msg)
			return false, false
		}
	}

	applied := 0
	toTarget := 0
	toSource := 0
	var execErrs []string
	for _, act := range actions {
		srcPath := resolvePath("source", act.RelPath)
		tgtPath := resolvePath("target", act.RelPath)

		switch act.Kind {
		case ActionCopyToTarget:
			meta, err := copyFileDirect(srcPath, tgtPath)
			if err != nil {
				execErrs = append(execErrs, fmt.Sprintf("copy→target %s: %v", act.RelPath, err))
				continue
			}
			_ = s.Store.PutSnapshot(model.SnapshotEntry{
				TargetID: tgt.ID, RelPath: act.RelPath, Size: meta.Size, ModTimeMS: meta.ModTimeMS, SHA256: meta.SHA256,
			})
			toTarget++
			applied++

		case ActionCopyToSource:
			meta, err := copyFileDirect(tgtPath, srcPath)
			if err != nil {
				execErrs = append(execErrs, fmt.Sprintf("copy→source %s: %v", act.RelPath, err))
				continue
			}
			_ = s.Store.PutSnapshot(model.SnapshotEntry{
				TargetID: tgt.ID, RelPath: act.RelPath, Size: meta.Size, ModTimeMS: meta.ModTimeMS, SHA256: meta.SHA256,
			})
			mutatedSource = true
			toSource++
			applied++

		case ActionDeleteTarget:
			if err := os.Remove(tgtPath); err != nil && !os.IsNotExist(err) {
				execErrs = append(execErrs, fmt.Sprintf("delete target %s: %v", act.RelPath, err))
				continue
			}
			_ = s.Store.DeleteSnapshot(tgt.ID, act.RelPath)
			toTarget++
			applied++

		case ActionDeleteSource:
			if err := os.Remove(srcPath); err != nil && !os.IsNotExist(err) {
				execErrs = append(execErrs, fmt.Sprintf("delete source %s: %v", act.RelPath, err))
				continue
			}
			_ = s.Store.DeleteSnapshot(tgt.ID, act.RelPath)
			mutatedSource = true
			toSource++
			applied++

		case ActionRecordBase:
			if act.SourceMeta == nil {
				continue
			}
			h := act.SourceMeta.SHA256
			if h == "" && act.Base != nil {
				h = act.Base.SHA256
			}
			_ = s.Store.PutSnapshot(model.SnapshotEntry{
				TargetID: tgt.ID, RelPath: act.RelPath, Size: act.SourceMeta.Size, ModTimeMS: act.SourceMeta.ModTimeMS, SHA256: h,
			})

		case ActionRemoveBase:
			_ = s.Store.DeleteSnapshot(tgt.ID, act.RelPath)

		case ActionConflict:
			changed, err := s.resolveAndRecordConflict(rule, tgt, act, srcPath, tgtPath)
			if err != nil {
				execErrs = append(execErrs, fmt.Sprintf("conflict %s: %v", act.RelPath, err))
				continue
			}
			if changed {
				mutatedSource = true
				toSource++
			} else {
				toTarget++
			}
			applied++
		}
	}

	now := time.Now().UTC()
	if len(execErrs) > 0 {
		msg := strings.Join(execErrs, "; ")
		_ = s.Store.UpdateTargetStatus(tgt.ID, model.StatusError, msg, &now)
		s.log(rule.ID, tgt.ID, model.LogError, "[%s] %s 部分操作失败 (%d 项成功): %s", rule.Name, tgt.Label, applied, msg)
		return false, mutatedSource
	}

	_ = s.Store.UpdateTargetStatus(tgt.ID, model.StatusIdle, "", &now)
	if applied > 0 {
		if toSource > 0 {
			s.log(rule.ID, tgt.ID, model.LogInfo, "[%s] %s → 本地，拉取变更 %d 项", rule.Name, tgt.Label, toSource)
		}
		if toTarget > 0 {
			if originLabel != "" && originLabel != tgt.Label {
				s.log(rule.ID, tgt.ID, model.LogInfo, "[%s] 本地 → %s，推送变更 %d 项（源自 %s）", rule.Name, tgt.Label, toTarget, originLabel)
			} else {
				s.log(rule.ID, tgt.ID, model.LogInfo, "[%s] 本地 → %s，推送变更 %d 项", rule.Name, tgt.Label, toTarget)
			}
		}
	}
	return true, mutatedSource
}

func (s *Syncer) resolveAndRecordConflict(rule model.SyncRule, tgt model.SyncTarget, act PlannedAction, srcPath, tgtPath string) (mutatedSource bool, err error) {
	now := time.Now()
	copyPath := uniqueConflictPath(ConflictCopyPath(srcPath, now))

	var winnerPath, loserPath, loserSide string
	if act.Winner == "target" {
		winnerPath, loserPath, loserSide = tgtPath, srcPath, "source"
	} else {
		winnerPath, loserPath, loserSide = srcPath, tgtPath, "target"
	}

	copyMeta, err := copyFileDirect(loserPath, copyPath)
	if err != nil {
		return false, fmt.Errorf("save conflict copy: %w", err)
	}

	var winMeta FileMeta
	if act.Winner == "target" {
		winMeta, err = copyFileDirect(winnerPath, srcPath)
		if err != nil {
			return false, fmt.Errorf("promote target winner: %w", err)
		}
		mutatedSource = true
	} else {
		winMeta, err = copyFileDirect(winnerPath, tgtPath)
		if err != nil {
			return false, fmt.Errorf("propagate source winner: %w", err)
		}
	}

	_ = s.Store.PutSnapshot(model.SnapshotEntry{
		TargetID: tgt.ID, RelPath: act.RelPath, Size: winMeta.Size, ModTimeMS: winMeta.ModTimeMS, SHA256: winMeta.SHA256,
	})
	_ = s.Store.AddConflict(model.ConflictRecord{
		RuleID:        rule.ID,
		TargetID:      tgt.ID,
		RelPath:       act.RelPath,
		Side:          loserSide,
		MainPath:      srcPath,
		ConflictPath:  copyPath,
		MainSize:      winMeta.Size,
		MainModTimeMS: winMeta.ModTimeMS,
		CopySize:      copyMeta.Size,
		CopyModTimeMS: copyMeta.ModTimeMS,
	})
	s.log(rule.ID, tgt.ID, model.LogWarn, "[%s → %s] 检测到冲突: %s，已保留较新版本并另存副本 %s",
		rule.Name, tgt.Label, act.RelPath, filepath.Base(copyPath))
	return mutatedSource, nil
}

func uniqueConflictPath(candidate string) string {
	if _, err := os.Stat(candidate); os.IsNotExist(err) {
		return candidate
	}
	dir := filepath.Dir(candidate)
	base := filepath.Base(candidate)
	ext := filepath.Ext(base)
	stem := strings.TrimSuffix(base, ext)
	for i := 1; i < 1000; i++ {
		next := filepath.Join(dir, fmt.Sprintf("%s_%d%s", stem, i, ext))
		if _, err := os.Stat(next); os.IsNotExist(err) {
			return next
		}
	}
	return candidate
}

// ResolveConflictKeepMain removes the conflict copy and marks the record resolved.
func (s *Syncer) ResolveConflictKeepMain(c model.ConflictRecord) error {
	if err := os.Remove(c.ConflictPath); err != nil && !os.IsNotExist(err) {
		return err
	}
	if err := s.Store.ResolveConflict(c.ID); err != nil {
		return err
	}
	s.log(c.RuleID, c.TargetID, model.LogInfo, "已解决冲突（保留主文件并删除副本）: %s", c.RelPath)
	s.notify()
	return nil
}

// ResolveConflictUseCopy overwrites main file with conflict copy, removes copy, and marks resolved.
func (s *Syncer) ResolveConflictUseCopy(c model.ConflictRecord) error {
	if _, err := copyFileDirect(c.ConflictPath, c.MainPath); err != nil {
		return err
	}
	if err := os.Remove(c.ConflictPath); err != nil && !os.IsNotExist(err) {
		return err
	}
	if err := s.Store.ResolveConflict(c.ID); err != nil {
		return err
	}
	s.log(c.RuleID, c.TargetID, model.LogInfo, "已解决冲突（用副本覆盖主文件）: %s", c.RelPath)
	s.notify()
	return nil
}

func scanSingleFile(filePath string) (map[string]FileMeta, error) {
	out := make(map[string]FileMeta)
	info, err := os.Stat(filePath)
	if os.IsNotExist(err) {
		return out, nil
	}
	if err != nil {
		return nil, err
	}
	if info.IsDir() {
		return nil, fmt.Errorf("expected file, got directory: %s", filePath)
	}
	out[singleFileKey] = FileMeta{
		Size:      info.Size(),
		ModTimeMS: info.ModTime().UnixMilli(),
	}
	return out, nil
}

func scanFolder(root string, extraIgnore []string) (map[string]FileMeta, error) {
	out := make(map[string]FileMeta)
	err := filepath.WalkDir(root, func(p string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if p == root {
			return nil
		}
		rel, err := filepath.Rel(root, p)
		if err != nil {
			return err
		}
		relSlash := filepath.ToSlash(rel)
		if ShouldIgnore(relSlash, extraIgnore) {
			if d.IsDir() {
				return filepath.SkipDir
			}
			return nil
		}
		if d.IsDir() {
			return nil
		}
		info, err := d.Info()
		if err != nil {
			return err
		}
		if !info.Mode().IsRegular() {
			return nil
		}
		out[relSlash] = FileMeta{
			Size:      info.Size(),
			ModTimeMS: info.ModTime().UnixMilli(),
		}
		return nil
	})
	return out, err
}

func sha256File(p string) (string, error) {
	f, err := os.Open(p)
	if err != nil {
		return "", err
	}
	defer f.Close()
	h := sha256.New()
	if _, err := io.Copy(h, f); err != nil {
		return "", err
	}
	return hex.EncodeToString(h.Sum(nil)), nil
}

// copyFileDirect writes directly to the real destination path (no .tmp dir rename)
// so macOS iCloud / OneDrive File Provider keep items ubiquitous.
func copyFileDirect(src, dst string) (FileMeta, error) {
	in, err := os.Open(src)
	if err != nil {
		return FileMeta{}, err
	}
	defer in.Close()

	srcInfo, err := in.Stat()
	if err != nil {
		return FileMeta{}, err
	}
	if err := os.MkdirAll(filepath.Dir(dst), 0o755); err != nil {
		return FileMeta{}, err
	}

	out, err := os.OpenFile(dst, os.O_CREATE|os.O_WRONLY|os.O_TRUNC, srcInfo.Mode().Perm())
	if err != nil {
		return FileMeta{}, err
	}
	h := sha256.New()
	w := io.MultiWriter(out, h)
	if _, err := io.Copy(w, in); err != nil {
		_ = out.Close()
		return FileMeta{}, err
	}
	if err := out.Sync(); err != nil {
		_ = out.Close()
		return FileMeta{}, err
	}
	if err := out.Close(); err != nil {
		return FileMeta{}, err
	}

	_ = os.Chtimes(dst, srcInfo.ModTime(), srcInfo.ModTime())
	dstInfo, err := os.Stat(dst)
	if err != nil {
		return FileMeta{
			Size:      srcInfo.Size(),
			ModTimeMS: srcInfo.ModTime().UnixMilli(),
			SHA256:    hex.EncodeToString(h.Sum(nil)),
		}, nil
	}
	return FileMeta{
		Size:      dstInfo.Size(),
		ModTimeMS: dstInfo.ModTime().UnixMilli(),
		SHA256:    hex.EncodeToString(h.Sum(nil)),
	}, nil
}
