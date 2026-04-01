# Gimble Tests

Quick sanity checks and ROS2 integration tests that run on CI.

## Structure

- **Unit tests** live in each `gimble-*` package (e.g. `gimble-ros/chat/tools/*_test.go`)
- **tests/** orchestrates running each package's test suite

New packages are picked up automatically — any `gimble-*` directory is tested.

## What runs

### Sanity (no ROS2 required)

- **Per-package unit tests** — `go test ./gimble-ros/...`, `go test ./gimble-sim/...`, etc.
- **Build** — `make build` (verifies binaries compile)

### Integration (requires Docker)

- Builds a ROS2 Docker container from `gimble-ros/docker/Dockerfile` (demo nodes: talker/listener)
- Runs `gim graph ros2 --container` and `gim analyze ros2 --container` against it
- Asserts nodes and topics are discovered
- Verifies a system context snapshot file is written to `~/.config/gimble/ros/snapshots/`

## Run locally

### Sanity

From repo root:

```bash
./tests/sanity.sh
```

Or via Makefile:

```bash
make sanity
```

### Integration

Requires Docker. From repo root:

```bash
./tests/integration.sh
```

## CI

The `sanity` workflow runs on push and pull requests. See `.github/workflows/sanity.yml`.

- **sanity** job: unit tests + build
- **integration** job: ROS2 Docker integration tests (runs after sanity)
