package tools

import (
	"context"
	"fmt"
	"strings"
	"time"

	"gimble.dev/gimble-ros/internal/ros"
)

type ROSSystemContext struct {
	Nodes         []ros.NodeDetails     `json:"nodes"`
	Topics        []ros.TopicConnection `json:"topics"`
	Services      []string              `json:"services"`
	Logs          ros.LogCollection     `json:"logs"`
	TraceGraph    ros.TraceGraph        `json:"trace_graph"`
	SystemMetrics ros.Diagnostics       `json:"system_metrics"`
	TopicSamples  map[string]string     `json:"topic_samples"`
	Summary       []string              `json:"summary"`
}

// AnalyzeROSSystem collects full ROS context. When topics is nil, uses env vars
// (GIMBLE_TOPIC_SAMPLES or GIMBLE_JOINT_TOPIC) for topic sampling.
func AnalyzeROSSystem(ctx context.Context, runner ros.Runner) (ROSSystemContext, error) {
	return AnalyzeROSSystemWithTopics(ctx, runner, nil)
}

// AnalyzeROSSystemWithTopics collects full ROS context. When topics is non-nil
// and non-empty, uses it for CollectTopicSamples; otherwise falls back to env.
func AnalyzeROSSystemWithTopics(ctx context.Context, runner ros.Runner, topics []string) (ROSSystemContext, error) {
	graph, err := ros.CollectSystemGraph(ctx, runner)
	if err != nil {
		return ROSSystemContext{}, err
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

	var topicSamples map[string]string
	if len(topics) > 0 {
		topicSamples = ros.CollectTopicSamples(ctx, runner, topics)
	} else if envTopics := ros.TopicsToSample(); len(envTopics) > 0 {
		topicSamples = ros.CollectTopicSamples(ctx, runner, envTopics)
	}
	if topicSamples == nil {
		topicSamples = make(map[string]string)
	}

	out := ROSSystemContext{
		Nodes:         graph.Nodes,
		Topics:        graph.Topics,
		Services:      graph.Services,
		Logs:          logs,
		TraceGraph:    traces,
		SystemMetrics: diag,
		TopicSamples:  topicSamples,
		Summary:       summarize(graph, logs, diag),
	}
	if store, err := DefaultSnapshotStore(); err == nil {
		_ = store.Push(TimestampedSnapshot{CollectedAt: time.Now(), Context: out})
	}
	return out, nil
}

func summarize(graph ros.SystemGraph, logs ros.LogCollection, diag ros.Diagnostics) []string {
	var issues []string
	if len(graph.Nodes) == 0 {
		issues = append(issues, "No ROS nodes discovered; verify ROS_DOMAIN_ID and environment setup")
	}
	for _, nl := range logs.Nodes {
		for _, line := range nl.Logs {
			lc := strings.ToLower(line)
			if strings.Contains(lc, "error") || strings.Contains(lc, "failed") || strings.Contains(lc, "crash") {
				issues = append(issues, fmt.Sprintf("Potential issue in %s: %s", nl.Node, line))
				break
			}
		}
	}
	if diag.DoctorOutput == "" {
		issues = append(issues, "ros2 doctor output unavailable")
	}
	if len(issues) == 0 {
		issues = append(issues, "No critical issues detected from collected ROS context")
	}
	return issues
}

// FastPoll collects only node/topic/service names (lightweight topology).
func FastPoll(ctx context.Context, runner ros.Runner) (LightSnapshot, error) {
	if runner == nil {
		runner = ros.ExecRunner{}
	}
	snap := LightSnapshot{CollectedAt: time.Now()}

	nodeOut, err := runner.Run(ctx, "ros2", "node", "list")
	if err != nil {
		return snap, err
	}
	for _, line := range strings.Split(nodeOut, "\n") {
		if t := strings.TrimSpace(line); t != "" {
			snap.Nodes = append(snap.Nodes, t)
		}
	}

	topicOut, _ := runner.Run(ctx, "ros2", "topic", "list")
	for _, line := range strings.Split(topicOut, "\n") {
		if t := strings.TrimSpace(line); t != "" {
			snap.Topics = append(snap.Topics, t)
		}
	}

	svcOut, _ := runner.Run(ctx, "ros2", "service", "list")
	for _, line := range strings.Split(svcOut, "\n") {
		if t := strings.TrimSpace(line); t != "" {
			snap.Services = append(snap.Services, t)
		}
	}

	return snap, nil
}
