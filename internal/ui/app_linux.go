//go:build linux

// Package ui owns all GTK widgets and timer state on the GTK event loop.
package ui

import (
	"context"
	_ "embed"
	"errors"
	"fmt"
	"os"
	"strconv"
	"strings"
	"time"

	"github.com/diamondburned/gotk4/pkg/gio/v2"
	"github.com/diamondburned/gotk4/pkg/glib/v2"
	"github.com/diamondburned/gotk4/pkg/gtk/v4"

	"timer/internal/platform"
	"timer/internal/settings"
	"timer/internal/timer"
)

//go:embed style.css
var stylesheet string

type window struct {
	widget        *gtk.ApplicationWindow
	timer         *timer.Timer
	inputs        *gtk.Box
	hours         *gtk.SpinButton
	minutes       *gtk.SpinButton
	countdown     *gtk.Label
	deadline      *gtk.Label
	message       *gtk.Label
	progress      *gtk.ProgressBar
	start         *gtk.Button
	cancel        *gtk.Button
	settings      string
	source        glib.SourceHandle
	running       bool
	busy          bool
	finished      bool
	closed        bool
	stopCommand   context.CancelFunc
	result        chan error
	checkShutdown func() error
	powerOff      func(context.Context) error
}

func Run(args []string) int {
	app := gtk.NewApplication("io.github.Weit145.ShutdownTimer", gio.ApplicationDefaultFlags)
	var current *window
	app.ConnectActivate(func() {
		if current == nil {
			current = newWindow(app)
		}
		current.widget.Present()
	})
	app.ConnectShutdown(func() {
		if current != nil {
			current.close()
		}
	})
	return app.Run(args)
}

func newWindow(app *gtk.Application) *window {
	w := &window{
		widget:        gtk.NewApplicationWindow(app),
		timer:         timer.New(platform.BootTime),
		result:        make(chan error, 1),
		checkShutdown: platform.CheckShutdown,
		powerOff: func(ctx context.Context) error {
			return platform.PowerOff(ctx, platform.RunCommand)
		},
	}
	w.widget.SetTitle("Таймер выключения")
	w.widget.SetDefaultSize(480, 560)
	w.widget.SetResizable(false)
	w.widget.SetIconName("system-shutdown")
	w.widget.AddCSSClass("timer-window")
	provider := gtk.NewCSSProvider()
	provider.LoadFromData(stylesheet)
	gtk.StyleContextAddProviderForDisplay(
		w.widget.Window.Widget.Display(),
		provider,
		gtk.STYLE_PROVIDER_PRIORITY_APPLICATION,
	)
	w.build()
	w.loadSettings()
	w.hours.ConnectChanged(w.preview)
	w.minutes.ConnectChanged(w.preview)
	w.start.ConnectClicked(w.startTimer)
	w.cancel.ConnectClicked(w.cancelTimer)
	w.widget.SetDefaultWidget(w.start)
	w.widget.ConnectCloseRequest(func() bool {
		w.close()
		return false
	})
	w.preview()
	w.source = glib.TimeoutAdd(250, w.tick)
	return w
}

