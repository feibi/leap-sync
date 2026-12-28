package ui

import (
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"

	"leap-sync/internal/model"
	"leap-sync/internal/platform"

	"github.com/egoist/mygo/ui"
)

// CloudKind identifies a recognized cloud storage provider, local path, or custom preset ("preset:<id>").
type CloudKind string

const (
	CloudAll      CloudKind = "all"
	CloudOneDrive CloudKind = "onedrive"
	CloudGDrive   CloudKind = "gdrive"
	CloudICloud   CloudKind = "icloud"
	CloudLocal    CloudKind = "local"
)

const presetKindPrefix = "preset:"

func presetCloudKind(id string) CloudKind {
	return CloudKind(presetKindPrefix + id)
}

func isPresetCloudKind(k CloudKind) (string, bool) {
	s := string(k)
	if strings.HasPrefix(s, presetKindPrefix) {
		return strings.TrimPrefix(s, presetKindPrefix), true
	}
	return "", false
}

// PresetIconOption describes one distinct non-default built-in icon choice for custom presets.
type PresetIconOption struct {
	Key   string
	Label string
}

var presetIconOptions = []PresetIconOption{
	{Key: "onedrive", Label: "OneDrive"},
	{Key: "gdrive", Label: "Google Drive"},
	{Key: "icloud", Label: "iCloud Drive"},
	{Key: "dropbox", Label: "Dropbox"},
	{Key: "nutstore", Label: "坚果云"},
	{Key: "aliyun", Label: "阿里云盘"},
	{Key: "baidu", Label: "百度网盘"},
	{Key: "nextcloud", Label: "Nextcloud"},
	{Key: "webdav", Label: "WebDAV"},
	{Key: "nas", Label: "NAS 存储"},
	{Key: "s3", Label: "对象存储"},
}

