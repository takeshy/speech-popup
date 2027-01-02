package main

import (
	"context"
	"errors"
	"fmt"
	"github.com/takeshy/speech-popup/internal/i18n"
	"log"
	"runtime"
	"strings"
	"sync"
	"time"

	"github.com/takeshy/speech-popup/internal/clipboard"
	"github.com/takeshy/speech-popup/internal/config"
	"github.com/takeshy/speech-popup/internal/desktop"
	"github.com/takeshy/speech-popup/internal/hotkey"
	"github.com/takeshy/speech-popup/internal/ipc"
	"github.com/takeshy/speech-popup/internal/store"
	"github.com/wailsapp/wails/v3/pkg/application"
)

// appIdentifier names the per-user directories owned by this app.
const appIdentifier = "speech-popup"

// App is the Wails application: a permanently resident popup window that is
// shown/hidden on demand. Exported methods are exposed to the frontend as
// bindings.
type App struct {
	application *application.App
	window      application.Window
	cfg         *config.Config
	store       *store.Store
	copier      *clipboard.Copier
	desktop     desktop.Platform
	ctx         context.Context
	tray        *application.SystemTray
	trayOnce    sync.Once
	// pendingOverlay asks the frontend to open Settings or Help as soon as the
	// window is shown (used by the tray menu).
	pendingOverlay string
	// actionMu serializes popup actions and hotkey registration changes.
	actionMu            sync.Mutex
	hotkeyMgr           *hotkey.Manager
	continuousHotkeyMgr *hotkey.Manager
	hotkeyErr           string

	showOptions ipc.Options
	// A nil pasteAfterHide means there is no paste to send. Otherwise it
	// holds the options to resume after a successful paste.
	pasteAfterHide *ipc.Options
	reopenTimer    *time.Timer

	mu            sync.Mutex
	visible       bool
	ready         bool
	pendingShow   bool
	overlayOpen   bool
	contentHeight int
	ipcServer     *ipc.Server
	liveMu        sync.Mutex
	liveSpeech    *liveSpeechSession
}

func NewApp(wailsApp *application.App, cfg *config.Config) *App {
	return &App{application: wailsApp, cfg: cfg}
}

func (a *App) SetWindow(window *application.WebviewWindow) { a.window = window }

// ServiceStartup is called by Wails once all services are registered.
func (a *App) ServiceStartup(ctx context.Context, _ application.ServiceOptions) error {
	a.ctx = ctx
	a.copier = clipboard.New(a.cfg.Clipboard.Backend, a.application.Clipboard.SetText)
	a.desktop = desktop.New()

	a.actionMu.Lock()
	a.startHotkeys(a.cfg.Hotkey)
	a.actionMu.Unlock()

	historyStore, err := store.New()
	if err != nil {
		log.Printf("history store: %v", err)
	} else {
		a.store = historyStore
	}

	endpoint := ipc.PrepareEndpoint(ipc.Endpoint())
	server, err := ipc.NewServer(endpoint)
	if err != nil {
		// Another daemon won the race for the endpoint. Staying resident
		// without IPC would leave an orphaned process nothing could ever
		// show/hide/toggle/quit, so back out and let the winner run.
		log.Printf("ipc server: %v", err)
		a.application.Quit()
		return nil
	}
	a.ipcServer = server
	server.SetHandler(a.handleCommand)
	server.SetQuitCallback(func() {
		a.application.Quit()
	})
	go server.Serve()
	return nil
}

// ServiceShutdown flushes pending writes and closes the socket.
func (a *App) ServiceShutdown() error {
	a.actionMu.Lock()
	a.cancelReopenLocked()
	a.stopHotkeys()
	a.actionMu.Unlock()
	a.StopLiveSpeech()
	a.mu.Lock()
	tray := a.tray
	a.tray = nil
	a.mu.Unlock()
	if tray != nil {
		tray.Destroy()
	}
	if a.ipcServer != nil {
		a.ipcServer.Close()
	}
	if a.store != nil {
		return a.store.Flush()
	}
	return nil
}

