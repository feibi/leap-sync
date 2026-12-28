package store

import (
	"database/sql"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"sync"
	"time"

	"leap-sync/internal/model"
	"leap-sync/internal/platform"

	"github.com/google/uuid"
	_ "modernc.org/sqlite"
)

const maxLogRows = 500

// Store wraps a single-writer WAL SQLite database safely across goroutines.
type Store struct {
	mu sync.Mutex
	db *sql.DB
}

// DefaultDBPath returns the standard per-OS application data path for state.db.
func DefaultDBPath() (string, error) {
	dir, err := os.UserConfigDir()
	if err != nil {
		return "", fmt.Errorf("resolve user config dir: %w", err)
	}
	appDir := filepath.Join(dir, "Leap-Sync")
	if err := os.MkdirAll(appDir, 0o755); err != nil {
		return "", fmt.Errorf("create app data dir: %w", err)
	}
	return filepath.Join(appDir, "state.db"), nil
}

// Open opens (or creates) the SQLite state database and runs migrations.
func Open(path string) (*Store, error) {
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return nil, fmt.Errorf("create db dir: %w", err)
	}
	db, err := sql.Open("sqlite", path)
	if err != nil {
		return nil, fmt.Errorf("open sqlite: %w", err)
	}
	db.SetMaxOpenConns(1)
	db.SetMaxIdleConns(1)

	pragmas := []string{
		"PRAGMA journal_mode=WAL;",
		"PRAGMA foreign_keys=ON;",
		"PRAGMA busy_timeout=5000;",
	}
	for _, p := range pragmas {
		if _, err := db.Exec(p); err != nil {
			_ = db.Close()
			return nil, fmt.Errorf("exec %s: %w", p, err)
		}
	}

	s := &Store{db: db}
	if err := s.migrate(); err != nil {
		_ = db.Close()
		return nil, err
	}
	return s, nil
}

func (s *Store) Close() error {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.db.Close()
}

func (s *Store) migrate() error {
	const schema = `
CREATE TABLE IF NOT EXISTS rules (
	id TEXT PRIMARY KEY,
	name TEXT NOT NULL,
	type TEXT NOT NULL,
	source_path TEXT NOT NULL,
	ignore_patterns TEXT NOT NULL DEFAULT '[]',
	enabled INTEGER NOT NULL DEFAULT 1,
	created_at TEXT NOT NULL,
	updated_at TEXT NOT NULL
);

CREATE TABLE IF NOT EXISTS targets (
	id TEXT PRIMARY KEY,
	rule_id TEXT NOT NULL,
	label TEXT NOT NULL,
	target_path TEXT NOT NULL,
	enabled INTEGER NOT NULL DEFAULT 1,
	marker_initialized INTEGER NOT NULL DEFAULT 0,
	status TEXT NOT NULL DEFAULT 'idle',
	last_error TEXT NOT NULL DEFAULT '',
	last_sync_at TEXT,
	FOREIGN KEY(rule_id) REFERENCES rules(id) ON DELETE CASCADE
);

CREATE TABLE IF NOT EXISTS sync_snapshots (
	target_id TEXT NOT NULL,
	rel_path TEXT NOT NULL,
	size INTEGER NOT NULL,
	mod_time_ms INTEGER NOT NULL,
	sha256 TEXT NOT NULL,
	PRIMARY KEY(target_id, rel_path),
	FOREIGN KEY(target_id) REFERENCES targets(id) ON DELETE CASCADE
);

CREATE TABLE IF NOT EXISTS conflicts (
	id TEXT PRIMARY KEY,
	rule_id TEXT NOT NULL,
	target_id TEXT NOT NULL,
	rel_path TEXT NOT NULL,
	side TEXT NOT NULL,
	main_path TEXT NOT NULL,
	conflict_path TEXT NOT NULL,
	main_size INTEGER NOT NULL DEFAULT 0,
	main_mod_time_ms INTEGER NOT NULL DEFAULT 0,
	copy_size INTEGER NOT NULL DEFAULT 0,
	copy_mod_time_ms INTEGER NOT NULL DEFAULT 0,
	resolved INTEGER NOT NULL DEFAULT 0,
	created_at TEXT NOT NULL
);

CREATE TABLE IF NOT EXISTS sync_logs (
	id INTEGER PRIMARY KEY AUTOINCREMENT,
	rule_id TEXT NOT NULL DEFAULT '',
	target_id TEXT NOT NULL DEFAULT '',
	level TEXT NOT NULL,
	message TEXT NOT NULL,
	created_at TEXT NOT NULL
);

CREATE TABLE IF NOT EXISTS settings (
	key TEXT PRIMARY KEY,
	value TEXT NOT NULL
);
`
	if _, err := s.db.Exec(schema); err != nil {
		return fmt.Errorf("migrate schema: %w", err)
	}
	return nil
}