// Linear 16x16 icons (1.5px stroke, currentColor).
var (
	icoBrandSync = ui.MustParseSVG([]byte(`<svg xmlns="http://www.w3.org/2000/svg" width="16" height="16" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round"><path d="M17.5 19H9a7 7 0 1 1 6.71-9h1.79a4.5 4.5 0 1 1 0 9Z"/><path d="M9.5 14.5 12 12l2.5 2.5"/><path d="M12 12v5"/></svg>`))

	icoDashboard = ui.MustParseSVG([]byte(`<svg xmlns="http://www.w3.org/2000/svg" width="16" height="16" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.75" stroke-linecap="round" stroke-linejoin="round"><rect x="3" y="3" width="7" height="7" rx="2"/><rect x="14" y="3" width="7" height="7" rx="2"/><rect x="14" y="14" width="7" height="7" rx="2"/><rect x="3" y="14" width="7" height="7" rx="2"/></svg>`))

	icoRules = ui.MustParseSVG([]byte(`<svg xmlns="http://www.w3.org/2000/svg" width="16" height="16" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.75" stroke-linecap="round" stroke-linejoin="round"><path d="M7 16 3 12l4-4"/><path d="M17 8l4 4-4 4"/><path d="M3 12h18"/></svg>`))

	icoAlert = ui.MustParseSVG([]byte(`<svg xmlns="http://www.w3.org/2000/svg" width="16" height="16" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.75" stroke-linecap="round" stroke-linejoin="round"><path d="m21.73 18-8-14a2 2 0 0 0-3.48 0l-8 14A2 2 0 0 0 4 21h16a2 2 0 0 0 1.73-3Z"/><path d="M12 9v4"/><path d="M12 17h.01"/></svg>`))

	icoSettings = ui.MustParseSVG([]byte(`<svg xmlns="http://www.w3.org/2000/svg" width="16" height="16" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.75" stroke-linecap="round" stroke-linejoin="round"><circle cx="12" cy="12" r="3"/><path d="M19.4 15a1.65 1.65 0 0 0 .33 1.82l.06.06a2 2 0 1 1-2.83 2.83l-.06-.06a1.65 1.65 0 0 0-1.82-.33 1.65 1.65 0 0 0-1 1.51V21a2 2 0 0 1-4 0v-.09A1.65 1.65 0 0 0 9 19.4a1.65 1.65 0 0 0-1.82.33l-.06.06a2 2 0 1 1-2.83-2.83l.06-.06a1.65 1.65 0 0 0 .33-1.82 1.65 1.65 0 0 0-1.51-1H3a2 2 0 0 1 0-4h.09A1.65 1.65 0 0 0 4.6 9a1.65 1.65 0 0 0-.33-1.82l-.06-.06a2 2 0 1 1 2.83-2.83l.06.06a1.65 1.65 0 0 0 1.82.33H9a1.65 1.65 0 0 0 1-1.51V3a2 2 0 0 1 4 0v.09a1.65 1.65 0 0 0 1 1.51 1.65 1.65 0 0 0 1.82-.33l.06-.06a2 2 0 1 1 2.83 2.83l-.06.06a1.65 1.65 0 0 0-.33 1.82V9c.26.604.852.997 1.51 1H21a2 2 0 0 1 0 4h-.09a1.65 1.65 0 0 0-1.51 1Z"/></svg>`))

	icoFolder = ui.MustParseSVG([]byte(`<svg xmlns="http://www.w3.org/2000/svg" width="16" height="16" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.75" stroke-linecap="round" stroke-linejoin="round"><path d="M4 20h16a2 2 0 0 0 2-2V8a2 2 0 0 0-2-2h-7.93a2 2 0 0 1-1.66-.9l-.82-1.2A2 2 0 0 0 7.93 3H4a2 2 0 0 0-2 2v13c0 1.1.9 2 2 2Z"/></svg>`))

	icoFile = ui.MustParseSVG([]byte(`<svg xmlns="http://www.w3.org/2000/svg" width="16" height="16" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.75" stroke-linecap="round" stroke-linejoin="round"><path d="M14.5 2H6a2 2 0 0 0-2 2v16a2 2 0 0 0 2 2h12a2 2 0 0 0 2-2V7.5L14.5 2Z"/><path d="M14 2v6h6"/><path d="M8 13h8"/><path d="M8 17h5"/></svg>`))

	icoCloud = ui.MustParseSVG([]byte(`<svg xmlns="http://www.w3.org/2000/svg" width="16" height="16" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.75" stroke-linecap="round" stroke-linejoin="round"><path d="M17.5 19H9a7 7 0 1 1 6.71-9h1.79a4.5 4.5 0 1 1 0 9Z"/></svg>`))

	icoSearch = ui.MustParseSVG([]byte(`<svg xmlns="http://www.w3.org/2000/svg" width="16" height="16" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.75" stroke-linecap="round" stroke-linejoin="round"><circle cx="11" cy="11" r="7"/><path d="m20 20-3.5-3.5"/></svg>`))

	icoRefresh = ui.MustParseSVG([]byte(`<svg xmlns="http://www.w3.org/2000/svg" width="16" height="16" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.75" stroke-linecap="round" stroke-linejoin="round"><path d="M21 12a9 9 0 0 0-9-9 9.75 9.75 0 0 0-6.74 2.74L3 8"/><path d="M3 3v5h5"/><path d="M3 12a9 9 0 0 0 9 9 9.75 9.75 0 0 0 6.74-2.74L21 16"/><path d="M16 16h5v5"/></svg>`))

	icoPause = ui.MustParseSVG([]byte(`<svg xmlns="http://www.w3.org/2000/svg" width="16" height="16" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.75" stroke-linecap="round" stroke-linejoin="round"><rect x="6" y="4" width="4" height="16" rx="1"/><rect x="14" y="4" width="4" height="16" rx="1"/></svg>`))

	icoPlay = ui.MustParseSVG([]byte(`<svg xmlns="http://www.w3.org/2000/svg" width="16" height="16" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.75" stroke-linecap="round" stroke-linejoin="round"><polygon points="6 4 20 12 6 20 6 4"/></svg>`))

	icoPlus = ui.MustParseSVG([]byte(`<svg xmlns="http://www.w3.org/2000/svg" width="16" height="16" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round"><path d="M12 5v14"/><path d="M5 12h14"/></svg>`))

	icoChevronDown = ui.MustParseSVG([]byte(`<svg xmlns="http://www.w3.org/2000/svg" width="16" height="16" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round"><path d="m6 9 6 6 6-6"/></svg>`))

	icoExport = ui.MustParseSVG([]byte(`<svg xmlns="http://www.w3.org/2000/svg" width="16" height="16" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.75" stroke-linecap="round" stroke-linejoin="round"><path d="M21 15v4a2 2 0 0 1-2 2H5a2 2 0 0 1-2-2v-4"/><path d="m17 8-5-5-5 5"/><path d="M12 3v12"/></svg>`))

	icoImport = ui.MustParseSVG([]byte(`<svg xmlns="http://www.w3.org/2000/svg" width="16" height="16" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.75" stroke-linecap="round" stroke-linejoin="round"><path d="M21 15v4a2 2 0 0 1-2 2H5a2 2 0 0 1-2-2v-4"/><path d="m7 10 5 5 5-5"/><path d="M12 15V3"/></svg>`))

	icoShieldCheck = ui.MustParseSVG([]byte(`<svg xmlns="http://www.w3.org/2000/svg" width="16" height="16" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.75" stroke-linecap="round" stroke-linejoin="round"><path d="M12 22s8-4 8-10V5l-8-3-8 3v7c0 6 8 10 8 10Z"/><path d="m9 12 2 2 4-4"/></svg>`))

	icoCheckCircle = ui.MustParseSVG([]byte(`<svg xmlns="http://www.w3.org/2000/svg" width="16" height="16" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.75" stroke-linecap="round" stroke-linejoin="round"><circle cx="12" cy="12" r="9"/><path d="m8.5 12.5 2.5 2.5 4.5-5"/></svg>`))

	icoArrowUpRight = ui.MustParseSVG([]byte(`<svg xmlns="http://www.w3.org/2000/svg" width="16" height="16" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.75" stroke-linecap="round" stroke-linejoin="round"><path d="M7 17 17 7"/><path d="M8 7h9v9"/></svg>`))

	icoArrowDownLeft = ui.MustParseSVG([]byte(`<svg xmlns="http://www.w3.org/2000/svg" width="16" height="16" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.75" stroke-linecap="round" stroke-linejoin="round"><path d="M17 7 7 17"/><path d="M16 17H7V8"/></svg>`))

	icoClock = ui.MustParseSVG([]byte(`<svg xmlns="http://www.w3.org/2000/svg" width="16" height="16" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.75" stroke-linecap="round" stroke-linejoin="round"><circle cx="12" cy="12" r="9"/><path d="M12 7v5l3 2"/></svg>`))

	icoClose = ui.MustParseSVG([]byte(`<svg xmlns="http://www.w3.org/2000/svg" width="16" height="16" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.8" stroke-linecap="round" stroke-linejoin="round"><path d="M18 6 6 18"/><path d="m6 6 12 12"/></svg>`))

	icoEdit = ui.MustParseSVG([]byte(`<svg xmlns="http://www.w3.org/2000/svg" width="16" height="16" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.75" stroke-linecap="round" stroke-linejoin="round"><path d="M12 20h9"/><path d="M16.5 3.5a2.12 2.12 0 1 1 3 3L7 19l-4 1 1-4Z"/></svg>`))

	icoTrash = ui.MustParseSVG([]byte(`<svg xmlns="http://www.w3.org/2000/svg" width="16" height="16" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.75" stroke-linecap="round" stroke-linejoin="round"><path d="M3 6h18"/><path d="M19 6v14a2 2 0 0 1-2 2H7a2 2 0 0 1-2-2V6"/><path d="M8 6V4a2 2 0 0 1 2-2h4a2 2 0 0 1 2 2v2"/></svg>`))

	icoHome = ui.MustParseSVG([]byte(`<svg xmlns="http://www.w3.org/2000/svg" width="16" height="16" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.75" stroke-linecap="round" stroke-linejoin="round"><path d="m3 10 9-7 9 7v10a2 2 0 0 1-2 2H5a2 2 0 0 1-2-2Z"/><path d="M9 22V12h6v10"/></svg>`))

	icoImage = ui.MustParseSVG([]byte(`<svg xmlns="http://www.w3.org/2000/svg" width="16" height="16" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.75" stroke-linecap="round" stroke-linejoin="round"><rect x="3" y="3" width="18" height="18" rx="3"/><circle cx="9" cy="9" r="2"/><path d="m21 15-4.5-4.5L5 21"/></svg>`))

	icoCopy = ui.MustParseSVG([]byte(`<svg xmlns="http://www.w3.org/2000/svg" width="16" height="16" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.75" stroke-linecap="round" stroke-linejoin="round"><rect x="9" y="9" width="13" height="13" rx="2"/><path d="M5 15H4a2 2 0 0 1-2-2V4a2 2 0 0 1 2-2h9a2 2 0 0 1 2 2v1"/></svg>`))

	icoLock = ui.MustParseSVG([]byte(`<svg xmlns="http://www.w3.org/2000/svg" width="16" height="16" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.75" stroke-linecap="round" stroke-linejoin="round"><rect x="4" y="11" width="16" height="10" rx="2"/><path d="M8 11V7a4 4 0 0 1 8 0v4"/></svg>`))

	icoMigration = ui.MustParseSVG([]byte(`<svg xmlns="http://www.w3.org/2000/svg" width="16" height="16" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.75" stroke-linecap="round" stroke-linejoin="round"><path d="M4 17h12"/><path d="m12 13 4 4-4 4"/><path d="M20 7H8"/><path d="m12 3-4 4 4 4"/></svg>`))

	icoMoon = ui.MustParseSVG([]byte(`<svg xmlns="http://www.w3.org/2000/svg" width="16" height="16" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.75" stroke-linecap="round" stroke-linejoin="round"><path d="M12 3a6 6 0 0 0 9 9 9 9 0 1 1-9-9Z"/></svg>`))
)

