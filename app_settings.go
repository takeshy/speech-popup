package main

import (
	"fmt"
	"github.com/takeshy/speech-popup/internal/i18n"
	"runtime"

	"github.com/takeshy/speech-popup/internal/clipboard"
	"github.com/takeshy/speech-popup/internal/config"
	"github.com/takeshy/speech-popup/internal/store"
)

// Bindings behind the ⋮ menu: version/help info and the Settings dialog.

// AppInfo is the read-only information shown in the menu and Settings.
type AppInfo struct {
	Version    string `json:"version"`
	OS         string `json:"os"`
	ConfigPath string `json:"configPath"`
	DataDir    string `json:"dataDir"`
	LogPath    string `json:"logPath"`
	// Report each registration independently so a conflict is visible in Settings.
	HotkeyEnabled          bool   `json:"hotkeyEnabled"`
	HotkeyKey              string `json:"hotkeyKey"`
	HotkeyActive           bool   `json:"hotkeyActive"`
	ContinuousHotkeyKey    string `json:"continuousHotkeyKey,omitempty"`
	ContinuousHotkeyActive bool   `json:"continuousHotkeyActive"`
	HotkeyError            string `json:"hotkeyError"`
}

// SaveConfigResult reports what SaveConfig applied immediately.
type SaveConfigResult struct {
	Path    string `json:"path"`
	Warning string `json:"warning"`
}

// Minimum window size while the Settings/Help overlay is open; the popup
// itself is deliberately small.
const (
	overlayMinWidth  = 640
	overlayMinHeight = 600
)

// GetAppInfo returns version and path information for the menu.
func (a *App) GetAppInfo() AppInfo {
	a.actionMu.Lock()
	defer a.actionMu.Unlock()
	a.mu.Lock()
	cfg := a.cfg.Hotkey
	a.mu.Unlock()
	hotkeyErr := a.hotkeyErr
	active := cfg.Enabled && a.hotkeyMgr != nil && a.hotkeyMgr.Active()
	continuousActive := cfg.Enabled && a.continuousHotkeyMgr != nil && a.continuousHotkeyMgr.Active()
	if cfg.Enabled && (!active || (cfg.HasContinuousHotkey() && !continuousActive)) && hotkeyErr == "" {
		// Wails may reject a shortcut after ServiceStartup, when it binds pending keys.
		hotkeyErr = i18n.T("ホットキーが登録されていません。他の割り当てを確認して設定を保存してください。")
	}
	return AppInfo{
		Version:                appVersion(),
		OS:                     runtime.GOOS,
		ConfigPath:             config.Path(),
		DataDir:                store.DataDir(),
		LogPath:                logPath(),
		HotkeyEnabled:          cfg.Enabled,
		HotkeyKey:              cfg.Accelerator,
		HotkeyActive:           active,
		ContinuousHotkeyKey:    cfg.ContinuousAccelerator,
		ContinuousHotkeyActive: continuousActive,
		HotkeyError:            hotkeyErr,
	}
}

// LoadConfig returns the configuration currently in effect.
func (a *App) LoadConfig() config.View {
	a.mu.Lock()
	view := config.ToView(a.cfg)
	a.mu.Unlock()
	restoreVertexProject(&view)
	return view
}

// SaveConfig validates, writes config.toml, and applies what can change at
// runtime: window size, speech settings, clipboard behaviour, and (on Windows and macOS)
// the hotkey. Every setting takes effect without a restart.
func (a *App) SaveConfig(view config.View) (SaveConfigResult, error) {
	restoreVertexProject(&view)
	next, err := config.FromView(view)
	if err != nil {
		return SaveConfigResult{}, err
	}
	path := config.Path()
	if err := config.Save(path, next); err != nil {
		return SaveConfigResult{}, fmt.Errorf(i18n.T("設定ファイルを書き込めません: %w"), err)
	}

	a.actionMu.Lock()
	defer a.actionMu.Unlock()

	result := SaveConfigResult{Path: path}
	a.mu.Lock()
	prev := *a.cfg
	*a.cfg = *next
	if prev.Window != next.Window {
		a.contentHeight = 0
	}
	overlay := a.overlayOpen
	a.mu.Unlock()

	if prev.Clipboard.Backend != next.Clipboard.Backend && a.application != nil {
		a.copier = clipboard.New(next.Clipboard.Backend, a.application.Clipboard.SetText)
	}
	// Saving retries failed registrations even if the keys did not change.
	needsRetry := next.Hotkey.Enabled && (a.hotkeyMgr == nil || !a.hotkeyMgr.Active() ||
		next.Hotkey.HasContinuousHotkey() && (a.continuousHotkeyMgr == nil || !a.continuousHotkeyMgr.Active()))
	if prev.Hotkey != next.Hotkey || needsRetry {
		a.startHotkeys(next.Hotkey)
		result.Warning = a.hotkeyErr
	}
	if a.window != nil && !overlay && (prev.Window.Width != next.Window.Width || prev.Window.Height != next.Window.Height) {
		a.window.SetSize(next.Window.Width, next.Window.Height)
	}
	return result, nil
}

// SetOverlayOpen grows the window while a Settings/Help overlay is shown and
// restores the configured size when it closes.
func (a *App) SetOverlayOpen(open bool) {
	a.actionMu.Lock()
	defer a.actionMu.Unlock()
	a.mu.Lock()
	a.overlayOpen = open
	width, height := a.cfg.Window.Width, max(a.cfg.Window.Height, a.contentHeight)
	a.mu.Unlock()
	if a.window == nil {
		return
	}
	if open {
		a.window.SetSize(max(width, overlayMinWidth), max(height, overlayMinHeight))
	} else {
		a.window.SetSize(width, height)
	}
}

// ResizePopup fits the editor without persisting temporary content dimensions.
func (a *App) ResizePopup(requestedHeight int) {
	a.actionMu.Lock()
	defer a.actionMu.Unlock()
	a.mu.Lock()
	if a.overlayOpen || a.window == nil {
		a.mu.Unlock()
		return
	}
	minimum := a.cfg.Window.Height
	width := a.cfg.Window.Width
	a.mu.Unlock()
	height := max(requestedHeight, minimum)
	if screen, err := a.window.GetScreen(); err == nil && screen != nil && screen.WorkArea.Height > 0 {
		area := screen.WorkArea
		height = min(height, max(120, area.Height-24))
		x, y := a.window.Position()
		newY := max(area.Y, min(y, area.Y+area.Height-height))
		if y != newY {
			a.window.SetPosition(x, newY)
		}
	}
	a.mu.Lock()
	a.contentHeight = height
	a.mu.Unlock()
	currentWidth, currentHeight := a.window.Size()
	if currentWidth != width || currentHeight != height {
		a.window.SetSize(width, height)
	}
}

// OAuth survives closing Settings without saving. Keep its project with the
// credentials too, so reopening or switching services can recover the pairing.
func restoreVertexProject(view *config.View) {
	credentials, err := loadVertexOAuthCredentials()
	if err != nil || credentials.RefreshToken == "" || credentials.ProjectID == "" {
		return
	}
	view.SetVertexProject(credentials.ProjectID)
}
