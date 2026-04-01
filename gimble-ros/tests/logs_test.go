package tests

import (
	"os"
	"path/filepath"
	"testing"

	"gimble.dev/gimble-ros/internal/ros"
)

func TestCollectNodeLogsMissingDirectory(t *testing.T) {
	tmp := t.TempDir()
	logs, err := ros.CollectNodeLogs(tmp)
	if err != nil {
		t.Fatalf("expected nil error, got %v", err)
	}
	if len(logs.Nodes) != 0 {
		t.Fatalf("expected no nodes, got %d", len(logs.Nodes))
	}
}

func TestCollectNodeLogsReadsLatest(t *testing.T) {
	tmp := t.TempDir()
	latest := filepath.Join(tmp, ".ros", "log", "latest")
	if err := os.MkdirAll(latest, 0o755); err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(latest, "perception_node-1.log")
	if err := os.WriteFile(path, []byte("error: crash\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	logs, err := ros.CollectNodeLogs(tmp)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if len(logs.Nodes) != 1 || logs.Nodes[0].Node != "perception_node" {
		t.Fatalf("unexpected logs: %+v", logs.Nodes)
	}
}
