package ros

import (
	"context"
	"fmt"
	"strings"
	"testing"
	"time"
)

type delayedGraphRunner struct {
	delay  time.Duration
	output map[string]string
}

func (r delayedGraphRunner) Run(ctx context.Context, name string, args ...string) (string, error) {
	select {
	case <-time.After(r.delay):
	case <-ctx.Done():
		return "", ctx.Err()
	}
	key := strings.Join(append([]string{name}, args...), " ")
	if out, ok := r.output[key]; ok {
		return out, nil
	}
	return "", fmt.Errorf("unexpected command: %s", key)
}

func TestCollectSystemGraph_UsesPerCommandTimeout(t *testing.T) {
	old := graphCommandTimeout
	graphCommandTimeout = 20 * time.Millisecond
	t.Cleanup(func() { graphCommandTimeout = old })

	runner := delayedGraphRunner{
		delay: 12 * time.Millisecond,
		output: map[string]string{
			"ros2 node list": "/talker\n/listener",
			"ros2 node info /talker": `Publishers:
  * /chatter [std_msgs/msg/String]
Subscribers:
  * /parameter_events [rcl_interfaces/msg/ParameterEvent]
Service Servers:
  * /talker/get_parameters`,
			"ros2 node info /listener": `Publishers:
  * /parameter_events [rcl_interfaces/msg/ParameterEvent]
Subscribers:
  * /chatter [std_msgs/msg/String]
Service Servers:
  * /listener/get_parameters`,
			"ros2 topic list": "/chatter",
			"ros2 topic info -v /chatter": `Publisher count:
Publishers:
  Node name: /talker
Subscription count:
Subscriptions:
  Node name: /listener`,
			"ros2 service list": "/talker/get_parameters\n/listener/get_parameters",
		},
	}

	graph, err := CollectSystemGraph(context.Background(), runner)
	if err != nil {
		t.Fatalf("CollectSystemGraph returned error: %v", err)
	}
	if len(graph.Nodes) != 2 {
		t.Fatalf("expected 2 nodes, got %d", len(graph.Nodes))
	}
	if len(graph.Topics) != 1 {
		t.Fatalf("expected 1 topic, got %d", len(graph.Topics))
	}
	if len(graph.Services) != 2 {
		t.Fatalf("expected 2 services, got %d", len(graph.Services))
	}
}
