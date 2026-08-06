package main

import (
	"bytes"
	"context"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"

	"github.com/frtasoniero/learnerd/internal/service"
	"github.com/frtasoniero/learnerd/internal/storage"
)

func TestParseSeedFlagsRecognizesForceAssignment(t *testing.T) {
	dir := t.TempDir()
	var stderr bytes.Buffer
	dataDir, _, _, _, result, force := parseSeedFlags([]string{"--data-dir", dir, "--force=true"}, &stderr)
	if result != 0 || !force || dataDir != dir {
		t.Fatalf("parseSeedFlags() = (%q, result %d, force %t), want (%q, 0, true); stderr = %q", dataDir, result, force, dir, stderr.String())
	}
}

func TestRunVersionAndHelp(t *testing.T) {
	tests := []struct {
		name       string
		args       []string
		wantCode   int
		wantStdout string
		wantStderr string
	}{
		{
			name:       "root version",
			args:       []string{"--version"},
			wantStdout: Version + "\n",
		},
		{
			name:       "seed version",
			args:       []string{"seed", "--version"},
			wantStdout: Version + "\n",
		},
		{
			name:       "root help",
			args:       []string{"--help"},
			wantStderr: "Usage: learnerd [--data-dir DIR] [--debug] [--version]",
		},
		{
			name:       "seed help",
			args:       []string{"seed", "--help"},
			wantStderr: "Usage: learnerd seed [--data-dir DIR] [--debug] [--force] [--version]",
		},
		{
			name:       "unknown flag",
			args:       []string{"--unknown"},
			wantCode:   2,
			wantStderr: "flag provided but not defined: -unknown",
		},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			var stdout bytes.Buffer
			var stderr bytes.Buffer

			code := run(test.args, &stdout, &stderr)
			if code != test.wantCode {
				t.Fatalf("run(%q) returned %d, want %d; stderr = %q", test.args, code, test.wantCode, stderr.String())
			}
			if stdout.String() != test.wantStdout {
				t.Errorf("stdout = %q, want %q", stdout.String(), test.wantStdout)
			}
			if test.wantStderr != "" && !bytes.Contains(stderr.Bytes(), []byte(test.wantStderr)) {
				t.Errorf("stderr = %q, want it to contain %q", stderr.String(), test.wantStderr)
			}
		})
	}
}

func TestParseCommonFlagsUsesEnvironmentAndExplicitFlagPrecedence(t *testing.T) {
	t.Setenv("LEARNERD_DATA_DIR", "/tmp/from-environment")
	t.Setenv("LEARNERD_DEBUG", "yes")
	var stderr bytes.Buffer
	dataDir, debug, version, help, result := parseCommonFlags("learnerd", []string{"--data-dir", "/tmp/from-flag"}, &stderr, false)
	if result != 0 || help || version || !debug || dataDir != "/tmp/from-flag" {
		t.Fatalf("parseCommonFlags() = (%q, %t, %t, %t, %d), want flag directory with environment debug", dataDir, debug, version, help, result)
	}
}

func TestDefaultDataDirUsesConfiguredDirectories(t *testing.T) {
	t.Setenv("LEARNERD_DATA_DIR", "/tmp/configured-data")
	dataDir, err := defaultDataDir()
	if err != nil {
		t.Fatalf("defaultDataDir() configured error = %v", err)
	}
	if dataDir != "/tmp/configured-data" {
		t.Fatalf("defaultDataDir() configured = %q, want configured path", dataDir)
	}

	t.Setenv("LEARNERD_DATA_DIR", "")
	if runtime.GOOS != "darwin" && runtime.GOOS != "windows" {
		t.Setenv("XDG_DATA_HOME", "/tmp/xdg-data")
		dataDir, err = defaultDataDir()
		if err != nil {
			t.Fatalf("defaultDataDir() XDG error = %v", err)
		}
		if dataDir != filepath.Join("/tmp/xdg-data", "learnerd") {
			t.Fatalf("defaultDataDir() XDG = %q, want XDG learnerd path", dataDir)
		}
	}
}

func TestLoggerForWritesDebugOnlyWhenEnabled(t *testing.T) {
	var disabled bytes.Buffer
	loggerFor(false, &disabled).Debug("hidden")
	if disabled.Len() != 0 {
		t.Fatalf("loggerFor(false) output = %q, want no debug output", disabled.String())
	}
	var enabled bytes.Buffer
	loggerFor(true, &enabled).Debug("visible", "key", "value")
	if output := enabled.String(); !strings.Contains(output, "msg=visible") || !strings.Contains(output, "key=value") {
		t.Fatalf("loggerFor(true) output = %q, want debug fields", output)
	}
}

func TestRunTUIRejectsFileDataDirectory(t *testing.T) {
	path := filepath.Join(t.TempDir(), "not-a-directory")
	if err := os.WriteFile(path, []byte("data"), 0o600); err != nil {
		t.Fatalf("WriteFile() error = %v", err)
	}
	var stdout bytes.Buffer
	var stderr bytes.Buffer
	if code := run([]string{"--data-dir", path}, &stdout, &stderr); code != 1 {
		t.Fatalf("run() code = %d, want 1; stderr = %q", code, stderr.String())
	}
	if !strings.Contains(stderr.String(), "not a directory") {
		t.Fatalf("run() stderr = %q, want storage initialization error", stderr.String())
	}
}

func TestRunSeedAddsSampleDataAndRequiresForceForExistingStore(t *testing.T) {
	dir := t.TempDir()
	var stdout bytes.Buffer
	var stderr bytes.Buffer
	if code := run([]string{"seed", "--data-dir", dir}, &stdout, &stderr); code != 0 {
		t.Fatalf("first seed code = %d, want 0; stderr = %q", code, stderr.String())
	}
	if !strings.Contains(stdout.String(), "Sample data added to "+dir) {
		t.Fatalf("first seed output = %q", stdout.String())
	}
	stdout.Reset()
	stderr.Reset()
	if code := run([]string{"seed", "--data-dir", dir}, &stdout, &stderr); code != 1 {
		t.Fatalf("second seed code = %d, want 1; stderr = %q", code, stderr.String())
	}
	if !strings.Contains(stderr.String(), "data already exists") {
		t.Fatalf("second seed stderr = %q", stderr.String())
	}
	forceDir := t.TempDir()
	store, err := storage.NewStore(forceDir)
	if err != nil {
		t.Fatalf("NewStore() force fixture error = %v", err)
	}
	application, err := service.New(store)
	if err != nil {
		t.Fatalf("service.New() force fixture error = %v", err)
	}
	if _, err := application.CreateSubject(context.Background(), "Custom", "Existing data"); err != nil {
		t.Fatalf("CreateSubject() force fixture error = %v", err)
	}
	stdout.Reset()
	stderr.Reset()
	if code := run([]string{"seed", "--data-dir", forceDir, "--force"}, &stdout, &stderr); code != 0 {
		t.Fatalf("force seed code = %d, want 0; stderr = %q", code, stderr.String())
	}
}
