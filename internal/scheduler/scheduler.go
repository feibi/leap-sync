package scheduler

import (
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"

	"leap-sync/internal/engine"
	"leap-sync/internal/model"
	"leap-sync/internal/store"

	"github.com/fsnotify/fsnotify"
)

const debounceDelay = 1500 * time.Millisecond

// Scheduler coordinates fsnotify debounced triggers and periodic full scans.
type Scheduler struct {
	store  *store.Store
	syncer *engine.Syncer

	mu       sync.Mutex
	watcher  *fsnotify.Watcher
	watches  map[string]watchEntry // watched dir -> rule mapping
	timers   map[string]*time.Timer
	ruleBusy        map[string]bool
	ruleRedo        map[string]bool
	paused          bool
	autoPaused      bool
	autoPauseReason string
	interval        time.Duration
	resetCh         chan time.Duration
	stopCh          chan struct{}
	stopped         bool
}

type watchEntry struct {
	ruleID   string
	ruleType model.RuleType
	srcPath  string
	ignores  []string
}

func New(st *store.Store, syncer *engine.Syncer) (*Scheduler, error) {
	w, err := fsnotify.NewWatcher()
	if err != nil {
		return nil, err
	}
	cfg, err := st.GetSettings()
	if err != nil {
		cfg = model.DefaultSettings()
	}
	return &Scheduler{
		store:    st,
		syncer:   syncer,
		watcher:  w,
		watches:  map[string]watchEntry{},
		timers:   map[string]*time.Timer{},
		ruleBusy: map[string]bool{},
		ruleRedo: map[string]bool{},
		paused:   cfg.Paused,
		interval: time.Duration(cfg.ScanIntervalSec) * time.Second,
		resetCh:  make(chan time.Duration, 1),
		stopCh:   make(chan struct{}),
	}, nil
}

// Start begins watching filesystem events and running the periodic ticker.
func (sc *Scheduler) Start() {
	_ = sc.ReloadWatchers()
	go sc.watchLoop()
	go sc.tickerLoop()
}

// Stop shuts down watcher, timers, and background loops.
func (sc *Scheduler) Stop() {
	sc.mu.Lock()
	if sc.stopped {
		sc.mu.Unlock()
		return
	}
	sc.stopped = true
	for _, t := range sc.timers {
		t.Stop()
	}
	sc.timers = map[string]*time.Timer{}
	close(sc.stopCh)
	sc.mu.Unlock()
	_ = sc.watcher.Close()
}

func (sc *Scheduler) IsPaused() bool {
	sc.mu.Lock()
	defer sc.mu.Unlock()
	return sc.paused
}

// IsAutoPaused reports whether automatic sync is temporarily paused due to
// system sleep, screen lock, or user inactivity.
func (sc *Scheduler) IsAutoPaused() (bool, string) {
	sc.mu.Lock()
	defer sc.mu.Unlock()
	return sc.autoPaused, sc.autoPauseReason
}

// IsEffectivelyPaused reports whether either manual pause or sleep/idle auto-pause is active.
func (sc *Scheduler) IsEffectivelyPaused() bool {
	sc.mu.Lock()
	defer sc.mu.Unlock()
	return sc.paused || sc.autoPaused
}

// SetAutoPaused updates the transient sleep/idle pause flag without overwriting
// the user's persisted manual pause setting. It returns true if the state changed.
func (sc *Scheduler) SetAutoPaused(autoPaused bool, reason string) bool {
	sc.mu.Lock()
	if !autoPaused {
		reason = ""
	}
	changed := sc.autoPaused != autoPaused || sc.autoPauseReason != reason
	sc.autoPaused = autoPaused
	sc.autoPauseReason = reason
	sc.mu.Unlock()
	if changed && sc.syncer.OnChange != nil {
		sc.syncer.OnChange()
	}
	return changed
}

func (sc *Scheduler) SetPaused(paused bool) error {
	cfg, err := sc.store.GetSettings()
	if err != nil {
		cfg = model.DefaultSettings()
	}
	cfg.Paused = paused
	if err := sc.store.SaveSettings(cfg); err != nil {
		return err
	}
	sc.mu.Lock()
	sc.paused = paused
	sc.mu.Unlock()
	if sc.syncer.OnChange != nil {
		sc.syncer.OnChange()
	}
	return nil
}

func (sc *Scheduler) UpdateInterval(sec int) {
	if sec < 5 {
		sec = 30
	}
	d := time.Duration(sec) * time.Second
	sc.mu.Lock()
	sc.interval = d
	sc.mu.Unlock()
	select {
	case sc.resetCh <- d:
	default:
	}
}

