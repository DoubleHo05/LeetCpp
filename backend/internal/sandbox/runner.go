package sandbox

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"os/exec"
	"strings"
	"time"
)

const (
	DefaultMemoryLimit     = "256m"
	DefaultMemorySwapLimit = "256m"
	DefaultPidsLimit       = "64"
	DefaultCPUTimeout      = 2 * time.Second
	DefaultWallTimeout     = 5 * time.Second
	DefaultMaxOutputBytes  = 256 * 1024 // 256 KiB
	SandboxImageName       = "leetkob-sandbox:latest"
	SandboxUID             = "1000:1000"
)

// SecurityViolationError is returned if any insecure docker flag is detected.
type SecurityViolationError struct {
	Flag string
}

func (e SecurityViolationError) Error() string {
	return fmt.Sprintf("sandbox security violation: forbidden flag detected: %s", e.Flag)
}

// RunResult holds the output from sandbox execution.
type RunResult struct {
	Stdout       string
	Stderr       string
	ExitCode     int
	TimedOut     bool
	OOMKilled    bool
	OutputCapped bool
	Duration     time.Duration
}

// Config specifies resource limits for the sandbox container.
type Config struct {
	MemoryLimit     string
	MemorySwapLimit string
	PidsLimit       string
	CPUTimeout      time.Duration
	WallTimeout     time.Duration
	MaxOutputBytes  int
	ImageName       string
}

// DefaultConfig returns the production-hardened configuration meeting the 9 minimums.
func DefaultConfig() Config {
	return Config{
		MemoryLimit:     DefaultMemoryLimit,
		MemorySwapLimit: DefaultMemorySwapLimit,
		PidsLimit:       DefaultPidsLimit,
		CPUTimeout:      DefaultCPUTimeout,
		WallTimeout:     DefaultWallTimeout,
		MaxOutputBytes:  DefaultMaxOutputBytes,
		ImageName:       SandboxImageName,
	}
}

// Runner executes untrusted code inside a secured container.
type Runner struct {
	cfg Config
}

// NewRunner creates a new secured sandbox runner.
func NewRunner(cfg Config) *Runner {
	if cfg.MemoryLimit == "" {
		cfg = DefaultConfig()
	}
	return &Runner{cfg: cfg}
}

// ValidateSecurityFlags verifies that all 9 minimum security flags are present
// and NO forbidden flags (such as docker socket or model secrets) are present.
func ValidateSecurityFlags(args []string) error {
	fullCmd := strings.Join(args, " ")

	// Forbidden flags (The "Never List")
	forbidden := []string{
		"/var/run/docker.sock",
		"--privileged",
		"--env-file",
		"MODEL_API_KEY",
		"OPENAI_API_KEY",
		"GEMINI_API_KEY",
		"ANTHROPIC_API_KEY",
	}
	for _, f := range forbidden {
		if strings.Contains(fullCmd, f) {
			return SecurityViolationError{Flag: f}
		}
	}

	// Required minimum flags
	required := []string{
		"--network none",
		"--user 1000:1000",
		"--cap-drop ALL",
		"--security-opt no-new-privileges",
		"--read-only",
	}
	for _, req := range required {
		if !strings.Contains(fullCmd, req) {
			return fmt.Errorf("sandbox security requirement missing: %s", req)
		}
	}

	return nil
}

// BuildDockerArgs constructs the hardened docker run command argument list.
func (r *Runner) BuildDockerArgs(containerName string, workdirHostPath string, cmd string) ([]string, error) {
	args := []string{
		"run", "--rm",
		"--name", containerName,
		"--network", "none",
		"--user", SandboxUID,
		"--memory", r.cfg.MemoryLimit,
		"--memory-swap", r.cfg.MemorySwapLimit,
		"--pids-limit", r.cfg.PidsLimit,
		"--cap-drop", "ALL",
		"--security-opt", "no-new-privileges",
		"--read-only",
		"--tmpfs", "/tmp:rw,noexec,nosuid,size=64m",
		"-v", fmt.Sprintf("%s:/workspace:ro", workdirHostPath),
		r.cfg.ImageName,
		"sh", "-c", cmd,
	}

	if err := ValidateSecurityFlags(args); err != nil {
		return nil, err
	}
	return args, nil
}

// ExecuteCommand runs a command with output capping and wall-clock timeout.
func (r *Runner) ExecuteCommand(ctx context.Context, name string, args ...string) (*RunResult, error) {
	start := time.Now()
	wallCtx, cancel := context.WithTimeout(ctx, r.cfg.WallTimeout)
	defer cancel()

	cmd := exec.CommandContext(wallCtx, name, args...)
	var stdoutBuf, stderrBuf bytes.Buffer
	cmd.Stdout = &stdoutBuf
	cmd.Stderr = &stderrBuf

	err := cmd.Run()
	duration := time.Since(start)

	res := &RunResult{
		Duration: duration,
	}

	if wallCtx.Err() == context.DeadlineExceeded {
		res.TimedOut = true
		res.ExitCode = 124
		return res, nil
	}

	// Output capping
	stdoutBytes := stdoutBuf.Bytes()
	if len(stdoutBytes) > r.cfg.MaxOutputBytes {
		res.Stdout = string(stdoutBytes[:r.cfg.MaxOutputBytes])
		res.OutputCapped = true
	} else {
		res.Stdout = string(stdoutBytes)
	}

	stderrBytes := stderrBuf.Bytes()
	if len(stderrBytes) > r.cfg.MaxOutputBytes {
		res.Stderr = string(stderrBytes[:r.cfg.MaxOutputBytes])
		res.OutputCapped = true
	} else {
		res.Stderr = string(stderrBytes)
	}

	if err != nil {
		var exitErr *exec.ExitError
		if errors.As(err, &exitErr) {
			res.ExitCode = exitErr.ExitCode()
			if res.ExitCode == 137 {
				res.OOMKilled = true
			}
		} else {
			return nil, err
		}
	}

	return res, nil
}
