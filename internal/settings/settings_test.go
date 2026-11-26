package settings

import (
	"os"
	"path/filepath"
	"testing"

	"timer/internal/timer"
)

func TestMissingAndInvalidSettingsUseDefault(t *testing.T) {
	path := filepath.Join(t.TempDir(), "settings.json")
	minutes, err := Load(path)
	if err != nil || minutes != timer.DefaultMinutes {
		t.Fatalf("missing settings: %d, %v", minutes, err)
	}
	for _, data := range []string{"{", `{}`, `{"minutes":0}`, `{"minutes":1440}`, `{"minutes":"30"}`} {
		if err := os.WriteFile(path, []byte(data), 0o600); err != nil {
			t.Fatal(err)
		}
		minutes, err := Load(path)
		if err == nil || minutes != timer.DefaultMinutes {
			t.Fatalf("Load(%q) = %d, %v", data, minutes, err)
		}
	}
}

func TestSaveAndReload(t *testing.T) {
	path := filepath.Join(t.TempDir(), "nested", "settings.json")
	for _, minutes := range []int{1, 90, timer.MaxMinutes} {
		if err := Save(path, minutes); err != nil {
			t.Fatal(err)
		}
		got, err := Load(path)
		if err != nil || got != minutes {
			t.Fatalf("reload = %d, %v; want %d", got, err, minutes)
		}
	}
	info, err := os.Stat(path)
	if err != nil {
		t.Fatal(err)
	}
	if info.Mode().Perm() != 0o600 {
		t.Fatalf("settings mode = %o", info.Mode().Perm())
	}
	entries, err := os.ReadDir(filepath.Dir(path))
	if err != nil || len(entries) != 1 {
		t.Fatalf("temporary files left behind: %v, %v", entries, err)
	}
	if err := Save(path, 0); err == nil {
		t.Fatal("invalid duration saved")
	}
	if minutes, err := Load(path); err != nil || minutes != timer.MaxMinutes {
		t.Fatalf("invalid save changed existing file: %d, %v", minutes, err)
	}
}

func TestUnavailableSettingsDirectory(t *testing.T) {
	parent := filepath.Join(t.TempDir(), "not-a-directory")
	if err := os.WriteFile(parent, []byte("file"), 0o600); err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(parent, "settings.json")
	if err := Save(path, 30); err == nil {
		t.Fatal("save unexpectedly succeeded")
	}
	if minutes, err := Load(path); err == nil || minutes != timer.DefaultMinutes {
		t.Fatalf("unreadable settings: %d, %v", minutes, err)
	}
}

func TestPathUsesXDGConfigHome(t *testing.T) {
	dir := t.TempDir()
	t.Setenv("XDG_CONFIG_HOME", dir)
	got, err := Path()
	want := filepath.Join(dir, "shutdown-timer", "settings.json")
	if err != nil || got != want {
		t.Fatalf("Path = %q, %v; want %q", got, err, want)
	}
}
