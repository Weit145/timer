//go:build linux

package platform

import (
	"context"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"strings"
	"time"
)

const shutdownTimeout = 15 * time.Second

// A timed-out client cannot prove whether systemd already accepted the request.
var ErrShutdownUncertain = errors.New("статус запроса на выключение неизвестен")

type CommandRunner func(context.Context, string, ...string) ([]byte, error)

func CheckShutdown() error {
	if _, err := exec.LookPath("systemctl"); err != nil {
		return fmt.Errorf("для выключения требуется systemd: %w", err)
	}
	if _, err := os.Stat("/run/systemd/system"); err != nil {
		return fmt.Errorf("система должна быть запущена с systemd: %w", err)
	}
	return nil
}

func RunCommand(ctx context.Context, name string, args ...string) ([]byte, error) {
	cmd := exec.CommandContext(ctx, name, args...)
	cmd.WaitDelay = time.Second
	return cmd.CombinedOutput()
}

func PowerOff(parent context.Context, run CommandRunner) error {
	ctx, cancel := context.WithTimeout(parent, shutdownTimeout)
	defer cancel()
	if err := ctx.Err(); err != nil {
		return fmt.Errorf("выключение отменено: %w", err)
	}
	output, err := run(ctx, "systemctl", "poweroff")
	if ctx.Err() != nil {
		if errors.Is(ctx.Err(), context.DeadlineExceeded) {
			return fmt.Errorf("%w: %w", ErrShutdownUncertain, ctx.Err())
		}
		return fmt.Errorf("ожидание выключения: %w", ctx.Err())
	}
	if err != nil {
		return fmt.Errorf("systemctl poweroff: %w: %s", err, strings.TrimSpace(string(output)))
	}
	return nil
}
