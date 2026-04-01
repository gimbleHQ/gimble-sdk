// Package ingest provides the context ingestion pipeline that formats a
// ROSSystemContext into an LLM prompt and calls an OpenAI-compatible API to
// produce robotics debugging insights.
package ingest

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"os"
	"sort"
	"strings"
	"time"

	"gimble.dev/gimble-ros/chat/tools"
	"gimble.dev/gimble-ros/internal/ros"
)

// Config holds the LLM connection settings. All fields are read from
// environment variables when using NewPipelineFromEnv.
type Config struct {
	// APIKey is the bearer token for the LLM provider (GIMBLE_AI_API_KEY).
	APIKey string
	// Endpoint is an OpenAI-compatible base URL (GIMBLE_AI_ENDPOINT).
	// Defaults to https://api.openai.com/v1
	Endpoint string
	// Model is the model identifier (GIMBLE_AI_MODEL). Defaults to gpt-4o.
	Model string
}

// ContextPipeline collects, formats, and submits system context to an LLM.
type ContextPipeline struct {
	cfg    Config
	client *http.Client
}

// NewPipelineFromEnv constructs a ContextPipeline from environment variables:
//
//	GIMBLE_AI_API_KEY   — required
//	GIMBLE_AI_ENDPOINT  — optional, defaults to https://api.openai.com/v1
//	GIMBLE_AI_MODEL     — optional, defaults to gpt-4o
func NewPipelineFromEnv() (*ContextPipeline, error) {
	key := os.Getenv("GIMBLE_AI_API_KEY")
	if key == "" {
		return nil, fmt.Errorf("GIMBLE_AI_API_KEY is not set")
	}
	endpoint := os.Getenv("GIMBLE_AI_ENDPOINT")
	if endpoint == "" {
		endpoint = "https://api.openai.com/v1"
	}
	model := os.Getenv("GIMBLE_AI_MODEL")
	if model == "" {
		model = "gpt-4o"
	}
	return &ContextPipeline{
		cfg:    Config{APIKey: key, Endpoint: endpoint, Model: model},
		client: &http.Client{Timeout: 120 * time.Second},
	}, nil
}

// Run collects a fresh ROSSystemContext using the given runner, formats it as
// an LLM prompt, calls the configured model, and writes the insight text to w.
func (p *ContextPipeline) Run(ctx context.Context, runner ros.Runner, w io.Writer) error {
	tctx, cancel := context.WithTimeout(ctx, 90*time.Second)
	defer cancel()

	sysCtx, err := tools.AnalyzeROSSystem(tctx, runner)
	if err != nil {
		return fmt.Errorf("collecting system context: %w", err)
	}

	prompt := FormatPrompt(sysCtx)
	insight, err := p.callLLM(ctx, prompt)
	if err != nil {
		return fmt.Errorf("LLM call failed: %w", err)
	}

	fmt.Fprintln(w, insight)
	return nil
}

// RunWithContext accepts a pre-collected ROSSystemContext, skipping collection.
// Useful when the caller already has the context (e.g. from a previous analyze).
func (p *ContextPipeline) RunWithContext(ctx context.Context, sysCtx tools.ROSSystemContext, w io.Writer) error {
	prompt := FormatPrompt(sysCtx)
	insight, err := p.callLLM(ctx, prompt)
	if err != nil {
		return fmt.Errorf("LLM call failed: %w", err)
	}
	fmt.Fprintln(w, insight)
	return nil
}

// ── Prompt Formatting ───────────────────────────────────────────────────────

// Message represents a single chat message (user or assistant).
type Message struct {
	Role    string `json:"role"`
	Content string `json:"content"`
}

const systemPrompt = `You are Gimble, an expert robotics debugging assistant specializing in ROS2 systems.
You receive a live system context snapshot from a running robot simulation and provide concise,
actionable debugging insights. Focus on anomalies, communication failures, performance issues,
and configuration problems. Structure your response with clear sections:
1. Summary of system state
2. Detected issues (if any)
3. Recommended next steps
When topic message samples are provided, infer robot state, joint positions, velocity commands,
sensor readings, or other semantic content from the message payloads to enrich your debugging insights.`

const chatSystemPrompt = `You are Gimble, an expert robotics debugging assistant specializing in ROS2 systems.
You have access to a live system context snapshot and, when available, a diff showing changes
since the previous snapshot. Use temporal changes to identify drift, degradation, intermittent
failures, and emerging issues. Answer the user's question concisely. If you spot anomalies
they didn't ask about, mention them briefly. Also mention the robot's current state and the scenario it is running in.
When topic message samples are provided, infer robot state, joint positions, velocity commands,
sensor readings, or other semantic content from the message payloads to enrich your debugging insights.`

