package ui

import (
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"

	"leap-sync/internal/engine"
	"leap-sync/internal/model"
	"leap-sync/internal/platform"
	"leap-sync/internal/scheduler"
	"leap-sync/internal/store"

	"github.com/egoist/mygo"
)

type targetFormRow struct {
	id          string
	label       string
	path        string
	enable      bool
	defaultRoot string // Auto-opened in the folder picker for preset cloud drives
	presetID    string // Non-empty when bound to a preset cloud drive (locks name/icon editing inside rule form)
}

type driveQuickChoice struct {
	kind     CloudKind
	label    string
	rootPath string
	preset   *model.CustomCloudPreset
}

type activityBar struct {
	label   string
	count   int
	ratio   float32
	active  bool
	isEmpty bool
	ruleID  string
}

type cloudHealthItem struct {
	kind     CloudKind
	label    string
	detected bool
	total    int
	healthy  int
	warn     int
	errCount int
	ratio    float32
	state    string // "all_ok" | "warn" | "error" | "unbound"
	preset   *model.CustomCloudPreset
}

type ruleRowStats struct {
	totalTargets   int
	enabledTargets int
	healthyTargets int
	lastSync       *time.Time
	status         model.TargetStatus
	cbTargetID     string
	cbTargetLabel  string
}

// AppUI holds shared backend handles, cached snapshots, and UI interaction state.
type AppUI struct {
	Store  *store.Store
	Syncer *engine.Syncer
	Sched  *scheduler.Scheduler
	Roots  platform.CloudRoots

	Win      *mygo.Window
	Tray     *mygo.Tray
	Quitting bool

	// OnPowerSettingChanged is invoked when the user toggles sleep/idle auto-pause
	// or updates its idle threshold so the background power monitor reacts immediately.
	OnPowerSettingChanged func()

	mu              sync.Mutex
	rules           []model.SyncRule
	conflicts       []model.ConflictRecord
	logs            []model.SyncLogEntry
	settings        model.AppSettings
	paused          bool
	autoPaused      bool
	autoPauseReason string

	tab string // "dashboard" | "rules" | "conflicts" | "migration" | "settings"

	// Shared toolbar & dashboard filter state
	searchQuery     string
	activityTypeIdx int // 0=all, 1=folder, 2=file

	// Rule editor state
	formOpen      bool
	editingRuleID string
	formName      string
	formTypeIdx   int // 0 = folder, 1 = file
	formSource    string
	formIgnores   string
	formEnabled   bool
	formTargets   []targetFormRow
	moreDrivesOpen bool

	// Logs page state
	logsSubTab        int // 0=sync logs & conflicts, 1=system logs (rule & preset operations)
	logFilterIdx      int // 0=all, 1=info, 2=warn, 3=error
	logCloudFilter    CloudKind
	logMoreCloudsOpen bool

	// Settings form state
	settingsLoaded        bool
	setIntervalStr        string
	setCBCountStr         string
	setCBRatioStr         string
	setStartAtLogin       bool
	setPauseOnSleepOrIdle bool
	setIdlePauseMinStr    string

	// Custom cloud preset editor state (Settings)
	presetFormOpen  bool
	editingPresetID string
	presetName      string
	presetRootPath  string
	presetIconKey   string
	presetIconPath  string

	notice      string
	noticeIsErr bool
	noticeSeq   uint64
}

func NewAppUI(st *store.Store, syncer *engine.Syncer, sched *scheduler.Scheduler, roots platform.CloudRoots) *AppUI {
	u := &AppUI{
		Store:          st,
		Syncer:         syncer,
		Sched:          sched,
		Roots:          roots,
		tab:            "dashboard",
		logCloudFilter: CloudAll,
	}
	u.Reload()
	return u
}

