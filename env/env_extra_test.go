package env_test

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"go.leapkit.dev/core/env"
)

func unsetEnv(t *testing.T, keys ...string) {
	t.Helper()

	for _, key := range keys {
		t.Cleanup(func() { _ = os.Unsetenv(key) })
		_ = os.Unsetenv(key)
	}
}

func writeEnvFile(t *testing.T, content string) string {
	t.Helper()

	path := filepath.Join(t.TempDir(), ".env")
	if err := os.WriteFile(path, []byte(content), 0o600); err != nil {
		t.Fatal(err)
	}

	return path
}

func TestLoadDefaultFile(t *testing.T) {
	unsetEnv(t, "LEAPKIT_ENV_DEFAULT")

	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, ".env"), []byte("LEAPKIT_ENV_DEFAULT=from_default\n"), 0o600); err != nil {
		t.Fatal(err)
	}

	wd, err := os.Getwd()
	if err != nil {
		t.Fatal(err)
	}
	if err := os.Chdir(dir); err != nil {
		t.Fatal(err)
	}
	defer func() { _ = os.Chdir(wd) }()

	if err := env.Load(); err != nil {
		t.Fatalf("env.Load() failed: %v", err)
	}

	if got := os.Getenv("LEAPKIT_ENV_DEFAULT"); got != "from_default" {
		t.Errorf("LEAPKIT_ENV_DEFAULT = %q, want from_default", got)
	}
}

func TestLoadSkipsMalformedLinesAndTrimsValues(t *testing.T) {
	unsetEnv(t, "LEAPKIT_ENV_EXPORT", "LEAPKIT_ENV_SPACED")

	path := writeEnvFile(t, `
NO_EQUALS_LINE
=ignored
export LEAPKIT_ENV_EXPORT=exported
LEAPKIT_ENV_SPACED = value with spaces
`)

	if err := env.Load(path); err != nil {
		t.Fatalf("env.Load failed: %v", err)
	}

	if got := os.Getenv("LEAPKIT_ENV_EXPORT"); got != "exported" {
		t.Errorf("LEAPKIT_ENV_EXPORT = %q, want exported", got)
	}
	if got := os.Getenv("LEAPKIT_ENV_SPACED"); got != "value with spaces" {
		t.Errorf("LEAPKIT_ENV_SPACED = %q, want 'value with spaces'", got)
	}
}

func TestLoadUnclosedMultilineValue(t *testing.T) {
	unsetEnv(t, "LEAPKIT_ENV_UNCLOSED")

	path := writeEnvFile(t, "LEAPKIT_ENV_UNCLOSED=\"first\nsecond")
	if err := env.Load(path); err != nil {
		t.Fatalf("env.Load failed: %v", err)
	}

	if got := os.Getenv("LEAPKIT_ENV_UNCLOSED"); got != "first\nsecond\n" {
		t.Errorf("LEAPKIT_ENV_UNCLOSED = %q, want %q", got, "first\nsecond\n")
	}
}

func TestLoadReturnsErrors(t *testing.T) {
	t.Run("line longer than scanner buffer", func(t *testing.T) {
		path := writeEnvFile(t, "LEAPKIT_ENV_LONG="+strings.Repeat("a", 70*1024)+"\n")

		err := env.Load(path)
		if err == nil {
			t.Fatal("expected scanner error for long line")
		}
	})

	t.Run("invalid path", func(t *testing.T) {
		err := env.Load("invalid\x00path")
		if err == nil {
			t.Fatal("expected error for invalid path")
		}
	})

	t.Run("setenv failure", func(t *testing.T) {
		path := writeEnvFile(t, "BAD\x00KEY=value\n")

		err := env.Load(path)
		if err == nil {
			t.Fatal("expected error setting environment variable with invalid key")
		}
	})
}
