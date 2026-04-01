package ros

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"time"
)

// Runner executes shell commands and returns trimmed stdout.
type Runner interface {
	Run(ctx context.Context, name string, args ...string) (string, error)
}

// ExecRunner is the default runner backed by os/exec.
// It auto-sources the first ROS2 setup file found under /opt/ros/*/setup.bash
// so callers do not need to know the installed distro name.
type ExecRunner struct{}

func (ExecRunner) Run(ctx context.Context, name string, args ...string) (string, error) {
	// Wrap in bash so the ROS2 environment is sourced first.
	// rosSetupPath discovers the distro at call time — version-agnostic.
	setup := rosSetupPath()
	var shellCmd string
	if setup != "" {
		shellCmd = fmt.Sprintf("source %s && %s", setup, BuildShellArgs(name, args))
	} else {
		shellCmd = BuildShellArgs(name, args)
	}
	cmd := exec.CommandContext(ctx, "bash", "-c", shellCmd)
	var stdout, stderr bytes.Buffer
	cmd.Stdout = &stdout
	cmd.Stderr = &stderr
	if err := cmd.Run(); err != nil {
		msg := strings.TrimSpace(stderr.String())
		if msg == "" {
			msg = err.Error()
		}
		return "", fmt.Errorf("%s %v failed: %w (%s)", name, args, err, msg)
	}
	return strings.TrimSpace(stdout.String()), nil
}

// rosSetupPath returns the first /opt/ros/*/setup.bash it can find,
// preferring the value of $ROS_DISTRO if already set.
func rosSetupPath() string {
	if distro := os.Getenv("ROS_DISTRO"); distro != "" {
		p := "/opt/ros/" + distro + "/setup.bash"
		if _, err := os.Stat(p); err == nil {
			return p
		}
	}
	// Fallback: glob /opt/ros/*/setup.bash and take the first hit
	matches, _ := filepath.Glob("/opt/ros/*/setup.bash")
	if len(matches) > 0 {
		return matches[0]
	}
	return ""
}

// BuildShellArgs builds a shell command string from name and args. Exported for testing.
func BuildShellArgs(name string, args []string) string {
	parts := make([]string, 0, len(args)+1)
	parts = append(parts, Shellescape(name))
	for _, a := range args {
		parts = append(parts, Shellescape(a))
	}
	return strings.Join(parts, " ")
}

// Shellescape wraps a single shell token in single quotes. Exported for testing.
func Shellescape(s string) string {
	return "'" + strings.ReplaceAll(s, "'", "'\\''") + "'"
}

// DockerRunner runs commands in a ROS2 docker container as a fallback for WSL setups.
type DockerRunner struct {
	Container string
}

func (d DockerRunner) Run(ctx context.Context, name string, args ...string) (string, error) {
	if d.Container == "" {
		return "", errors.New("docker container name is required")
	}
	// Source whichever ROS2 distro is present inside the container.
	inner := fmt.Sprintf(
		"source $(ls /opt/ros/*/setup.bash 2>/dev/null | head -1) 2>/dev/null; %s",
		BuildShellArgs(name, args),
	)
	execArgs := []string{"exec", d.Container, "bash", "-c", inner}
	return ExecRunner{}.Run(ctx, "docker", execArgs...)
}

// WithTimeout creates a context with a sane command timeout.
func WithTimeout(parent context.Context, timeout time.Duration) (context.Context, context.CancelFunc) {
	if timeout <= 0 {
		timeout = 5 * time.Second
	}
	return context.WithTimeout(parent, timeout)
}
