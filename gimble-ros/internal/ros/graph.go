package ros

import (
	"context"
	"encoding/json"
	"sort"
	"strings"
	"time"
)

var graphCommandTimeout = 10 * time.Second

type TopicConnection struct {
	Name        string   `json:"name"`
	Publishers  []string `json:"publishers"`
	Subscribers []string `json:"subscribers"`
}

type NodeDetails struct {
	Name        string   `json:"name"`
	Publishers  []string `json:"publishers"`
	Subscribers []string `json:"subscribers"`
	Services    []string `json:"services"`
}

type SystemGraph struct {
	Nodes    []NodeDetails     `json:"nodes"`
	Topics   []TopicConnection `json:"topics"`
	Services []string          `json:"services"`
	Raw      map[string]string `json:"raw,omitempty"`
}

func CollectSystemGraph(ctx context.Context, runner Runner) (SystemGraph, error) {
	if runner == nil {
		runner = ExecRunner{}
	}

	graph := SystemGraph{Raw: map[string]string{}}

	nodeList, err := runGraphCommand(ctx, runner, "ros2", "node", "list")
	if err != nil {
		return graph, err
	}
	nodes := NonEmptyLines(nodeList)
	for _, node := range nodes {
		info, ierr := runGraphCommand(ctx, runner, "ros2", "node", "info", node)
		if ierr != nil {
			continue
		}
		graph.Raw["node_info:"+node] = info
		graph.Nodes = append(graph.Nodes, ParseNodeDetails(node, info))
	}

	topicList, err := runGraphCommand(ctx, runner, "ros2", "topic", "list")
	if err != nil {
		return graph, err
	}
	for _, topic := range NonEmptyLines(topicList) {
		info, ierr := runGraphCommand(ctx, runner, "ros2", "topic", "info", "-v", topic)
		if ierr != nil {
			continue
		}
		graph.Raw["topic_info:"+topic] = info
		graph.Topics = append(graph.Topics, ParseTopicInfo(topic, info))
	}

	svcList, err := runGraphCommand(ctx, runner, "ros2", "service", "list")
	if err != nil {
		return graph, err
	}
	graph.Services = NonEmptyLines(svcList)
	sort.Strings(graph.Services)

	return graph, nil
}

func (g SystemGraph) JSON() string {
	b, _ := json.MarshalIndent(g, "", "  ")
	return string(b)
}

// ParseNodeDetails parses ros2 node info output into NodeDetails. Exported for testing.
func ParseNodeDetails(name, info string) NodeDetails {
	d := NodeDetails{Name: name}
	section := ""
	for _, raw := range strings.Split(info, "\n") {
		line := strings.TrimSpace(raw)
		switch line {
		case "Publishers:":
			section = "pub"
			continue
		case "Subscribers:":
			section = "sub"
			continue
		case "Service Servers:", "Service Clients:":
			section = "svc"
			continue
		}
		if !strings.HasPrefix(line, "*") {
			continue
		}
		item := strings.TrimSpace(strings.TrimPrefix(line, "*"))
		item = strings.Split(item, "[")[0]
		item = strings.TrimSpace(item)
		switch section {
		case "pub":
			d.Publishers = append(d.Publishers, item)
		case "sub":
			d.Subscribers = append(d.Subscribers, item)
		case "svc":
			d.Services = append(d.Services, item)
		}
	}
	sort.Strings(d.Publishers)
	sort.Strings(d.Subscribers)
	sort.Strings(d.Services)
	return d
}

// ParseTopicInfo parses ros2 topic info -v output into TopicConnection. Exported for testing.
func ParseTopicInfo(name, info string) TopicConnection {
	t := TopicConnection{Name: name}
	section := ""
	for _, raw := range strings.Split(info, "\n") {
		line := strings.TrimSpace(raw)
		switch line {
		case "Publisher count:", "Publishers:":
			section = "pub"
			continue
		case "Subscription count:", "Subscriptions:":
			section = "sub"
			continue
		}
		if strings.HasPrefix(line, "Node name:") {
			node := strings.TrimSpace(strings.TrimPrefix(line, "Node name:"))
			switch section {
			case "pub":
				t.Publishers = append(t.Publishers, node)
			case "sub":
				t.Subscribers = append(t.Subscribers, node)
			}
		}
	}
	sort.Strings(t.Publishers)
	sort.Strings(t.Subscribers)
	return t
}

// NonEmptyLines returns non-empty trimmed lines from input. Exported for testing.
func NonEmptyLines(in string) []string {
	var out []string
	for _, line := range strings.Split(in, "\n") {
		line = strings.TrimSpace(line)
		if line != "" {
			out = append(out, line)
		}
	}
	return out
}

func runGraphCommand(ctx context.Context, runner Runner, name string, args ...string) (string, error) {
	tctx, cancel := WithTimeout(ctx, graphCommandTimeout)
	defer cancel()
	return runner.Run(tctx, name, args...)
}
