package main

import (
	"bytes"
	"encoding/json"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

// buildDriver builds the standalone driver binary for the smoke tests.
func buildDriver(t *testing.T) string {
	t.Helper()
	bin := filepath.Join(t.TempDir(), "pgxlint")
	cmd := exec.Command("go", "build", "-o", bin, ".")
	if out, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("build driver: %v\n%s", err, out)
	}
	return bin
}

func runDriver(t *testing.T, bin string, args ...string) (stdout, stderr string, exitCode int) {
	t.Helper()
	cmd := exec.Command(bin, args...)
	cmd.Dir = filepath.Join("..", "..")
	var out, errb bytes.Buffer
	cmd.Stdout, cmd.Stderr = &out, &errb
	err := cmd.Run()
	if exitErr, ok := err.(*exec.ExitError); ok {
		exitCode = exitErr.ExitCode()
	} else if err != nil {
		t.Fatalf("run driver: %v", err)
	}
	return out.String(), errb.String(), exitCode
}

// TestDriverStandardFlags covers the "Standalone driver CLI" scenarios:
// the standard go/analysis driver flags work alongside pgxlint flags.
func TestDriverStandardFlags(t *testing.T) {
	if testing.Short() {
		t.Skip("builds the driver binary")
	}
	bin := buildDriver(t)

	stdout, stderr, code := runDriver(t, bin, "-json", "./internal/registry")
	if code != 0 || strings.Contains(stderr, "flag provided but not defined") {
		t.Fatalf("-json: exit %d, stderr:\n%s", code, stderr)
	}
	var got map[string]json.RawMessage
	if err := json.Unmarshal([]byte(stdout), &got); err != nil {
		t.Fatalf("-json output is not a JSON object: %v\n%s", err, stdout)
	}

	_, stderr, code = runDriver(t, bin, "-skip-tests=false", "-c=2", "./internal/registry")
	if code != 0 || strings.Contains(stderr, "flag provided but not defined") {
		t.Fatalf("mixed flags: exit %d, stderr:\n%s", code, stderr)
	}

	stdout, stderr, code = runDriver(t, bin, "-flags")
	if code != 0 || !strings.HasPrefix(strings.TrimSpace(stdout), "[") {
		t.Fatalf("-flags: exit %d, stdout:\n%s\nstderr:\n%s", code, stdout, stderr)
	}
}

// TestDriverUnknownFlag keeps the exit-2 contract for genuinely unknown
// flags (handled by the go/analysis driver).
func TestDriverUnknownFlag(t *testing.T) {
	if testing.Short() {
		t.Skip("builds the driver binary")
	}
	bin := buildDriver(t)
	_, stderr, code := runDriver(t, bin, "-definitely-not-a-flag", "./internal/registry")
	if code != 2 || !strings.Contains(stderr, "flag provided but not defined") {
		t.Fatalf("unknown flag: exit %d, stderr:\n%s", code, stderr)
	}
}