func (w *window) build() {
	root := gtk.NewBox(gtk.OrientationVertical, 20)
	root.SetMarginTop(28)
	root.SetMarginBottom(24)
	root.SetMarginStart(28)
	root.SetMarginEnd(28)
	w.widget.SetChild(root)
	heading := gtk.NewLabel("Таймер выключения")
	heading.AddCSSClass("app-heading")
	heading.SetXAlign(0)
	root.Append(heading)
	subtitle := gtk.NewLabel("Выберите, через сколько выключить компьютер")
	subtitle.AddCSSClass("dim-label")
	subtitle.SetXAlign(0)
	root.Append(subtitle)

	w.inputs = gtk.NewBox(gtk.OrientationVertical, 18)
	root.Append(w.inputs)
	presets := gtk.NewBox(gtk.OrientationHorizontal, 6)
	presets.SetHomogeneous(true)
	for _, preset := range []struct {
		label   string
		minutes int
	}{
		{label: "15 мин", minutes: 15},
		{label: "30 мин", minutes: 30},
		{label: "45 мин", minutes: 45},
		{label: "1 час", minutes: 60},
		{label: "2 часа", minutes: 120},
	} {
		button := gtk.NewButtonWithLabel(preset.label)
		button.AddCSSClass("preset")
		button.ConnectClicked(func() {
			w.hours.SetValue(float64(preset.minutes / 60))
			w.minutes.SetValue(float64(preset.minutes % 60))
		})
		presets.Append(button)
	}
	w.inputs.Append(presets)
	fields := gtk.NewBox(gtk.OrientationHorizontal, 16)
	fields.SetHomogeneous(true)
	w.hours = addTimeField(fields, "Часы", 23)
	w.minutes = addTimeField(fields, "Минуты", 59)
	w.inputs.Append(fields)

	card := gtk.NewBox(gtk.OrientationVertical, 8)
	card.AddCSSClass("countdown-card")
	caption := gtk.NewLabel("ОСТАЛОСЬ ДО ВЫКЛЮЧЕНИЯ")
	caption.AddCSSClass("countdown-caption")
	card.Append(caption)
	w.countdown = gtk.NewLabel("00:30:00")
	w.countdown.AddCSSClass("countdown")
	card.Append(w.countdown)
	w.deadline = gtk.NewLabel("")
	w.deadline.AddCSSClass("dim-label")
	card.Append(w.deadline)
	w.progress = gtk.NewProgressBar()
	w.progress.SetMarginTop(12)
	card.Append(w.progress)
	root.Append(card)

	w.message = gtk.NewLabel("")
	w.message.SetWrap(true)
	w.message.SetMaxWidthChars(48)
	w.message.SetXAlign(0)
	w.message.SetVisible(false)
	root.Append(w.message)
	w.start = gtk.NewButtonWithLabel("Запустить таймер")
	w.start.AddCSSClass("suggested-action")
	w.start.AddCSSClass("main-action")
	root.Append(w.start)
	w.cancel = gtk.NewButtonWithLabel("Отменить таймер")
	w.cancel.AddCSSClass("destructive-action")
	w.cancel.AddCSSClass("main-action")
	w.cancel.SetVisible(false)
	root.Append(w.cancel)
	note := gtk.NewLabel("Время сна учитывается.\nЗакрытие окна отменяет таймер.")
	note.AddCSSClass("dim-label")
	note.SetJustify(gtk.JustifyCenter)
	root.Append(note)
}

func addTimeField(parent *gtk.Box, title string, maximum float64) *gtk.SpinButton {
	box := gtk.NewBox(gtk.OrientationVertical, 8)
	label := gtk.NewLabel(title)
	label.SetXAlign(0)
	label.AddCSSClass("dim-label")
	box.Append(label)
	field := gtk.NewSpinButtonWithRange(0, maximum, 1)
	field.SetNumeric(true)
	field.SetUpdatePolicy(gtk.UpdateIfValid)
	field.AddCSSClass("time-field")
	box.Append(field)
	parent.Append(box)
	label.SetMnemonicWidget(field)
	field.SetTooltipText(title)
	return field
}

func (w *window) loadSettings() {
	minutes := timer.DefaultMinutes
	path, err := settings.Path()
	if err == nil {
		w.settings = path
		minutes, err = settings.Load(path)
	}
	if err != nil {
		w.showError("Не удалось загрузить настройки. Выбрано 30 минут.", err)
	}
	w.hours.SetValue(float64(minutes / 60))
	w.minutes.SetValue(float64(minutes % 60))
}

// Read the editable text, not the spin button's possibly stale committed value.
func (w *window) selectedMinutes() (int, error) {
	hours, hoursErr := strconv.Atoi(strings.TrimSpace(w.hours.Text()))
	minutes, minutesErr := strconv.Atoi(strings.TrimSpace(w.minutes.Text()))
	if hoursErr != nil || minutesErr != nil || hours < 0 || hours > 23 || minutes < 0 || minutes > 59 {
		return 0, fmt.Errorf("введите часы от 0 до 23 и минуты от 0 до 59")
	}
	total := hours*60 + minutes
	return total, timer.ValidateMinutes(total)
}

