//go:build linux

package platform

import (
	"context"
	"errors"
	"reflect"
	"strings"
	"testing"
	"time"
)

func TestPowerOffCommand(t *testing.T) {
	calls := 0
	run := func(ctx context.Context, name string, args ...string) ([]byte, error) {
		calls++
		if name != "systemctl" || !reflect.DeepEqual(args, []string{"poweroff"}) {
			t.Fatalf("unexpected command: %s %v", name, args)
		}
		deadline, ok := ctx.Deadline()
		if !ok || time.Until(deadline) > shutdownTimeout {
			t.Fatal("command must have a bounded deadline")
		}
		return nil, nil
	}
	if err := PowerOff(context.Background(), run); err != nil {
		t.Fatal(err)
	}
	if calls != 1 {
		t.Fatalf("calls = %d", calls)
	}
}

func TestPowerOffRetainsDiagnostics(t *testing.T) {
	failure := errors.New("exit status 1")
	err := PowerOff(context.Background(), func(context.Context, string, ...string) ([]byte, error) {
		return []byte("Access denied\n"), failure
	})
	if !errors.Is(err, failure) || !strings.Contains(err.Error(), "Access denied") {
		t.Fatalf("lost command diagnostics: %v", err)
	}
}

func TestPowerOffCanceledBeforeExecution(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	err := PowerOff(ctx, func(context.Context, string, ...string) ([]byte, error) {
		t.Fatal("command executed after cancellation")
		return nil, nil
	})
	if !errors.Is(err, context.Canceled) {
		t.Fatalf("error = %v", err)
	}
}

func TestPowerOffDeadline(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Millisecond)
	defer cancel()
	err := PowerOff(ctx, func(ctx context.Context, _ string, _ ...string) ([]byte, error) {
		<-ctx.Done()
		return nil, ctx.Err()
	})
	if !errors.Is(err, context.DeadlineExceeded) {
		t.Fatalf("error = %v", err)
	}
	if !errors.Is(err, ErrShutdownUncertain) {
		t.Fatalf("timeout must not imply shutdown was rejected: %v", err)
	}
}

func TestPowerOffCancelDuringExecution(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	err := PowerOff(ctx, func(ctx context.Context, _ string, _ ...string) ([]byte, error) {
		cancel()
		<-ctx.Done()
		return nil, ctx.Err()
	})
	if !errors.Is(err, context.Canceled) {
		t.Fatalf("error = %v", err)
	}
}

func TestCheckShutdownMissing(t *testing.T) {
	t.Setenv("PATH", t.TempDir())
	if err := CheckShutdown(); err == nil {
		t.Fatal("missing systemctl accepted")
	}
}

func TestBootTime(t *testing.T) {
	first, err := BootTime()
	if err != nil || first <= 0 {
		t.Fatalf("BootTime = %v, %v", first, err)
	}
	second, err := BootTime()
	if err != nil || second < first {
		t.Fatalf("BootTime moved backwards: %v, %v", second, err)
	}
}
