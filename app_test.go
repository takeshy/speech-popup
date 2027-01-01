package main

import (
	"errors"
	"slices"
	"testing"
	"testing/synctest"
	"time"

	"github.com/takeshy/speech-popup/internal/clipboard"
	"github.com/takeshy/speech-popup/internal/config"
	"github.com/takeshy/speech-popup/internal/ipc"
	"github.com/wailsapp/wails/v3/pkg/application"
)

type popupTestWindow struct {
	*application.WebviewWindow
	visible bool
	hides   int
}

func (w *popupTestWindow) IsVisible() bool { return w.visible }

func (w *popupTestWindow) Hide() application.Window {
	w.hides++
	w.visible = false
	return w
}

func TestHidePopupClosesNativeWindowWithoutCachedVisibilityOrCopy(t *testing.T) {
	window := &popupTestWindow{visible: true}
	app := NewApp(nil, config.Default())
	app.window = window
	app.pendingShow = true
	app.showOptions = ipc.Options{Append: "marker", Continuous: true}
	// macOS may bring a native window forward without going through ShowPopup.
	// Closing an empty editor must work even though app.visible is still false.
	app.HidePopup()
	if window.visible || window.hides != 1 {
		t.Fatalf("native window did not hide: visible=%t hides=%d", window.visible, window.hides)
	}
	if app.visible || app.pendingShow || app.showOptions != (ipc.Options{}) {
		t.Fatal("popup session state was not cleared")
	}
	app.HidePopup()
	if window.hides != 1 {
		t.Fatal("a duplicate hide should not repeat the native hide")
	}
}

func TestParseContinuous(t *testing.T) {
	if opts, err := parseCommandOptions([]string{"--continuous"}); err != nil || opts != (ipc.Options{Continuous: true}) {
		t.Fatalf("--continuous: options = %+v, err = %v", opts, err)
	}
	for _, args := range [][]string{{"--continuous", "--append", "tag"}, {"--append=tag", "--continuous"}} {
		opts, err := parseCommandOptions(args)
		if err != nil || !opts.Continuous || opts.Append != "tag" {
			t.Fatalf("%v: options = %+v, err = %v", args, opts, err)
		}
	}
	if _, err := parseCommandOptions([]string{"--continous"}); err == nil {
		t.Fatal("misspelled flag was accepted")
	}
}

type popupTestDesktop struct {
	actions  []string
	pasteErr error
}

func (d *popupTestDesktop) Name() string   { return "test" }
func (d *popupTestDesktop) RememberFocus() { d.actions = append(d.actions, "remember") }
func (d *popupTestDesktop) RestoreFocus()  { d.actions = append(d.actions, "restore") }
func (d *popupTestDesktop) PasteKeys(key string) error {
	d.actions = append(d.actions, "paste "+key)
	return d.pasteErr
}

func newPopupTestApp(opts ipc.Options) (*App, *popupTestDesktop) {
	app := NewApp(nil, config.Default())
	desktop := &popupTestDesktop{}
	app.desktop = desktop
	app.copier = clipboard.New("wails", func(text string) bool {
		desktop.actions = append(desktop.actions, "copy "+text)
		return true
	})
	// A show arriving during startup must keep its options until ready.
	app.handleCommand("show", opts)
	app.NotifyReady(nil)
	return app, desktop
}

func TestContinuousPasteReopensUntilEmptyTurn(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		app, desktop := newPopupTestApp(ipc.Options{Continuous: true})
		for _, text := range []string{"first", "second"} {
			if copied, err := app.CopyTranscript(text); !copied || err != nil {
				t.Fatalf("copy = %v, err = %v", copied, err)
			}
			app.HidePopup()
			if app.IsVisible() {
				t.Fatal("popup regained focus before the target could process the paste")
			}
			time.Sleep(reopenDelay)
			synctest.Wait()
			if !app.IsVisible() {
				t.Fatalf("did not reopen after %q", text)
			}
		}
		if copied, err := app.CopyTranscript(""); copied || err != nil {
			t.Fatalf("empty turn copied = %v, err = %v", copied, err)
		}
		app.HidePopup()
		time.Sleep(time.Second)
		want := []string{"remember", "copy first", "restore", "paste " + app.cfg.Clipboard.PasteKey,
			"remember", "copy second", "restore", "paste " + app.cfg.Clipboard.PasteKey, "remember", "restore"}
		if app.IsVisible() || !slices.Equal(desktop.actions, want) {
			t.Fatalf("visible = %v, actions = %v", app.IsVisible(), desktop.actions)
		}
	})
}