func (a *App) handleCommand(command string, opts ipc.Options) error {
	switch command {
	case "show":
		a.showPopup(opts)
	case "hide":
		a.HidePopup()
	case "toggle":
		a.TogglePopup()
	}
	return nil
}

func (a *App) stopHotkeys() {
	if a.hotkeyMgr != nil {
		a.hotkeyMgr.Stop()
		a.hotkeyMgr = nil
	}
	if a.continuousHotkeyMgr != nil {
		a.continuousHotkeyMgr.Stop()
		a.continuousHotkeyMgr = nil
	}
}

// Release both keys before registering so they can be swapped in Settings.
// A conflict with one shortcut must not prevent the other from working.
func (a *App) startHotkeys(cfg config.HotkeyConfig) {
	a.stopHotkeys()
	a.hotkeyErr = ""
	if !cfg.Enabled {
		return
	}
	var warnings []string
	register := func(key string, show func()) *hotkey.Manager {
		mgr, err := hotkey.Start(a.application.GlobalShortcut, key, show)
		if err != nil {
			message := describeHotkeyError(key, err)
			warnings = append(warnings, message)
			log.Printf("hotkey: %s (%v)", message, err)
			return nil
		}
		log.Printf("hotkey: registered %s", key)
		return mgr
	}
	a.hotkeyMgr = register(cfg.Accelerator, a.ShowPopup)
	if cfg.HasContinuousHotkey() {
		a.continuousHotkeyMgr = register(cfg.ContinuousAccelerator, func() {
			a.showPopup(ipc.Options{Continuous: true})
		})
	}
	a.hotkeyErr = strings.Join(warnings, "\n")
}

// describeHotkeyError turns the Win32 failure into something actionable. The
// overwhelmingly common cause is another application holding the combination.
func describeHotkeyError(accelerator string, err error) string {
	if errors.Is(err, hotkey.ErrUnsupported) {
		return i18n.T("この OS ではシステム側で `speech-popup show` にキーを割り当ててください。")
	}
	if runtime.GOOS == "windows" && strings.Contains(err.Error(), "1409") {
		return fmt.Sprintf(i18n.T("%s は他のアプリが既に登録しているため使えません。設定で別のキーにしてください。"), accelerator)
	}
	return fmt.Sprintf(i18n.T("ホットキー %s を登録できません: %v"), accelerator, err)
}

func (a *App) openFileDialog(title string, filters []application.FileFilter) (string, error) {
	if a.application == nil {
		return "", fmt.Errorf("application is not running")
	}
	return a.application.Dialog.OpenFileWithOptions(&application.OpenFileDialogOptions{
		Title: title, Filters: filters,
	}).PromptForSingleSelection()
}

func (a *App) openURL(url string) error {
	if a.application == nil {
		return fmt.Errorf("application is not running")
	}
	return a.application.Browser.OpenURL(url)
}

// TogglePopup flips window visibility.
func (a *App) TogglePopup() {
	a.actionMu.Lock()
	defer a.actionMu.Unlock()

	a.mu.Lock()
	if !a.ready {
		a.pendingShow = !a.pendingShow
		a.showOptions = ipc.Options{}
		a.mu.Unlock()
		return
	}
	visible := a.visible
	a.mu.Unlock()

	if visible || a.reopenTimer != nil {
		a.hidePopupLocked()
	} else {
		a.showPopupLocked(ipc.Options{})
	}
}

// IsVisible reports whether the popup window is currently shown.
func (a *App) IsVisible() bool {
	a.mu.Lock()
	defer a.mu.Unlock()
	return a.visible
}

// ShowPopup shows the window and tells the frontend to restore its session.
// If it is already visible, the window and text area are focused instead.
// Requests received before NotifyReady are queued.
func (a *App) ShowPopup() {
	a.showPopup(ipc.Options{})
}

func (a *App) showPopup(opts ipc.Options) {
	a.actionMu.Lock()
	defer a.actionMu.Unlock()
	a.showPopupLocked(opts)
}

