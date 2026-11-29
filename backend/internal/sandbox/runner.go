package sandbox

import (
	"bytes"
	"context"
	"crypto/rand"
	"encoding/base64"
	"errors"
	"fmt"
	"os/exec"
	"strconv"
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
	Stdout        string
	Stderr        string
	ExitCode      int
	TimedOut      bool
	OOMKilled     bool
	OutputCapped  bool
	Duration      time.Duration
	containerName string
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
	defaults := DefaultConfig()
	if cfg.MemoryLimit == "" {
		cfg.MemoryLimit = defaults.MemoryLimit
	}
	if cfg.MemorySwapLimit == "" {
		cfg.MemorySwapLimit = defaults.MemorySwapLimit
	}
	if cfg.PidsLimit == "" {
		cfg.PidsLimit = defaults.PidsLimit
	}
	if cfg.CPUTimeout <= 0 {
		cfg.CPUTimeout = defaults.CPUTimeout
	}
	if cfg.WallTimeout <= 0 {
		cfg.WallTimeout = defaults.WallTimeout
	}
	if cfg.MaxOutputBytes <= 0 {
		cfg.MaxOutputBytes = defaults.MaxOutputBytes
	}
	if cfg.ImageName == "" {
		cfg.ImageName = defaults.ImageName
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
	for _, arg := range args {
		flag, _, _ := strings.Cut(arg, "=")
		switch flag {
		case "-v", "--volume", "--volumes-from", "--mount", "-e", "--env":
			return SecurityViolationError{Flag: flag}
		}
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

// Input arrives over stdin as two base64 lines. All files exist only on tmpfs.
const submissionScript = `
set -eu
cd /work
IFS= read -r source
IFS= read -r input
printf '%s' "$source" | base64 -d > main.cpp
printf '%s' "$input" | base64 -d > stdin
unset source input
if ! (ulimit -t "$1"; exec g++ -std=c++17 -O2 main.cpp -o main); then
	exit 100
fi
ulimit -t "$1"
exec ./main < stdin
`

func (r *Runner) BuildDockerArgs(containerName string) ([]string, error) {
	cpuSeconds := (r.cfg.CPUTimeout-1)/time.Second + 1
	args := []string{
		"create", "-i",
		"--name", containerName,
		"--network", "none",
		"--user", SandboxUID,
		"--memory", r.cfg.MemoryLimit,
		"--memory-swap", r.cfg.MemorySwapLimit,
		"--pids-limit", r.cfg.PidsLimit,
		"--cap-drop", "ALL",
		"--security-opt", "no-new-privileges",
		"--read-only",
		"--log-driver", "none",
		"--tmpfs", "/tmp:rw,noexec,nosuid,size=64m",
		"--tmpfs", "/work:rw,exec,nosuid,nodev,size=32m,uid=1000,gid=1000,mode=0700",
		r.cfg.ImageName,
		"sh", "-c", submissionScript, "sandbox", strconv.FormatInt(int64(cpuSeconds), 10),
	}
	if err := ValidateSecurityFlags(args); err != nil {
		return nil, err
	}
	return args, nil
}

func (r *Runner) Run(ctx context.Context, code, input string) (result *RunResult, err error) {
	name := "leetkob-" + strings.ToLower(rand.Text())
	args, err := r.BuildDockerArgs(name)
	if err != nil {
		return nil, err
	}
	cleanup := func() error {
		cleanupCtx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		output, err := exec.CommandContext(cleanupCtx, "docker", "rm", "-f", name).CombinedOutput()
		if err != nil {
			return fmt.Errorf("remove sandbox: %w: %s", err, output)
		}
		return nil
	}
	createCtx, cancel := context.WithTimeout(ctx, r.cfg.WallTimeout)
	output, createErr := exec.CommandContext(createCtx, "docker", args...).CombinedOutput()
	cancel()
	if createErr != nil {
		// A canceled create request can still have reached the daemon.
		_ = cleanup()
		return nil, fmt.Errorf("create sandbox: %w: %s", createErr, output)
	}
	defer func() { err = errors.Join(err, cleanup()) }()

	data := base64.StdEncoding.EncodeToString([]byte(code)) + "\n" +
		base64.StdEncoding.EncodeToString([]byte(input)) + "\n"
	result, err = r.execute(ctx, strings.NewReader(data), "docker", "start", "-ai", name)
	if result != nil {
		result.containerName = name
	}
	if err != nil || result.TimedOut || result.OutputCapped {
		return result, err
	}
	inspectCtx, stopInspect := context.WithTimeout(ctx, r.cfg.WallTimeout)
	defer stopInspect()
	state, err := exec.CommandContext(inspectCtx, "docker", "inspect", "--format", "{{.State.ExitCode}} {{.State.OOMKilled}} {{.State.Error}}", name).Output()
	if err != nil {
		return nil, fmt.Errorf("inspect sandbox: %w", err)
	}
	fields := strings.SplitN(strings.TrimSpace(string(state)), " ", 3)
	if len(fields) < 2 || (len(fields) == 3 && fields[2] != "") {
		return nil, fmt.Errorf("unexpected sandbox state: %s", state)
	}
	result.ExitCode, err = strconv.Atoi(fields[0])
	if err != nil {
		return nil, fmt.Errorf("read sandbox exit status: %w", err)
	}
	result.OOMKilled = fields[1] == "true"
	if result.ExitCode == 137 && !result.OOMKilled {
		// Dockerd can publish the exit before it processes the cgroup OOM event.
		// Match the event by container name to distinguish it from a CPU-limit kill.
		result.OOMKilled = oomEvent(ctx, name)
	}
	return result, nil
}

func oomEvent(ctx context.Context, name string) bool {
	const grace = 750 * time.Millisecond
	until := time.Now().Add(grace).UTC().Format(time.RFC3339Nano)
	eventCtx, cancel := context.WithTimeout(ctx, grace+time.Second)
	defer cancel()
	out, _ := exec.CommandContext(eventCtx, "docker", "events",
		"--since", "1m", "--until", until,
		"--filter", "type=container", "--filter", "event=oom", "--filter", "container="+name,
		"--format", "{{.Action}}",
	).Output()
	for _, event := range strings.Fields(string(out)) {
		if event == "oom" {
			return true
		}
	}
	return false
}

type limitedOutput struct {
	buffer bytes.Buffer
	limit  int
	capped bool
	stop   context.CancelFunc
}

func (w *limitedOutput) Write(data []byte) (int, error) {
	remaining := w.limit - w.buffer.Len()
	if len(data) > remaining {
		w.capped = true
		w.stop()
		_, _ = w.buffer.Write(data[:remaining])
		return len(data), nil
	}
	return w.buffer.Write(data)
}

func (r *Runner) ExecuteCommand(ctx context.Context, name string, args ...string) (*RunResult, error) {
	return r.execute(ctx, nil, name, args...)
}

func (r *Runner) execute(ctx context.Context, stdin *strings.Reader, name string, args ...string) (*RunResult, error) {
	start := time.Now()
	wallCtx, cancel := context.WithTimeout(ctx, r.cfg.WallTimeout)
	defer cancel()
	cmd := exec.CommandContext(wallCtx, name, args...)
	cmd.WaitDelay = time.Second
	if stdin != nil {
		cmd.Stdin = stdin
	}
	stdout := &limitedOutput{limit: r.cfg.MaxOutputBytes, stop: cancel}
	stderr := &limitedOutput{limit: r.cfg.MaxOutputBytes, stop: cancel}
	cmd.Stdout, cmd.Stderr = stdout, stderr
	runErr := cmd.Run()
	result := &RunResult{
		Stdout: stdout.buffer.String(), Stderr: stderr.buffer.String(), Duration: time.Since(start),
		OutputCapped: stdout.capped || stderr.capped,
	}
	switch {
	case ctx.Err() != nil:
		return nil, ctx.Err()
	case result.OutputCapped:
		return result, nil
	case wallCtx.Err() == context.DeadlineExceeded:
		result.TimedOut = true
		result.ExitCode = 124
	case runErr != nil:
		var exitErr *exec.ExitError
		if !errors.As(runErr, &exitErr) {
			return nil, runErr
		}
		result.ExitCode = exitErr.ExitCode()
	}
	return result, nil
}