// Official multi-color cloud provider brand SVGs rendered via ui.Image.
var (
	svgBrandOneDrive = ui.MustParseSVG([]byte(`<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 24 24"><path fill="#0364B8" d="M6.8 18.5h11.1c2.5 0 4.6-2 4.6-4.5 0-2.1-1.5-3.9-3.5-4.4-.5-3-3.1-5.3-6.2-5.3-2.6 0-4.9 1.6-5.8 3.9-.3 0-.6-.1-.9-.1-2.5 0-4.6 2-4.6 4.6 0 .3 0 .5.1.8l5.2 5Z"/><path fill="#0078D4" d="M9.6 9.3a5.8 5.8 0 0 0-3.4-1.1c-2.5 0-4.6 2-4.6 4.6 0 1 .3 1.9.9 2.7l7.1-6.2Z"/><path fill="#1490DF" d="M18.9 9.6c-.3 0-.6 0-.9.1-1.6-1.7-4.3-1.9-6.2-.5L9.6 9.3l6.8 9.2h1.5c2.5 0 4.6-2 4.6-4.5 0-2.3-1.6-4.1-3.6-4.4Z"/><path fill="#28A8EA" d="M2.5 15.5c.8 1.8 2.6 3 4.7 3h10.7l-8.3-9.2-7.1 6.2Z"/></svg>`))

	svgBrandGDrive = ui.MustParseSVG([]byte(`<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 24 24"><path fill="#0066DA" d="M4.2 19.6 2.3 16.3a1.4 1.4 0 0 1 0-1.4L8.6 4.1a1.4 1.4 0 0 1 1.2-.7h3.8L5.4 17.6l-1.2 2Z"/><path fill="#00832D" d="M4.2 19.6c.4.3.9.5 1.4.5h12.8c.5 0 1-.2 1.4-.5l-2.3-4H6.5l-2.3 4Z"/><path fill="#FFBA00" d="M15.3 3.4h-3.8c-.5 0-1 .2-1.3.7l5.3 9.2h7.2a1.4 1.4 0 0 0-.2-.8L16.6 4.1a1.4 1.4 0 0 0-1.3-.7Z"/><path fill="#00AC47" d="M8.6 4.1 2.3 14.9c-.3.5-.3 1.1 0 1.6l1.9 3.1 4.1-7.1 3.7-6.4-2.2-2.7c-.4 0-.9.2-1.2.7Z"/><path fill="#0066DA" d="M19.8 19.6l2-3.3c.3-.5.3-1.1 0-1.6l-1.9-3.1-4.4 4 2 4h2.3Z"/><path fill="#2684FC" d="M6.5 15.6l-2.3 4h15.6l-2.3-4H6.5Z"/></svg>`))

	svgBrandICloud = ui.MustParseSVG([]byte(`<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 24 24"><path fill="#2F8CFF" d="M6.9 18.5h10.8c2.6 0 4.8-2 4.8-4.5 0-2.2-1.7-4.1-3.9-4.4-.5-3-3.1-5.1-6.2-5.1-2.5 0-4.8 1.5-5.8 3.7-.3 0-.5-.1-.8-.1-2.5 0-4.6 2-4.6 4.5 0 3.3 2.6 5.9 5.7 5.9Z"/><path fill="#64B5FF" d="M12.4 5.8c2.4 0 4.4 1.7 4.9 4 .2.9.9 1.5 1.8 1.6 1.4.2 2.4 1.3 2.4 2.7 0 1.5-1.3 2.8-3 2.8H7.2c-2.2 0-4-1.7-4-3.8 0-1.8 1.4-3.3 3.2-3.3.2 0 .4 0 .6.1.7.1 1.4-.3 1.7-1 .7-1.9 2.2-3.1 3.7-3.1Z" opacity="0.45"/></svg>`))

	svgBrandLocal = ui.MustParseSVG([]byte(`<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 24 24"><path fill="#64748B" d="M4 5.5A2.5 2.5 0 0 1 6.5 3h3.2a2.5 2.5 0 0 1 1.8.8l1.2 1.2H17.5A2.5 2.5 0 0 1 20 7.5v10a2.5 2.5 0 0 1-2.5 2.5h-11A2.5 2.5 0 0 1 4 17.5v-12Z"/><path fill="#94A3B8" d="M4 9.5h16v8a2.5 2.5 0 0 1-2.5 2.5h-11A2.5 2.5 0 0 1 4 17.5v-8Z"/></svg>`))
)

