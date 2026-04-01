package ros

import (
	"context"
	"encoding/json"
	"strings"
	"time"
)

type Diagnostics struct {
	DoctorOutput string            `json:"doctor_output"`
	TopicHz      map[string]string `json:"topic_hz"`
	TopicBw      map[string]string `json:"topic_bw"`
	NodeInfo     map[string]string `json:"node_info"`
}

func CollectDiagnostics(ctx context.Context, runner Runner, topics []string, nodes []string) Diagnostics {
	if runner == nil {
		runner = ExecRunner{}
	}
	d := Diagnostics{
		TopicHz:  make(map[string]string),
		TopicBw:  make(map[string]string),
		NodeInfo: make(map[string]string),
	}
	tctx, cancel := WithTimeout(ctx, 5*time.Second)
	defer cancel()

	if out, err := runner.Run(tctx, "ros2", "doctor", "--report"); err == nil {
		d.DoctorOutput = out
	}
	for _, topic := range topics {
		if strings.TrimSpace(topic) == "" {
			continue
		}
		if out, err := runner.Run(tctx, "ros2", "topic", "hz", topic, "-w", "5"); err == nil {
			d.TopicHz[topic] = out
		}
		if out, err := runner.Run(tctx, "ros2", "topic", "bw", topic, "-w", "5"); err == nil {
			d.TopicBw[topic] = out
		}
	}
	for _, node := range nodes {
		if strings.TrimSpace(node) == "" {
			continue
		}
		if out, err := runner.Run(tctx, "ros2", "node", "info", node); err == nil {
			d.NodeInfo[node] = out
		}
	}
	return d
}

func (d Diagnostics) JSON() string {
	b, _ := json.MarshalIndent(d, "", "  ")
	return string(b)
}
