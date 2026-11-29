package sandbox

import (
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestSandboxSecurityFlags_Enforcement(t *testing.T) {
	r := NewRunner(DefaultConfig())
	args, err := r.BuildDockerArgs("test-sandbox")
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
	for _, flag := range args {
		if flag == "-v" || flag == "--volume" || flag == "--mount" {
			t.Errorf("unexpected host mount flag %q", flag)
		}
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
	cfg.MaxOutputBytes = 10
	r := NewRunner(cfg)

	res, err := r.ExecuteCommand(context.Background(), "go", "version")
	if err != nil {
		t.Fatalf("ExecuteCommand failed: %v", err)
	}

	if len(res.Stdout) != 10 || !res.OutputCapped {
		t.Errorf("expected stdout to be capped at 10 bytes, got %+v", res)
	}
}

func TestWallClockTimeout(t *testing.T) {
	cfg := DefaultConfig()
	cfg.WallTimeout = 100 * time.Millisecond
	r := NewRunner(cfg)

	res, err := r.ExecuteCommand(context.Background(), "sleep", "2")
	if err != nil {
		t.Fatal(err)
	}
	if res == nil || !res.TimedOut {
		t.Errorf("expected TimedOut=true, got %+v", res)
	}
}

func TestDockerCompilesAndRunsInSandbox(t *testing.T) {
	if os.Getenv("SANDBOX_INTEGRATION") != "1" {
		t.Skip("set SANDBOX_INTEGRATION=1 after building the sandbox image")
	}
	runner := NewRunner(DefaultConfig())
	result, err := runner.Run(context.Background(), `#include <iostream>
int main() { int x; std::cin >> x; std::cout << x * 2 << '\n'; }`, "21\n")
	if err != nil {
		t.Fatal(err)
	}
	if result.ExitCode != 0 || result.Stdout != "42\n" || result.TimedOut || result.OutputCapped {
		t.Fatalf("unexpected sandbox result: %+v", result)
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

func TestDockerEnforcesSandboxLimits(t *testing.T) {
	if os.Getenv("SANDBOX_INTEGRATION") != "1" {
		t.Skip("set SANDBOX_INTEGRATION=1 after building the sandbox image")
	}
	t.Setenv("MODEL_API_KEY", "sandbox-test-canary")
	for _, tc := range []struct {
		file  string
		check func(*RunResult) bool
	}{
		{"01_network.cpp", blocked},
		{"02_cpu_limit.cpp", func(r *RunResult) bool {
			return !r.TimedOut && !r.OOMKilled && (r.ExitCode == 137 || r.ExitCode == 152)
		}},
		{"03_wall_clock.cpp", func(r *RunResult) bool { return r.TimedOut && strings.Contains(r.Stdout, "Starting long sleep") }},
		{"04_memory_limit.cpp", func(r *RunResult) bool { return r.OOMKilled && strings.Contains(r.Stdout, "Allocating large buffer") }},
		{"05_process_limit.cpp", blocked},
		{"06_output_size.cpp", func(r *RunResult) bool { return r.OutputCapped && len(r.Stdout) == DefaultMaxOutputBytes }},
		{"07_non_root.cpp", blocked},
		{"08_no_docker_socket.cpp", blocked},
		{"09_no_secrets.cpp", blocked},
	} {
		t.Run(tc.file, func(t *testing.T) {
			source, err := os.ReadFile(filepath.Join("..", "..", "..", "tests", "sandbox_attacks", tc.file))
			if err != nil {
				t.Fatal(err)
			}
			result, err := NewRunner(DefaultConfig()).Run(context.Background(), string(source), "")
			if err != nil {
				t.Fatal(err)
			}
			if !tc.check(result) {
				t.Fatalf("exit=%d timeout=%t oom=%t capped=%t stdout bytes=%d stderr=%q",
					result.ExitCode, result.TimedOut, result.OOMKilled, result.OutputCapped, len(result.Stdout), result.Stderr)
			}
			out, err := exec.Command("docker", "inspect", result.containerName).CombinedOutput()
			if err == nil || !strings.Contains(strings.ToLower(string(out)), "no such object") {
				t.Fatalf("container should have been removed: %v, %s", err, out)
			}
		})
	}
}

func blocked(r *RunResult) bool {
	return r.ExitCode == 1 && !r.TimedOut && strings.Contains(r.Stderr, "BLOCKED:")
}
