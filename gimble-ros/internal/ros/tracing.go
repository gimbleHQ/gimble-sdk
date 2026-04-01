package ros

import (
	"bufio"
	"context"
	"encoding/json"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"time"
)

type Span struct {
	Name      string `json:"name"`
	Node      string `json:"node"`
	StartTime string `json:"start_time,omitempty"`
	Duration  int64  `json:"duration_ms,omitempty"`
}

type TraceGraph struct {
	TraceDir string `json:"trace_dir"`
	Spans    []Span `json:"spans"`
}

func StartROS2Trace(ctx context.Context, runner Runner, session string) (string, error) {
	if runner == nil {
		runner = ExecRunner{}
	}
	if session == "" {
		session = "gimble_ros_" + time.Now().Format("20060102_150405")
	}
	tctx, cancel := WithTimeout(ctx, 5*time.Second)
	defer cancel()
	_, err := runner.Run(tctx, "ros2", "trace", "-s", session)
	if err != nil {
		return "", err
	}
	return session, nil
}

// ParseTraceEvents reads trace data from ~/.ros/tracing/<latest>.
// It tries babeltrace2 first (CTF binary traces from LTTng), then falls
// back to scanning .txt/.log files for text-based trace output.
func ParseTraceEvents(home string) (TraceGraph, error) {
	if home == "" {
		h, err := os.UserHomeDir()
		if err != nil {
			return TraceGraph{}, err
		}
		home = h
	}
	root := filepath.Join(home, ".ros", "tracing")
	latest, err := latestDir(root)
	if err != nil {
		return TraceGraph{TraceDir: root}, nil
	}

	graph, ctfErr := parseCTFTraces(latest)
	if ctfErr == nil && len(graph.Spans) > 0 {
		return graph, nil
	}

	return parseTextTraces(latest)
}

// ParseCTFTraces shells out to babeltrace2 to read CTF trace data and
// parse ROS2 tracepoints into Spans with duration information.
func ParseCTFTraces(ctx context.Context, runner Runner, traceDir string) (TraceGraph, error) {
	return parseCTFTraces(traceDir)
}

func parseCTFTraces(traceDir string) (TraceGraph, error) {
	graph := TraceGraph{TraceDir: traceDir}

	bt2, err := exec.LookPath("babeltrace2")
	if err != nil {
		return graph, fmt.Errorf("babeltrace2 not found: %w", err)
	}

	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()

	cmd := exec.CommandContext(ctx, bt2, traceDir)
	out, err := cmd.Output()
	if err != nil {
		return graph, fmt.Errorf("babeltrace2 failed: %w", err)
	}

	graph.Spans = ParseBabeltrace2Output(string(out))
	sort.Slice(graph.Spans, func(i, j int) bool { return graph.Spans[i].Name < graph.Spans[j].Name })
	return graph, nil
}

// babeltrace2 output format (one event per line):
//   [HH:MM:SS.nnnnnnnnn] (+s.nnnnnnnnn) <provider>:<event> { fields... }
var (
	btTimestampRe = regexp.MustCompile(`\[([0-9:.]+)\]`)
	btEventRe     = regexp.MustCompile(`ros2:(\w+)`)
	btFieldRe     = regexp.MustCompile(`(\w+)\s*=\s*"?([^",}]+)"?`)
)

// ParseBabeltrace2Output parses babeltrace2 output into Spans. Exported for testing.
func ParseBabeltrace2Output(output string) []Span {
	type callbackKey struct {
		node     string
		callback string
	}
	starts := make(map[callbackKey]time.Duration)
	var spans []Span

	scanner := bufio.NewScanner(strings.NewReader(output))
	for scanner.Scan() {
		line := scanner.Text()

		evMatch := btEventRe.FindStringSubmatch(line)
		if len(evMatch) < 2 {
			continue
		}
		event := evMatch[1]

		fields := make(map[string]string)
		for _, m := range btFieldRe.FindAllStringSubmatch(line, -1) {
			fields[m[1]] = m[2]
		}

		ts := ParseTraceTimestamp(line)
		node := fields["node"]
		callback := fields["callback"]

		switch event {
		case "rclcpp_callback_start":
			key := callbackKey{node: node, callback: callback}
			starts[key] = ts

		case "rclcpp_callback_end":
			key := callbackKey{node: node, callback: callback}
			if startTs, ok := starts[key]; ok {
				dur := ts - startTs
				name := BuildCallbackName(node, callback)
				spans = append(spans, Span{
					Name:      name,
					Node:      node,
					StartTime: formatDuration(startTs),
					Duration:  dur.Milliseconds(),
				})
				delete(starts, key)
			}

		case "rclcpp_publish":
			topic := fields["topic_name"]
			if topic == "" {
				topic = fields["topic"]
			}
			name := "publish"
			if node != "" {
				name = node + "_publish"
			}
			if topic != "" {
				name += "_" + topic
			}
			spans = append(spans, Span{
				Name:      name,
				Node:      node,
				StartTime: formatDuration(ts),
			})

		case "rcl_subscription_init":
			topic := fields["topic_name"]
			if topic == "" {
				topic = fields["topic"]
			}
			name := "subscription_init"
			if node != "" {
				name = node + "_sub_init"
			}
			if topic != "" {
				name += "_" + topic
			}
			spans = append(spans, Span{
				Name:      name,
				Node:      node,
				StartTime: formatDuration(ts),
			})
		}
	}

	// Emit unpaired callback starts as spans without duration
	for key, startTs := range starts {
		name := BuildCallbackName(key.node, key.callback)
		spans = append(spans, Span{
			Name:      name,
			Node:      key.node,
			StartTime: formatDuration(startTs),
		})
	}

	return spans
}