// FormatPrompt serializes a ROSSystemContext into a structured LLM user prompt.
// It surfaces the most diagnostic-rich information concisely.
func FormatPrompt(sysCtx tools.ROSSystemContext) string {
	var b strings.Builder

	// Metadata
	robotID := os.Getenv("ROBOT_ID")
	scenario := os.Getenv("GIMBLE_SCENARIO")
	if robotID != "" || scenario != "" {
		b.WriteString("## Context\n")
		if robotID != "" {
			fmt.Fprintf(&b, "- Robot ID: %s\n", robotID)
		}
		if scenario != "" {
			fmt.Fprintf(&b, "- Scenario: %s\n", scenario)
		}
		b.WriteString("\n")
	}

	// Node topology
	b.WriteString("## Node Topology\n")
	fmt.Fprintf(&b, "%d nodes, %d topics, %d services\n\n", len(sysCtx.Nodes), len(sysCtx.Topics), len(sysCtx.Services))
	for _, node := range sysCtx.Nodes {
		fmt.Fprintf(&b, "- `%s`  pub:%d  sub:%d  svc:%d\n",
			node.Name, len(node.Publishers), len(node.Subscribers), len(node.Services))
	}
	b.WriteString("\n")

	// Topic connectivity (show orphaned topics — publishers or subscribers = 0)
	orphaned := topicsWithMissingEndpoints(sysCtx.Topics)
	if len(orphaned) > 0 {
		b.WriteString("## Orphaned Topics (no publishers or no subscribers)\n")
		for _, t := range orphaned {
			fmt.Fprintf(&b, "- `%s`  publishers:%d  subscribers:%d\n", t.Name, len(t.Publishers), len(t.Subscribers))
		}
		b.WriteString("\n")
	}

	// Log error signals
	errorLines := collectLogErrors(sysCtx.Logs)
	if len(errorLines) > 0 {
		b.WriteString("## Log Error Signals\n")
		for node, line := range errorLines {
			fmt.Fprintf(&b, "- [%s] %s\n", node, truncate(line, 200))
		}
		b.WriteString("\n")
	}

	// Diagnostics
	if sysCtx.SystemMetrics.DoctorOutput != "" {
		b.WriteString("## ros2 doctor Output\n```\n")
		b.WriteString(truncate(sysCtx.SystemMetrics.DoctorOutput, 1000))
		b.WriteString("\n```\n\n")
	} else {
		b.WriteString("## ros2 doctor Output\n_unavailable_\n\n")
	}

	// Topic hz anomalies
	if len(sysCtx.SystemMetrics.TopicHz) > 0 {
		b.WriteString("## Topic Rates (hz)\n")
		for topic, hz := range sysCtx.SystemMetrics.TopicHz {
			fmt.Fprintf(&b, "- `%s`: %s\n", topic, truncate(hz, 120))
		}
		b.WriteString("\n")
	}

	// Topic message samples
	if len(sysCtx.TopicSamples) > 0 {
		b.WriteString("## Topic Message Samples\n")
		topics := make([]string, 0, len(sysCtx.TopicSamples))
		for topic, sample := range sysCtx.TopicSamples {
			if sample != "" {
				topics = append(topics, topic)
			}
		}
		sort.Strings(topics)
		for _, topic := range topics {
			sample := sysCtx.TopicSamples[topic]
			fmt.Fprintf(&b, "### `%s`\n```yaml\n%s\n```\n\n", topic, truncate(sample, 900))
		}
	}

	// Trace callback hotspots
	if len(sysCtx.TraceGraph.Spans) > 0 {
		b.WriteString("## Trace Callback Hotspots (top 10)\n")
		top := topSpans(sysCtx.TraceGraph.Spans, 10)
		for _, s := range top {
			fmt.Fprintf(&b, "- `%s` (node: %s)\n", s.Name, s.Node)
		}
		b.WriteString("\n")
	}

	// Pre-computed summary flags
	if len(sysCtx.Summary) > 0 {
		b.WriteString("## Summary Flags\n")
		for _, s := range sysCtx.Summary {
			fmt.Fprintf(&b, "- %s\n", s)
		}
		b.WriteString("\n")
	}

	b.WriteString("---\nBased on the above system context, provide debugging insights and recommended next steps.")
	return b.String()
}

// FormatChatPrompt builds the full OpenAI messages array for a multi-turn
// chat session. It includes: system prompt, system context as the first
// user message, optional diff, conversation history, and the new user question.
func FormatChatPrompt(sysCtx tools.ROSSystemContext, diffSummary string, history []Message, question string) []Message {
	msgs := []Message{{Role: "system", Content: chatSystemPrompt}}

	contextMsg := FormatPrompt(sysCtx)
	if diffSummary != "" {
		contextMsg += "\n\n## Changes Since Previous Snapshot\n" + diffSummary
	}
	msgs = append(msgs, Message{Role: "user", Content: contextMsg})
	msgs = append(msgs, Message{Role: "assistant", Content: "I've reviewed the system context. What would you like to know?"})

	for _, m := range history {
		msgs = append(msgs, m)
	}

	msgs = append(msgs, Message{Role: "user", Content: question})
	return msgs
}

