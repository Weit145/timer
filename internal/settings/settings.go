// Package settings stores only the last started duration, never an active timer.
package settings

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"

	"timer/internal/timer"
)

type preferences struct {
	Minutes int `json:"minutes"`
}

func Path() (string, error) {
	dir, err := os.UserConfigDir()
	if err != nil {
		return "", fmt.Errorf("найти каталог настроек: %w", err)
	}
	return filepath.Join(dir, "shutdown-timer", "settings.json"), nil
}

func Load(path string) (int, error) {
	data, err := os.ReadFile(path)
	if errors.Is(err, os.ErrNotExist) {
		return timer.DefaultMinutes, nil
	}
	if err != nil {
		return timer.DefaultMinutes, fmt.Errorf("прочитать настройки: %w", err)
	}
	var prefs preferences
	if err := json.Unmarshal(data, &prefs); err != nil {
		return timer.DefaultMinutes, fmt.Errorf("повреждены настройки: %w", err)
	}
	if err := timer.ValidateMinutes(prefs.Minutes); err != nil {
		return timer.DefaultMinutes, fmt.Errorf("неверное время в настройках: %w", err)
	}
	return prefs.Minutes, nil
}

func Save(path string, minutes int) (err error) {
	if err := timer.ValidateMinutes(minutes); err != nil {
		return err
	}
	dir := filepath.Dir(path)
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return fmt.Errorf("создать каталог настроек: %w", err)
	}
	file, err := os.CreateTemp(dir, ".settings-*")
	if err != nil {
		return fmt.Errorf("создать файл настроек: %w", err)
	}
	tempPath := file.Name()
	defer func() {
		if removeErr := os.Remove(tempPath); removeErr != nil && !errors.Is(removeErr, os.ErrNotExist) {
			err = errors.Join(err, removeErr)
		}
	}()
	writeErr := json.NewEncoder(file).Encode(preferences{Minutes: minutes})
	closeErr := file.Close()
	if err := errors.Join(writeErr, closeErr); err != nil {
		return fmt.Errorf("записать настройки: %w", err)
	}
	if err := os.Rename(tempPath, path); err != nil {
		return fmt.Errorf("сохранить настройки: %w", err)
	}
	return nil
}