func (w *window) preview() {
	if w.running || w.busy || w.finished {
		return
	}
	minutes, err := w.selectedMinutes()
	w.start.SetSensitive(err == nil)
	if err != nil {
		w.countdown.SetText("--:--:--")
		w.deadline.SetText("Выберите время от 1 минуты до 23 ч 59 мин")
		return
	}
	duration := time.Duration(minutes) * time.Minute
	w.countdown.SetText(timer.FormatRemaining(duration))
	w.showDeadline(duration)
}

func (w *window) showDeadline(remaining time.Duration) {
	target := time.Now().Add(remaining)
	format := "15:04"
	if target.Day() != time.Now().Day() {
		format = "02.01 в 15:04"
	}
	w.deadline.SetText("Выключение в " + target.Format(format))
}

func (w *window) startTimer() {
	if w.running || w.busy || w.finished || w.closed {
		return
	}
	minutes, err := w.selectedMinutes()
	if err != nil {
		w.showError("Проверьте введённое время.", err)
		return
	}
	if err := w.checkShutdown(); err != nil {
		w.showError("Выключение недоступно: требуется Linux с systemd.", err)
		return
	}
	if err := w.timer.Start(minutes); err != nil {
		w.showError("Не удалось запустить таймер.", err)
		return
	}
	w.running = true
	w.inputs.SetSensitive(false)
	w.start.SetVisible(false)
	w.cancel.SetVisible(true)
	w.message.SetVisible(false)
	w.progress.SetFraction(0)
	if w.settings != "" {
		if err := settings.Save(w.settings, minutes); err != nil {
			w.showError("Таймер работает, но сохранить выбранное время не удалось.", err)
		}
	}
	w.tick()
}

func (w *window) cancelTimer() {
	if w.busy {
		return
	}
	w.timer.Cancel()
	w.reset()
	w.message.RemoveCSSClass("error")
	w.message.SetText("Таймер отменён")
	w.message.SetVisible(true)
}

func (w *window) reset() {
	w.running = false
	w.busy = false
	w.inputs.SetSensitive(true)
	w.start.SetVisible(true)
	w.cancel.SetVisible(false)
	w.cancel.SetSensitive(true)
	w.progress.SetFraction(0)
	w.preview()
}

func (w *window) tick() bool {
	if w.closed {
		return false
	}
	if w.busy {
		select {
		case err := <-w.result:
			w.stopCommand()
			w.stopCommand = nil
			if errors.Is(err, platform.ErrShutdownUncertain) {
				w.busy = false
				w.finished = true
				w.cancel.SetVisible(false)
				w.deadline.SetText("Статус выключения неизвестен")
				w.showError("Не удалось подтвердить выключение. Проверьте состояние системы.", err)
			} else if err != nil {
				w.reset()
				w.showError("Не удалось выключить компьютер. Таймер остановлен.", err)
			} else {
				w.busy = false
				w.finished = true
				w.cancel.SetVisible(false)
				w.deadline.SetText("Запрос на выключение отправлен")
			}
		default:
		}
		return true
	}
	if !w.running {
		w.preview()
		return true
	}
	state, err := w.timer.Status()
	if err != nil {
		w.reset()
		w.showError("Не удалось продолжить отсчёт. Таймер остановлен.", err)
		return true
	}
	w.countdown.SetText(timer.FormatRemaining(state.Remaining))
	w.progress.SetFraction(state.Progress)
	w.showDeadline(state.Remaining)
	if state.Due {
		w.beginShutdown()
	}
	return true
}

func (w *window) beginShutdown() {
	w.running = false
	w.busy = true
	w.cancel.SetSensitive(false)
	w.deadline.SetText("Выключаем компьютер…")
	ctx, cancel := context.WithCancel(context.Background())
	w.stopCommand = cancel
	go func() {
		w.result <- w.powerOff(ctx)
	}()
}

func (w *window) showError(message string, err error) {
	fmt.Fprintln(os.Stderr, message, err)
	w.message.AddCSSClass("error")
	w.message.SetText(message + "\n" + err.Error())
	w.message.SetVisible(true)
}

func (w *window) close() {
	if w.closed {
		return
	}
	w.closed = true
	w.timer.Cancel()
	if w.stopCommand != nil {
		w.stopCommand()
	}
	if w.source != 0 {
		glib.SourceRemove(w.source)
		w.source = 0
	}
}
