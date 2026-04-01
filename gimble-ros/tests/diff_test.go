package tests

import (
	"strings"
	"testing"

	"gimble.dev/gimble-ros/chat/tools"
	"gimble.dev/gimble-ros/internal/ros"
)

func TestDiffSnapshots_NoChanges(t *testing.T) {
	ctx := tools.ROSSystemContext{
		Nodes:    []ros.NodeDetails{{Name: "/a"}},
		Topics:   []ros.TopicConnection{{Name: "/t1", Publishers: []string{"/a"}, Subscribers: []string{"/a"}}},
		Services: []string{"/s1"},
	}
	diff := tools.DiffSnapshots(ctx, ctx)
	if !diff.IsEmpty() {
		t.Fatal("expected empty diff for identical contexts")
	}
	summary := diff.Summary()
	if !strings.Contains(summary, "No changes") {
		t.Fatalf("unexpected summary: %s", summary)
	}
}

func TestDiffSnapshots_NodeAddedRemoved(t *testing.T) {
	prev := tools.ROSSystemContext{
		Nodes: []ros.NodeDetails{{Name: "/a"}, {Name: "/b"}},
	}
	curr := tools.ROSSystemContext{
		Nodes: []ros.NodeDetails{{Name: "/b"}, {Name: "/c"}},
	}
	diff := tools.DiffSnapshots(prev, curr)
	if len(diff.NodesAdded) != 1 || diff.NodesAdded[0] != "/c" {
		t.Fatalf("expected /c added, got %v", diff.NodesAdded)
	}
	if len(diff.NodesRemoved) != 1 || diff.NodesRemoved[0] != "/a" {
		t.Fatalf("expected /a removed, got %v", diff.NodesRemoved)
	}
}

func TestDiffSnapshots_TopicAddedRemoved(t *testing.T) {
	prev := tools.ROSSystemContext{
		Topics: []ros.TopicConnection{
			{Name: "/cmd_vel", Publishers: []string{"/nav"}, Subscribers: []string{"/base"}},
		},
	}
	curr := tools.ROSSystemContext{
		Topics: []ros.TopicConnection{
			{Name: "/odom", Publishers: []string{"/base"}, Subscribers: []string{"/nav"}},
		},
	}
	diff := tools.DiffSnapshots(prev, curr)
	if len(diff.TopicsAdded) != 1 || diff.TopicsAdded[0] != "/odom" {
		t.Fatalf("expected /odom added, got %v", diff.TopicsAdded)
	}
	if len(diff.TopicsRemoved) != 1 || diff.TopicsRemoved[0] != "/cmd_vel" {
		t.Fatalf("expected /cmd_vel removed, got %v", diff.TopicsRemoved)
	}
}

func TestDiffSnapshots_PubSubChange(t *testing.T) {
	prev := tools.ROSSystemContext{
		Topics: []ros.TopicConnection{
			{Name: "/t1", Publishers: []string{"/a"}, Subscribers: []string{"/b"}},
		},
	}
	curr := tools.ROSSystemContext{
		Topics: []ros.TopicConnection{
			{Name: "/t1", Publishers: []string{"/a", "/c"}, Subscribers: []string{"/b"}},
		},
	}
	diff := tools.DiffSnapshots(prev, curr)
	if len(diff.PubSubChanges) != 1 {
		t.Fatalf("expected 1 pubsub change, got %d", len(diff.PubSubChanges))
	}
	c := diff.PubSubChanges[0]
	if c.PubsBefore != 1 || c.PubsAfter != 2 {
		t.Fatalf("expected pubs 1->2, got %d->%d", c.PubsBefore, c.PubsAfter)
	}
}

func TestDiffSnapshots_NewErrors(t *testing.T) {
	prev := tools.ROSSystemContext{
		Logs: ros.LogCollection{
			Nodes: []ros.NodeLog{{Node: "/nav", Logs: []string{"info: started"}}},
		},
	}
	curr := tools.ROSSystemContext{
		Logs: ros.LogCollection{
			Nodes: []ros.NodeLog{
				{Node: "/nav", Logs: []string{"info: started", "error: collision detected"}},
			},
		},
	}
	diff := tools.DiffSnapshots(prev, curr)
	if len(diff.NewErrors) != 1 {
		t.Fatalf("expected 1 new error, got %d", len(diff.NewErrors))
	}
	if !strings.Contains(diff.NewErrors[0], "collision") {
		t.Fatalf("expected collision error, got: %s", diff.NewErrors[0])
	}
}

func TestDiffSnapshots_HzDrift(t *testing.T) {
	prev := tools.ROSSystemContext{
		SystemMetrics: ros.Diagnostics{
			TopicHz: map[string]string{"/scan": "10.0 Hz"},
		},
	}
	curr := tools.ROSSystemContext{
		SystemMetrics: ros.Diagnostics{
			TopicHz: map[string]string{"/scan": "5.2 Hz"},
		},
	}
	diff := tools.DiffSnapshots(prev, curr)
	if len(diff.HzDrift) != 1 {
		t.Fatalf("expected 1 hz drift, got %d", len(diff.HzDrift))
	}
	if diff.HzDrift[0].Before != "10.0 Hz" || diff.HzDrift[0].After != "5.2 Hz" {
		t.Fatalf("unexpected drift: %+v", diff.HzDrift[0])
	}
}

func TestDiffSnapshots_SummaryFormat(t *testing.T) {
	prev := tools.ROSSystemContext{
		Nodes: []ros.NodeDetails{{Name: "/a"}},
	}
	curr := tools.ROSSystemContext{
		Nodes: []ros.NodeDetails{{Name: "/a"}, {Name: "/b"}},
	}
	diff := tools.DiffSnapshots(prev, curr)
	summary := diff.Summary()
	if !strings.Contains(summary, "Nodes Added") {
		t.Fatalf("summary missing 'Nodes Added': %s", summary)
	}
	if !strings.Contains(summary, "`/b`") {
		t.Fatalf("summary missing /b: %s", summary)
	}
}
