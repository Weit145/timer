//go:build linux

package ui

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"runtime"
	"sync/atomic"
	"testing"
	"time"

	"github.com/diamondburned/gotk4/pkg/gio/v2"
	"github.com/diamondburned/gotk4/pkg/glib/v2"
	"github.com/diamondburned/gotk4/pkg/gtk/v4"

	"timer/internal/platform"
	"timer/internal/settings"
	"timer/internal/timer"
)

// Opt in with a disposable GTK display. Every shutdown executor is replaced.
func TestGTKWorkflow(t *testing.T) {
	if os.Getenv("TIMER_GTK_TEST") != "1" {
		t.Skip("set TIMER_GTK_TEST=1 with a disposable GTK display")
	}
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	app := gtk.NewApplication("io.github.Weit145.ShutdownTimer.Tests", gio.ApplicationNonUnique)
	var w *window
	var calls atomic.Int32
	now := time.Hour
	stage := 0
	app.ConnectActivate(func() {
		w = newWindow(app)
		w.widget.Present()
		w.timer = timer.New(func() (time.Duration, error) { return now, nil })
		w.checkShutdown = func() error { return nil }
		w.powerOff = func(context.Context) error {
			calls.Add(1)
			return errors.New("test: permission denied")
		}
		if got, err := w.selectedMinutes(); err != nil || got != 30 {
			t.Errorf("initial duration = %d, %v", got, err)
		}
		w.hours.SetText("0")
		w.minutes.SetText("0")
		if w.start.Sensitive() {
			t.Error("zero duration enables start")
		}
		w.minutes.SetText("60")
		if _, err := w.selectedMinutes(); err == nil {
			t.Error("out-of-range minute text accepted")
		}
		w.hours.SetText("23")
		w.minutes.SetText("59")
		if got, err := w.selectedMinutes(); err != nil || got != timer.MaxMinutes {
			t.Errorf("maximum duration = %d, %v", got, err)
		}
		w.hours.SetValue(0)
		w.minutes.SetValue(1)
		w.startTimer()
		if !w.running || w.inputs.Sensitive() || w.start.Visible() || !w.cancel.Visible() {
			t.Error("invalid running UI state")
		}
		if got, err := settings.Load(w.settings); err != nil || got != 1 {
			t.Errorf("started interval not saved: %d, %v", got, err)
		}
		w.cancelTimer()
		now += 2 * time.Minute
		w.tick()
		if w.running || !w.inputs.Sensitive() || calls.Load() != 0 {
			t.Error("canceled timer triggered shutdown or blocked editing")
		}
		w.startTimer()
		now += 2 * time.Minute // Expired during suspend / a delayed update.
		w.tick()
		for range 3 {
			w.tick()
		}
		glib.TimeoutAdd(25, func() bool {
			switch stage {
			case 0:
				w.tick()
				if w.busy {
					return true
				}
				if calls.Load() != 1 || !w.inputs.Sensitive() || !w.start.Visible() {
					t.Error("shutdown error must allow retry; command must run once")
				}
				if !w.message.Visible() {
					t.Error("shutdown error is invisible")
				}
				// A settings failure must not stop a valid countdown.
				w.settings = filepath.Join(t.TempDir(), "parent", "settings.json")
				if err := os.WriteFile(filepath.Dir(w.settings), []byte("file"), 0o600); err != nil {
					t.Error(err)
				}
				w.startTimer()
				if !w.running || !w.message.Visible() {
					t.Error("settings write error stopped the countdown or is invisible")
				}
				// Close through the actual window signal, not just the timer method.
				w.widget.Close()
				now += 2 * time.Hour
				if !w.closed || w.source != 0 || w.tick() {
					t.Error("close did not cancel the event source")
				}
				if calls.Load() != 1 {
					t.Error("closed window executed another shutdown")
				}
				app.Quit()
				stage++
				return false
			}
			return false
		})
	})
	watchdog := glib.TimeoutAdd(5000, func() bool {
		t.Error("GTK test timed out")
		if w != nil {
			w.close()
		}
		app.Quit()
		return false
	})
	if code := app.Run([]string{"shutdown-timer-test"}); code != 0 {
		t.Errorf("GTK application exit code = %d", code)
	}
	if stage == 1 {
		glib.SourceRemove(watchdog)
	}
	if w != nil {
		w.close()
	}
}

func TestGTKUncertainShutdownIsNotRetried(t *testing.T) {
	if os.Getenv("TIMER_GTK_TEST") != "1" {
		t.Skip("set TIMER_GTK_TEST=1 with a disposable GTK display")
	}
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	app := gtk.NewApplication("io.github.Weit145.ShutdownTimer.UncertainTest", gio.ApplicationNonUnique)
	var calls atomic.Int32
	var w *window
	app.ConnectActivate(func() {
		w = newWindow(app)
		w.widget.Present()
		w.checkShutdown = func() error { return nil }
		w.powerOff = func(context.Context) error {
			calls.Add(1)
			return platform.ErrShutdownUncertain
		}
		now := time.Hour
		w.timer = timer.New(func() (time.Duration, error) { return now, nil })
		w.minutes.SetValue(1)
		w.startTimer()
		now += 2 * time.Minute
		w.tick()
		glib.TimeoutAdd(25, func() bool {
			w.tick()
			if w.busy {
				return true
			}
			w.startTimer()
			w.tick()
			if !w.finished || w.running || w.start.Visible() || w.inputs.Sensitive() || calls.Load() != 1 {
				t.Error("uncertain shutdown must block retries")
			}
			w.widget.Close()
			app.Quit()
			return false
		})
	})
	watchdog := glib.TimeoutAdd(5000, func() bool {
		t.Error("GTK test timed out")
		app.Quit()
		return false
	})
	if code := app.Run([]string{"shutdown-timer-test"}); code != 0 {
		t.Errorf("GTK application exit code = %d", code)
	}
	if w != nil && w.closed {
		glib.SourceRemove(watchdog)
	}
	if w != nil {
		w.close()
	}
}