// Reload refreshes the cached database snapshot and requests a window redraw.
// Safe to call from any goroutine.
func (u *AppUI) Reload() {
	rules, _ := u.Store.ListRules()
	conflicts, _ := u.Store.ListConflicts(true)
	settings, err := u.Store.GetSettings()
	if err != nil {
		settings = model.DefaultSettings()
	}
	// Load the full retained log window so dashboard charts and client-side cloud/level filters stay consistent.
	logs, _ := u.Store.ListLogs("all", 500)

	// Automatically seed unified presets from detected cloud roots and existing rules once.
	if seedDefaultPresetsIfNeeded(rules, u.Roots, &settings) {
		_ = u.Store.SaveSettings(settings)
	}

	u.mu.Lock()
	u.rules = rules
	u.conflicts = conflicts
	u.logs = logs
	u.settings = settings
	if u.Sched != nil {
		u.paused = u.Sched.IsPaused()
		u.autoPaused, u.autoPauseReason = u.Sched.IsAutoPaused()
	} else {
		u.paused = settings.Paused
		u.autoPaused = false
		u.autoPauseReason = ""
	}
	if !u.settingsLoaded {
		u.loadSettingsFormLocked(settings)
	}
	win := u.Win
	u.mu.Unlock()

	if win != nil {
		win.Invalidate()
	}
}

func (u *AppUI) loadSettingsFormLocked(cfg model.AppSettings) {
	u.setIntervalStr = strconv.Itoa(cfg.ScanIntervalSec)
	u.setCBCountStr = strconv.Itoa(cfg.CircuitBreakerCount)
	u.setCBRatioStr = fmt.Sprintf("%.2f", cfg.CircuitBreakerRatio)
	u.setStartAtLogin = cfg.StartAtLogin
	u.setPauseOnSleepOrIdle = cfg.PauseOnSleepOrIdle
	idleMin := cfg.IdlePauseMinutes
	if idleMin <= 0 {
		idleMin = 15
	}
	u.setIdlePauseMinStr = strconv.Itoa(idleMin)
	u.settingsLoaded = true
}

func (u *AppUI) setNotice(msg string, isErr bool) {
	u.mu.Lock()
	u.notice = msg
	u.noticeIsErr = isErr
	u.noticeSeq++
	seq := u.noticeSeq
	win := u.Win
	u.mu.Unlock()
	if win != nil {
		win.Invalidate()
	}
	go func() {
		time.Sleep(3500 * time.Millisecond)
		u.mu.Lock()
		if u.noticeSeq != seq {
			u.mu.Unlock()
			return
		}
		u.notice = ""
		u.noticeIsErr = false
		w := u.Win
		u.mu.Unlock()
		if w != nil {
			w.Invalidate()
		}
	}()
}

func (u *AppUI) clearNotice() {
	u.mu.Lock()
	u.notice = ""
	u.noticeIsErr = false
	u.noticeSeq++
	u.mu.Unlock()
}

func (u *AppUI) snapshot() (rules []model.SyncRule, conflicts []model.ConflictRecord, logs []model.SyncLogEntry, settings model.AppSettings, paused bool, notice string, noticeIsErr bool) {
	u.mu.Lock()
	defer u.mu.Unlock()
	return u.rules, u.conflicts, u.logs, u.settings, u.paused, u.notice, u.noticeIsErr
}

func (u *AppUI) autoPauseSnapshot() (bool, string) {
	u.mu.Lock()
	defer u.mu.Unlock()
	return u.autoPaused, u.autoPauseReason
}

func (u *AppUI) switchTab(id string) {
	u.tab = id
	u.clearNotice()
	if id == "settings" {
		u.mu.Lock()
		u.loadSettingsFormLocked(u.settings)
		u.mu.Unlock()
	}
	if id == "conflicts" {
		go u.Reload()
	}
}

func tabTitle(id string) string {
	switch id {
	case "rules":
		return "同步规则"
	case "conflicts":
		return "日志与冲突"
	case "migration":
		return "配置迁移"
	case "settings":
		return "设置"
	default:
		return "同步概览"
	}
}

const systemLogPrefix = "[系统] "

func (u *AppUI) logSystem(level model.LogLevel, format string, args ...any) {
	msg := systemLogPrefix + fmt.Sprintf(format, args...)
	_ = u.Store.AppendLog("", "", level, msg)
}