// Distinct built-in icons for unified cloud drive presets (never the generic default folder).
var presetBrandSVGs = map[string]*ui.SVG{
	"onedrive":  svgBrandOneDrive,
	"gdrive":    svgBrandGDrive,
	"icloud":    svgBrandICloud,
	"dropbox":   ui.MustParseSVG([]byte(`<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 24 24"><path fill="#0061FF" d="m7 4 5 3.2L7 10.4 2 7.2 7 4Zm10 0 5 3.2-5 3.2-5-3.2L17 4ZM2 13.6l5-3.2 5 3.2-5 3.2-5-3.2Zm15-3.2 5 3.2-5 3.2-5-3.2 5-3.2ZM7 18l5-3.2L17 18l-5 3.2L7 18Z"/></svg>`)),
	"nutstore":  ui.MustParseSVG([]byte(`<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 24 24"><rect x="2" y="2" width="20" height="20" rx="6" fill="#F59E0B"/><path fill="#FFFFFF" d="M12 5.5c2.9 0 5.3 2.1 5.6 5 .1 2.2-.9 4.5-3.2 6.3-.9.7-1.8 1.2-2.4 1.5-.6-.3-1.5-.8-2.4-1.5-2.3-1.8-3.3-4.1-3.2-6.3.3-2.9 2.7-5 5.6-5Zm0 3a2.2 2.2 0 1 0 0 4.4 2.2 2.2 0 0 0 0-4.4Z"/></svg>`)),
	"aliyun":    ui.MustParseSVG([]byte(`<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 24 24"><rect x="2" y="2" width="20" height="20" rx="6" fill="#6366F1"/><path fill="#FFFFFF" d="M7.5 16.5a3.5 3.5 0 0 1-.4-6.98 4.8 4.8 0 0 1 9.28-.66A3.6 3.6 0 0 1 17 16.5H7.5Zm4.5-6.2-2.6 3.7h5.2L12 10.3Z"/></svg>`)),
	"baidu":     ui.MustParseSVG([]byte(`<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 24 24"><rect x="2" y="2" width="20" height="20" rx="6" fill="#2563EB"/><circle cx="9.2" cy="12.5" r="3.4" fill="none" stroke="#FFFFFF" stroke-width="2"/><circle cx="14.8" cy="12.5" r="3.4" fill="none" stroke="#FFFFFF" stroke-width="2"/></svg>`)),
	"nextcloud": ui.MustParseSVG([]byte(`<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 24 24"><rect x="2" y="2" width="20" height="20" rx="6" fill="#0082C9"/><circle cx="12" cy="12" r="3.6" fill="none" stroke="#FFFFFF" stroke-width="2"/><circle cx="6.7" cy="12" r="1.9" fill="none" stroke="#FFFFFF" stroke-width="1.6"/><circle cx="17.3" cy="12" r="1.9" fill="none" stroke="#FFFFFF" stroke-width="1.6"/></svg>`)),
	"webdav":    ui.MustParseSVG([]byte(`<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 24 24"><rect x="2" y="2" width="20" height="20" rx="6" fill="#0D9488"/><circle cx="12" cy="12" r="5.5" fill="none" stroke="#FFFFFF" stroke-width="1.8"/><path fill="none" stroke="#FFFFFF" stroke-width="1.6" d="M6.5 12h11M12 6.5c1.9 1.7 1.9 9.3 0 11M12 6.5c-1.9 1.7-1.9 9.3 0 11"/></svg>`)),
	"nas":       ui.MustParseSVG([]byte(`<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 24 24"><rect x="2" y="2" width="20" height="20" rx="6" fill="#334155"/><rect x="6" y="7" width="12" height="4" rx="1.2" fill="#FFFFFF"/><rect x="6" y="13" width="12" height="4" rx="1.2" fill="#FFFFFF"/><circle cx="8.5" cy="9" r="0.9" fill="#22C55E"/><circle cx="8.5" cy="15" r="0.9" fill="#22C55E"/></svg>`)),
	"s3":        ui.MustParseSVG([]byte(`<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 24 24"><rect x="2" y="2" width="20" height="20" rx="6" fill="#059669"/><path fill="#FFFFFF" d="M12 5.5 18 9v6l-6 3.5L6 15V9l6-3.5Zm0 2.1L8.4 9.7 12 11.8l3.6-2.1L12 7.6Zm-4.2 3.7v2.7l3.3 1.9v-2.7L7.8 11.3Zm8.4 0-3.3 1.9v2.7l3.3-1.9v-2.7Z"/></svg>`)),
}

