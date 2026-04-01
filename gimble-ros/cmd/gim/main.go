// Command gim is the Gimble CLI for robotics debugging.
//
// Usage:
//
//	gim <action> <system> [flags]
//	gim analyze ros2                             # one-shot analysis
//	gim analyze ros2 --duration 5                # monitor for 5s
//	gim chat    ros2                             # interactive REPL
//	gim analyze ros2 --container <id>            # ROS2 inside Docker
//
// Environment variables:
//
//	GIMBLE_AI_API_KEY   LLM API key (required for AI insights / chat)
//	GIMBLE_AI_ENDPOINT  OpenAI-compatible endpoint (default: https://api.openai.com/v1)
//	GIMBLE_AI_MODEL     Model name (default: gpt-4o)
package main

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"os"
	"strconv"
	"strings"
	"time"

	"gimble.dev/gimble-ros/chat"
	"gimble.dev/gimble-ros/chat/ingest"
	"gimble.dev/gimble-ros/chat/tools"
	gimcmd "gimble.dev/gimble-ros/cmd"
	"gimble.dev/gimble-ros/internal/ros"
)

// version is set at build time via -ldflags
var version = "dev"

// flags parsed from the CLI
var (
	flagDuration float64
	flagTick     float64
	flagPush     string // URL to push context to (e.g. http://localhost:5555)
)

func main() {
	if err := run(); err != nil {
		fmt.Fprintf(os.Stderr, "error: %v\n", err)
		os.Exit(1)
	}
}

func run() error {
	args := os.Args[1:]
	if len(args) == 0 || args[0] == "--help" || args[0] == "-h" || args[0] == "help" {
		printUsage()
		return nil
	}
	if args[0] == "--version" || args[0] == "-v" {
		fmt.Println("gim", version)
		return nil
	}

	remaining, err := extractAllFlags(args)
	if err != nil {
		return err
	}

	command, runner, err := gimcmd.ParseROSCommandArgs(remaining)
	if err != nil {
		return err
	}

	timeout := 120 * time.Second
	if flagDuration > 0 {
		timeout = time.Duration(flagDuration+60) * time.Second
	}
	ctx, cancel := context.WithTimeout(context.Background(), timeout)
	defer cancel()

	switch command {
	case "analyze":
		return runAnalyze(ctx, runner)
	case "chat":
		return runChat(ctx, runner)
	default:
		out, err := gimcmd.Dispatch(ctx, command, runner)
		if err != nil {
			return err
		}
		fmt.Println(out)
		return nil
	}
}

// runAnalyze handles both one-shot and --duration monitoring mode.
func runAnalyze(ctx context.Context, runner ros.Runner) error {
	store, err := tools.DefaultSnapshotStore()
	if err != nil {
		return err
	}

	if flagDuration > 0 {
		return runMonitorAnalyze(ctx, runner, store)
	}

	fmt.Fprintln(os.Stderr, "[gim] collecting system context...")
	sysCtx, err := tools.AnalyzeROSSystem(ctx, runner)
	if err != nil {
		return fmt.Errorf("analysis failed: %w", err)
	}

	pushContext(sysCtx)

	if os.Getenv("GIMBLE_AI_API_KEY") == "" {
		fmt.Fprintln(os.Stderr, "[gim] GIMBLE_AI_API_KEY not set — printing raw JSON (set key for AI insights)")
		b, err := json.MarshalIndent(sysCtx, "", "  ")
		if err != nil {
			return err
		}
		fmt.Println(string(b))
		return nil
	}

	pipeline, err := ingest.NewPipelineFromEnv()
	if err != nil {
		return err
	}
	fmt.Fprintln(os.Stderr, "[gim] running context ingestion pipeline...")
	return pipeline.RunWithContext(ctx, sysCtx, os.Stdout)
}

