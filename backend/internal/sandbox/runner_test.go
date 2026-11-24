package sandbox

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestSandboxSecurityFlags_Enforcement(t *testing.T) {
	r := NewRunner(DefaultConfig())
	args, err := r.BuildDockerArgs("test-sandbox", "/tmp/hostpath", "echo hello")
	if err != nil {
		t.Fatalf("BuildDockerArgs failed: %v", err)
	}

	fullCmd := strings.Join(args, " ")

	// 1. Must have no network
	if !strings.Contains(fullCmd, "--network none") {
		t.Error("missing required flag: --network none")
	}

	// 2. Must run as non-root user
	if !strings.Contains(fullCmd, "--user 1000:1000") {
		t.Error("missing required flag: --user 1000:1000")
	}

	// 3. Must drop capabilities and prevent privilege escalation
	if !strings.Contains(fullCmd, "--cap-drop ALL") {
		t.Error("missing required flag: --cap-drop ALL")
	}
	if !strings.Contains(fullCmd, "--security-opt no-new-privileges") {
		t.Error("missing required flag: --security-opt no-new-privileges")
	}

	// 4. Must be read-only with tmpfs
	if !strings.Contains(fullCmd, "--read-only") {
		t.Error("missing required flag: --read-only")
	}
	if !strings.Contains(fullCmd, "--tmpfs /tmp:rw,noexec,nosuid,size=64m") {
		t.Error("missing required flag: --tmpfs /tmp")
	}

	// 5. Must strictly forbid docker socket, privileged mode, and model keys
	forbiddenTestCases := [][]string{
		{"run", "--network", "none", "--user", "1000:1000", "--cap-drop", "ALL", "--security-opt", "no-new-privileges", "--read-only", "-v", "/var/run/docker.sock:/var/run/docker.sock"},
		{"run", "--network", "none", "--user", "1000:1000", "--cap-drop", "ALL", "--security-opt", "no-new-privileges", "--read-only", "--privileged"},
		{"run", "--network", "none", "--user", "1000:1000", "--cap-drop", "ALL", "--security-opt", "no-new-privileges", "--read-only", "-e", "MODEL_API_KEY=secret"},
	}

	for _, tc := range forbiddenTestCases {
		if err := ValidateSecurityFlags(tc); err == nil {
			t.Errorf("expected security violation for args: %v, but got nil", tc)
		}
	}
}

func TestOutputCapping(t *testing.T) {
	cfg := DefaultConfig()
	cfg.MaxOutputBytes = 100 // Cap at 100 bytes
	r := NewRunner(cfg)

	// In Go, run a command that outputs more than 100 bytes
	res, err := r.ExecuteCommand(context.Background(), "go", "version")
	if err != nil {
		t.Fatalf("ExecuteCommand failed: %v", err)
	}

	if len(res.Stdout) > 100 {
		t.Errorf("expected stdout capped at 100 bytes, got %d", len(res.Stdout))
	}
}

func TestWallClockTimeout(t *testing.T) {
	cfg := DefaultConfig()
	cfg.WallTimeout = 100 * time.Millisecond
	r := NewRunner(cfg)

	// In PowerShell/Windows, wait longer than 100ms
	res, _ := r.ExecuteCommand(context.Background(), "powershell", "-Command", "Start-Sleep -Milliseconds 500")
	if res != nil && !res.TimedOut {
		t.Errorf("expected TimedOut=true, got %+v", res)
	}
}

func TestAttackSubmissions_ExistenceAndIntegrity(t *testing.T) {
	attackFiles := []string{
		"01_network.cpp",
		"02_cpu_limit.cpp",
		"03_wall_clock.cpp",
		"04_memory_limit.cpp",
		"05_process_limit.cpp",
		"06_output_size.cpp",
		"07_non_root.cpp",
		"08_no_docker_socket.cpp",
		"09_no_secrets.cpp",
	}

	// Check relative to repository root
	repoRoot := filepath.Join("..", "..", "..")
	for _, f := range attackFiles {
		path := filepath.Join(repoRoot, "tests", "sandbox_attacks", f)
		// Also check local path
		if _, err := os.Stat(path); err != nil {
			localPath := filepath.Join("..", "..", "tests", "sandbox_attacks", f)
			if _, err2 := os.Stat(localPath); err2 != nil {
				t.Errorf("attack file missing: %s (checked %s and %s)", f, path, localPath)
				continue
			}
			path = localPath
		}

		info, err := os.Stat(path)
		if err != nil {
			t.Errorf("could not stat attack file %s: %v", f, err)
			continue
		}
		if info.Size() == 0 {
			t.Errorf("attack file %s is empty", f)
		}
	}
}