func TestContinuousMarkerDoesNotRestartEmptyTurn(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		app, desktop := newPopupTestApp(ipc.Options{Continuous: true, Append: "tag"})
		for _, text := range []string{"first", "second", ""} {
			if copied, err := app.CopyTranscript(text); !copied || err != nil {
				t.Fatalf("copy = %v, err = %v", copied, err)
			}
			app.HidePopup()
			time.Sleep(time.Second)
			if app.IsVisible() != (text != "") {
				t.Fatalf("unexpected visibility after %q", text)
			}
		}
		for _, action := range []string{"copy first tag", "copy second tag", "copy tag"} {
			if !slices.Contains(desktop.actions, action) {
				t.Errorf("missing %q in %v", action, desktop.actions)
			}
		}
	})
}

func TestContinuousRequiresSuccessfulTranscriptPaste(t *testing.T) {
	for _, tc := range []struct {
		name          string
		prepare       func(*App, *popupTestDesktop)
		wantCopyError bool
	}{
		{"ordinary show", func(app *App, _ *popupTestDesktop) { app.ShowPopup() }, false},
		{"LLM Hub show", func(app *App, _ *popupTestDesktop) { app.showPopup(ipc.Options{Append: "⟦voice-chat⟧"}) }, false},
		{"copy error", func(app *App, _ *popupTestDesktop) { app.copier = nil }, true},
		{"auto paste off", func(app *App, _ *popupTestDesktop) { app.cfg.Clipboard.AutoPaste = false }, false},
		{"paste error", func(_ *App, d *popupTestDesktop) { d.pasteErr = errors.New("paste failed") }, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			synctest.Test(t, func(t *testing.T) {
				app, desktop := newPopupTestApp(ipc.Options{Continuous: true})
				tc.prepare(app, desktop)
				copied, err := app.CopyTranscript("text")
				if (err != nil) != tc.wantCopyError || copied != (err == nil) {
					t.Fatalf("copy = %v, err = %v", copied, err)
				}
				app.HidePopup()
				time.Sleep(time.Second)
				if app.IsVisible() {
					t.Fatal("unexpected automatic reopen")
				}
			})
		})
	}
}

func TestContinuousCloseWithoutTranscript(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		app, _ := newPopupTestApp(ipc.Options{Continuous: true})
		app.HidePopup()
		time.Sleep(time.Second)
		if app.IsVisible() {
			t.Fatal("cancel reopened the popup")
		}
		app.showPopup(ipc.Options{Continuous: true})
		if err := app.CopyToClipboard("binding"); err != nil {
			t.Fatal(err)
		}
		app.HidePopup()
		time.Sleep(time.Second)
		if app.IsVisible() {
			t.Fatal("copying a shortcut from Settings reopened the popup")
		}
	})
}

func TestPendingReopenYieldsToExplicitCommands(t *testing.T) {
	for _, command := range []string{"hide", "toggle", "show", "shutdown"} {
		t.Run(command, func(t *testing.T) {
			synctest.Test(t, func(t *testing.T) {
				app, _ := newPopupTestApp(ipc.Options{Continuous: true})
				if copied, err := app.CopyTranscript("text"); !copied || err != nil {
					t.Fatalf("copy = %v, err = %v", copied, err)
				}
				app.HidePopup()
				if command == "shutdown" {
					if err := app.ServiceShutdown(); err != nil {
						t.Fatal(err)
					}
				} else {
					app.handleCommand(command, ipc.Options{})
				}
				time.Sleep(time.Second)
				if app.IsVisible() != (command == "show") || app.showOptions.Continuous {
					t.Fatalf("visible = %v, options = %+v", app.IsVisible(), app.showOptions)
				}
			})
		})
	}
}