// runMonitorAnalyze runs the adaptive tick monitor loop for --duration seconds,
// then feeds the temporal data to the LLM.
func runMonitorAnalyze(ctx context.Context, runner ros.Runner, store *tools.SnapshotStore) error {
	cfg := tools.DefaultMonitorConfig()
	cfg.Duration = time.Duration(flagDuration * float64(time.Second))
	if flagTick > 0 {
		cfg.FastTick = time.Duration(flagTick * float64(time.Second))
	}

	result, err := tools.MonitorLoop(ctx, runner, store, cfg, os.Stderr)
	if err != nil {
		return fmt.Errorf("monitoring failed: %w", err)
	}

	if result.Last == nil {
		return fmt.Errorf("no snapshots collected")
	}

	pushContext(result.Last.Context)

	var diffSummary string
	if result.First != nil && result.Last != result.First {
		diff := tools.DiffSnapshots(result.First.Context, result.Last.Context)
		if !diff.IsEmpty() {
			diffSummary = diff.Summary()
			fmt.Fprintln(os.Stderr, "[gim] temporal diff:")
			fmt.Fprintln(os.Stderr, diffSummary)
		}
	}

	if os.Getenv("GIMBLE_AI_API_KEY") == "" {
		fmt.Fprintln(os.Stderr, "[gim] GIMBLE_AI_API_KEY not set — printing raw JSON")
		b, _ := json.MarshalIndent(result.Last.Context, "", "  ")
		fmt.Println(string(b))
		return nil
	}

	pipeline, err := ingest.NewPipelineFromEnv()
	if err != nil {
		return err
	}

	msgs := ingest.FormatChatPrompt(
		result.Last.Context,
		diffSummary,
		nil,
		"Analyze this ROS2 system based on the current snapshot and temporal changes. Provide debugging insights.",
	)
	fmt.Fprintln(os.Stderr, "[gim] sending temporal analysis to LLM...")
	answer, err := pipeline.CallLLMChat(ctx, msgs)
	if err != nil {
		return err
	}
	fmt.Println(answer)
	return nil
}

// runChat opens an interactive REPL session.
func runChat(ctx context.Context, runner ros.Runner) error {
	store, err := tools.DefaultSnapshotStore()
	if err != nil {
		return err
	}

	pipeline, _ := ingest.NewPipelineFromEnv()
	session := chat.NewChatSession(runner, pipeline, store)

	// Optional initial monitoring phase
	if flagDuration > 0 {
		cfg := tools.DefaultMonitorConfig()
		cfg.Duration = time.Duration(flagDuration * float64(time.Second))
		if flagTick > 0 {
			cfg.FastTick = time.Duration(flagTick * float64(time.Second))
		}
		result, err := tools.MonitorLoop(ctx, runner, store, cfg, os.Stderr)
		if err != nil {
			return fmt.Errorf("initial monitoring failed: %w", err)
		}
		if result.Last != nil {
			session.SetContext(result.Last.Context)
		}
	} else {
		fmt.Fprintln(os.Stderr, "[gim] collecting initial system context...")
		if err := session.CollectInitialContext(ctx); err != nil {
			return err
		}
	}

	sysCtx := session.Context()
	fmt.Fprintf(os.Stderr, "[gim] ready — %d nodes, %d topics, %d services\n",
		len(sysCtx.Nodes), len(sysCtx.Topics), len(sysCtx.Services))
	fmt.Fprintln(os.Stderr, "[gim] commands: /refresh  /diff  /history  /exit")
	fmt.Fprintln(os.Stderr, "")

	scanner := bufio.NewScanner(os.Stdin)
	for {
		fmt.Fprint(os.Stderr, "gimble> ")
		if !scanner.Scan() {
			break
		}
		input := strings.TrimSpace(scanner.Text())
		if input == "" {
			continue
		}

		switch {
		case input == "/exit" || input == "/quit":
			fmt.Fprintln(os.Stderr, "[gim] goodbye")
			return nil

		case input == "/refresh":
			fmt.Fprintln(os.Stderr, "[gim] refreshing system context...")
			summary, err := session.Refresh(ctx)
			if err != nil {
				fmt.Fprintf(os.Stderr, "[gim] error: %v\n", err)
				continue
			}
			sysCtx = session.Context()
			fmt.Fprintf(os.Stderr, "[gim] updated — %d nodes, %d topics\n",
				len(sysCtx.Nodes), len(sysCtx.Topics))
			fmt.Println(summary)

		case input == "/diff":
			fmt.Println(session.Diff())

		case input == "/history":
			snaps, err := store.LoadAll()
			if err != nil {
				fmt.Fprintf(os.Stderr, "[gim] error loading snapshots: %v\n", err)
				continue
			}
			fmt.Fprintf(os.Stderr, "[gim] %d snapshots stored\n", len(snaps))
			for i, s := range snaps {
				fmt.Fprintf(os.Stdout, "%d. %s  nodes:%d  topics:%d\n",
					i+1, s.CollectedAt.Format(time.RFC3339),
					len(s.Context.Nodes), len(s.Context.Topics))
			}

		case strings.HasPrefix(input, "/"):
			fmt.Fprintf(os.Stderr, "[gim] unknown command: %s\n", input)

		default:
			answer, err := session.Ask(ctx, input)
			if err != nil {
				fmt.Fprintf(os.Stderr, "[gim] error: %v\n", err)
				continue
			}
			fmt.Println(answer)
		}
	}

	return nil
}

