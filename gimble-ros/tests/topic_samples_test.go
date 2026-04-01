package tests

import (
	"context"
	"reflect"
	"testing"

	"gimble.dev/gimble-ros/internal/ros"
)

func TestTopicsToSample(t *testing.T) {
	t.Run("unset returns nil", func(t *testing.T) {
		t.Setenv("GIMBLE_TOPIC_SAMPLES", "")
		t.Setenv("GIMBLE_JOINT_TOPIC", "")
		got := ros.TopicsToSample()
		if got != nil {
			t.Errorf("TopicsToSample() = %v, want nil", got)
		}
	})

	t.Run("GIMBLE_TOPIC_SAMPLES comma-separated", func(t *testing.T) {
		t.Setenv("GIMBLE_TOPIC_SAMPLES", "/joint_states,/cmd_vel")
		t.Setenv("GIMBLE_JOINT_TOPIC", "")
		got := ros.TopicsToSample()
		want := []string{"/joint_states", "/cmd_vel"}
		if !reflect.DeepEqual(got, want) {
			t.Errorf("TopicsToSample() = %v, want %v", got, want)
		}
	})

	t.Run("GIMBLE_TOPIC_SAMPLES trims spaces", func(t *testing.T) {
		t.Setenv("GIMBLE_TOPIC_SAMPLES", " /foo , /bar ")
		t.Setenv("GIMBLE_JOINT_TOPIC", "")
		got := ros.TopicsToSample()
		want := []string{"/foo", "/bar"}
		if !reflect.DeepEqual(got, want) {
			t.Errorf("TopicsToSample() = %v, want %v", got, want)
		}
	})

	t.Run("GIMBLE_TOPIC_SAMPLES skips empty", func(t *testing.T) {
		t.Setenv("GIMBLE_TOPIC_SAMPLES", "/a,,/b,")
		t.Setenv("GIMBLE_JOINT_TOPIC", "")
		got := ros.TopicsToSample()
		want := []string{"/a", "/b"}
		if !reflect.DeepEqual(got, want) {
			t.Errorf("TopicsToSample() = %v, want %v", got, want)
		}
	})

	t.Run("GIMBLE_JOINT_TOPIC when GIMBLE_TOPIC_SAMPLES unset", func(t *testing.T) {
		t.Setenv("GIMBLE_TOPIC_SAMPLES", "")
		t.Setenv("GIMBLE_JOINT_TOPIC", "/joint_states")
		got := ros.TopicsToSample()
		want := []string{"/joint_states"}
		if !reflect.DeepEqual(got, want) {
			t.Errorf("TopicsToSample() = %v, want %v", got, want)
		}
	})

	t.Run("GIMBLE_TOPIC_SAMPLES overrides GIMBLE_JOINT_TOPIC", func(t *testing.T) {
		t.Setenv("GIMBLE_TOPIC_SAMPLES", "/foo")
		t.Setenv("GIMBLE_JOINT_TOPIC", "/joint_states")
		got := ros.TopicsToSample()
		want := []string{"/foo"}
		if !reflect.DeepEqual(got, want) {
			t.Errorf("TopicsToSample() = %v, want %v (GIMBLE_TOPIC_SAMPLES should take precedence)", got, want)
		}
	})
}

func TestCollectTopicSamples_EmptyTopics(t *testing.T) {
	ctx := context.Background()
	got := ros.CollectTopicSamples(ctx, nil, []string{"", "  ", ""})
	if len(got) != 0 {
		t.Errorf("CollectTopicSamples with empty topics = %v, want empty map", got)
	}
}
