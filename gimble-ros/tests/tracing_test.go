package tests

import (
	"strings"
	"testing"

	"gimble.dev/gimble-ros/internal/ros"
)

func TestParseBabeltrace2Output_CallbackPairs(t *testing.T) {
	output := strings.Join([]string{
		`[10:00:01.000000000] (+0.000000001) host ros2:rclcpp_callback_start: { node = "nav_node", callback = "0x1234" }`,
		`[10:00:01.005000000] (+0.005000000) host ros2:rclcpp_callback_end: { node = "nav_node", callback = "0x1234" }`,
	}, "\n")

	spans := ros.ParseBabeltrace2Output(output)
	if len(spans) != 1 {
		t.Fatalf("expected 1 span, got %d", len(spans))
	}
	if spans[0].Duration != 5 {
		t.Fatalf("expected 5ms duration, got %d", spans[0].Duration)
	}
	if spans[0].Node != "nav_node" {
		t.Fatalf("expected node nav_node, got %s", spans[0].Node)
	}
}

func TestParseBabeltrace2Output_Publish(t *testing.T) {
	output := `[10:00:02.000000000] (+0.000000001) host ros2:rclcpp_publish: { node = "cam_node", topic_name = "/image_raw" }`

	spans := ros.ParseBabeltrace2Output(output)
	if len(spans) != 1 {
		t.Fatalf("expected 1 span, got %d", len(spans))
	}
	if !strings.Contains(spans[0].Name, "publish") {
		t.Fatalf("expected publish in name, got %s", spans[0].Name)
	}
	if !strings.Contains(spans[0].Name, "/image_raw") {
		t.Fatalf("expected /image_raw in name, got %s", spans[0].Name)
	}
}

func TestParseBabeltrace2Output_SubscriptionInit(t *testing.T) {
	output := `[10:00:03.000000000] (+0.000000001) host ros2:rcl_subscription_init: { node = "ctrl_node", topic_name = "/cmd_vel" }`

	spans := ros.ParseBabeltrace2Output(output)
	if len(spans) != 1 {
		t.Fatalf("expected 1 span, got %d", len(spans))
	}
	if !strings.Contains(spans[0].Name, "sub_init") {
		t.Fatalf("expected sub_init in name, got %s", spans[0].Name)
	}
}

func TestParseBabeltrace2Output_UnpairedStart(t *testing.T) {
	output := `[10:00:04.000000000] (+0.000000001) host ros2:rclcpp_callback_start: { node = "orphan_node", callback = "0x5678" }`

	spans := ros.ParseBabeltrace2Output(output)
	if len(spans) != 1 {
		t.Fatalf("expected 1 span from unpaired start, got %d", len(spans))
	}
	if spans[0].Duration != 0 {
		t.Fatalf("expected 0 duration for unpaired, got %d", spans[0].Duration)
	}
}

func TestParseBabeltrace2Output_Empty(t *testing.T) {
	spans := ros.ParseBabeltrace2Output("")
	if len(spans) != 0 {
		t.Fatalf("expected 0 spans, got %d", len(spans))
	}
}

func TestParseTraceTimestamp(t *testing.T) {
	ts := ros.ParseTraceTimestamp(`[10:30:45.123456789] (+0.000000001) host ros2:something: {}`)
	hours := ts.Hours()
	if hours < 10.5 || hours > 10.52 {
		t.Fatalf("unexpected parsed time: %v", ts)
	}
}

func TestBuildCallbackName(t *testing.T) {
	tests := []struct {
		node, callback, expected string
	}{
		{"", "", "callback"},
		{"nav", "", "nav_callback"},
		{"nav", "0x1234", "nav_callback_0x1234"},
		{"", "0x1234", "callback_0x1234"},
	}
	for _, tt := range tests {
		got := ros.BuildCallbackName(tt.node, tt.callback)
		if got != tt.expected {
			t.Errorf("BuildCallbackName(%q, %q) = %q, want %q", tt.node, tt.callback, got, tt.expected)
		}
	}
}