func isSystemLog(entry model.SyncLogEntry) bool {
	return strings.HasPrefix(entry.Message, systemLogPrefix)
}

func systemLogDisplay(entry model.SyncLogEntry) (category string, cleanMsg string) {
	msg := strings.TrimPrefix(entry.Message, systemLogPrefix)
	switch {
	case strings.Contains(msg, "预设"):
		return "预设", msg
	case strings.Contains(msg, "规则"):
		return "规则", msg
	case strings.Contains(msg, "导入") || strings.Contains(msg, "导出") || strings.Contains(msg, "配置"):
		return "迁移", msg
	case strings.Contains(msg, "暂停") || strings.Contains(msg, "恢复") || strings.Contains(msg, "同步"):
		return "调度", msg
	default:
		return "设置", msg
	}
}

func filteredSystemLogs(logs []model.SyncLogEntry, levelIdx int, query string) []model.SyncLogEntry {
	lvl := logFilterLevel(levelIdx)
	q := strings.ToLower(strings.TrimSpace(query))
	out := make([]model.SyncLogEntry, 0)
	for _, entry := range logs {
		if !isSystemLog(entry) {
			continue
		}
		if lvl != "all" && string(entry.Level) != lvl {
			continue
		}
		if q != "" && !strings.Contains(strings.ToLower(entry.Message), q) {
			continue
		}
		out = append(out, entry)
	}
	return out
}

func filteredSyncLogsOnly(logs []model.SyncLogEntry, rules []model.SyncRule, roots platform.CloudRoots, presets []model.CustomCloudPreset, levelIdx int, cloudFilter CloudKind, query string) []model.SyncLogEntry {
	raw := filteredLogsWithPresets(logs, rules, roots, presets, levelIdx, cloudFilter, query)
	out := make([]model.SyncLogEntry, 0, len(raw))
	for _, e := range raw {
		if !isSystemLog(e) {
			out = append(out, e)
		}
	}
	return out
}

func (u *AppUI) openLogsDir() {
	dbPath, err := store.DefaultDBPath()
	if err != nil {
		u.setNotice("定位日志目录失败: "+err.Error(), true)
		return
	}
	dir := filepath.Dir(dbPath)
	if err := mygo.Shell.OpenPath(dir); err != nil {
		u.setNotice("打开日志目录失败: "+err.Error(), true)
		return
	}
	u.setNotice("已打开日志与数据目录: "+dir, false)
}

func (u *AppUI) openNewRuleForm(ruleType model.RuleType) {
	u.mu.Lock()
	defer u.mu.Unlock()
	u.formOpen = true
	u.editingRuleID = ""
	u.formName = ""
	if ruleType == model.RuleFile {
		u.formTypeIdx = 1
	} else {
		u.formTypeIdx = 0
	}
	u.formSource = ""
	u.formIgnores = ""
	u.formEnabled = true
	u.formTargets = []targetFormRow{{label: "OneDrive", enable: true}}
	u.notice = ""
}

func (u *AppUI) openEditRuleForm(r model.SyncRule) {
	u.mu.Lock()
	defer u.mu.Unlock()
	u.formOpen = true
	u.editingRuleID = r.ID
	u.formName = r.Name
	if r.Type == model.RuleFile {
		u.formTypeIdx = 1
	} else {
		u.formTypeIdx = 0
	}
	u.formSource = r.SourcePath
	u.formIgnores = strings.Join(r.IgnorePatterns, ", ")
	u.formEnabled = r.Enabled
	u.formTargets = make([]targetFormRow, 0, len(r.Targets))
	for _, t := range r.Targets {
		row := targetFormRow{
			id:     t.ID,
			label:  t.Label,
			path:   t.TargetPath,
			enable: t.Enabled,
		}
		if p := matchCustomPreset(t.Label, t.TargetPath, u.settings.CustomClouds); p != nil {
			row.presetID = p.ID
			row.defaultRoot = p.RootPath
		}
		u.formTargets = append(u.formTargets, row)
	}
	if len(u.formTargets) == 0 {
		u.formTargets = []targetFormRow{{label: "目标 1", enable: true}}
	}
	u.notice = ""
}