// ParseTraceTimestamp extracts timestamp from babeltrace2 line. Exported for testing.
func ParseTraceTimestamp(line string) time.Duration {
	m := btTimestampRe.FindStringSubmatch(line)
	if len(m) < 2 {
		return 0
	}
	parts := strings.Split(m[1], ":")
	if len(parts) != 3 {
		return 0
	}
	h, _ := strconv.Atoi(parts[0])
	min, _ := strconv.Atoi(parts[1])

	secParts := strings.SplitN(parts[2], ".", 2)
	sec, _ := strconv.Atoi(secParts[0])
	var ns int64
	if len(secParts) == 2 {
		frac := secParts[1]
		for len(frac) < 9 {
			frac += "0"
		}
		if len(frac) > 9 {
			frac = frac[:9]
		}
		ns, _ = strconv.ParseInt(frac, 10, 64)
	}

	return time.Duration(h)*time.Hour +
		time.Duration(min)*time.Minute +
		time.Duration(sec)*time.Second +
		time.Duration(ns)*time.Nanosecond
}

// BuildCallbackName builds a span name from node and callback. Exported for testing.
func BuildCallbackName(node, callback string) string {
	name := "callback"
	if node != "" {
		name = node + "_callback"
	}
	if callback != "" {
		name += "_" + callback
	}
	return name
}

func formatDuration(d time.Duration) string {
	h := int(d.Hours())
	m := int(d.Minutes()) % 60
	s := d.Seconds() - float64(h*3600+m*60)
	return fmt.Sprintf("%02d:%02d:%09.6f", h, m, s)
}

// parseTextTraces is the legacy fallback that scans .txt/.log files.
func parseTextTraces(traceDir string) (TraceGraph, error) {
	graph := TraceGraph{TraceDir: traceDir}

	nodeRe := regexp.MustCompile(`node=([^\s]+)`)
	callbackRe := regexp.MustCompile(`callback=([^\s]+)`)

	_ = filepath.WalkDir(traceDir, func(path string, d os.DirEntry, werr error) error {
		if werr != nil || d.IsDir() {
			return nil
		}
		if !strings.HasSuffix(path, ".txt") && !strings.HasSuffix(path, ".log") {
			return nil
		}
		f, oerr := os.Open(path)
		if oerr != nil {
			return nil
		}
		defer f.Close()

		s := bufio.NewScanner(f)
		for s.Scan() {
			line := s.Text()
			if !strings.Contains(line, "rclcpp_callback_start") {
				continue
			}
			node := extract(nodeRe, line)
			cb := extract(callbackRe, line)
			graph.Spans = append(graph.Spans, Span{
				Name: BuildCallbackName(node, cb),
				Node: node,
			})
		}
		return nil
	})
	sort.Slice(graph.Spans, func(i, j int) bool { return graph.Spans[i].Name < graph.Spans[j].Name })
	return graph, nil
}

func (t TraceGraph) JSON() string {
	b, _ := json.MarshalIndent(t, "", "  ")
	return string(b)
}

func latestDir(root string) (string, error) {
	entries, err := os.ReadDir(root)
	if err != nil {
		return "", err
	}
	var latest string
	var latestTime time.Time
	for _, e := range entries {
		if !e.IsDir() {
			continue
		}
		fi, ierr := e.Info()
		if ierr != nil {
			continue
		}
		if fi.ModTime().After(latestTime) {
			latestTime = fi.ModTime()
			latest = filepath.Join(root, e.Name())
		}
	}
	if latest == "" {
		return "", os.ErrNotExist
	}
	return latest, nil
}

func extract(re *regexp.Regexp, line string) string {
	m := re.FindStringSubmatch(line)
	if len(m) > 1 {
		return m[1]
	}
	return ""
}