// ShowPopupWithOverlay shows the window and asks the frontend to open one of
// the overlays straight away. The tray menu uses it so Settings is reachable
// even when the popup has never been opened.
func (a *App) ShowPopupWithOverlay(overlay string) {
	a.actionMu.Lock()
	defer a.actionMu.Unlock()
	a.mu.Lock()
	a.pendingOverlay = overlay
	a.mu.Unlock()
	a.showPopupLocked(a.showOptions)
}

func (a *App) showPopupLocked(opts ipc.Options) {
	a.cancelReopenLocked()
	// A new show can arrive between CopyTranscript and HidePopup. Never
	// resume an older session over the new caller's popup.
	if a.pasteAfterHide != nil {
		a.pasteAfterHide.Continuous = false
	}
	a.showOptions = opts
	a.mu.Lock()
	if !a.ready {
		a.pendingShow = true
		a.mu.Unlock()
		return
	}
	overlay := a.pendingOverlay
	a.pendingOverlay = overlayNone
	wasVisible := a.visible
	a.visible = true
	a.mu.Unlock()
	log.Printf("popup show: continuous=%t", opts.Continuous)

	activate := func() {
		if !wasVisible && a.desktop != nil {
			a.desktop.RememberFocus()
		}
		if a.window != nil {
			a.window.Show()
			if wasVisible || runtime.GOOS == "darwin" {
				a.window.Focus()
			}
		}
	}
	if runtime.GOOS == "darwin" && a.application != nil {
		// Capture the previous app and focus the popup in the same AppKit turn.
		application.InvokeSync(activate)
	} else {
		activate()
	}
	if a.application != nil {
		if wasVisible {
			a.application.Event.Emit("popup:focus-input", overlay, opts.Continuous)
		} else {
			a.application.Event.Emit("popup:shown", overlay, opts.Continuous)
		}
	}
}

// HidePopup hides the window (the daemon keeps running), flushing any staged
// history writes first. When auto-paste is enabled and text was just copied,
// focus is restored to the previous window and the configured paste shortcut
// (clipboard.paste_key) is sent after the configured delay.
func (a *App) HidePopup() {
	a.actionMu.Lock()
	defer a.actionMu.Unlock()
	a.hidePopupLocked()
}

func (a *App) hidePopupLocked() {
	a.cancelReopenLocked()
	a.showOptions = ipc.Options{}
	paste := a.pasteAfterHide
	a.pasteAfterHide = nil
	a.mu.Lock()
	wasVisible := a.visible
	a.visible = false
	a.pendingShow = false
	a.mu.Unlock()

	doPaste := paste != nil
	// macOS can bring a native window forward without ShowPopup updating our
	// cached flag. A plain close must still hide it, even with no copied text.
	nativeVisible := a.window != nil && a.window.IsVisible()
	log.Printf("popup hide: cachedVisible=%t nativeVisible=%t autoPaste=%t", wasVisible, nativeVisible, doPaste)
	if nativeVisible {
		wasVisible = true
	}
	if !wasVisible && !doPaste {
		return
	}
	if a.application != nil {
		// Release the microphone even if the frontend is mid-recording.
		a.application.Event.Emit("popup:hidden")
	}
	if a.store != nil {
		if err := a.store.Flush(); err != nil {
			log.Printf("history flush: %v", err)
		}
	}
	if a.window != nil {
		a.window.Hide()
		if a.application != nil {
			window := a.window
			// WebKit's occlusion state updates on the next Cocoa run-loop pass.
			time.AfterFunc(100*time.Millisecond, func() {
				log.Printf("popup hide: nativeVisible after hide=%t", window.IsVisible())
			})
		}
	}
	if a.desktop == nil {
		return
	}
	if a.cfg.Window.RestoreFocus || doPaste {
		a.desktop.RestoreFocus()
	}
	if doPaste {
		time.Sleep(time.Duration(a.cfg.Clipboard.AutoPasteDelayMs) * time.Millisecond)
		if err := a.desktop.PasteKeys(a.cfg.Clipboard.PasteKey); err != nil {
			log.Printf("paste: %v", err)
		} else if paste.Continuous {
			a.scheduleReopenLocked(*paste)
		}
	}
}