func (u *AppUI) addCloudTarget(label, rootPath string) {
	u.addPresetTarget("", label, rootPath)
}

func (u *AppUI) addPresetTarget(presetID, label, rootPath string) {
	u.mu.Lock()
	defer u.mu.Unlock()
	suggested := rootPath
	if u.formTypeIdx == 0 && u.formName != "" && rootPath != "" {
		suggested = rootPath + "/" + u.formName
	}
	for i := range u.formTargets {
		if strings.TrimSpace(u.formTargets[i].path) == "" {
			u.formTargets[i].label = label
			u.formTargets[i].path = suggested
			u.formTargets[i].defaultRoot = rootPath
			u.formTargets[i].presetID = presetID
			u.formTargets[i].enable = true
			return
		}
	}
	u.formTargets = append(u.formTargets, targetFormRow{
		label:       label,
		path:        suggested,
		defaultRoot: rootPath,
		presetID:    presetID,
		enable:      true,
	})
}

// seedDefaultPresetsIfNeeded populates unified CustomClouds on first run from
// detected cloud roots and any drives already used in existing rules.
func seedDefaultPresetsIfNeeded(rules []model.SyncRule, roots platform.CloudRoots, settings *model.AppSettings) bool {
	if settings.PresetsInitialized || len(settings.CustomClouds) > 0 {
		return false
	}

	seenKey := map[string]bool{}
	seenName := map[string]bool{}
	add := func(id, name, root, iconKey string) {
		name = strings.TrimSpace(name)
		root = strings.TrimSpace(root)
		if name == "" || root == "" || seenName[strings.ToLower(name)] {
			return
		}
		seenName[strings.ToLower(name)] = true
		seenKey[iconKey] = true
		settings.CustomClouds = append(settings.CustomClouds, model.CustomCloudPreset{
			ID:       id,
			Name:     name,
			RootPath: filepath.Clean(root),
			IconKey:  iconKey,
		})
	}

	// Infer root path for a target inside an existing rule.
	inferRoot := func(ruleType model.RuleType, targetPath string) string {
		clean := filepath.Clean(targetPath)
		if ruleType == model.RuleFile {
			if info, err := os.Stat(clean); err == nil && info.IsDir() {
				return clean
			}
			return filepath.Dir(clean)
		}
		return filepath.Dir(clean)
	}

	// 1. Seed the three standard cloud drives from detected roots (or existing rules fallback).
	known := []struct {
		id      string
		kind    CloudKind
		name    string
		iconKey string
		root    string
	}{
		{"preset-onedrive", CloudOneDrive, "OneDrive", "onedrive", roots.OneDrive},
		{"preset-gdrive", CloudGDrive, "Google Drive", "gdrive", roots.GDrive},
		{"preset-icloud", CloudICloud, "iCloud Drive", "icloud", roots.ICloud},
	}
	for _, k := range known {
		root := k.root
		if root == "" {
			for _, r := range rules {
				for _, tgt := range r.Targets {
					if classifyCloudType(tgt.Label, tgt.TargetPath, roots) == k.kind && tgt.TargetPath != "" {
						root = inferRoot(r.Type, tgt.TargetPath)
						break
					}
				}
				if root != "" {
					break
				}
			}
		}
		if root != "" {
			add(k.id, k.name, root, k.iconKey)
		}
	}

	// 2. Also pick up any additional drives already referenced in existing rules.
	for _, r := range rules {
		for _, tgt := range r.Targets {
			if tgt.TargetPath == "" || tgt.Label == "" {
				continue
			}
			lbl := strings.TrimSpace(tgt.Label)
			if seenName[strings.ToLower(lbl)] {
				continue
			}
			kind := classifyCloudType(lbl, tgt.TargetPath, roots)
			if (kind == CloudOneDrive && seenKey["onedrive"]) ||
				(kind == CloudGDrive && seenKey["gdrive"]) ||
				(kind == CloudICloud && seenKey["icloud"]) {
				continue
			}
			iconKey := guessPresetIconKey(lbl + " " + tgt.TargetPath)
			id := "preset-" + strings.ReplaceAll(strings.ToLower(lbl), " ", "-")
			add(id, lbl, inferRoot(r.Type, tgt.TargetPath), iconKey)
		}
	}

	settings.PresetsInitialized = true
	return true
}

