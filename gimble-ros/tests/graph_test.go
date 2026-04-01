package tests

import (
	"reflect"
	"testing"

	"gimble.dev/gimble-ros/internal/ros"
)

func TestNonEmptyLines(t *testing.T) {
	tests := []struct {
		in   string
		want []string
	}{
		{"", nil},
		{"  \n\n  ", nil},
		{"a", []string{"a"}},
		{"a\nb", []string{"a", "b"}},
		{" a \n  b  \n\n c ", []string{"a", "b", "c"}},
	}
	for _, tt := range tests {
		got := ros.NonEmptyLines(tt.in)
		if !reflect.DeepEqual(got, tt.want) {
			t.Errorf("NonEmptyLines(%q) = %v, want %v", tt.in, got, tt.want)
		}
	}
}

func TestParseNodeDetails(t *testing.T) {
	info := `Node name: /talker
Publishers:
  * /chatter [std_msgs/msg/String]
Subscribers:
  * /chatter [std_msgs/msg/String]
Service Servers:
  * /talker/get_parameters
Service Clients:
  * /talker/set_parameters`

	got := ros.ParseNodeDetails("/talker", info)
	if got.Name != "/talker" {
		t.Errorf("Name = %q, want /talker", got.Name)
	}
	if !reflect.DeepEqual(got.Publishers, []string{"/chatter"}) {
		t.Errorf("Publishers = %v, want [/chatter]", got.Publishers)
	}
	if !reflect.DeepEqual(got.Subscribers, []string{"/chatter"}) {
		t.Errorf("Subscribers = %v, want [/chatter]", got.Subscribers)
	}
	if len(got.Services) != 2 {
		t.Errorf("Services = %v, want 2 items", got.Services)
	}
}

func TestParseNodeDetails_EmptyInfo(t *testing.T) {
	got := ros.ParseNodeDetails("/foo", "")
	if got.Name != "/foo" {
		t.Errorf("Name = %q, want /foo", got.Name)
	}
	if len(got.Publishers) != 0 || len(got.Subscribers) != 0 || len(got.Services) != 0 {
		t.Errorf("expected empty slices, got %+v", got)
	}
}

func TestParseTopicInfo(t *testing.T) {
	info := `Type: std_msgs/msg/String
Publisher count: 1
Publishers:
  Node name: /talker
Subscription count: 1
Subscriptions:
  Node name: /listener`

	got := ros.ParseTopicInfo("/chatter", info)
	if got.Name != "/chatter" {
		t.Errorf("Name = %q, want /chatter", got.Name)
	}
	if !reflect.DeepEqual(got.Publishers, []string{"/talker"}) {
		t.Errorf("Publishers = %v, want [/talker]", got.Publishers)
	}
	if !reflect.DeepEqual(got.Subscribers, []string{"/listener"}) {
		t.Errorf("Subscribers = %v, want [/listener]", got.Subscribers)
	}
}

func TestParseTopicInfo_EmptyInfo(t *testing.T) {
	got := ros.ParseTopicInfo("/foo", "")
	if got.Name != "/foo" {
		t.Errorf("Name = %q, want /foo", got.Name)
	}
	if len(got.Publishers) != 0 || len(got.Subscribers) != 0 {
		t.Errorf("expected empty slices, got %+v", got)
	}
}

func TestSystemGraph_JSON(t *testing.T) {
	g := ros.SystemGraph{
		Nodes:  []ros.NodeDetails{{Name: "/node1"}},
		Topics: []ros.TopicConnection{{Name: "/topic1"}},
	}
	json := g.JSON()
	if json == "" {
		t.Fatal("JSON() returned empty string")
	}
	if len(json) < 20 {
		t.Errorf("JSON too short: %q", json)
	}
}