type cachedPresetIcon struct {
	bitmap  *ui.Bitmap
	svg     *ui.SVG
	modTime time.Time
	size    int64
}

var (
	presetIconMu    sync.Mutex
	presetIconCache = map[string]cachedPresetIcon{}
)

func loadCustomIconFile(path string) (*ui.Bitmap, *ui.SVG) {
	if path == "" {
		return nil, nil
	}
	info, err := os.Stat(path)
	if err != nil || info.IsDir() {
		return nil, nil
	}

	presetIconMu.Lock()
	if cached, ok := presetIconCache[path]; ok && cached.modTime.Equal(info.ModTime()) && cached.size == info.Size() {
		presetIconMu.Unlock()
		return cached.bitmap, cached.svg
	}
	presetIconMu.Unlock()

	data, err := os.ReadFile(path)
	if err != nil {
		return nil, nil
	}
	var bm *ui.Bitmap
	var svg *ui.SVG
	if strings.EqualFold(filepath.Ext(path), ".svg") {
		svg, _ = ui.ParseSVG(data)
	} else {
		bm, _ = ui.DecodeBitmap(data)
	}
	if bm == nil && svg == nil {
		return nil, nil
	}

	presetIconMu.Lock()
	presetIconCache[path] = cachedPresetIcon{
		bitmap:  bm,
		svg:     svg,
		modTime: info.ModTime(),
		size:    info.Size(),
	}
	presetIconMu.Unlock()
	return bm, svg
}