func guessPresetIconKey(hay string) string {
	s := strings.ToLower(hay)
	switch {
	case strings.Contains(s, "onedrive"):
		return "onedrive"
	case strings.Contains(s, "google") || strings.Contains(s, "gdrive"):
		return "gdrive"
	case strings.Contains(s, "icloud"):
		return "icloud"
	case strings.Contains(s, "dropbox"):
		return "dropbox"
	case strings.Contains(s, "nutstore") || strings.Contains(s, "坚果"):
		return "nutstore"
	case strings.Contains(s, "aliyun") || strings.Contains(s, "阿里"):
		return "aliyun"
	case strings.Contains(s, "baidu") || strings.Contains(s, "百度"):
		return "baidu"
	case strings.Contains(s, "nextcloud"):
		return "nextcloud"
	case strings.Contains(s, "webdav"):
		return "webdav"
	case strings.Contains(s, "s3") || strings.Contains(s, "oss") || strings.Contains(s, "cos"):
		return "s3"
	default:
		return "nas"
	}
}

func (u *AppUI) buildDriveQuickChoices(presets []model.CustomCloudPreset) (inline []driveQuickChoice, overflow []driveQuickChoice) {
	all := make([]driveQuickChoice, 0, len(presets))
	for i := range presets {
		p := presets[i]
		all = append(all, driveQuickChoice{kind: presetCloudKind(p.ID), label: p.Name, rootPath: p.RootPath, preset: &p})
	}
	const maxInline = 3
	if len(all) <= maxInline {
		return all, nil
	}
	return all[:maxInline], all[maxInline:]
}

func resolveTargetDefaultDir(row targetFormRow, roots platform.CloudRoots, presets []model.CustomCloudPreset) string {
	cur := strings.TrimSpace(row.path)
	if cur != "" {
		if info, err := os.Stat(cur); err == nil && info.IsDir() {
			return cur
		}
		parent := filepath.Dir(cur)
		if info, err := os.Stat(parent); err == nil && info.IsDir() {
			return parent
		}
	}
	if strings.TrimSpace(row.defaultRoot) != "" {
		if info, err := os.Stat(row.defaultRoot); err == nil && info.IsDir() {
			return row.defaultRoot
		}
	}
	if p := matchCustomPreset(row.label, row.path, presets); p != nil && p.RootPath != "" {
		return p.RootPath
	}
	switch classifyCloudType(row.label, row.path, roots) {
	case CloudOneDrive:
		return roots.OneDrive
	case CloudGDrive:
		return roots.GDrive
	case CloudICloud:
		return roots.ICloud
	}
	return ""
}

func logFilterLevel(idx int) string {
	switch idx {
	case 1:
		return string(model.LogInfo)
	case 2:
		return string(model.LogWarn)
	case 3:
		return string(model.LogError)
	default:
		return "all"
	}
}

func formatBytes(n int64) string {
	if n < 1024 {
		return fmt.Sprintf("%d B", n)
	}
	if n < 1024*1024 {
		return fmt.Sprintf("%.1f KB", float64(n)/1024)
	}
	return fmt.Sprintf("%.1f MB", float64(n)/(1024*1024))
}

func latestSyncTime(rules []model.SyncRule) *time.Time {
	var latest *time.Time
	for _, r := range rules {
		for _, tgt := range r.Targets {
			if tgt.LastSyncAt == nil {
				continue
			}
			if latest == nil || tgt.LastSyncAt.After(*latest) {
				ts := *tgt.LastSyncAt
				latest = &ts
			}
		}
	}
	return latest
}

