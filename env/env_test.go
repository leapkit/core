package env_test

import (
	"os"
	"path/filepath"
	"testing"

	"go.leapkit.dev/core/env"
)

func TestLoad(t *testing.T) {
	t.Run("loads variables without overwriting existing environment variables", func(t *testing.T) {
		dir := t.TempDir()
		envFile := filepath.Join(dir, ".env")
		content := `
# Comment line
LEAPKIT_TEST_A=from_file
export LEAPKIT_TEST_B="quoted value"
LEAPKIT_TEST_C='single quoted'
LEAPKIT_TEST_EXISTING=from_file
LEAPKIT_TEST_MULTILINE="line1
line2"
`
		if err := os.WriteFile(envFile, []byte(content), 0o600); err != nil {
			t.Fatal(err)
		}

		// Ensure clean state after test
		for _, k := range []string{
			"LEAPKIT_TEST_A",
			"LEAPKIT_TEST_B",
			"LEAPKIT_TEST_C",
			"LEAPKIT_TEST_EXISTING",
			"LEAPKIT_TEST_MULTILINE",
		} {
			t.Cleanup(func() { _ = os.Unsetenv(k) })
			_ = os.Unsetenv(k)
		}

		t.Setenv("LEAPKIT_TEST_EXISTING", "already_set")

		if err := env.Load(envFile); err != nil {
			t.Fatalf("env.Load failed: %v", err)
		}

		if got := os.Getenv("LEAPKIT_TEST_A"); got != "from_file" {
			t.Errorf("LEAPKIT_TEST_A = %q, want from_file", got)
		}
		if got := os.Getenv("LEAPKIT_TEST_B"); got != "quoted value" {
			t.Errorf("LEAPKIT_TEST_B = %q, want 'quoted value'", got)
		}
		if got := os.Getenv("LEAPKIT_TEST_C"); got != "single quoted" {
			t.Errorf("LEAPKIT_TEST_C = %q, want 'single quoted'", got)
		}
		if got := os.Getenv("LEAPKIT_TEST_EXISTING"); got != "already_set" {
			t.Errorf("LEAPKIT_TEST_EXISTING = %q, want already_set (must not overwrite)", got)
		}
		if got := os.Getenv("LEAPKIT_TEST_MULTILINE"); got != "line1\nline2" {
			t.Errorf("LEAPKIT_TEST_MULTILINE = %q, want 'line1\\nline2'", got)
		}
	})

	t.Run("earlier files take precedence and missing files are ignored", func(t *testing.T) {
		dir := t.TempDir()
		first := filepath.Join(dir, ".env.local")
		second := filepath.Join(dir, ".env")
		missing := filepath.Join(dir, ".env.missing")

		if err := os.WriteFile(first, []byte("LEAPKIT_TEST_PRIO=local\n"), 0o600); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(second, []byte("LEAPKIT_TEST_PRIO=base\nLEAPKIT_TEST_BASE=ok\n"), 0o600); err != nil {
			t.Fatal(err)
		}

		t.Cleanup(func() {
			_ = os.Unsetenv("LEAPKIT_TEST_PRIO")
			_ = os.Unsetenv("LEAPKIT_TEST_BASE")
		})
		_ = os.Unsetenv("LEAPKIT_TEST_PRIO")
		_ = os.Unsetenv("LEAPKIT_TEST_BASE")

		if err := env.Load(missing, first, second); err != nil {
			t.Fatalf("env.Load failed: %v", err)
		}

		if got := os.Getenv("LEAPKIT_TEST_PRIO"); got != "local" {
			t.Errorf("LEAPKIT_TEST_PRIO = %q, want local", got)
		}
		if got := os.Getenv("LEAPKIT_TEST_BASE"); got != "ok" {
			t.Errorf("LEAPKIT_TEST_BASE = %q, want ok", got)
		}
	})
}
