package timer

import (
	"errors"
	"strconv"
	"testing"
	"time"
)

func TestValidateMinutes(t *testing.T) {
	for _, minutes := range []int{-1, 0, 1, 30, MaxMinutes, MaxMinutes + 1} {
		t.Run(strconv.Itoa(minutes), func(t *testing.T) {
			wantValid := minutes >= 1 && minutes <= MaxMinutes
			if gotValid := ValidateMinutes(minutes) == nil; gotValid != wantValid {
				t.Fatalf("ValidateMinutes(%d) valid = %v", minutes, gotValid)
			}
		})
	}
}

func TestCountdownUsesElapsedTimeAndExpiresOnce(t *testing.T) {
	for _, delay := range []time.Duration{time.Second, 20 * time.Second, 90 * time.Second} {
		t.Run(delay.String(), func(t *testing.T) {
			now := time.Hour
			countdown := New(func() (time.Duration, error) { return now, nil })
			if err := countdown.Start(1); err != nil {
				t.Fatal(err)
			}
			if err := countdown.Start(2); err == nil {
				t.Fatal("second start must not replace an active timer")
			}
			now += delay // Includes a delayed UI callback or time spent suspended.
			state, err := countdown.Status()
			if err != nil {
				t.Fatal(err)
			}
			if delay < time.Minute {
				if !state.Running || state.Due || state.Remaining != time.Minute-delay {
					t.Fatalf("unexpected state: %+v", state)
				}
				if state.Progress <= 0 || state.Progress >= 1 {
					t.Fatalf("unexpected progress: %v", state.Progress)
				}
				now += time.Minute
				state, err = countdown.Status()
				if err != nil {
					t.Fatal(err)
				}
			}
			if !state.Due || state.Running || state.Remaining != 0 || state.Progress != 1 {
				t.Fatalf("expected expiration: %+v", state)
			}
			for range 3 {
				state, err = countdown.Status()
				if err != nil || state.Due {
					t.Fatalf("expiration must be consumed once: %+v, %v", state, err)
				}
			}
		})
	}
}

func TestCancelAndRestart(t *testing.T) {
	now := time.Hour
	countdown := New(func() (time.Duration, error) { return now, nil })
	if err := countdown.Start(1); err != nil {
		t.Fatal(err)
	}
	countdown.Cancel()
	now += 2 * time.Hour
	state, err := countdown.Status()
	if err != nil || state.Due || state.Running {
		t.Fatalf("canceled timer expired: %+v, %v", state, err)
	}
	if err := countdown.Start(2); err != nil {
		t.Fatal(err)
	}
	state, err = countdown.Status()
	if err != nil || state.Remaining != 2*time.Minute || !state.Running {
		t.Fatalf("restart: %+v, %v", state, err)
	}
}

func TestClockFailureStopsTimer(t *testing.T) {
	failure := errors.New("clock unavailable")
	var clockErr error
	countdown := New(func() (time.Duration, error) { return time.Hour, clockErr })
	clockErr = failure
	if err := countdown.Start(1); !errors.Is(err, failure) {
		t.Fatalf("start error = %v", err)
	}
	clockErr = nil
	if err := countdown.Start(1); err != nil {
		t.Fatal(err)
	}
	clockErr = failure
	if _, err := countdown.Status(); !errors.Is(err, failure) {
		t.Fatalf("status error = %v", err)
	}
	clockErr = nil
	state, err := countdown.Status()
	if err != nil || state.Running || state.Due {
		t.Fatalf("clock failure must stop timer: %+v, %v", state, err)
	}
}

func TestFormatRemaining(t *testing.T) {
	for _, tc := range []struct {
		input time.Duration
		want  string
	}{
		{input: -time.Second, want: "00:00:00"},
		{input: 0, want: "00:00:00"},
		{input: time.Millisecond, want: "00:00:01"},
		{input: 61 * time.Second, want: "00:01:01"},
		{input: time.Duration(MaxMinutes) * time.Minute, want: "23:59:00"},
	} {
		if got := FormatRemaining(tc.input); got != tc.want {
			t.Errorf("FormatRemaining(%v) = %q, want %q", tc.input, got, tc.want)
		}
	}
}