// ListRules returns all rules with their attached targets.
func (s *Store) ListRules() ([]model.SyncRule, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.listRulesLocked()
}

func (s *Store) listRulesLocked() ([]model.SyncRule, error) {
	rows, err := s.db.Query(`
		SELECT id, name, type, source_path, ignore_patterns, enabled, created_at, updated_at
		FROM rules ORDER BY created_at ASC
	`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var rules []model.SyncRule
	idx := map[string]int{}
	for rows.Next() {
		var r model.SyncRule
		var ignoreJSON, created, updated string
		var enabled int
		if err := rows.Scan(&r.ID, &r.Name, &r.Type, &r.SourcePath, &ignoreJSON, &enabled, &created, &updated); err != nil {
			return nil, err
		}
		_ = json.Unmarshal([]byte(ignoreJSON), &r.IgnorePatterns)
		r.Enabled = enabled != 0
		r.CreatedAt, _ = time.Parse(time.RFC3339Nano, created)
		r.UpdatedAt, _ = time.Parse(time.RFC3339Nano, updated)
		idx[r.ID] = len(rules)
		rules = append(rules, r)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}

	tRows, err := s.db.Query(`
		SELECT id, rule_id, label, target_path, enabled, marker_initialized, status, last_error, last_sync_at
		FROM targets ORDER BY id ASC
	`)
	if err != nil {
		return nil, err
	}
	defer tRows.Close()

	for tRows.Next() {
		var t model.SyncTarget
		var enabled, marker int
		var lastSync sql.NullString
		if err := tRows.Scan(&t.ID, &t.RuleID, &t.Label, &t.TargetPath, &enabled, &marker, &t.Status, &t.LastError, &lastSync); err != nil {
			return nil, err
		}
		t.Enabled = enabled != 0
		t.MarkerInitialized = marker != 0
		if lastSync.Valid && lastSync.String != "" {
			if ts, err := time.Parse(time.RFC3339Nano, lastSync.String); err == nil {
				t.LastSyncAt = &ts
			}
		}
		if i, ok := idx[t.RuleID]; ok {
			rules[i].Targets = append(rules[i].Targets, t)
		}
	}
	return rules, tRows.Err()
}

// GetRule returns one rule and its targets by ID.
func (s *Store) GetRule(id string) (model.SyncRule, bool, error) {
	rules, err := s.ListRules()
	if err != nil {
		return model.SyncRule{}, false, err
	}
	for _, r := range rules {
		if r.ID == id {
			return r, true, nil
		}
	}
	return model.SyncRule{}, false, nil
}

// UpsertRule creates or updates a rule and reconciles its target list.
func (s *Store) UpsertRule(rule model.SyncRule) (model.SyncRule, error) {
	s.mu.Lock()
	defer s.mu.Unlock()

	now := time.Now().UTC()
	if rule.ID == "" {
		rule.ID = uuid.NewString()
	}
	if rule.CreatedAt.IsZero() {
		rule.CreatedAt = now
	}
	rule.UpdatedAt = now
	if rule.Type == "" {
		rule.Type = model.RuleFolder
	}
	if rule.IgnorePatterns == nil {
		rule.IgnorePatterns = []string{}
	}
	ignoreJSON, _ := json.Marshal(rule.IgnorePatterns)

	tx, err := s.db.Begin()
	if err != nil {
		return rule, err
	}
	defer func() { _ = tx.Rollback() }()

	_, err = tx.Exec(`
		INSERT INTO rules (id, name, type, source_path, ignore_patterns, enabled, created_at, updated_at)
		VALUES (?, ?, ?, ?, ?, ?, ?, ?)
		ON CONFLICT(id) DO UPDATE SET
			name=excluded.name,
			type=excluded.type,
			source_path=excluded.source_path,
			ignore_patterns=excluded.ignore_patterns,
			enabled=excluded.enabled,
			updated_at=excluded.updated_at
	`, rule.ID, rule.Name, rule.Type, filepath.Clean(rule.SourcePath), string(ignoreJSON),
		boolInt(rule.Enabled), rule.CreatedAt.Format(time.RFC3339Nano), rule.UpdatedAt.Format(time.RFC3339Nano))
	if err != nil {
		return rule, err
	}

	keepIDs := map[string]bool{}
	for i := range rule.Targets {
		t := &rule.Targets[i]
		if t.ID == "" {
			t.ID = uuid.NewString()
		}
		t.RuleID = rule.ID
		t.TargetPath = filepath.Clean(t.TargetPath)
		if t.Status == "" {
			t.Status = model.StatusIdle
		}
		keepIDs[t.ID] = true

		// Reset marker/snapshots only when the target path changed.
		var oldPath string
		err := tx.QueryRow(`SELECT target_path FROM targets WHERE id = ?`, t.ID).Scan(&oldPath)
		pathChanged := err == nil && filepath.Clean(oldPath) != t.TargetPath
		if pathChanged {
			t.MarkerInitialized = false
			if _, err := tx.Exec(`DELETE FROM sync_snapshots WHERE target_id = ?`, t.ID); err != nil {
				return rule, err
			}
		}

		_, err = tx.Exec(`
			INSERT INTO targets (id, rule_id, label, target_path, enabled, marker_initialized, status, last_error)
			VALUES (?, ?, ?, ?, ?, ?, ?, ?)
			ON CONFLICT(id) DO UPDATE SET
				label=excluded.label,
				target_path=excluded.target_path,
				enabled=excluded.enabled,
				marker_initialized=CASE WHEN targets.target_path != excluded.target_path THEN 0 ELSE targets.marker_initialized END
		`, t.ID, t.RuleID, t.Label, t.TargetPath, boolInt(t.Enabled), boolInt(t.MarkerInitialized), t.Status, t.LastError)
		if err != nil {
			return rule, err
		}
	}

	rows, err := tx.Query(`SELECT id FROM targets WHERE rule_id = ?`, rule.ID)
	if err != nil {
		return rule, err
	}
	var toDelete []string
	for rows.Next() {
		var tid string
		if err := rows.Scan(&tid); err != nil {
			rows.Close()
			return rule, err
		}
		if !keepIDs[tid] {
			toDelete = append(toDelete, tid)
		}
	}
	rows.Close()
	for _, tid := range toDelete {
		if _, err := tx.Exec(`DELETE FROM targets WHERE id = ?`, tid); err != nil {
			return rule, err
		}
	}

	if err := tx.Commit(); err != nil {
		return rule, err
	}
	return rule, nil
}

// DeleteRule removes a rule and cascades to its targets and snapshots.
func (s *Store) DeleteRule(id string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	_, err := s.db.Exec(`DELETE FROM rules WHERE id = ?`, id)
	return err
}

// SetRuleEnabled toggles a rule's enabled flag.
func (s *Store) SetRuleEnabled(id string, enabled bool) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	_, err := s.db.Exec(`UPDATE rules SET enabled = ?, updated_at = ? WHERE id = ?`,
		boolInt(enabled), time.Now().UTC().Format(time.RFC3339Nano), id)
	return err
}

