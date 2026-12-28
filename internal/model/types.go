package model

import "time"

type RuleType string

const (
	RuleFolder RuleType = "folder"
	RuleFile   RuleType = "file"
)

type TargetStatus string

const (
	StatusIdle           TargetStatus = "idle"
	StatusSyncing        TargetStatus = "syncing"
	StatusOffline        TargetStatus = "offline"
	StatusCircuitBreaker TargetStatus = "circuit_breaker"
	StatusError          TargetStatus = "error"
)

type LogLevel string

const (
	LogInfo  LogLevel = "info"
	LogWarn  LogLevel = "warn"
	LogError LogLevel = "error"
)

type SyncRule struct {
	ID             string       `json:"id"`
	Name           string       `json:"name"`
	Type           RuleType     `json:"type"`
	SourcePath     string       `json:"source_path"`
	IgnorePatterns []string     `json:"ignore_patterns"`
	Enabled        bool         `json:"enabled"`
	CreatedAt      time.Time    `json:"created_at"`
	UpdatedAt      time.Time    `json:"updated_at"`
	Targets        []SyncTarget `json:"targets,omitempty"`
}

type SyncTarget struct {
	ID                string       `json:"id"`
	RuleID            string       `json:"rule_id"`
	Label             string       `json:"label"`
	TargetPath        string       `json:"target_path"`
	Enabled           bool         `json:"enabled"`
	MarkerInitialized bool         `json:"marker_initialized"`
	Status            TargetStatus `json:"status"`
	LastError         string       `json:"last_error"`
	LastSyncAt        *time.Time   `json:"last_sync_at,omitempty"`
}

type SnapshotEntry struct {
	TargetID  string `json:"target_id"`
	RelPath   string `json:"rel_path"`
	Size      int64  `json:"size"`
	ModTimeMS int64  `json:"mod_time_ms"`
	SHA256    string `json:"sha256"`
}

type ConflictRecord struct {
	ID             string    `json:"id"`
	RuleID         string    `json:"rule_id"`
	TargetID       string    `json:"target_id"`
	RelPath        string    `json:"rel_path"`
	Side           string    `json:"side"` // "source" or "target"
	MainPath       string    `json:"main_path"`
	ConflictPath   string    `json:"conflict_path"`
	MainSize       int64     `json:"main_size"`
	MainModTimeMS  int64     `json:"main_mod_time_ms"`
	CopySize       int64     `json:"copy_size"`
	CopyModTimeMS  int64     `json:"copy_mod_time_ms"`
	Resolved       bool      `json:"resolved"`
	CreatedAt      time.Time `json:"created_at"`
}

type SyncLogEntry struct {
	ID        int64     `json:"id"`
	RuleID    string    `json:"rule_id"`
	TargetID  string    `json:"target_id"`
	Level     LogLevel  `json:"level"`
	Message   string    `json:"message"`
	CreatedAt time.Time `json:"created_at"`
}

// CustomCloudPreset defines a user-configured cloud/storage drive preset.
type CustomCloudPreset struct {
	ID       string `json:"id"`
	Name     string `json:"name"`
	RootPath string `json:"root_path"`
	IconKey  string `json:"icon_key,omitempty"`  // Distinct built-in icon key (non-default)
	IconPath string `json:"icon_path,omitempty"` // Local image/SVG icon path
}

type AppSettings struct {
	ScanIntervalSec     int                 `json:"scan_interval_sec"`
	CircuitBreakerCount int                 `json:"circuit_breaker_count"`
	CircuitBreakerRatio float64             `json:"circuit_breaker_ratio"`
	StartAtLogin        bool                `json:"start_at_login"`
	Paused              bool                `json:"paused"`
	PauseOnSleepOrIdle  bool                `json:"pause_on_sleep_or_idle,omitempty"`
	IdlePauseMinutes    int                 `json:"idle_pause_minutes,omitempty"`
	PresetsInitialized  bool                `json:"presets_initialized,omitempty"`
	CustomClouds        []CustomCloudPreset `json:"custom_clouds,omitempty"`
}

func DefaultSettings() AppSettings {
	return AppSettings{
		ScanIntervalSec:     30,
		CircuitBreakerCount: 20,
		CircuitBreakerRatio: 0.50,
		StartAtLogin:        false,
		Paused:              false,
		PauseOnSleepOrIdle:  false,
		IdlePauseMinutes:    15,
	}
}

type PortableConfig struct {
	Version  int            `json:"version"`
	Settings AppSettings    `json:"settings"`
	Rules    []PortableRule `json:"rules"`
}

type PortableRule struct {
	ID             string           `json:"id"`
	Name           string           `json:"name"`
	Type           RuleType         `json:"type"`
	SourcePath     string           `json:"source_path"`
	IgnorePatterns []string         `json:"ignore_patterns"`
	Enabled        bool             `json:"enabled"`
	Targets        []PortableTarget `json:"targets"`
}

type PortableTarget struct {
	ID         string `json:"id"`
	Label      string `json:"label"`
	TargetPath string `json:"target_path"`
	Enabled    bool   `json:"enabled"`
}