func computeRuleStats(r model.SyncRule) ruleRowStats {
	st := ruleRowStats{
		totalTargets: len(r.Targets),
		status:       model.StatusIdle,
	}
	severity := func(s model.TargetStatus) int {
		switch s {
		case model.StatusError:
			return 5
		case model.StatusCircuitBreaker:
			return 4
		case model.StatusOffline:
			return 3
		case model.StatusSyncing:
			return 2
		default:
			return 1
		}
	}
	worst := 0
	for _, tgt := range r.Targets {
		if tgt.LastSyncAt != nil {
			if st.lastSync == nil || tgt.LastSyncAt.After(*st.lastSync) {
				ts := *tgt.LastSyncAt
				st.lastSync = &ts
			}
		}
		if !tgt.Enabled {
			continue
		}
		st.enabledTargets++
		if tgt.Status == model.StatusIdle || tgt.Status == model.StatusSyncing {
			st.healthyTargets++
		}
		if tgt.Status == model.StatusCircuitBreaker && st.cbTargetID == "" {
			st.cbTargetID = tgt.ID
			st.cbTargetLabel = tgt.Label
		}
		if sv := severity(tgt.Status); sv > worst {
			worst = sv
			st.status = tgt.Status
		}
	}
	return st
}

func buildTargetIndex(rules []model.SyncRule) (map[string]model.SyncRule, map[string]model.SyncTarget) {
	ruleMap := make(map[string]model.SyncRule, len(rules))
	targetMap := make(map[string]model.SyncTarget)
	for _, r := range rules {
		ruleMap[r.ID] = r
		for _, tgt := range r.Targets {
			targetMap[tgt.ID] = tgt
		}
	}
	return ruleMap, targetMap
}

func resolveLogCloud(entry model.SyncLogEntry, targetMap map[string]model.SyncTarget, roots platform.CloudRoots) CloudKind {
	return resolveLogCloudWithPresets(entry, targetMap, roots, nil)
}

func resolveLogCloudWithPresets(entry model.SyncLogEntry, targetMap map[string]model.SyncTarget, roots platform.CloudRoots, presets []model.CustomCloudPreset) CloudKind {
	if entry.TargetID != "" {
		if tgt, ok := targetMap[entry.TargetID]; ok {
			return classifyCloudKindWithPresets(tgt.Label, tgt.TargetPath, roots, presets)
		}
	}
	msg := strings.ToLower(entry.Message)
	for _, p := range presets {
		if strings.TrimSpace(p.Name) != "" && strings.Contains(msg, strings.ToLower(p.Name)) {
			return presetCloudKind(p.ID)
		}
	}
	switch {
	case strings.Contains(msg, "onedrive"):
		return CloudOneDrive
	case strings.Contains(msg, "google") || strings.Contains(msg, "gdrive") || strings.Contains(msg, "我的云端硬盘") || strings.Contains(msg, "my drive"):
		return CloudGDrive
	case strings.Contains(msg, "icloud") || strings.Contains(msg, "com~apple~clouddocs"):
		return CloudICloud
	default:
		return ""
	}
}

func filteredRules(rules []model.SyncRule, query string) []model.SyncRule {
	q := strings.ToLower(strings.TrimSpace(query))
	if q == "" {
		return rules
	}
	out := make([]model.SyncRule, 0, len(rules))
	for _, r := range rules {
		if strings.Contains(strings.ToLower(r.Name), q) ||
			strings.Contains(strings.ToLower(r.SourcePath), q) {
			out = append(out, r)
			continue
		}
		matched := false
		for _, tgt := range r.Targets {
			if strings.Contains(strings.ToLower(tgt.Label), q) ||
				strings.Contains(strings.ToLower(tgt.TargetPath), q) {
				matched = true
				break
			}
		}
		if matched {
			out = append(out, r)
		}
	}
	return out
}