// PasteKeys dispatches keystrokes. Leave the target focused briefly so it
// can handle them before the popup takes focus and starts recording again.
const reopenDelay = 200 * time.Millisecond

func (a *App) scheduleReopenLocked(opts ipc.Options) {
	var timer *time.Timer
	timer = time.AfterFunc(reopenDelay, func() {
		a.actionMu.Lock()
		defer a.actionMu.Unlock()
		// Stop cannot recall a callback that is already waiting for actionMu.
		if a.reopenTimer == timer {
			a.showPopupLocked(opts)
		}
	})
	a.reopenTimer = timer
}

func (a *App) cancelReopenLocked() {
	if a.reopenTimer != nil {
		a.reopenTimer.Stop()
		a.reopenTimer = nil
	}
}

// NotifyReady is called by the frontend once its settings and history have
// loaded; a queued show request is served now.
func (a *App) NotifyReady(capabilities map[string]bool) {
	log.Printf("frontend ready: secureContext=%t getUserMedia=%t MediaRecorder=%t OfflineAudioContext=%t",
		capabilities["secureContext"], capabilities["getUserMedia"],
		capabilities["mediaRecorder"], capabilities["offlineAudioContext"])
	a.actionMu.Lock()
	defer a.actionMu.Unlock()

	a.mu.Lock()
	a.ready = true
	pending := a.pendingShow
	a.pendingShow = false
	a.mu.Unlock()

	if pending {
		a.showPopupLocked(a.showOptions)
	}
}

// LoadHistory returns the persisted copy history JSON.
func (a *App) LoadHistory() string {
	if a.store == nil {
		return "[]"
	}
	return a.store.LoadHistory()
}

// SaveHistory persists the copy history JSON (debounced).
func (a *App) SaveHistory(data string) error {
	if a.store == nil {
		return nil
	}
	return a.store.SaveHistory(data)
}

// ReadClipboard returns the current plain-text clipboard content.
func (a *App) ReadClipboard() string {
	if a.application == nil {
		return ""
	}
	text, ok := a.application.Clipboard.Text()
	if !ok {
		return ""
	}
	return text
}

// CopyTranscript copies what the popup holds, with the marker from
// `show --append` added. The marker is appended even when nothing was
// dictated, so pressing Enter on an empty popup is a message the caller can
// act on (typically: the user is done talking) rather than silence.
// It reports false when there was nothing to copy at all, which the frontend
// tells apart from a clipboard failure.
func (a *App) CopyTranscript(text string) (bool, error) {
	a.actionMu.Lock()
	defer a.actionMu.Unlock()
	opts := a.showOptions
	// An empty turn ends dictation, even if --append sends a marker.
	if strings.TrimSpace(text) == "" {
		text = ""
		opts.Continuous = false
	}
	if marker := opts.Append; marker != "" {
		if text != "" && !strings.HasSuffix(text, " ") {
			text += " "
		}
		text += marker
	}
	if text == "" {
		a.pasteAfterHide = nil
		return false, nil
	}
	if err := a.copyToClipboard(text, opts); err != nil {
		return false, err
	}
	a.showOptions.Append = ""
	return true, nil
}

// CopyToClipboard places text on the clipboard. It arms the auto-paste step
// performed by HidePopup when enabled.
func (a *App) CopyToClipboard(text string) error {
	a.actionMu.Lock()
	defer a.actionMu.Unlock()
	return a.copyToClipboard(text, ipc.Options{})
}

func (a *App) copyToClipboard(text string, opts ipc.Options) error {
	a.pasteAfterHide = nil
	if text == "" {
		return nil
	}
	if a.copier == nil {
		return errClipboardUnavailable{}
	}
	if err := a.copier.Copy(text); err != nil {
		return err
	}
	if a.cfg.Clipboard.AutoPaste {
		a.pasteAfterHide = &opts
	}
	return nil
}

type errClipboardUnavailable struct{}

func (errClipboardUnavailable) Error() string { return "clipboard is not ready" }
