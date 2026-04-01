package ros

import (
	"bufio"
	"encoding/json"
	"os"
	"path/filepath"
	"sort"
	"strings"
)

type NodeLog struct {
	Node string   `json:"node"`
	Logs []string `json:"logs"`
}

type LogCollection struct {
	SourcePath string    `json:"source_path"`
	Nodes      []NodeLog `json:"nodes"`
}

func CollectNodeLogs(home string) (LogCollection, error) {
	if home == "" {
		h, err := os.UserHomeDir()
		if err != nil {
			return LogCollection{}, err
		}
		home = h
	}
	latest := filepath.Join(home, ".ros", "log", "latest")
	collection := LogCollection{SourcePath: latest}

	nodeMap := map[string][]string{}
	err := filepath.WalkDir(latest, func(path string, d os.DirEntry, err error) error {
		if err != nil || d.IsDir() {
			return nil
		}
		if !(strings.HasSuffix(path, ".log") || strings.HasSuffix(path, ".txt")) {
			return nil
		}
		node := inferNodeFromFilename(filepath.Base(path))
		f, oerr := os.Open(path)
		if oerr != nil {
			return nil
		}
		defer f.Close()
		scanner := bufio.NewScanner(f)
		for scanner.Scan() {
			line := strings.TrimSpace(scanner.Text())
			if line != "" {
				nodeMap[node] = append(nodeMap[node], line)
			}
		}
		return nil
	})
	if err != nil {
		return collection, err
	}

	for node, lines := range nodeMap {
		collection.Nodes = append(collection.Nodes, NodeLog{Node: node, Logs: lines})
	}
	sort.Slice(collection.Nodes, func(i, j int) bool { return collection.Nodes[i].Node < collection.Nodes[j].Node })
	return collection, nil
}

func (l LogCollection) JSON() string {
	b, _ := json.MarshalIndent(l, "", "  ")
	return string(b)
}

func inferNodeFromFilename(name string) string {
	for _, delimiter := range []string{"-", "_"} {
		if idx := strings.Index(name, delimiter); idx > 0 {
			return name[:idx]
		}
	}
	return strings.TrimSuffix(name, filepath.Ext(name))
}