func filteredLogs(logs []model.SyncLogEntry, rules []model.SyncRule, roots platform.CloudRoots, levelIdx int, cloudFilter CloudKind, query string) []model.SyncLogEntry {
	return filteredLogsWithPresets(logs, rules, roots, nil, levelIdx, cloudFilter, query)
}

func filteredLogsWithPresets(logs []model.SyncLogEntry, rules []model.SyncRule, roots platform.CloudRoots, presets []model.CustomCloudPreset, levelIdx int, cloudFilter CloudKind, query string) []model.SyncLogEntry {
	lvl := logFilterLevel(levelIdx)
	q := strings.ToLower(strings.TrimSpace(query))
	ruleMap, targetMap := buildTargetIndex(rules)

	out := make([]model.SyncLogEntry, 0, len(logs))
	for _, entry := range logs {
		if lvl != "all" && string(entry.Level) != lvl {
			continue
		}
		if cloudFilter != CloudAll {
			kind := resolveLogCloudWithPresets(entry, targetMap, roots, presets)
			if kind != cloudFilter {
				continue
			}
		}
		if q != "" {
			hay := strings.ToLower(entry.Message)
			if r, ok := ruleMap[entry.RuleID]; ok {
				hay += " " + strings.ToLower(r.Name) + " " + strings.ToLower(r.SourcePath)
			}
			if tgt, ok := targetMap[entry.TargetID]; ok {
				hay += " " + strings.ToLower(tgt.Label) + " " + strings.ToLower(tgt.TargetPath)
			}
			if !strings.Contains(hay, q) {
				continue
			}
		}
		out = append(out, entry)
	}
	return out
}

func buildActivityBars(rules []model.SyncRule, logs []model.SyncLogEntry, typeFilterIdx int) (bars []activityBar, totalLogs int, isEmpty bool) {
	matching := make([]model.SyncRule, 0, len(rules))
	allowed := make(map[string]bool, len(rules))
	for _, r := range rules {
		if typeFilterIdx == 1 && r.Type != model.RuleFolder {
			continue
		}
		if typeFilterIdx == 2 && r.Type != model.RuleFile {
			continue
		}
		matching = append(matching, r)
		allowed[r.ID] = true
	}

	if len(matching) == 0 {
		placeholders := []string{"规则 1", "规则 2", "规则 3", "规则 4", "规则 5"}
		bars = make([]activityBar, 0, len(placeholders))
		for _, lbl := range placeholders {
			bars = append(bars, activityBar{label: lbl, isEmpty: true})
		}
		return bars, 0, true
	}

	counts := make(map[string]int, len(matching))
	for _, l := range logs {
		if allowed[l.RuleID] {
			counts[l.RuleID]++
			totalLogs++
		}
	}

	type scored struct {
		rule  model.SyncRule
		count int
	}
	items := make([]scored, 0, len(matching))
	for _, r := range matching {
		items = append(items, scored{rule: r, count: counts[r.ID]})
	}
	sort.SliceStable(items, func(i, j int) bool {
		if items[i].count != items[j].count {
			return items[i].count > items[j].count
		}
		return items[i].rule.CreatedAt.Before(items[j].rule.CreatedAt)
	})
	if len(items) > 7 {
		items = items[:7]
	}

	maxCount := 0
	for _, it := range items {
		if it.count > maxCount {
			maxCount = it.count
		}
	}

	if maxCount == 0 {
		for _, it := range items {
			bars = append(bars, activityBar{
				label:   it.rule.Name,
				count:   0,
				isEmpty: true,
				ruleID:  it.rule.ID,
			})
		}
		return bars, 0, true
	}

	for i, it := range items {
		bars = append(bars, activityBar{
			label:   it.rule.Name,
			count:   it.count,
			ratio:   float32(it.count) / float32(maxCount),
			active:  i == 0,
			isEmpty: it.count == 0,
			ruleID:  it.rule.ID,
		})
	}
	return bars, totalLogs, false
}

func buildCloudHealthStats(rules []model.SyncRule, roots platform.CloudRoots) []cloudHealthItem {
	return buildCloudHealthStatsWithPresets(rules, roots, nil)
}

