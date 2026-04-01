package ros

import (
	"context"
	"os"
	"strings"
	"time"
)

const topicSampleTimeout = 3 * time.Second

// TopicsToSample returns the list of topics to sample from environment variables.
// Precedence: GIMBLE_TOPIC_SAMPLES (comma-separated) > GIMBLE_JOINT_TOPIC.
// Returns nil if neither is set.
func TopicsToSample() []string {
	if v := os.Getenv("GIMBLE_TOPIC_SAMPLES"); v != "" {
		var out []string
		for _, t := range strings.Split(v, ",") {
			t = strings.TrimSpace(t)
			if t != "" {
				out = append(out, t)
			}
		}
		return out
	}
	if v := os.Getenv("GIMBLE_JOINT_TOPIC"); v != "" {
		return []string{strings.TrimSpace(v)}
	}
	return nil
}

// CollectTopicSamples runs `ros2 topic echo --once` for each topic and returns
// topic -> raw YAML message. Empty string on timeout or error. Skips empty topic names.
func CollectTopicSamples(ctx context.Context, runner Runner, topics []string) map[string]string {
	if runner == nil {
		runner = ExecRunner{}
	}
	out := make(map[string]string)
	for _, topic := range topics {
		topic = strings.TrimSpace(topic)
		if topic == "" {
			continue
		}
		tctx, cancel := WithTimeout(ctx, topicSampleTimeout)
		sample, err := runner.Run(tctx, "ros2", "topic", "echo", topic, "--once")
		cancel()
		if err == nil && sample != "" {
			out[topic] = sample
		}
	}
	return out
}