// copyPresetIconFile copies a user-chosen icon into app data dir so it survives moving/deleting the original.
func copyPresetIconFile(srcPath, destDir, presetID string) (string, error) {
	if srcPath == "" {
		return "", nil
	}
	cleanSrc := filepath.Clean(srcPath)
	cleanDir := filepath.Clean(destDir)
	if hasPathPrefix(cleanSrc, cleanDir) {
		return cleanSrc, nil
	}
	if err := os.MkdirAll(cleanDir, 0o755); err != nil {
		return "", err
	}
	ext := strings.ToLower(filepath.Ext(cleanSrc))
	if ext == "" {
		ext = ".png"
	}
	dstPath := filepath.Join(cleanDir, presetID+ext)
	in, err := os.Open(cleanSrc)
	if err != nil {
		return "", err
	}
	defer in.Close()
	out, err := os.OpenFile(dstPath, os.O_CREATE|os.O_WRONLY|os.O_TRUNC, 0o644)
	if err != nil {
		return "", err
	}
	if _, err := io.Copy(out, in); err != nil {
		_ = out.Close()
		return "", err
	}
	if err := out.Close(); err != nil {
		return "", err
	}
	presetIconMu.Lock()
	delete(presetIconCache, dstPath)
	presetIconMu.Unlock()
	return dstPath, nil
}

