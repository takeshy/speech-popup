package main

import (
	"strings"
	"testing"

	"github.com/takeshy/speech-popup/internal/config"
	"github.com/takeshy/speech-popup/internal/hotkey"
	"github.com/wailsapp/wails/v3/pkg/application"
)

func TestWindowsHotkeyConflictAndRetry(t *testing.T) {
	cfg := config.Default()
	cfg.Hotkey.Accelerator = "Ctrl+Alt+Shift+F22"
	cfg.Hotkey.ContinuousAccelerator = "Ctrl+Alt+Shift+F23"
	blocker, err := hotkey.Start(nil, cfg.Hotkey.ContinuousAccelerator, func() {})
	if err != nil {
		t.Skipf("test hotkey unavailable: %v", err)
	}
	defer blocker.Stop()

	app := NewApp(&application.App{}, cfg)
	defer app.stopHotkeys()
	app.startHotkeys(cfg.Hotkey)
	info := app.GetAppInfo()
	if !info.HotkeyActive || info.ContinuousHotkeyActive || !strings.Contains(info.HotkeyError, cfg.Hotkey.ContinuousAccelerator) {
		t.Fatalf("unexpected shortcut status after conflict: %+v", info)
	}

	blocker.Stop()
	t.Setenv("APPDATA", t.TempDir())
	result, err := app.SaveConfig(config.ToView(cfg))
	if err != nil || result.Warning != "" {
		t.Fatalf("retry: %+v, %v", result, err)
	}
	if info := app.GetAppInfo(); !info.HotkeyActive || !info.ContinuousHotkeyActive || info.HotkeyError != "" {
		t.Fatalf("both keys should be active after retry: %+v", info)
	}
	normal, continuous := app.hotkeyMgr, app.continuousHotkeyMgr
	view := config.ToView(cfg)
	view.Hotkey.Enabled = false
	if _, err := app.SaveConfig(view); err != nil {
		t.Fatal(err)
	}
	if normal.Active() || continuous.Active() {
		t.Fatal("disabling shortcuts must release both registrations")
	}
}
