#!/usr/bin/env bash
# Sanity tests for CI. No ROS2 required.
set -euo pipefail

cd "$(dirname "$0")/.."

for pkg in gimble-*/; do
  pkg="${pkg%/}"
  echo "==> Running tests for $pkg..."
  # Run tests package (gimble-ros/tests); fallback to full tree if no tests/ dir
  if [[ -d "$pkg/tests" ]]; then
    go test ./$pkg/tests
  else
    go test ./$pkg/...
  fi
done

echo "==> Verifying build..."
make build

echo "==> Sanity checks passed"