// UpdateTargetStatus persists target health status, error message, and optional last sync timestamp.
func (s *Store) UpdateTargetStatus(targetID string, status model.TargetStatus, lastErr string, syncedAt *time.Time) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if syncedAt != nil {
		_, err := s.db.Exec(`UPDATE targets SET status = ?, last_error = ?, last_sync_at = ? WHERE id = ?`,
			status, lastErr, syncedAt.UTC().Format(time.RFC3339Nano), targetID)
		return err
	}
	_, err := s.db.Exec(`UPDATE targets SET status = ?, last_error = ? WHERE id = ?`,
		status, lastErr, targetID)
	return err
}

// SetTargetMarkerInitialized marks a folder target as having created its anchor file.
func (s *Store) SetTargetMarkerInitialized(targetID string, initialized bool) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	_, err := s.db.Exec(`UPDATE targets SET marker_initialized = ? WHERE id = ?`, boolInt(initialized), targetID)
	return err
}

// LoadSnapshots loads all base snapshot entries for one target.
func (s *Store) LoadSnapshots(targetID string) (map[string]model.SnapshotEntry, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	rows, err := s.db.Query(`
		SELECT target_id, rel_path, size, mod_time_ms, sha256
		FROM sync_snapshots WHERE target_id = ?
	`, targetID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	out := make(map[string]model.SnapshotEntry)
	for rows.Next() {
		var e model.SnapshotEntry
		if err := rows.Scan(&e.TargetID, &e.RelPath, &e.Size, &e.ModTimeMS, &e.SHA256); err != nil {
			return nil, err
		}
		out[e.RelPath] = e
	}
	return out, rows.Err()
}

// PutSnapshot inserts or updates a single snapshot row.
func (s *Store) PutSnapshot(e model.SnapshotEntry) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	_, err := s.db.Exec(`
		INSERT INTO sync_snapshots (target_id, rel_path, size, mod_time_ms, sha256)
		VALUES (?, ?, ?, ?, ?)
		ON CONFLICT(target_id, rel_path) DO UPDATE SET
			size=excluded.size,
			mod_time_ms=excluded.mod_time_ms,
			sha256=excluded.sha256
	`, e.TargetID, e.RelPath, e.Size, e.ModTimeMS, e.SHA256)
	return err
}