// pushContext POSTs a ROSSystemContext to the Gimble chat server's /api/ingest/ros endpoint.
func pushContext(sysCtx tools.ROSSystemContext) {
	if flagPush == "" {
		return
	}
	url := flagPush + "/api/ingest/ros"
	b, err := json.Marshal(sysCtx)
	if err != nil {
		fmt.Fprintf(os.Stderr, "[gim] push: marshal error: %v\n", err)
		return
	}
	resp, err := http.Post(url, "application/json", bytes.NewReader(b))
	if err != nil {
		fmt.Fprintf(os.Stderr, "[gim] push: failed to reach %s: %v\n", url, err)
		return
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		fmt.Fprintf(os.Stderr, "[gim] push: server returned %d\n", resp.StatusCode)
		return
	}
	var result struct {
		Nodes  int `json:"nodes"`
		Topics int `json:"topics"`
	}
	if err := json.NewDecoder(resp.Body).Decode(&result); err == nil {
		fmt.Fprintf(os.Stderr, "[gim] pushed context to Gimble chat server (%d nodes, %d topics)\n", result.Nodes, result.Topics)
	}
}

// extractAllFlags pulls --scenario, --robot-id, --duration, --tick, --push from args.
func extractAllFlags(args []string) ([]string, error) {
	out := make([]string, 0, len(args))
	for i := 0; i < len(args); i++ {
		switch args[i] {
		case "--scenario":
			if i+1 >= len(args) {
				return nil, fmt.Errorf("--scenario requires a value")
			}
			i++
			os.Setenv("GIMBLE_SCENARIO", args[i])
		case "--robot-id":
			if i+1 >= len(args) {
				return nil, fmt.Errorf("--robot-id requires a value")
			}
			i++
			os.Setenv("ROBOT_ID", args[i])
		case "--duration":
			if i+1 >= len(args) {
				return nil, fmt.Errorf("--duration requires a value (seconds)")
			}
			i++
			v, err := strconv.ParseFloat(args[i], 64)
			if err != nil {
				return nil, fmt.Errorf("--duration: %w", err)
			}
			flagDuration = v
		case "--tick":
			if i+1 >= len(args) {
				return nil, fmt.Errorf("--tick requires a value (seconds)")
			}
			i++
			v, err := strconv.ParseFloat(args[i], 64)
			if err != nil {
				return nil, fmt.Errorf("--tick: %w", err)
			}
			flagTick = v
		case "--push":
			if i+1 >= len(args) {
				return nil, fmt.Errorf("--push requires a URL (e.g. http://localhost:5555)")
			}
			i++
			flagPush = strings.TrimRight(args[i], "/")
		default:
			out = append(out, args[i])
		}
	}
	return out, nil
}

func printUsage() {
	fmt.Fprint(os.Stderr, `Gimble — robotics debugging CLI

Usage:
  gim <action> <system> [flags]

Actions:
  analyze   collect system context and produce AI insights (one-shot or monitored)
  chat      interactive debugging REPL with multi-turn conversation
  graph     collect node/topic/service graph
  logs      collect node log output
  trace     start an LTTng trace session

Systems:
  ros2      ROS2 (native in WSL2 or inside a Docker container)

Flags:
  --container <id>    run ros2 commands inside a Docker container (optional)
  --duration <sec>    monitor for N seconds with adaptive tick sampling
  --tick <sec>        fast tick interval in seconds (default: 0.5)
  --push <url>        push context to Gimble chat server (e.g. http://localhost:5555)
  --scenario <name>   label attached to persisted artifacts (analyze only)
  --robot-id <id>     robot identifier attached to persisted artifacts

Environment:
  GIMBLE_AI_API_KEY   LLM API key — enables AI insights and chat
  GIMBLE_AI_ENDPOINT  OpenAI-compatible base URL (default: https://api.openai.com/v1)
  GIMBLE_AI_MODEL     model name (default: gpt-4o)

Examples:
  gim analyze ros2                                # one-shot analysis
  gim analyze ros2 --duration 5                   # 5s adaptive monitoring
  gim analyze ros2 --duration 30 --tick 1         # 30s, 1s fast tick
  gim analyze ros2 --push http://localhost:5555   # push context to chat UI
  gim chat ros2                                   # interactive REPL
  gim chat ros2 --duration 10                     # REPL with 10s initial monitor
  gim analyze ros2 --container my-ros2            # ROS2 in Docker
  gim graph   ros2
  gim logs    ros2
  gim trace   ros2

Chat commands:
  /refresh    re-collect ROS2 system context
  /diff       show changes since last snapshot
  /history    list stored snapshots
  /exit       quit the session
`)
}
