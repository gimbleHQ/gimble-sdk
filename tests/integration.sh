#!/usr/bin/env bash
# Integration tests: run gim against a ROS2 Docker container with demo nodes.
# Requires Docker. Used by CI and can be run locally: ./tests/integration.sh
set -euo pipefail

# Container runs ROS2 demo_nodes_cpp (talker/listener). Name reflects its purpose.
CONTAINER_NAME="gimble-ros2-integration"
IMAGE_NAME="gimble-ros2-demo"
SCRIPT_DIR="$(cd "$(dirname "$0")" && pwd)"
REPO_ROOT="$(cd "$SCRIPT_DIR/.." && pwd)"

cleanup() {
  docker stop "$CONTAINER_NAME" >/dev/null 2>&1 || true
  docker rm "$CONTAINER_NAME" >/dev/null 2>&1 || true
}

print_debug_info() {
  echo "==> Debug: container status"
  docker ps -a --filter "name=$CONTAINER_NAME" || true
  echo "==> Debug: container logs"
  docker logs "$CONTAINER_NAME" 2>/dev/null || true
}
on_error() {
  echo "ERROR: integration script failed at line $1"
  print_debug_info
}
trap 'on_error $LINENO' ERR
trap cleanup EXIT

cd "$REPO_ROOT"

echo "==> Ensuring no stale container with same name exists..."
docker rm -f "$CONTAINER_NAME" 2>/dev/null || true

echo "==> Building ROS2 demo image..."
docker build -t "$IMAGE_NAME" -f gimble-ros/docker/Dockerfile .

echo "==> Starting ROS2 container..."
docker run -d --name "$CONTAINER_NAME" "$IMAGE_NAME"

if [[ "$(docker inspect -f '{{.State.Running}}' "$CONTAINER_NAME" 2>/dev/null || echo false)" != "true" ]]; then
  echo "ERROR: ROS2 container is not running"
  print_debug_info
  exit 1
fi

echo "==> Waiting for ROS2 nodes to start..."
for i in {1..30}; do
  if docker exec "$CONTAINER_NAME" ros2 node list 2>/dev/null | grep -q "/talker"; then
    echo "    Nodes ready after ${i}s"
    break
  fi
  if [[ $i -eq 30 ]]; then
    echo "ERROR: /talker node did not appear within 30s"
    docker exec "$CONTAINER_NAME" ros2 node list 2>/dev/null || true
    print_debug_info
    exit 1
  fi
  sleep 1
done

echo "==> Waiting for /chatter topic to become available..."
for i in {1..30}; do
  if docker exec "$CONTAINER_NAME" ros2 topic list 2>/dev/null | grep -q "^/chatter$"; then
    echo "    Topic ready after ${i}s"
    break
  fi
  if [[ $i -eq 30 ]]; then
    echo "ERROR: /chatter topic did not appear within 30s"
    docker exec "$CONTAINER_NAME" ros2 topic list 2>/dev/null || true
    print_debug_info
    exit 1
  fi
  sleep 1
done

echo "==> Building gim..."
make build

echo "==> Running gim graph ros2 --container $CONTAINER_NAME..."
GRAPH_JSON=""
for i in {1..5}; do
  GRAPH_JSON=$(./gimble-ros/gim graph ros2 --container "$CONTAINER_NAME" 2>/dev/null || true)

  if echo "$GRAPH_JSON" | jq -e . >/dev/null; then
    NODE_COUNT=$(echo "$GRAPH_JSON" | jq -r '.nodes | length')
    TOPIC_COUNT=$(echo "$GRAPH_JSON" | jq -r '.topics | length')
    if [[ "$NODE_COUNT" -ge 1 && "$TOPIC_COUNT" -ge 1 ]]; then
      break
    fi
  fi

  if [[ $i -lt 5 ]]; then
    echo "    Graph not ready yet (attempt $i/5), retrying..."
    sleep 2
  fi
done

if ! echo "$GRAPH_JSON" | jq -e . >/dev/null; then
  echo "ERROR: gim graph did not return valid JSON"
  echo "$GRAPH_JSON"
  exit 1
fi

echo "==> Verifying graph output..."
NODE_COUNT=$(echo "$GRAPH_JSON" | jq -r '.nodes | length')
TOPIC_COUNT=$(echo "$GRAPH_JSON" | jq -r '.topics | length')

if [[ "$NODE_COUNT" -lt 1 ]]; then
  echo "ERROR: Expected at least 1 node, got $NODE_COUNT"
  echo "$GRAPH_JSON" | jq .
  exit 1
fi

if [[ "$TOPIC_COUNT" -lt 1 ]]; then
  echo "ERROR: Expected at least 1 topic, got $TOPIC_COUNT"
  echo "$GRAPH_JSON" | jq .
  exit 1
fi

echo "    Found $NODE_COUNT node(s), $TOPIC_COUNT topic(s)"

echo "==> Running gim analyze ros2 --container $CONTAINER_NAME..."
ANALYZE_OUT=$(GIMBLE_AI_API_KEY= ./gimble-ros/gim analyze ros2 --container "$CONTAINER_NAME" 2>&1)

if [[ -z "$ANALYZE_OUT" ]]; then
  echo "ERROR: gim analyze produced no output"
  exit 1
fi

if ! echo "$ANALYZE_OUT" | grep -q '"nodes"'; then
  echo "ERROR: gim analyze output missing nodes"
  echo "$ANALYZE_OUT"
  exit 1
fi

if ! echo "$ANALYZE_OUT" | grep -q '"topics"'; then
  echo "ERROR: gim analyze output missing topics"
  echo "$ANALYZE_OUT"
  exit 1
fi

echo "==> Verifying system context snapshot file was written..."
# gim analyze persists to ~/.config/gimble/ros/snapshots/; use temp HOME for isolation
export HOME=$(mktemp -d)
SNAPSHOT_DIR="$HOME/.config/gimble/ros/snapshots"
# Re-run analyze to write snapshot in our isolated dir
./gimble-ros/gim analyze ros2 --container "$CONTAINER_NAME" >/dev/null 2>&1
FULL_SNAPSHOTS=$(find "$SNAPSHOT_DIR" -maxdepth 1 -name "*.json" ! -name "*.light.json" 2>/dev/null | wc -l)
if [[ "$FULL_SNAPSHOTS" -lt 1 ]]; then
  echo "ERROR: Expected at least 1 snapshot file in $SNAPSHOT_DIR, got $FULL_SNAPSHOTS"
  ls -la "$SNAPSHOT_DIR" 2>/dev/null || true
  exit 1
fi
echo "    Found $FULL_SNAPSHOTS snapshot file(s)"

echo "==> Integration tests passed"
