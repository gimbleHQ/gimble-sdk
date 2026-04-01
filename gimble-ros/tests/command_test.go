package tests

import (
	"context"
	"testing"
	"time"

	"gimble.dev/gimble-ros/internal/ros"
)

func TestShellescape(t *testing.T) {
	tests := []struct {
		in   string
		want string
	}{
		{"", "''"},
		{"simple", "'simple'"},
		{"with spaces", "'with spaces'"},
		{"with'quote", "'with'\\''quote'"},
		{"a'b'c", "'a'\\''b'\\''c'"},
	}
	for _, tt := range tests {
		got := ros.Shellescape(tt.in)
		if got != tt.want {
			t.Errorf("Shellescape(%q) = %q, want %q", tt.in, got, tt.want)
		}
	}
}

func TestBuildShellArgs(t *testing.T) {
	got := ros.BuildShellArgs("ros2", []string{"node", "list"})
	want := "'ros2' 'node' 'list'"
	if got != want {
		t.Errorf("BuildShellArgs = %q, want %q", got, want)
	}
}

func TestWithTimeout(t *testing.T) {
	ctx := context.Background()
	t.Run("positive duration", func(t *testing.T) {
		tctx, cancel := ros.WithTimeout(ctx, 100*time.Millisecond)
		defer cancel()
		if tctx == nil {
			t.Fatal("expected non-nil context")
		}
		select {
		case <-tctx.Done():
			t.Fatal("context should not be done yet")
		default:
		}
	})
	t.Run("zero or negative uses default", func(t *testing.T) {
		tctx, cancel := ros.WithTimeout(ctx, 0)
		defer cancel()
		if tctx == nil {
			t.Fatal("expected non-nil context")
		}
	})
}
