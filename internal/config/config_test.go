package config_test

import (
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/Xeei/PersonalSpace/internal/config"
)

func writeConfig(t *testing.T, contents string) string {
	t.Helper()
	path := filepath.Join(t.TempDir(), "config.toml")
	if err := os.WriteFile(path, []byte(contents), 0o600); err != nil {
		t.Fatal(err)
	}
	return path
}

func TestMissingFileFallsBackToDefaults(t *testing.T) {
	cfg, err := config.Load(filepath.Join(t.TempDir(), "absent.toml"))
	if err != nil {
		t.Fatalf("Load() error = %v, want defaults", err)
	}
	if cfg.Port != 8765 {
		t.Errorf("Port = %d, want 8765", cfg.Port)
	}
}

func TestPortComesFromFile(t *testing.T) {
	cfg, err := config.Load(writeConfig(t, "port = 9000\n"))
	if err != nil {
		t.Fatal(err)
	}
	if cfg.Port != 9000 {
		t.Errorf("Port = %d, want 9000", cfg.Port)
	}
}

func TestFileWithoutPortKeepsDefaultPort(t *testing.T) {
	cfg, err := config.Load(writeConfig(t, "# nothing set yet\n"))
	if err != nil {
		t.Fatal(err)
	}
	if cfg.Port != 8765 {
		t.Errorf("Port = %d, want 8765", cfg.Port)
	}
}

func TestInvalidFileIsAnErrorNamingTheFile(t *testing.T) {
	cases := map[string]string{
		"not TOML":          "port = = 9000\n",
		"port not number":   "port = \"high\"\n",
		"port too high":     "port = 70000\n",
		"port not positive": "port = 0\n",
	}
	for name, contents := range cases {
		t.Run(name, func(t *testing.T) {
			path := writeConfig(t, contents)
			_, err := config.Load(path)
			if err == nil {
				t.Fatal("Load() error = nil, want an error")
			}
			if !strings.Contains(err.Error(), path) {
				t.Errorf("error %q does not name the file %q", err, path)
			}
		})
	}
}

func TestDefaultPathIsInHomeConfigFolder(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)

	path, err := config.DefaultPath()
	if err != nil {
		t.Fatal(err)
	}
	want := filepath.Join(home, ".config", "personalspace", "config.toml")
	if path != want {
		t.Errorf("DefaultPath() = %q, want %q", path, want)
	}
}

func TestCalendarIDsComeFromFile(t *testing.T) {
	cfg, err := config.Load(writeConfig(t, "[calendar]\nids = [\"primary\", \"team@group.calendar.google.com\"]\n"))
	if err != nil {
		t.Fatal(err)
	}
	want := []string{"primary", "team@group.calendar.google.com"}
	if !slices.Equal(cfg.Calendar.IDs, want) {
		t.Errorf("Calendar.IDs = %v, want %v", cfg.Calendar.IDs, want)
	}
}

func TestCalendarDefaultsToPrimaryCalendar(t *testing.T) {
	for name, path := range map[string]string{
		"missing file":      filepath.Join(t.TempDir(), "absent.toml"),
		"no calendar table": writeConfig(t, "port = 9000\n"),
	} {
		t.Run(name, func(t *testing.T) {
			cfg, err := config.Load(path)
			if err != nil {
				t.Fatal(err)
			}
			if !slices.Equal(cfg.Calendar.IDs, []string{"primary"}) {
				t.Errorf("Calendar.IDs = %v, want [primary]", cfg.Calendar.IDs)
			}
		})
	}
}

func TestEmptyCalendarIDsIsAnErrorNamingTheFile(t *testing.T) {
	path := writeConfig(t, "[calendar]\nids = []\n")
	_, err := config.Load(path)
	if err == nil || !strings.Contains(err.Error(), path) {
		t.Errorf("Load() error = %v, want one naming %s", err, path)
	}
}

func TestGitHubOwnersComeFromFile(t *testing.T) {
	cfg, err := config.Load(writeConfig(t, "[github]\nowners = [\"xeei\", \"team\"]\n"))
	if err != nil {
		t.Fatal(err)
	}
	if !slices.Equal(cfg.GitHub.Owners, []string{"xeei", "team"}) {
		t.Errorf("GitHub.Owners = %q, want [xeei team]", cfg.GitHub.Owners)
	}
}

func TestBlankGitHubOwnerIsAnErrorNamingTheFile(t *testing.T) {
	path := writeConfig(t, "[github]\nowners = [\"xeei\", \" \"]\n")
	_, err := config.Load(path)
	if err == nil || !strings.Contains(err.Error(), path) {
		t.Errorf("Load() error = %v, want one naming %s", err, path)
	}
}

func TestHomeworkIsCopiedToGoogleCalendarUnlessTurnedOff(t *testing.T) {
	for contents, want := range map[string]bool{
		"port = 9000\n":                         true,
		"[homework]\n":                          true,
		"[homework]\ngoogle_calendar = false\n": false,
	} {
		cfg, err := config.Load(writeConfig(t, contents))
		if err != nil {
			t.Fatal(err)
		}
		if cfg.Homework.GoogleCalendar != want {
			t.Errorf("%q: GoogleCalendar = %v, want %v", contents, cfg.Homework.GoogleCalendar, want)
		}
	}
}
