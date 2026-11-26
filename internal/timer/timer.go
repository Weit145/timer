// Package timer implements the countdown without depending on a GUI or wall clock.
package timer

import (
	"errors"
	"fmt"
	"time"
)

const (
	DefaultMinutes = 30
	MaxMinutes     = 24*60 - 1
)

type Clock func() (time.Duration, error)

// Timer is owned by one event loop. Status consumes the expiration event once.
type Timer struct {
	now      Clock
	deadline time.Duration
	duration time.Duration
	running  bool
}

type Snapshot struct {
	Running   bool
	Due       bool
	Remaining time.Duration
	Progress  float64
}

func New(now Clock) *Timer {
	return &Timer{now: now}
}

func ValidateMinutes(minutes int) error {
	if minutes < 1 || minutes > MaxMinutes {
		return errors.New("выберите время от 1 минуты до 23 часов 59 минут")
	}
	return nil
}

func (t *Timer) Start(minutes int) error {
	if t.running {
		return errors.New("таймер уже запущен")
	}
	if err := ValidateMinutes(minutes); err != nil {
		return err
	}
	now, err := t.now()
	if err != nil {
		return fmt.Errorf("прочитать часы: %w", err)
	}
	t.duration = time.Duration(minutes) * time.Minute
	t.deadline = now + t.duration
	t.running = true
	return nil
}

func (t *Timer) Cancel() {
	t.running = false
}

func (t *Timer) Status() (Snapshot, error) {
	if !t.running {
		return Snapshot{}, nil
	}
	now, err := t.now()
	if err != nil {
		t.Cancel()
		return Snapshot{}, fmt.Errorf("прочитать часы: %w", err)
	}
	remaining := t.deadline - now
	if remaining <= 0 {
		t.running = false
		return Snapshot{Due: true, Progress: 1}, nil
	}
	return Snapshot{
		Running:   true,
		Remaining: remaining,
		Progress:  max(0, 1-float64(remaining)/float64(t.duration)),
	}, nil
}

func FormatRemaining(remaining time.Duration) string {
	seconds := max(0, int((remaining+time.Second-1)/time.Second))
	return fmt.Sprintf("%02d:%02d:%02d", seconds/3600, seconds/60%60, seconds%60)
}