// ReloadWatchers refreshes fsnotify directory watches for all enabled rules.
func (sc *Scheduler) ReloadWatchers() error {
	rules, err := sc.store.ListRules()
	if err != nil {
		return err
	}

	next := map[string]watchEntry{}
	for _, r := range rules {
		if !r.Enabled {
			continue
		}
		if r.Type == model.RuleFile {
			dir := filepath.Clean(filepath.Dir(r.SourcePath))
			if info, err := os.Stat(dir); err == nil && info.IsDir() {
				next[dir] = watchEntry{ruleID: r.ID, ruleType: r.Type, srcPath: filepath.Clean(r.SourcePath), ignores: r.IgnorePatterns}
			}
			continue
		}
		root := filepath.Clean(r.SourcePath)
		if info, err := os.Stat(root); err != nil || !info.IsDir() {
			continue
		}
		_ = filepath.WalkDir(root, func(p string, d fs.DirEntry, err error) error {
			if err != nil || !d.IsDir() {
				return nil
			}
			if p != root {
				rel, rerr := filepath.Rel(root, p)
				if rerr == nil && engine.ShouldIgnore(filepath.ToSlash(rel), r.IgnorePatterns) {
					return filepath.SkipDir
				}
			}
			next[filepath.Clean(p)] = watchEntry{ruleID: r.ID, ruleType: r.Type, srcPath: root, ignores: r.IgnorePatterns}
			return nil
		})
	}

	sc.mu.Lock()
	for dir := range sc.watches {
		if _, keep := next[dir]; !keep {
			_ = sc.watcher.Remove(dir)
		}
	}
	for dir := range next {
		if _, exists := sc.watches[dir]; !exists {
			_ = sc.watcher.Add(dir)
		}
	}
	sc.watches = next
	sc.mu.Unlock()
	return nil
}

// SyncAll asynchronously triggers sync for all enabled rules.
func (sc *Scheduler) SyncAll() {
	rules, err := sc.store.ListRules()
	if err != nil {
		return
	}
	for _, r := range rules {
		if r.Enabled {
			go sc.runRule(r.ID, engine.SyncOptions{})
		}
	}
}

// SyncRule asynchronously triggers sync for one rule.
func (sc *Scheduler) SyncRule(ruleID string) {
	go sc.runRule(ruleID, engine.SyncOptions{})
}

// BypassAndSyncTarget triggers a sync for one rule while bypassing circuit breaker for one target.
func (sc *Scheduler) BypassAndSyncTarget(ruleID, targetID string) {
	go sc.runRule(ruleID, engine.SyncOptions{BypassTargetID: targetID})
}

func (sc *Scheduler) runRule(ruleID string, opts engine.SyncOptions) {
	sc.mu.Lock()
	if sc.stopped {
		sc.mu.Unlock()
		return
	}
	if sc.ruleBusy[ruleID] {
		sc.ruleRedo[ruleID] = true
		sc.mu.Unlock()
		return
	}
	sc.ruleBusy[ruleID] = true
	sc.mu.Unlock()

	for {
		rule, ok, err := sc.store.GetRule(ruleID)
		if err == nil && ok && rule.Enabled {
			_ = sc.syncer.SyncRule(rule, opts)
			opts = engine.SyncOptions{}
		}
		sc.mu.Lock()
		if sc.ruleRedo[ruleID] && !sc.stopped {
			sc.ruleRedo[ruleID] = false
			sc.mu.Unlock()
			continue
		}
		delete(sc.ruleBusy, ruleID)
		sc.mu.Unlock()
		break
	}
	// Pick up newly created subdirectories after sync.
	_ = sc.ReloadWatchers()
}

func (sc *Scheduler) scheduleDebounced(ruleID string) {
	sc.mu.Lock()
	defer sc.mu.Unlock()
	if sc.stopped || sc.paused || sc.autoPaused {
		return
	}
	if t, ok := sc.timers[ruleID]; ok {
		t.Reset(debounceDelay)
		return
	}
	sc.timers[ruleID] = time.AfterFunc(debounceDelay, func() {
		sc.mu.Lock()
		delete(sc.timers, ruleID)
		paused := sc.paused || sc.autoPaused
		sc.mu.Unlock()
		if !paused {
			sc.runRule(ruleID, engine.SyncOptions{})
		}
	})
}

func (sc *Scheduler) watchLoop() {
	for {
		select {
		case <-sc.stopCh:
			return
		case ev, ok := <-sc.watcher.Events:
			if !ok {
				return
			}
			dir := filepath.Clean(filepath.Dir(ev.Name))
			sc.mu.Lock()
			entry, exists := sc.watches[dir]
			sc.mu.Unlock()
			if !exists {
				continue
			}
			if entry.ruleType == model.RuleFile {
				if filepath.Clean(ev.Name) != entry.srcPath && !strings.EqualFold(filepath.Base(ev.Name), filepath.Base(entry.srcPath)) {
					continue
				}
			} else {
				if engine.ShouldIgnore(filepath.Base(ev.Name), entry.ignores) {
					continue
				}
			}
			sc.scheduleDebounced(entry.ruleID)
		case _, ok := <-sc.watcher.Errors:
			if !ok {
				return
			}
		}
	}
}

func (sc *Scheduler) tickerLoop() {
	sc.mu.Lock()
	d := sc.interval
	sc.mu.Unlock()
	if d < 5*time.Second {
		d = 30 * time.Second
	}
	ticker := time.NewTicker(d)
	defer ticker.Stop()

	for {
		select {
		case <-sc.stopCh:
			return
		case nextD := <-sc.resetCh:
			ticker.Reset(nextD)
		case <-ticker.C:
			if !sc.IsEffectivelyPaused() {
				sc.SyncAll()
			}
		}
	}
}