// classifyCloudType infers the cloud provider from path roots or target label.
func classifyCloudType(label, targetPath string, roots platform.CloudRoots) CloudKind {
	clean := filepath.Clean(targetPath)
	if targetPath != "" {
		if roots.OneDrive != "" && hasPathPrefix(clean, filepath.Clean(roots.OneDrive)) {
			return CloudOneDrive
		}
		if roots.GDrive != "" && hasPathPrefix(clean, filepath.Clean(roots.GDrive)) {
			return CloudGDrive
		}
		if roots.ICloud != "" && hasPathPrefix(clean, filepath.Clean(roots.ICloud)) {
			return CloudICloud
		}
	}
	hay := strings.ToLower(label + " " + targetPath)
	switch {
	case strings.Contains(hay, "onedrive"):
		return CloudOneDrive
	case strings.Contains(hay, "google") || strings.Contains(hay, "gdrive") || strings.Contains(hay, "我的云端硬盘") || strings.Contains(hay, "my drive"):
		return CloudGDrive
	case strings.Contains(hay, "icloud") || strings.Contains(hay, "com~apple~clouddocs"):
		return CloudICloud
	default:
		return CloudLocal
	}
}

func matchCustomPreset(label, targetPath string, presets []model.CustomCloudPreset) *model.CustomCloudPreset {
	if len(presets) == 0 {
		return nil
	}
	if strings.TrimSpace(targetPath) != "" {
		clean := filepath.Clean(targetPath)
		var best *model.CustomCloudPreset
		bestLen := -1
		for i := range presets {
			p := &presets[i]
			if strings.TrimSpace(p.RootPath) == "" {
				continue
			}
			root := filepath.Clean(p.RootPath)
			if hasPathPrefix(clean, root) && len(root) > bestLen {
				best = p
				bestLen = len(root)
			}
		}
		if best != nil {
			return best
		}
	}
	if strings.TrimSpace(label) != "" {
		for i := range presets {
			if strings.EqualFold(strings.TrimSpace(presets[i].Name), strings.TrimSpace(label)) {
				return &presets[i]
			}
		}
	}
	return nil
}

