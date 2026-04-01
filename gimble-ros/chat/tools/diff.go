package tools

import (
	"fmt"
	"strings"

	"gimble.dev/gimble-ros/internal/ros"
)

// SnapshotDiff holds the structural differences between two ROSSystemContext snapshots.
type SnapshotDiff struct {
	NodesAdded    []string        `json:"nodes_added,omitempty"`
	NodesRemoved  []string        `json:"nodes_removed,omitempty"`
	TopicsAdded   []string        `json:"topics_added,omitempty"`
	TopicsRemoved []string        `json:"topics_removed,omitempty"`
	PubSubChanges []PubSubChange  `json:"pubsub_changes,omitempty"`
	NewErrors     []string        `json:"new_errors,omitempty"`
	HzDrift       []HzDriftEntry  `json:"hz_drift,omitempty"`
}

// PubSubChange records a change in publisher/subscriber count for a topic.
type PubSubChange struct {
	Topic          string `json:"topic"`
	PubsBefore     int    `json:"pubs_before"`
	PubsAfter      int    `json:"pubs_after"`
	SubsBefore     int    `json:"subs_before"`
	SubsAfter      int    `json:"subs_after"`
}

// HzDriftEntry records a change in topic publish rate.
type HzDriftEntry struct {
	Topic  string `json:"topic"`
	Before string `json:"before"`
	After  string `json:"after"`
}

// DiffSnapshots computes the structural diff between a previous and current context.
func DiffSnapshots(prev, curr ROSSystemContext) SnapshotDiff {
	var d SnapshotDiff

	prevNodes := nodeNameSet(prev.Nodes)
	currNodes := nodeNameSet(curr.Nodes)
	d.NodesAdded = setDiff(currNodes, prevNodes)
	d.NodesRemoved = setDiff(prevNodes, currNodes)

	prevTopics := topicNameSet(prev.Topics)
	currTopics := topicNameSet(curr.Topics)
	d.TopicsAdded = setDiff(currTopics, prevTopics)
	d.TopicsRemoved = setDiff(prevTopics, currTopics)

	d.PubSubChanges = diffPubSub(prev.Topics, curr.Topics)
	d.NewErrors = diffErrors(prev.Logs, curr.Logs)
	d.HzDrift = diffHz(prev.SystemMetrics.TopicHz, curr.SystemMetrics.TopicHz)

	return d
}

// IsEmpty returns true if no changes were detected.
func (d SnapshotDiff) IsEmpty() bool {
	return len(d.NodesAdded) == 0 &&
		len(d.NodesRemoved) == 0 &&
		len(d.TopicsAdded) == 0 &&
		len(d.TopicsRemoved) == 0 &&
		len(d.PubSubChanges) == 0 &&
		len(d.NewErrors) == 0 &&
		len(d.HzDrift) == 0
}

// Summary produces a human-readable markdown summary of the diff.
func (d SnapshotDiff) Summary() string {
	if d.IsEmpty() {
		return "No changes detected between snapshots."
	}

	var b strings.Builder
	b.WriteString("## System Changes\n\n")

	if len(d.NodesAdded) > 0 {
		b.WriteString("### Nodes Added\n")
		for _, n := range d.NodesAdded {
			fmt.Fprintf(&b, "- `%s`\n", n)
		}
		b.WriteString("\n")
	}
	if len(d.NodesRemoved) > 0 {
		b.WriteString("### Nodes Removed\n")
		for _, n := range d.NodesRemoved {
			fmt.Fprintf(&b, "- `%s`\n", n)
		}
		b.WriteString("\n")
	}
	if len(d.TopicsAdded) > 0 {
		b.WriteString("### Topics Added\n")
		for _, t := range d.TopicsAdded {
			fmt.Fprintf(&b, "- `%s`\n", t)
		}
		b.WriteString("\n")
	}
	if len(d.TopicsRemoved) > 0 {
		b.WriteString("### Topics Removed\n")
		for _, t := range d.TopicsRemoved {
			fmt.Fprintf(&b, "- `%s`\n", t)
		}
		b.WriteString("\n")
	}
	if len(d.PubSubChanges) > 0 {
		b.WriteString("### Publisher/Subscriber Changes\n")
		for _, c := range d.PubSubChanges {
			fmt.Fprintf(&b, "- `%s`: pubs %d->%d, subs %d->%d\n",
				c.Topic, c.PubsBefore, c.PubsAfter, c.SubsBefore, c.SubsAfter)
		}
		b.WriteString("\n")
	}
	if len(d.NewErrors) > 0 {
		b.WriteString("### New Error Signals\n")
		for _, e := range d.NewErrors {
			fmt.Fprintf(&b, "- %s\n", e)
		}
		b.WriteString("\n")
	}
	if len(d.HzDrift) > 0 {
		b.WriteString("### Topic Rate Changes\n")
		for _, h := range d.HzDrift {
			fmt.Fprintf(&b, "- `%s`: %s -> %s\n", h.Topic, h.Before, h.After)
		}
		b.WriteString("\n")
	}

	return b.String()
}

func nodeNameSet(nodes []ros.NodeDetails) map[string]bool {
	m := make(map[string]bool, len(nodes))
	for _, n := range nodes {
		m[n.Name] = true
	}
	return m
}

func topicNameSet(topics []ros.TopicConnection) map[string]bool {
	m := make(map[string]bool, len(topics))
	for _, t := range topics {
		m[t.Name] = true
	}
	return m
}

func setDiff(a, b map[string]bool) []string {
	var out []string
	for k := range a {
		if !b[k] {
			out = append(out, k)
		}
	}
	return out
}

func diffPubSub(prev, curr []ros.TopicConnection) []PubSubChange {
	prevMap := make(map[string]ros.TopicConnection, len(prev))
	for _, t := range prev {
		prevMap[t.Name] = t
	}
	var changes []PubSubChange
	for _, c := range curr {
		p, ok := prevMap[c.Name]
		if !ok {
			continue
		}
		if len(p.Publishers) != len(c.Publishers) || len(p.Subscribers) != len(c.Subscribers) {
			changes = append(changes, PubSubChange{
				Topic:      c.Name,
				PubsBefore: len(p.Publishers),
				PubsAfter:  len(c.Publishers),
				SubsBefore: len(p.Subscribers),
				SubsAfter:  len(c.Subscribers),
			})
		}
	}
	return changes
}

func diffErrors(prev, curr ros.LogCollection) []string {
	prevErrors := make(map[string]bool)
	keywords := []string{"error", "failed", "crash", "fatal", "exception"}
	for _, nl := range prev.Nodes {
		for _, line := range nl.Logs {
			lc := strings.ToLower(line)
			for _, kw := range keywords {
				if strings.Contains(lc, kw) {
					prevErrors[line] = true
					break
				}
			}
		}
	}
	var newErrs []string
	for _, nl := range curr.Nodes {
		for _, line := range nl.Logs {
			lc := strings.ToLower(line)
			for _, kw := range keywords {
				if strings.Contains(lc, kw) {
					if !prevErrors[line] {
						newErrs = append(newErrs, fmt.Sprintf("[%s] %s", nl.Node, line))
					}
					break
				}
			}
		}
	}
	return newErrs
}

func diffHz(prev, curr map[string]string) []HzDriftEntry {
	var drifts []HzDriftEntry
	for topic, currHz := range curr {
		prevHz, ok := prev[topic]
		if !ok {
			continue
		}
		if prevHz != currHz {
			drifts = append(drifts, HzDriftEntry{Topic: topic, Before: prevHz, After: currHz})
		}
	}
	return drifts
}
