# Gimble ROS

AI-in-the-loop tracing instrumentation for robotics debugging.
Collects system context from a live ROS2 system, feeds it through an LLM,
and surfaces debugging insights — one-shot, over time, or interactively.

## Architecture

```
Windows (C:\)                        WSL2 (Ubuntu 24.04)
  Isaac Sim 5.1.0  ── FastDDS ──→   ROS2 Jazzy (native)
  + ROS2 Bridge         DDS            ↑
  + Jazzy            multicast     gim analyze ros2
                    ROS_DOMAIN_ID=0    ↓
                                    ~/.config/gimble/ros/snapshots/
                                       ↓
                                    LLM API → insights
```

Isaac Sim runs natively on Windows. ROS2 Jazzy is installed natively in WSL2
(not Docker). Default FastDDS multicast discovery works across the
Windows/WSL2 vEthernet bridge with no special DDS configuration.

## Quickstart

### 1. Install ROS2

Install ROS2 Jazzy (or your distro) natively. See [ros.org](https://docs.ros.org/en/jazzy/Installation.html).

### 2. Install `gim` (use it like `git`)

```bash
cd ~/gimble/gimble-ros
go build -o ~/.local/bin/gim ./cmd/gim/main.go
```

Make sure `~/.local/bin` is on your PATH:

```bash
echo 'export PATH="$HOME/.local/bin:$PATH"' >> ~/.bashrc
source ~/.bashrc
```

Verify:

```bash
gim --help
```

To update after pulling new changes:

```bash
cd ~/gimble/gimble-ros && go build -o ~/.local/bin/gim ./cmd/gim/main.go
```

### 3. Run analysis

```bash
gim analyze ros2
```

Without `GIMBLE_AI_API_KEY`, this prints raw system context as JSON. With a key set, it produces AI insights.

## CLI Reference

```
gim <action> <system> [flags]
```

| Action | Description |
|---|---|
| `analyze` | Full system context + AI insights (one-shot or monitored) |
| `chat` | Interactive debugging REPL with multi-turn conversation |
| `graph` | Node/topic/service graph |
| `logs` | Node log output |
| `trace` | Start an LTTng trace session |

| System | Description |
|---|---|
| `ros2` | ROS2 (native in WSL2 or in a Docker container) |

| Flag | Description |
|---|---|
| `--container <id>` | Run ros2 commands inside a Docker container (optional) |
| `--duration <sec>` | Monitor for N seconds with adaptive tick sampling |
| `--tick <sec>` | Fast tick interval in seconds (default: 0.5) |
| `--scenario <name>` | Label attached to persisted artifacts (analyze only) |
| `--robot-id <id>` | Robot identifier attached to persisted artifacts |

### Topic message sampling (analyze / chat)

When set, `gim analyze` and `gim chat` sample message content from the specified topics and include it in the LLM prompt for inference (joint positions, velocity commands, etc.):

| Variable | Description |
|---|---|
| `GIMBLE_TOPIC_SAMPLES` | Comma-separated topics to sample (e.g. `/joint_states,/cmd_vel`) |
| `GIMBLE_JOINT_TOPIC` | Fallback single topic when `GIMBLE_TOPIC_SAMPLES` is unset (e.g. `/joint_states`) |

If neither is set, no topic sampling occurs.

## Monitoring Mode (`--duration`)

When `--duration` is set, `gim analyze` runs an adaptive tick loop:

- **Fast ticks** (every 0.5s by default): lightweight topology poll — `ros2 node list`, `topic list`, `service list`
- **Slow ticks** (every 5s): full diagnostics — `ros2 doctor`, `topic hz/bw`, full `node info`, logs, traces
- Full context always collected at t=0 and t=end

Snapshots are stored as timestamped JSON files in `~/.config/gimble/ros/snapshots/` as a fixed-size ring buffer (oldest evicted when capacity is reached).

```bash
gim analyze ros2 --duration 5                   # 5s adaptive monitoring
gim analyze ros2 --duration 30 --tick 1         # 30s, 1s fast tick
```

After the monitoring window, a temporal diff is computed between the first and last snapshots and sent to the LLM for analysis.

## Interactive Chat (`gim chat`)

`gim chat ros2` opens an interactive REPL for multi-turn debugging conversations:

```bash
export GIMBLE_AI_API_KEY=sk-...
gim chat ros2
```

```
[gim] collecting initial system context...
[gim] ready — 5 nodes, 12 topics, 8 services
[gim] commands: /refresh  /diff  /history  /exit

gimble> what nodes are running?
The following 5 nodes are active: /nav_node, /camera_node, ...

gimble> /refresh
[gim] refreshing system context...
## System Changes
### Nodes Added
- `/new_sensor_node`

gimble> what changed and is it expected?
A new node /new_sensor_node appeared since the last snapshot...

gimble> /exit
```

| Command | Description |
|---|---|
| `/refresh` | Re-collect ROS2 system context and show diff |
| `/diff` | Show changes since last snapshot |
| `/history` | List stored snapshots with timestamps |
| `/exit` | Quit the session |

You can also run an initial monitoring phase before entering chat:

```bash
gim chat ros2 --duration 10    # monitor 10s, then enter REPL
```

## Testing

### Unit tests (no ROS2 required)

```bash
cd ~/gimble/gimble-ros
go test ./...
```

### Smoke test — raw JSON (no API key)

Make sure Isaac Sim is running with the ROS2 bridge, then:

```bash
gim analyze ros2
```

Expected output:
```
[gim] collecting system context...
[gim] GIMBLE_AI_API_KEY not set — printing raw JSON (set key for AI insights)
{ "nodes": [...], "topics": [...], ... }
```

### Monitored analysis

```bash
gim analyze ros2 --duration 5
```

Expected output:
```
[gim] starting 5s monitoring session (fast=0.5s, slow=5.0s)
[gim] tick 0/10 | full context collection...
[gim] tick 0/10 | 5 nodes, 12 topics, 8 services
[gim] tick 1/10 | 5 nodes, 12 topics (light)
...
[gim] collecting final snapshot...
[gim] monitoring complete: 2 full + 8 light snapshots
```

### Sub-command tests

```bash
gim graph ros2   # node/topic/service graph (~5s)
gim logs  ros2   # node log output
gim trace ros2   # start LTTng trace session
```

### Full AI pipeline

```bash
export GIMBLE_AI_API_KEY=sk-...
export GIMBLE_AI_MODEL=gpt-4o

gim analyze ros2 --scenario my_test --robot-id robot_01
```

Insights are printed to stdout. Artifacts are persisted to `~/.config/gimble/ros/snapshots/`.

### Local LLM (Ollama)

```bash
export GIMBLE_AI_ENDPOINT=http://localhost:11434/v1
export GIMBLE_AI_MODEL=llama3
export GIMBLE_AI_API_KEY=ollama

gim analyze ros2
gim chat ros2
```

### Verify persisted snapshots

After any `analyze` run:

```bash
ls ~/.config/gimble/ros/snapshots/
# 1741234567890000000.json  1741234572890000000.light.json  ...

cat ~/.config/gimble/ros/snapshots/$(ls -t ~/.config/gimble/ros/snapshots/*.json | head -1) | python3 -m json.tool | head -40
```

### Docker alternative

If ROS2 is running inside a Docker container instead of natively in WSL2:

```bash
gim analyze ros2 --container my-ros2-container
gim graph   ros2 --container my-ros2-container
gim chat    ros2 --container my-ros2-container
```

## Telemetry HTTP Server

The `cmd/telemetry/main.go` binary runs as an HTTP server on port 8001.

| Endpoint | Method | Description |
|---|---|---|
| `/health` | GET | Liveness check |
| `/graph` | GET | ROS2 node/topic/service graph |
| `/logs` | GET | Node log output |
| `/diagnostics` | GET | `ros2 doctor` + topic hz/bw |
| `/trace` | POST | Start a new trace session |
| `/analyze` | POST | Full system analysis (persists JSON artifacts) |
| `/chat` | POST | Multi-turn chat (accepts `{"question":"...", "session_id":"..."}`) |
| `/chat/refresh` | POST | Re-collect context for a session |
| `/chat/sessions` | GET | List active chat sessions |

### Chat HTTP example

```bash
# Start a conversation
curl -X POST http://localhost:8001/chat \
  -H "Content-Type: application/json" \
  -d '{"question": "What nodes are running?"}'

# Continue with the returned session_id
curl -X POST http://localhost:8001/chat \
  -H "Content-Type: application/json" \
  -d '{"question": "Any issues?", "session_id": "abc123..."}'

# Refresh context mid-conversation
curl -X POST http://localhost:8001/chat/refresh \
  -H "Content-Type: application/json" \
  -d '{"session_id": "abc123..."}'
```

## Snapshots & Ring Buffer

Collectors persist outputs as timestamped JSON to `~/.config/gimble/ros/snapshots/`:

- Full snapshots: `<unix_nanos>.json` — complete `ROSSystemContext`
- Light snapshots: `<unix_nanos>.light.json` — topology only (nodes, topics, services)

The store acts as a fixed-size ring buffer (default capacity: 100). Oldest files are evicted when the buffer is full.

## ROS2 Tracing

Gimble supports two trace parsing backends:

1. **babeltrace2** (preferred) — parses CTF binary traces from LTTng. Install: `apt install babeltrace2`
2. **Text fallback** — scans `.txt`/`.log` files in `~/.ros/tracing/` for callback events

To capture a trace:

```bash
gim trace ros2                    # starts an LTTng session
# ... run your test scenario ...
gim analyze ros2                  # will parse traces from ~/.ros/tracing/
```

## Isaac Sim Interop

Default FastDDS multicast discovery works across the Windows/WSL2 bridge.
No CycloneDDS XML or special DDS config is needed.

Requirements:
- `ROS_DOMAIN_ID=0` on both sides
- Windows firewall rule for UDP ports 7400-7420
- Isaac Sim launched via `isaac-sim.selector.bat` with `isaacsim.ros2.bridge` + `jazzy`

See your simulator or ROS2 bridge documentation for setup instructions.
