# gimble-ros architecture

┌─────────────────────────────────────────────────────────────────────────────┐
│                           ENTRY POINTS                                      │
├─────────────────────────────────────────────────────────────────────────────┤
│  cmd/gim/main.go          │  cmd/telemetry/main.go                          │
│  CLI: gim analyze/chat/   │  HTTP server (port 8001)                        │
│  graph/logs/trace         │  GET /graph, /logs, /diagnostics                │
│                           │  POST /analyze, /chat, /trace                   │
└──────────────┬────────────┴────────────────┬────────────────────────────────┘
               │                             │
               ▼                             ▼
┌──────────────────────────────────────────────────────────────────────────────┐
│                         chat/tools (aggregation layer)                       │
│  ros_analyze.go  → AnalyzeROSSystem()  → aggregates all collectors           │
│  snapshot.go     → SnapshotStore      → ring buffer to ~/.config/gimble/ros/ │
│  monitor.go      → MonitorLoop        → adaptive tick (fast/slow polls)      │
│  diff.go         → DiffSnapshots      → temporal diff between snapshots      │
└──────────────────────────────────────────────────────────────────────────────┘
               │
               ▼
┌──────────────────────────────────────────────────────────────────────────────┐
│                    internal/ros (collectors)                                 │
│  command.go   → Runner interface, ExecRunner, DockerRunner                   │
│  graph.go     → CollectSystemGraph (nodes, topics, services via ros2 CLI)    │
│  logs.go      → CollectNodeLogs (~/.ros/log/latest/*.log)                    │
│  diagnostics.go → CollectDiagnostics (ros2 doctor, topic hz/bw)              │
│  tracing.go   → StartROS2Trace, ParseTraceEvents (LTTng/babeltrace2)         │
└──────────────────────────────────────────────────────────────────────────────┘
               │
               ▼
┌──────────────────────────────────────────────────────────────────────────────┐
│                    chat/ingest (LLM pipeline)                                │
│  pipeline.go  → FormatPrompt, CallLLMChat, RunWithContext                    │
│                Formats ROSSystemContext → OpenAI-compatible API              │
└──────────────────────────────────────────────────────────────────────────────┘
               │
               ▼
┌──────────────────────────────────────────────────────────────────────────────┐
│                    chat/session.go (interactive REPL)                        │
│  ChatSession  → CollectInitialContext, Ask, Refresh, Diff                    │
│                Multi-turn conversation with system context + history         │
└──────────────────────────────────────────────────────────────────────────────┘