// CallLLMChat sends a multi-turn conversation to the LLM and returns the
// assistant response.
func (p *ContextPipeline) CallLLMChat(ctx context.Context, msgs []Message) (string, error) {
	internal := make([]message, len(msgs))
	for i, m := range msgs {
		internal[i] = message{Role: m.Role, Content: m.Content}
	}
	return p.callLLMMessages(ctx, internal)
}

// ── LLM Call ────────────────────────────────────────────────────────────────

type chatRequest struct {
	Model    string    `json:"model"`
	Messages []message `json:"messages"`
}

type message struct {
	Role    string `json:"role"`
	Content string `json:"content"`
}

type chatResponse struct {
	Choices []struct {
		Message struct {
			Content string `json:"content"`
		} `json:"message"`
	} `json:"choices"`
	Error *struct {
		Message string `json:"message"`
	} `json:"error,omitempty"`
}

func (p *ContextPipeline) callLLM(ctx context.Context, userPrompt string) (string, error) {
	return p.callLLMMessages(ctx, []message{
		{Role: "system", Content: systemPrompt},
		{Role: "user", Content: userPrompt},
	})
}

func (p *ContextPipeline) callLLMMessages(ctx context.Context, msgs []message) (string, error) {
	payload := chatRequest{Model: p.cfg.Model, Messages: msgs}

	body, err := json.Marshal(payload)
	if err != nil {
		return "", err
	}

	url := strings.TrimRight(p.cfg.Endpoint, "/") + "/chat/completions"
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, url, bytes.NewReader(body))
	if err != nil {
		return "", err
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Authorization", "Bearer "+p.cfg.APIKey)

	resp, err := p.client.Do(req)
	if err != nil {
		return "", fmt.Errorf("HTTP request to %s: %w", url, err)
	}
	defer resp.Body.Close()

	raw, err := io.ReadAll(resp.Body)
	if err != nil {
		return "", fmt.Errorf("reading response body: %w", err)
	}

	if resp.StatusCode != http.StatusOK {
		return "", fmt.Errorf("LLM API returned %d: %s", resp.StatusCode, truncate(string(raw), 300))
	}

	var result chatResponse
	if err := json.Unmarshal(raw, &result); err != nil {
		return "", fmt.Errorf("parsing LLM response: %w", err)
	}
	if result.Error != nil {
		return "", fmt.Errorf("LLM error: %s", result.Error.Message)
	}
	if len(result.Choices) == 0 || result.Choices[0].Message.Content == "" {
		return "", fmt.Errorf("LLM returned empty response")
	}
	return result.Choices[0].Message.Content, nil
}

// ── Helpers ──────────────────────────────────────────────────────────────────

func topicsWithMissingEndpoints(topics []ros.TopicConnection) []ros.TopicConnection {
	var out []ros.TopicConnection
	for _, t := range topics {
		if len(t.Publishers) == 0 || len(t.Subscribers) == 0 {
			out = append(out, t)
		}
	}
	return out
}

func collectLogErrors(logs ros.LogCollection) map[string]string {
	out := map[string]string{}
	keywords := []string{"error", "failed", "crash", "fatal", "exception"}
	for _, nl := range logs.Nodes {
		for _, line := range nl.Logs {
			lc := strings.ToLower(line)
			for _, kw := range keywords {
				if strings.Contains(lc, kw) {
					out[nl.Node] = line
					break
				}
			}
			if _, found := out[nl.Node]; found {
				break
			}
		}
	}
	return out
}

func topSpans(spans []ros.Span, n int) []ros.Span {
	// Count occurrences by name
	freq := map[string]int{}
	byName := map[string]ros.Span{}
	for _, s := range spans {
		freq[s.Name]++
		byName[s.Name] = s
	}
	type entry struct {
		name  string
		count int
	}
	entries := make([]entry, 0, len(freq))
	for name, count := range freq {
		entries = append(entries, entry{name, count})
	}
	sort.Slice(entries, func(i, j int) bool { return entries[i].count > entries[j].count })
	out := make([]ros.Span, 0, n)
	for i, e := range entries {
		if i >= n {
			break
		}
		out = append(out, byName[e.name])
	}
	return out
}

func truncate(s string, max int) string {
	if len(s) <= max {
		return s
	}
	return s[:max] + "…"
}
