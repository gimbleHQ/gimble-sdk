package ros

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"testing"
)

type mapGraphRunner struct {
	output map[string]string
	errs   map[string]error
}

func (r mapGraphRunner) Run(_ context.Context, name string, args ...string) (string, error) {
	key := strings.Join(append([]string{name}, args...), " ")
	if err, ok := r.errs[key]; ok {
		return "", err
	}
	if out, ok := r.output[key]; ok {
		return out, nil
	}
	return "", fmt.Errorf("unexpected command: %s", key)
}

func TestCollectSystemGraph_ReturnsErrorWhenTopicListFails(t *testing.T) {
	errTopic := errors.New("topic list failed")
	runner := mapGraphRunner{
		output: map[string]string{
			"ros2 node list":         "/talker",
			"ros2 node info /talker": "Publishers:\n  * /chatter [std_msgs/msg/String]",
			"ros2 service list":      "/talker/get_parameters",
		},
		errs: map[string]error{
			"ros2 topic list": errTopic,
		},
	}

	_, err := CollectSystemGraph(context.Background(), runner)
	if !errors.Is(err, errTopic) {
		t.Fatalf("expected topic list error %v, got %v", errTopic, err)
	}
}

func TestCollectSystemGraph_ReturnsErrorWhenServiceListFails(t *testing.T) {
	errSvc := errors.New("service list failed")
	runner := mapGraphRunner{
		output: map[string]string{
			"ros2 node list":              "/talker",
			"ros2 node info /talker":      "Publishers:\n  * /chatter [std_msgs/msg/String]",
			"ros2 topic list":             "/chatter",
			"ros2 topic info -v /chatter": "Publisher count:\nPublishers:\n  Node name: /talker",
		},
		errs: map[string]error{
			"ros2 service list": errSvc,
		},
	}

	_, err := CollectSystemGraph(context.Background(), runner)
	if !errors.Is(err, errSvc) {
		t.Fatalf("expected service list error %v, got %v", errSvc, err)
	}
}
