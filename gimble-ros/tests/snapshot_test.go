package tests

import (
	"os"
	"testing"
	"time"

	"gimble.dev/gimble-ros/chat/tools"
	"gimble.dev/gimble-ros/internal/ros"
)

func TestSnapshotStore_PushAndLoad(t *testing.T) {
	dir := t.TempDir()
	store := &tools.SnapshotStore{Dir: dir, Capacity: 5}

	for i := 0; i < 3; i++ {
		err := store.Push(tools.TimestampedSnapshot{
			CollectedAt: time.Now().Add(time.Duration(i) * time.Second),
			Context: tools.ROSSystemContext{
				Nodes: []ros.NodeDetails{{Name: "/node_" + string(rune('a'+i))}},
			},
		})
		if err != nil {
			t.Fatal(err)
		}
	}

	all, err := store.LoadAll()
	if err != nil {
		t.Fatal(err)
	}
	if len(all) != 3 {
		t.Fatalf("expected 3 snapshots, got %d", len(all))
	}

	last, err := store.LoadLast(1)
	if err != nil {
		t.Fatal(err)
	}
	if len(last) != 1 {
		t.Fatalf("expected 1 snapshot, got %d", len(last))
	}
}

func TestSnapshotStore_Eviction(t *testing.T) {
	dir := t.TempDir()
	store := &tools.SnapshotStore{Dir: dir, Capacity: 3}

	for i := 0; i < 5; i++ {
		err := store.Push(tools.TimestampedSnapshot{
			CollectedAt: time.Now().Add(time.Duration(i) * time.Millisecond),
			Context:     tools.ROSSystemContext{},
		})
		if err != nil {
			t.Fatal(err)
		}
		time.Sleep(time.Millisecond)
	}

	entries, err := os.ReadDir(dir)
	if err != nil {
		t.Fatal(err)
	}
	count := 0
	for _, e := range entries {
		if !e.IsDir() {
			count++
		}
	}
	if count > 3 {
		t.Fatalf("expected at most 3 files after eviction, got %d", count)
	}
}

func TestSnapshotStore_LightSnapshots(t *testing.T) {
	dir := t.TempDir()
	store := &tools.SnapshotStore{Dir: dir, Capacity: 10}

	err := store.PushLight(tools.LightSnapshot{
		CollectedAt: time.Now(),
		Nodes:       []string{"/a", "/b"},
		Topics:      []string{"/t1"},
		Services:    []string{"/s1"},
	})
	if err != nil {
		t.Fatal(err)
	}

	lights, err := store.LoadAllLight()
	if err != nil {
		t.Fatal(err)
	}
	if len(lights) != 1 {
		t.Fatalf("expected 1 light snapshot, got %d", len(lights))
	}
	if len(lights[0].Nodes) != 2 {
		t.Fatalf("expected 2 nodes, got %d", len(lights[0].Nodes))
	}

	full, err := store.LoadAll()
	if err != nil {
		t.Fatal(err)
	}
	if len(full) != 0 {
		t.Fatalf("expected 0 full snapshots, got %d", len(full))
	}
}

func TestSnapshotStore_Latest(t *testing.T) {
	dir := t.TempDir()
	store := &tools.SnapshotStore{Dir: dir, Capacity: 10}

	latest, err := store.Latest()
	if err != nil {
		t.Fatal(err)
	}
	if latest != nil {
		t.Fatal("expected nil latest on empty store")
	}

	_ = store.Push(tools.TimestampedSnapshot{
		CollectedAt: time.Now(),
		Context:     tools.ROSSystemContext{Nodes: []ros.NodeDetails{{Name: "/first"}}},
	})
	time.Sleep(time.Millisecond)
	_ = store.Push(tools.TimestampedSnapshot{
		CollectedAt: time.Now(),
		Context:     tools.ROSSystemContext{Nodes: []ros.NodeDetails{{Name: "/second"}}},
	})

	latest, err = store.Latest()
	if err != nil {
		t.Fatal(err)
	}
	if latest == nil || len(latest.Context.Nodes) == 0 {
		t.Fatal("expected non-empty latest")
	}
	if latest.Context.Nodes[0].Name != "/second" {
		t.Fatalf("expected /second, got %s", latest.Context.Nodes[0].Name)
	}
}