func buildCloudHealthStatsWithPresets(rules []model.SyncRule, roots platform.CloudRoots, presets []model.CustomCloudPreset) []cloudHealthItem {
	if len(presets) == 0 {
		order := []CloudKind{CloudOneDrive, CloudGDrive, CloudICloud, CloudLocal}
		byKind := make(map[CloudKind]*cloudHealthItem, 4)
		for _, k := range order {
			detected := false
			switch k {
			case CloudOneDrive:
				detected = roots.OneDrive != ""
			case CloudGDrive:
				detected = roots.GDrive != ""
			case CloudICloud:
				detected = roots.ICloud != ""
			case CloudLocal:
				detected = true
			}
			byKind[k] = &cloudHealthItem{
				kind:     k,
				label:    cloudKindLabel(k),
				detected: detected,
			}
		}

		for _, r := range rules {
			for _, tgt := range r.Targets {
				if !tgt.Enabled {
					continue
				}
				k := classifyCloudType(tgt.Label, tgt.TargetPath, roots)
				it := byKind[k]
				it.total++
				switch tgt.Status {
				case model.StatusIdle, model.StatusSyncing:
					it.healthy++
				case model.StatusError:
					it.errCount++
				default:
					it.warn++
				}
			}
		}

		out := make([]cloudHealthItem, 0, 4)
		for _, k := range order {
			it := byKind[k]
			if k == CloudLocal && it.total == 0 {
				continue
			}
			finalizeHealthItem(it)
			out = append(out, *it)
		}
		return out
	}

	byKey := make(map[CloudKind]*cloudHealthItem, len(presets)+1)
	order := make([]CloudKind, 0, len(presets)+1)
	for i := range presets {
		p := presets[i]
		k := presetCloudKind(p.ID)
		detected := false
		if info, err := os.Stat(p.RootPath); err == nil && info.IsDir() {
			detected = true
		}
		pc := p
		byKey[k] = &cloudHealthItem{
			kind:     k,
			label:    p.Name,
			detected: detected,
			preset:   &pc,
		}
		order = append(order, k)
	}
	localItem := &cloudHealthItem{kind: CloudLocal, label: cloudKindLabel(CloudLocal), detected: true}
	byKey[CloudLocal] = localItem

	for _, r := range rules {
		for _, tgt := range r.Targets {
			if !tgt.Enabled {
				continue
			}
			k := classifyCloudKindWithPresets(tgt.Label, tgt.TargetPath, roots, presets)
			it, ok := byKey[k]
			if !ok {
				it = localItem
			}
			it.total++
			switch tgt.Status {
			case model.StatusIdle, model.StatusSyncing:
				it.healthy++
			case model.StatusError:
				it.errCount++
			default:
				it.warn++
			}
		}
	}

	out := make([]cloudHealthItem, 0, len(order)+1)
	for _, k := range order {
		it := byKey[k]
		finalizeHealthItem(it)
		out = append(out, *it)
	}
	if localItem.total > 0 {
		finalizeHealthItem(localItem)
		out = append(out, *localItem)
	}
	return out
}

func finalizeHealthItem(it *cloudHealthItem) {
	switch {
	case it.total == 0:
		it.state = "unbound"
		it.ratio = 0
	case it.errCount > 0:
		it.state = "error"
		it.ratio = float32(it.healthy) / float32(it.total)
	case it.warn > 0:
		it.state = "warn"
		it.ratio = float32(it.healthy) / float32(it.total)
	default:
		it.state = "all_ok"
		it.ratio = 1
	}
}

func shortenLabel(s string, maxRunes int) string {
	rs := []rune(s)
	if len(rs) <= maxRunes {
		return s
	}
	return string(rs[:maxRunes-1]) + "…"
}

func detectedCloudCount(roots platform.CloudRoots) int {
	n := 0
	if roots.OneDrive != "" {
		n++
	}
	if roots.GDrive != "" {
		n++
	}
	if roots.ICloud != "" {
		n++
	}
	return n
}