func classifyCloudKindWithPresets(label, targetPath string, roots platform.CloudRoots, presets []model.CustomCloudPreset) CloudKind {
	if p := matchCustomPreset(label, targetPath, presets); p != nil {
		return presetCloudKind(p.ID)
	}
	return classifyCloudType(label, targetPath, roots)
}

func hasPathPrefix(path, prefix string) bool {
	if path == prefix {
		return true
	}
	sep := string(filepath.Separator)
	return strings.HasPrefix(path, strings.TrimRight(prefix, sep)+sep)
}

func cloudKindLabel(k CloudKind) string {
	switch k {
	case CloudOneDrive:
		return "OneDrive"
	case CloudGDrive:
		return "Google Drive"
	case CloudICloud:
		return "iCloud Drive"
	case CloudLocal:
		return "本地/其他"
	default:
		return "全部网盘"
	}
}

func cloudKindShortLabel(k CloudKind) string {
	switch k {
	case CloudOneDrive:
		return "OneDrive"
	case CloudGDrive:
		return "Google Drive"
	case CloudICloud:
		return "iCloud"
	case CloudLocal:
		return "本地"
	default:
		return "全部"
	}
}

func cloudKindLabelWithPresets(k CloudKind, presets []model.CustomCloudPreset) string {
	if id, ok := isPresetCloudKind(k); ok {
		for _, p := range presets {
			if p.ID == id {
				return p.Name
			}
		}
	}
	return cloudKindLabel(k)
}

func cloudKindSVG(k CloudKind) *ui.SVG {
	switch k {
	case CloudOneDrive:
		return svgBrandOneDrive
	case CloudGDrive:
		return svgBrandGDrive
	case CloudICloud:
		return svgBrandICloud
	default:
		return svgBrandLocal
	}
}

func presetIconSVG(key string) *ui.SVG {
	if s, ok := presetBrandSVGs[key]; ok {
		return s
	}
	return presetBrandSVGs["nas"]
}

func renderCloudIcon(c *ui.Context, k CloudKind, size float32) ui.Element {
	return ui.Image(c, cloudKindSVG(k)).Size(size, size).Shrink(0)
}

func renderPresetIcon(c *ui.Context, p model.CustomCloudPreset, size float32) ui.Element {
	if p.IconPath != "" {
		if bm, svg := loadCustomIconFile(p.IconPath); bm != nil {
			return ui.Image(c, bm).Size(size, size).Radius(size * 0.24).Shrink(0)
		} else if svg != nil {
			return ui.Image(c, svg).Size(size, size).Shrink(0)
		}
	}
	if p.IconKey != "" {
		return ui.Image(c, presetIconSVG(p.IconKey)).Size(size, size).Shrink(0)
	}
	// Distinct letter badge fallback if a portable preset's local icon file isn't present on this machine.
	initial := "云"
	rs := []rune(strings.TrimSpace(p.Name))
	if len(rs) > 0 {
		initial = strings.ToUpper(string(rs[0]))
	}
	return ui.Box(c).Size(size, size).Radius(size * 0.28).Background(colBrand).Center().Shrink(0).Children(func() {
		ui.Text(c, initial).FontSize(size * 0.56).Bold().TextColor(colBrandFg).SingleLine()
	})
}

func renderTargetIcon(c *ui.Context, label, targetPath string, roots platform.CloudRoots, presets []model.CustomCloudPreset, size float32) ui.Element {
	if p := matchCustomPreset(label, targetPath, presets); p != nil {
		return renderPresetIcon(c, *p, size)
	}
	return renderCloudIcon(c, classifyCloudType(label, targetPath, roots), size)
}

func renderCloudKindIcon(c *ui.Context, k CloudKind, presets []model.CustomCloudPreset, size float32) ui.Element {
	if id, ok := isPresetCloudKind(k); ok {
		for _, p := range presets {
			if p.ID == id {
				return renderPresetIcon(c, p, size)
			}
		}
	}
	return renderCloudIcon(c, k, size)
}

// unused reference silencer for fmt/icoArrowDownLeft kept for future log arrows
var _ = fmt.Sprintf
var _ = icoArrowDownLeft
