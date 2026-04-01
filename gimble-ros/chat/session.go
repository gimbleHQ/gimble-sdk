// Package chat provides the interactive ChatSession that ties together
// system context collection, temporal diffing, snapshot persistence, and
// multi-turn LLM conversation.
package chat

import (
	"context"
	"fmt"
	"time"

	"gimble.dev/gimble-ros/chat/ingest"
	"gimble.dev/gimble-ros/chat/tools"
	"gimble.dev/gimble-ros/internal/ros"
)

// ChatSession maintains state for an interactive debugging conversation.
type ChatSession struct {
	Runner   ros.Runner
	Pipeline *ingest.ContextPipeline
	Store    *tools.SnapshotStore

	context  tools.ROSSystemContext
	previous *tools.ROSSystemContext
	history  []ingest.Message
	lastDiff *tools.SnapshotDiff
}

// NewChatSession creates a session. If pipeline is nil (no API key), Ask()
// will return an error prompting the user to set GIMBLE_AI_API_KEY.
func NewChatSession(runner ros.Runner, pipeline *ingest.ContextPipeline, store *tools.SnapshotStore) *ChatSession {
	return &ChatSession{
		Runner:   runner,
		Pipeline: pipeline,
		Store:    store,
	}
}

// CollectInitialContext gathers the first system snapshot. Call this once
// before entering the REPL loop.
func (s *ChatSession) CollectInitialContext(ctx context.Context) error {
	sysCtx, err := tools.AnalyzeROSSystem(ctx, s.Runner)
	if err != nil {
		return fmt.Errorf("initial context collection: %w", err)
	}
	s.context = sysCtx
	return nil
}

// Ask sends a user question to the LLM with full system context, temporal
// diff, and conversation history. Returns the assistant response.
func (s *ChatSession) Ask(ctx context.Context, question string) (string, error) {
	if s.Pipeline == nil {
		return "", fmt.Errorf("GIMBLE_AI_API_KEY not set — cannot use chat mode without an LLM API key")
	}

	var diffSummary string
	if s.lastDiff != nil && !s.lastDiff.IsEmpty() {
		diffSummary = s.lastDiff.Summary()
	}

	msgs := ingest.FormatChatPrompt(s.context, diffSummary, s.history, question)
	answer, err := s.Pipeline.CallLLMChat(ctx, msgs)
	if err != nil {
		return "", err
	}

	s.history = append(s.history,
		ingest.Message{Role: "user", Content: question},
		ingest.Message{Role: "assistant", Content: answer},
	)

	return answer, nil
}

// Refresh re-collects system context, computes a diff against the previous
// snapshot, and persists the new snapshot.
func (s *ChatSession) Refresh(ctx context.Context) (string, error) {
	prev := s.context

	sysCtx, err := tools.AnalyzeROSSystem(ctx, s.Runner)
	if err != nil {
		return "", fmt.Errorf("refresh failed: %w", err)
	}

	diff := tools.DiffSnapshots(prev, sysCtx)
	s.lastDiff = &diff
	s.previous = &prev
	s.context = sysCtx

	if s.Store != nil {
		_ = s.Store.Push(tools.TimestampedSnapshot{
			CollectedAt: time.Now(),
			Context:     sysCtx,
		})
	}

	return diff.Summary(), nil
}

// Diff returns a summary of changes between the current context and
// the previous one. Returns empty string if no previous context exists.
func (s *ChatSession) Diff() string {
	if s.previous == nil {
		return "No previous snapshot to compare against. Use /refresh first."
	}
	diff := tools.DiffSnapshots(*s.previous, s.context)
	return diff.Summary()
}

// Context returns the current system context.
func (s *ChatSession) Context() tools.ROSSystemContext {
	return s.context
}

// SetContext replaces the current system context (used after MonitorLoop).
func (s *ChatSession) SetContext(ctx tools.ROSSystemContext) {
	if len(s.context.Nodes) > 0 {
		s.previous = &tools.ROSSystemContext{}
		*s.previous = s.context
		diff := tools.DiffSnapshots(*s.previous, ctx)
		s.lastDiff = &diff
	}
	s.context = ctx
}

// HistoryLen returns the number of messages in the conversation history.
func (s *ChatSession) HistoryLen() int {
	return len(s.history)
}
