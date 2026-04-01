package tools

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"time"
)

// TimestampedSnapshot wraps a full ROSSystemContext with collection metadata.
type TimestampedSnapshot struct {
	CollectedAt time.Time        `json:"collected_at"`
	Context     ROSSystemContext `json:"context"`
}

// LightSnapshot captures only the topology (fast poll).
type LightSnapshot struct {
	CollectedAt time.Time `json:"collected_at"`
	Nodes       []string  `json:"nodes"`
	Topics      []string  `json:"topics"`
	Services    []string  `json:"services"`
}

// SnapshotStore is a fixed-capacity FIFO ring buffer of snapshot files on disk.
type SnapshotStore struct {
	Dir      string
	Capacity int
}

const defaultCapacity = 100

// DefaultSnapshotStore returns a store rooted at ~/.config/gimble/ros/snapshots/.
func DefaultSnapshotStore() (*SnapshotStore, error) {
	home, err := os.UserHomeDir()
	if err != nil {
		return nil, err
	}
	dir := filepath.Join(home, ".config", "gimble", "ros", "snapshots")
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return nil, err
	}
	return &SnapshotStore{Dir: dir, Capacity: defaultCapacity}, nil
}

// Push writes a full snapshot to disk and evicts the oldest file if at capacity.
func (s *SnapshotStore) Push(snap TimestampedSnapshot) error {
	if err := os.MkdirAll(s.Dir, 0o755); err != nil {
		return err
	}
	name := fmt.Sprintf("%d.json", snap.CollectedAt.UnixNano())
	b, err := json.Marshal(snap)
	if err != nil {
		return err
	}
	if err := os.WriteFile(filepath.Join(s.Dir, name), b, 0o644); err != nil {
		return err
	}
	return s.evict()
}

// PushLight writes a lightweight topology snapshot.
func (s *SnapshotStore) PushLight(snap LightSnapshot) error {
	if err := os.MkdirAll(s.Dir, 0o755); err != nil {
		return err
	}
	name := fmt.Sprintf("%d.light.json", snap.CollectedAt.UnixNano())
	b, err := json.Marshal(snap)
	if err != nil {
		return err
	}
	if err := os.WriteFile(filepath.Join(s.Dir, name), b, 0o644); err != nil {
		return err
	}
	return s.evict()
}

// LoadAll returns every snapshot file sorted oldest-first.
func (s *SnapshotStore) LoadAll() ([]TimestampedSnapshot, error) {
	return s.loadN(0)
}

// LoadLast returns the most recent n full snapshots.
func (s *SnapshotStore) LoadLast(n int) ([]TimestampedSnapshot, error) {
	return s.loadN(n)
}

// Latest returns the most recent full snapshot, or nil if none exist.
func (s *SnapshotStore) Latest() (*TimestampedSnapshot, error) {
	snaps, err := s.loadN(1)
	if err != nil {
		return nil, err
	}
	if len(snaps) == 0 {
		return nil, nil
	}
	return &snaps[0], nil
}

// LoadAllLight returns every light snapshot file sorted oldest-first.
func (s *SnapshotStore) LoadAllLight() ([]LightSnapshot, error) {
	entries, err := os.ReadDir(s.Dir)
	if err != nil {
		if os.IsNotExist(err) {
			return nil, nil
		}
		return nil, err
	}
	var lights []LightSnapshot
	for _, e := range sortedEntries(entries) {
		if !strings.HasSuffix(e.Name(), ".light.json") {
			continue
		}
		b, err := os.ReadFile(filepath.Join(s.Dir, e.Name()))
		if err != nil {
			continue
		}
		var ls LightSnapshot
		if json.Unmarshal(b, &ls) == nil {
			lights = append(lights, ls)
		}
	}
	return lights, nil
}

// Count returns total number of snapshot files in the store.
func (s *SnapshotStore) Count() int {
	entries, err := os.ReadDir(s.Dir)
	if err != nil {
		return 0
	}
	n := 0
	for _, e := range entries {
		if strings.HasSuffix(e.Name(), ".json") {
			n++
		}
	}
	return n
}

// Clear removes all snapshot files.
func (s *SnapshotStore) Clear() error {
	entries, err := os.ReadDir(s.Dir)
	if err != nil {
		if os.IsNotExist(err) {
			return nil
		}
		return err
	}
	for _, e := range entries {
		if strings.HasSuffix(e.Name(), ".json") {
			os.Remove(filepath.Join(s.Dir, e.Name()))
		}
	}
	return nil
}

func (s *SnapshotStore) loadN(n int) ([]TimestampedSnapshot, error) {
	entries, err := os.ReadDir(s.Dir)
	if err != nil {
		if os.IsNotExist(err) {
			return nil, nil
		}
		return nil, err
	}

	var fullFiles []os.DirEntry
	for _, e := range sortedEntries(entries) {
		if strings.HasSuffix(e.Name(), ".json") && !strings.HasSuffix(e.Name(), ".light.json") {
			fullFiles = append(fullFiles, e)
		}
	}

	if n > 0 && len(fullFiles) > n {
		fullFiles = fullFiles[len(fullFiles)-n:]
	}

	var snaps []TimestampedSnapshot
	for _, e := range fullFiles {
		b, err := os.ReadFile(filepath.Join(s.Dir, e.Name()))
		if err != nil {
			continue
		}
		var ts TimestampedSnapshot
		if json.Unmarshal(b, &ts) == nil {
			snaps = append(snaps, ts)
		}
	}
	return snaps, nil
}

func (s *SnapshotStore) evict() error {
	entries, err := os.ReadDir(s.Dir)
	if err != nil {
		return err
	}
	var jsonFiles []os.DirEntry
	for _, e := range entries {
		if strings.HasSuffix(e.Name(), ".json") {
			jsonFiles = append(jsonFiles, e)
		}
	}
	if len(jsonFiles) <= s.Capacity {
		return nil
	}
	sorted := sortedEntries(jsonFiles)
	toRemove := len(sorted) - s.Capacity
	for i := 0; i < toRemove; i++ {
		os.Remove(filepath.Join(s.Dir, sorted[i].Name()))
	}
	return nil
}

// sortedEntries sorts directory entries by the leading unix-nano timestamp in the filename.
func sortedEntries(entries []os.DirEntry) []os.DirEntry {
	sort.Slice(entries, func(i, j int) bool {
		return extractNano(entries[i].Name()) < extractNano(entries[j].Name())
	})
	return entries
}

func extractNano(name string) int64 {
	parts := strings.SplitN(name, ".", 2)
	if len(parts) == 0 {
		return 0
	}
	n, _ := strconv.ParseInt(parts[0], 10, 64)
	return n
}
