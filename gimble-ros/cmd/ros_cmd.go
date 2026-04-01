package cmd

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strings"

	"gimble.dev/gimble-ros/internal/ros"
)

// ParseROSCommandArgs parses the argument list using the canonical grammar:
//
//	gim <action> <system> [--container <id>]
//	gim analyze  ros2     --container my-ros2-container
//
// <action> is the first positional arg (analyze, graph, logs, trace).
// <system> is the optional second positional arg (must not start with "-").
// Defaults to "ros2" when omitted. Returns an error for unknown system names.
// --container (or the legacy --docker alias) sets the Docker container target.
func ParseROSCommandArgs(args []string) (string, ros.Runner, error) {
	if len(args) == 0 {
		return "", nil, errors.New("usage: gim <action> <system> [--container <id>]\nexample: gim analyze ros2 --container my-container")
	}

	command := strings.ToLower(args[0])
	rest := args[1:]

	// Consume optional positional system arg — any non-flag token is the system.
	system := "ros2"
	if len(rest) > 0 && !strings.HasPrefix(rest[0], "-") {
		system = strings.ToLower(rest[0])
		rest = rest[1:]
	}
	if system != "ros2" {
		return "", nil, fmt.Errorf("unknown system %q (supported: ros2)", system)
	}

	var container string
	remaining := make([]string, 0, len(rest))
	for i := 0; i < len(rest); i++ {
		switch rest[i] {
		case "--container":
			if i+1 >= len(rest) {
				return "", nil, errors.New("--container requires a value")
			}
			i++
			container = rest[i]
		case "--docker": // legacy alias
			if i+1 >= len(rest) {
				return "", nil, errors.New("--docker requires a value")
			}
			i++
			container = rest[i]
		default:
			remaining = append(remaining, rest[i])
		}
	}
	_ = remaining // reserved for future per-system flags

	var runner ros.Runner
	if container != "" {
		runner = ros.DockerRunner{Container: container}
	} else {
		runner = ros.ExecRunner{}
	}

	return command, runner, nil
}

// Dispatch executes the given subcommand with the given runner and returns the
// result as a JSON string. It is called by the gim CLI after parseROSCommandArgs.
func Dispatch(ctx context.Context, command string, runner ros.Runner) (string, error) {
	switch command {
	case "graph":
		graph, err := ros.CollectSystemGraph(ctx, runner)
		if err != nil {
			return "", err
		}
		return graph.JSON(), nil

	case "logs":
		logs, err := ros.CollectNodeLogs("")
		if err != nil {
			return "", err
		}
		return logs.JSON(), nil

	case "trace":
		session, err := ros.StartROS2Trace(ctx, runner, "")
		if err != nil {
			return "", err
		}
		return fmt.Sprintf(`{"session":%q}`, session), nil

	case "analyze":
		// analyze is handled by the caller (gim CLI) so it can pipe the result
		// through the context ingestion pipeline. Return raw JSON as fallback.
		result, err := analyzeJSON(ctx, runner)
		if err != nil {
			return "", err
		}
		return result, nil

	default:
		return "", fmt.Errorf("unknown command: %s (valid: analyze graph logs trace)", command)
	}
}

// analyzeJSON runs the full system analysis and returns the raw JSON. Callers
// that want AI insights should use chat/ingest.ContextPipeline instead.
func analyzeJSON(ctx context.Context, runner ros.Runner) (string, error) {
	graph, err := ros.CollectSystemGraph(ctx, runner)
	if err != nil {
		return "", err
	}
	logs, _ := ros.CollectNodeLogs("")
	traces, _ := ros.ParseTraceEvents("")

	topicNames := make([]string, 0, len(graph.Topics))
	for _, t := range graph.Topics {
		topicNames = append(topicNames, t.Name)
	}
	nodeNames := make([]string, 0, len(graph.Nodes))
	for _, n := range graph.Nodes {
		nodeNames = append(nodeNames, n.Name)
	}
	diag := ros.CollectDiagnostics(ctx, runner, topicNames, nodeNames)

	out := struct {
		Nodes   interface{} `json:"nodes"`
		Topics  interface{} `json:"topics"`
		Logs    interface{} `json:"logs"`
		Traces  interface{} `json:"traces"`
		Diag    interface{} `json:"diagnostics"`
	}{
		Nodes:  graph.Nodes,
		Topics: graph.Topics,
		Logs:   logs,
		Traces: traces,
		Diag:   diag,
	}
	b, err := json.MarshalIndent(out, "", "  ")
	if err != nil {
		return "", err
	}
	return string(b), nil
}