// DeleteSnapshot deletes a single snapshot row.
func (s *Store) DeleteSnapshot(targetID, relPath string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	_, err := s.db.Exec(`DELETE FROM sync_snapshots WHERE target_id = ? AND rel_path = ?`, targetID, relPath)
	return err
}

// AddConflict records a new unresolved conflict.
func (s *Store) AddConflict(c model.ConflictRecord) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if c.ID == "" {
		c.ID = uuid.NewString()
	}
	if c.CreatedAt.IsZero() {
		c.CreatedAt = time.Now().UTC()
	}
	_, err := s.db.Exec(`
		INSERT INTO conflicts (
			id, rule_id, target_id, rel_path, side, main_path, conflict_path,
			main_size, main_mod_time_ms, copy_size, copy_mod_time_ms, resolved, created_at
		) VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)
	`, c.ID, c.RuleID, c.TargetID, c.RelPath, c.Side, c.MainPath, c.ConflictPath,
		c.MainSize, c.MainModTimeMS, c.CopySize, c.CopyModTimeMS, boolInt(c.Resolved), c.CreatedAt.Format(time.RFC3339Nano))
	return err
}

// ListConflicts returns unresolved (or all) conflict records newest first.
func (s *Store) ListConflicts(onlyUnresolved bool) ([]model.ConflictRecord, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	query := `
		SELECT id, rule_id, target_id, rel_path, side, main_path, conflict_path,
		       main_size, main_mod_time_ms, copy_size, copy_mod_time_ms, resolved, created_at
		FROM conflicts
	`
	if onlyUnresolved {
		query += ` WHERE resolved = 0`
	}
	query += ` ORDER BY created_at DESC`

	rows, err := s.db.Query(query)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var out []model.ConflictRecord
	for rows.Next() {
		var c model.ConflictRecord
		var resolved int
		var created string
		if err := rows.Scan(
			&c.ID, &c.RuleID, &c.TargetID, &c.RelPath, &c.Side, &c.MainPath, &c.ConflictPath,
			&c.MainSize, &c.MainModTimeMS, &c.CopySize, &c.CopyModTimeMS, &resolved, &created,
		); err != nil {
			return nil, err
		}
		c.Resolved = resolved != 0
		c.CreatedAt, _ = time.Parse(time.RFC3339Nano, created)
		out = append(out, c)
	}
	return out, rows.Err()
}

// ResolveConflict marks a conflict record as resolved.
func (s *Store) ResolveConflict(id string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	_, err := s.db.Exec(`UPDATE conflicts SET resolved = 1 WHERE id = ?`, id)
	return err
}

// AppendLog adds a log entry and prunes old logs beyond maxLogRows.
func (s *Store) AppendLog(ruleID, targetID string, level model.LogLevel, msg string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	_, err := s.db.Exec(`
		INSERT INTO sync_logs (rule_id, target_id, level, message, created_at)
		VALUES (?, ?, ?, ?, ?)
	`, ruleID, targetID, level, msg, time.Now().UTC().Format(time.RFC3339Nano))
	if err != nil {
		return err
	}
	_, _ = s.db.Exec(`
		DELETE FROM sync_logs WHERE id NOT IN (
			SELECT id FROM sync_logs ORDER BY id DESC LIMIT ?
		)
	`, maxLogRows)
	return nil
}

// ListLogs returns recent logs newest first, optionally filtered by level.
func (s *Store) ListLogs(levelFilter string, limit int) ([]model.SyncLogEntry, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if limit <= 0 {
		limit = 200
	}
	var rows *sql.Rows
	var err error
	if levelFilter != "" && levelFilter != "all" {
		rows, err = s.db.Query(`
			SELECT id, rule_id, target_id, level, message, created_at
			FROM sync_logs WHERE level = ? ORDER BY id DESC LIMIT ?
		`, levelFilter, limit)
	} else {
		rows, err = s.db.Query(`
			SELECT id, rule_id, target_id, level, message, created_at
			FROM sync_logs ORDER BY id DESC LIMIT ?
		`, limit)
	}
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var out []model.SyncLogEntry
	for rows.Next() {
		var l model.SyncLogEntry
		var created string
		if err := rows.Scan(&l.ID, &l.RuleID, &l.TargetID, &l.Level, &l.Message, &created); err != nil {
			return nil, err
		}
		l.CreatedAt, _ = time.Parse(time.RFC3339Nano, created)
		out = append(out, l)
	}
	return out, rows.Err()
}

