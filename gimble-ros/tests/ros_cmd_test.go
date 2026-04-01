package tests

import (
	"strings"
	"testing"

	"gimble.dev/gimble-ros/cmd"
	"gimble.dev/gimble-ros/internal/ros"
)

func TestParseROSCommandArgs_CanonicalForm(t *testing.T) {
	command, runner, err := cmd.ParseROSCommandArgs([]string{"analyze", "ros2", "--container", "rosbox"})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if command != "analyze" {
		t.Fatalf("expected analyze, got %s", command)
	}
	if _, ok := runner.(ros.DockerRunner); !ok {
		t.Fatalf("expected DockerRunner, got %T", runner)
	}
}

func TestParseROSCommandArgs_SystemDefaultsToROS2(t *testing.T) {
	command, runner, err := cmd.ParseROSCommandArgs([]string{"graph"})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if command != "graph" {
		t.Fatalf("expected graph, got %s", command)
	}
	if runner == nil {
		t.Fatal("expected non-nil runner")
	}
}

func TestParseROSCommandArgs_UnknownSystemReturnsError(t *testing.T) {
	_, _, err := cmd.ParseROSCommandArgs([]string{"analyze", "kafka"})
	if err == nil {
		t.Fatal("expected error for unknown system")
	}
	if !strings.Contains(err.Error(), "unknown system") {
		t.Fatalf("expected 'unknown system' in error, got: %v", err)
	}
}

func TestParseROSCommandArgs_MissingContainerValue(t *testing.T) {
	_, _, err := cmd.ParseROSCommandArgs([]string{"analyze", "ros2", "--container"})
	if err == nil {
		t.Fatal("expected error for missing --container value")
	}
}

func TestParseROSCommandArgs_LegacyDockerFlag(t *testing.T) {
	command, runner, err := cmd.ParseROSCommandArgs([]string{"analyze", "ros2", "--docker", "rosbox"})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if command != "analyze" {
		t.Fatalf("expected analyze, got %s", command)
	}
	dr, ok := runner.(ros.DockerRunner)
	if !ok {
		t.Fatalf("expected DockerRunner, got %T", runner)
	}
	if dr.Container != "rosbox" {
		t.Fatalf("expected container rosbox, got %s", dr.Container)
	}
}

func TestParseROSCommandArgs_MissingDockerValue(t *testing.T) {
	_, _, err := cmd.ParseROSCommandArgs([]string{"graph", "ros2", "--docker"})
	if err == nil {
		t.Fatal("expected error for missing --docker value")
	}
}

func TestParseROSCommandArgs_ExecRunnerWhenNoContainer(t *testing.T) {
	command, runner, err := cmd.ParseROSCommandArgs([]string{"graph", "ros2"})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if command != "graph" {
		t.Fatalf("expected graph, got %s", command)
	}
	if _, ok := runner.(ros.ExecRunner); !ok {
		t.Fatalf("expected ExecRunner, got %T", runner)
	}
}

func TestParseROSCommandArgs_EmptyArgsReturnsError(t *testing.T) {
	_, _, err := cmd.ParseROSCommandArgs([]string{})
	if err == nil {
		t.Fatal("expected error for empty args")
	}
}
