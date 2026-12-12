package config

import (
	"os"
	"path/filepath"
	"testing"
)

// writeConfigFile creates a cairn.json with the given JSON body and returns its path.
func writeConfigFile(t *testing.T, body string) string {
	t.Helper()
	path := filepath.Join(t.TempDir(), "cairn.json")
	if err := os.WriteFile(path, []byte(body), 0600); err != nil {
		t.Fatalf("write config: %v", err)
	}
	return path
}

// loadConfig loads a cairn.json with the given body and returns the manager.
func loadConfig(t *testing.T, body string) *Manager {
	t.Helper()
	m := NewManager()
	if err := m.Load(writeConfigFile(t, body), ""); err != nil {
		t.Fatalf("load: %v", err)
	}
	return m
}

func TestAutoArchiveDefaults(t *testing.T) {
	m := loadConfig(t, `{}`)
	cfg := m.Get()
	if cfg.AutoArchiveDays != 0 {
		t.Errorf("AutoArchiveDays = %d, want 0 (off)", cfg.AutoArchiveDays)
	}
	if cfg.ArchiveDeleteDays != DefaultArchiveDeleteDays {
		t.Errorf("ArchiveDeleteDays = %d, want %d", cfg.ArchiveDeleteDays, DefaultArchiveDeleteDays)
	}
	if w := m.Warnings(); len(w) != 0 {
		t.Errorf("unexpected warnings: %v", w)
	}
}

func TestAutoArchiveFromFile(t *testing.T) {
	m := loadConfig(t, `{"auto_archive_days": 180, "archive_delete_days": 0}`)
	cfg := m.Get()
	if cfg.AutoArchiveDays != 180 {
		t.Errorf("AutoArchiveDays = %d, want 180", cfg.AutoArchiveDays)
	}
	if cfg.ArchiveDeleteDays != 0 {
		t.Errorf("ArchiveDeleteDays = %d, want 0 (never delete)", cfg.ArchiveDeleteDays)
	}
}

func TestAutoArchiveFromEnv(t *testing.T) {
	// Env vars take precedence over the config file value.
	t.Setenv("CAIRN_AUTO_ARCHIVE_DAYS", "90")
	t.Setenv("CAIRN_ARCHIVE_DELETE_DAYS", "30")
	m := loadConfig(t, `{"auto_archive_days": 180, "archive_delete_days": 365}`)
	cfg := m.Get()
	if cfg.AutoArchiveDays != 90 || cfg.ArchiveDeleteDays != 30 {
		t.Errorf("got auto_archive_days %d, archive_delete_days %d; want 90, 30",
			cfg.AutoArchiveDays, cfg.ArchiveDeleteDays)
	}
}

func TestAutoArchiveInvalidValuesFallBack(t *testing.T) {
	tests := []struct {
		name       string
		body       string
		env        map[string]string
		wantDays   int
		wantDelete int
	}{
		{"negative archive days", `{"auto_archive_days": -5}`, nil, 0, DefaultArchiveDeleteDays},
		{"fractional archive days", `{"auto_archive_days": 1.5}`, nil, 0, DefaultArchiveDeleteDays},
		{"negative delete days", `{"auto_archive_days": 180, "archive_delete_days": -1}`, nil, 180, DefaultArchiveDeleteDays},
		{"text in env", `{}`, map[string]string{"CAIRN_AUTO_ARCHIVE_DAYS": "six months"}, 0, DefaultArchiveDeleteDays},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			for k, v := range tt.env {
				t.Setenv(k, v)
			}
			m := loadConfig(t, tt.body)
			cfg := m.Get()
			if cfg.AutoArchiveDays != tt.wantDays || cfg.ArchiveDeleteDays != tt.wantDelete {
				t.Errorf("got %d, %d; want %d, %d", cfg.AutoArchiveDays, cfg.ArchiveDeleteDays, tt.wantDays, tt.wantDelete)
			}
			if len(m.Warnings()) != 1 {
				t.Errorf("warnings = %v, want exactly one", m.Warnings())
			}
		})
	}
}

func TestLegacyDisableAutoArchiveIgnored(t *testing.T) {
	// Old configs that still carry the retired key keep loading.
	m := loadConfig(t, `{"disable_auto_archive": true}`)
	if m.Get().AutoArchiveDays != 0 {
		t.Errorf("AutoArchiveDays = %d, want 0", m.Get().AutoArchiveDays)
	}
}

func TestDesktopHotkeyDefault(t *testing.T) {
	path := writeConfigFile(t, `{}`)
	m := NewManager()
	if err := m.Load(path, ""); err != nil {
		t.Fatalf("load: %v", err)
	}
	if got := m.Get().DesktopHotkey; got != "" {
		t.Errorf("DesktopHotkey = %q, want empty default", got)
	}
}

func TestDesktopHotkeyFromFile(t *testing.T) {
	path := writeConfigFile(t, `{"desktop_hotkey": "Ctrl+Alt+B"}`)
	m := NewManager()
	if err := m.Load(path, ""); err != nil {
		t.Fatalf("load: %v", err)
	}
	if got := m.Get().DesktopHotkey; got != "Ctrl+Alt+B" {
		t.Errorf("DesktopHotkey = %q, want Ctrl+Alt+B", got)
	}
}

func TestDesktopHotkeyFromEnv(t *testing.T) {
	// Env vars take precedence over the config file value.
	path := writeConfigFile(t, `{"desktop_hotkey": "Ctrl+Alt+B"}`)
	t.Setenv("CAIRN_DESKTOP_HOTKEY", "off")
	m := NewManager()
	if err := m.Load(path, ""); err != nil {
		t.Fatalf("load: %v", err)
	}
	if got := m.Get().DesktopHotkey; got != "off" {
		t.Errorf("DesktopHotkey = %q, want CAIRN_DESKTOP_HOTKEY=off to override config file", got)
	}
}

func TestSetUpdatesResolvedConfig(t *testing.T) {
	tmp := t.TempDir()
	t.Setenv("XDG_CONFIG_HOME", tmp)
	t.Setenv("HOME", tmp)
	t.Setenv("CAIRN_DROPBOX_APP_KEY", "")
	t.Setenv("CAIRN_DB_PATH", "")

	m := NewManager()
	if err := m.Load("", ""); err != nil {
		t.Fatalf("Load: %v", err)
	}
	cfg := m.Get()
	if cfg.DropboxAppKey != "" {
		t.Fatalf("expected empty app key, got %q", cfg.DropboxAppKey)
	}

	m.Set("dropbox_app_key", "new-key")
	m.Set("db_path", "/tmp/custom.db")

	if got := m.Get().DropboxAppKey; got != "new-key" {
		t.Errorf("DropboxAppKey = %q, want %q", got, "new-key")
	}
	if got := m.Get().DBPath; got != "/tmp/custom.db" {
		t.Errorf("DBPath = %q, want %q", got, "/tmp/custom.db")
	}
	// Previously returned pointers observe the update too.
	if cfg.DropboxAppKey != "new-key" {
		t.Errorf("earlier Get() pointer DropboxAppKey = %q, want %q", cfg.DropboxAppKey, "new-key")
	}
}