// GetSettings loads AppSettings with defaults applied for missing fields.
func (s *Store) GetSettings() (model.AppSettings, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.getSettingsLocked()
}

func (s *Store) getSettingsLocked() (model.AppSettings, error) {
	cfg := model.DefaultSettings()
	var raw string
	err := s.db.QueryRow(`SELECT value FROM settings WHERE key = 'app'`).Scan(&raw)
	if err == sql.ErrNoRows {
		return cfg, nil
	}
	if err != nil {
		return cfg, err
	}
	if err := json.Unmarshal([]byte(raw), &cfg); err != nil {
		return model.DefaultSettings(), err
	}
	if cfg.ScanIntervalSec < 5 {
		cfg.ScanIntervalSec = 30
	}
	if cfg.CircuitBreakerCount <= 0 {
		cfg.CircuitBreakerCount = 20
	}
	if cfg.CircuitBreakerRatio <= 0 || cfg.CircuitBreakerRatio > 1 {
		cfg.CircuitBreakerRatio = 0.50
	}
	if cfg.IdlePauseMinutes <= 0 {
		cfg.IdlePauseMinutes = 15
	}
	return cfg, nil
}

// SaveSettings persists AppSettings.
func (s *Store) SaveSettings(cfg model.AppSettings) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	b, err := json.Marshal(cfg)
	if err != nil {
		return err
	}
	_, err = s.db.Exec(`
		INSERT INTO settings (key, value) VALUES ('app', ?)
		ON CONFLICT(key) DO UPDATE SET value=excluded.value
	`, string(b))
	return err
}

// ExportPortable converts all rules and settings into a portable config using {{VAR}} tokens.
func (s *Store) ExportPortable(roots platform.CloudRoots) (model.PortableConfig, error) {
	s.mu.Lock()
	defer s.mu.Unlock()

	cfg, err := s.getSettingsLocked()
	if err != nil {
		return model.PortableConfig{}, err
	}
	rules, err := s.listRulesLocked()
	if err != nil {
		return model.PortableConfig{}, err
	}

	out := model.PortableConfig{
		Version:  1,
		Settings: cfg,
		Rules:    make([]model.PortableRule, 0, len(rules)),
	}
	for _, r := range rules {
		pr := model.PortableRule{
			ID:             r.ID,
			Name:           r.Name,
			Type:           r.Type,
			SourcePath:     platform.FoldPath(r.SourcePath, roots),
			IgnorePatterns: r.IgnorePatterns,
			Enabled:        r.Enabled,
			Targets:        make([]model.PortableTarget, 0, len(r.Targets)),
		}
		for _, t := range r.Targets {
			pr.Targets = append(pr.Targets, model.PortableTarget{
				ID:         t.ID,
				Label:      t.Label,
				TargetPath: platform.FoldPath(t.TargetPath, roots),
				Enabled:    t.Enabled,
			})
		}
		out.Rules = append(out.Rules, pr)
	}
	return out, nil
}

// ImportPortable restores rules and settings from a portable config, expanding {{VAR}} tokens.
func (s *Store) ImportPortable(pc model.PortableConfig, roots platform.CloudRoots) error {
	if err := s.SaveSettings(pc.Settings); err != nil {
		return err
	}
	for _, pr := range pc.Rules {
		r := model.SyncRule{
			ID:             pr.ID,
			Name:           pr.Name,
			Type:           pr.Type,
			SourcePath:     platform.ExpandPath(pr.SourcePath, roots),
			IgnorePatterns: pr.IgnorePatterns,
			Enabled:        pr.Enabled,
			Targets:        make([]model.SyncTarget, 0, len(pr.Targets)),
		}
		for _, pt := range pr.Targets {
			r.Targets = append(r.Targets, model.SyncTarget{
				ID:         pt.ID,
				Label:      pt.Label,
				TargetPath: platform.ExpandPath(pt.TargetPath, roots),
				Enabled:    pt.Enabled,
			})
		}
		if _, err := s.UpsertRule(r); err != nil {
			return err
		}
	}
	return nil
}

func boolInt(b bool) int {
	if b {
		return 1
	}
	return 0
}
