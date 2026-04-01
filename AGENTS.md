# Gimble

## Repository structure

- `gimble-ros/` — ROS2 context collection, CLI (`gim`), telemetry HTTP server
- `go.work` — Go workspace (use ./gimble-ros)
- `scripts/` — packaging (package-deb.sh, apt/build-repo.sh, apt/sign-repo.sh)

## Agent roles

- **Cursor agent** (`.cursor/rules/`): Integration, Go code, CLI, HTTP API
- **Codex agent** (`.codex/rules/`): Release, packaging, git tagging, changelog

## Release process

1. Run local validation: `gim analyze ros2`, `gim graph ros2`, `gim logs ros2`, `gim trace ros2`
2. Tag: `git tag v0.1.0 && git push origin v0.1.0`
3. GitHub Actions builds .deb, publishes APT repo to gh-pages, creates GitHub Release

## CI

- **sanity**: unit tests + build (no ROS2)
- **integration**: ROS2 Docker container with demo nodes; runs `gim graph` and `gim analyze` via `--container`

## Build

```bash
make build          # gim + telemetry to gimble-ros/
make build-linux    # Linux amd64/arm64 to dist/
make package-deb    # .deb packages to dist/
```
