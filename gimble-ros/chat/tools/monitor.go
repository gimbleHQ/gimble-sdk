package tools

import (
	"context"
	"fmt"
	"io"
	"time"

	"gimble.dev/gimble-ros/internal/ros"
)

// MonitorConfig controls the adaptive tick loop.
type MonitorConfig struct {
	Duration time.Duration // total monitoring window; 0 = one-shot
	FastTick time.Duration // light poll interval (default 500ms)
	SlowTick time.Duration // full poll interval (default 5s)
	MaxSnaps int           // ring buffer capacity (default 100)
}

// DefaultMonitorConfig returns sane defaults.
func DefaultMonitorConfig() MonitorConfig {
	return MonitorConfig{
		Duration: 0,
		FastTick: 500 * time.Millisecond,
		SlowTick: 5 * time.Second,
		MaxSnaps: 100,
	}
}

// MonitorResult holds everything collected during a monitoring session.
type MonitorResult struct {
	FullSnapshots  []TimestampedSnapshot
	LightSnapshots []LightSnapshot
	First          *TimestampedSnapshot
	Last           *TimestampedSnapshot
}

// MonitorLoop runs adaptive tick sampling for the configured duration.
// At t=0 and t=end it always does a full (slow) poll. Between those, it
// alternates between fast topology polls and periodic slow full polls.
// Progress is written to w.
func MonitorLoop(ctx context.Context, runner ros.Runner, store *SnapshotStore, cfg MonitorConfig, w io.Writer) (*MonitorResult, error) {
	if cfg.FastTick <= 0 {
		cfg.FastTick = 500 * time.Millisecond
	}
	if cfg.SlowTick <= 0 {
		cfg.SlowTick = 5 * time.Second
	}
	if cfg.MaxSnaps > 0 {
		store.Capacity = cfg.MaxSnaps
	}

	result := &MonitorResult{}

	// One-shot mode: single full collection, same as gim analyze ros2
	if cfg.Duration <= 0 {
		snap, err := slowPoll(ctx, runner, store, w, 1, 1)
		if err != nil {
			return nil, err
		}
		result.FullSnapshots = append(result.FullSnapshots, *snap)
		result.First = snap
		result.Last = snap
		return result, nil
	}

	deadline := time.Now().Add(cfg.Duration)
	tickNum := 0
	totalTicks := int(cfg.Duration / cfg.FastTick)
	lastSlow := time.Time{}

	// t=0: initial full context
	fmt.Fprintf(w, "[gim] starting %s monitoring session (fast=%.1fs, slow=%.1fs)\n",
		cfg.Duration, cfg.FastTick.Seconds(), cfg.SlowTick.Seconds())

	initial, err := slowPoll(ctx, runner, store, w, 0, totalTicks)
	if err != nil {
		return nil, fmt.Errorf("initial poll failed: %w", err)
	}
	result.FullSnapshots = append(result.FullSnapshots, *initial)
	result.First = initial
	lastSlow = time.Now()

	fastTicker := time.NewTicker(cfg.FastTick)
	defer fastTicker.Stop()

	for {
		select {
		case <-ctx.Done():
			return result, ctx.Err()
		case <-fastTicker.C:
			tickNum++
			if time.Now().After(deadline) {
				goto finish
			}

			if time.Since(lastSlow) >= cfg.SlowTick {
				snap, err := slowPoll(ctx, runner, store, w, tickNum, totalTicks)
				if err != nil {
					fmt.Fprintf(w, "[gim] slow poll error at tick %d: %v\n", tickNum, err)
					continue
				}
				result.FullSnapshots = append(result.FullSnapshots, *snap)
				result.Last = snap
				lastSlow = time.Now()
			} else {
				light, err := fastPollTick(ctx, runner, store, w, tickNum, totalTicks)
				if err != nil {
					fmt.Fprintf(w, "[gim] fast poll error at tick %d: %v\n", tickNum, err)
					continue
				}
				result.LightSnapshots = append(result.LightSnapshots, *light)
			}
		}
	}

finish:
	// Final full context collection
	fmt.Fprintf(w, "[gim] collecting final snapshot...\n")
	final, err := slowPoll(ctx, runner, store, w, totalTicks, totalTicks)
	if err != nil {
		fmt.Fprintf(w, "[gim] final poll error: %v\n", err)
	} else {
		result.FullSnapshots = append(result.FullSnapshots, *final)
		result.Last = final
	}

	fmt.Fprintf(w, "[gim] monitoring complete: %d full + %d light snapshots\n",
		len(result.FullSnapshots), len(result.LightSnapshots))
	return result, nil
}

func slowPoll(ctx context.Context, runner ros.Runner, store *SnapshotStore, w io.Writer, tick, total int) (*TimestampedSnapshot, error) {
	if total > 0 {
		fmt.Fprintf(w, "[gim] tick %d/%d | full context collection...\n", tick, total)
	}
	sysCtx, err := AnalyzeROSSystem(ctx, runner)
	if err != nil {
		return nil, err
	}
	snap := TimestampedSnapshot{CollectedAt: time.Now(), Context: sysCtx}
	if store != nil {
		_ = store.Push(snap)
	}
	if total > 0 {
		fmt.Fprintf(w, "[gim] tick %d/%d | %d nodes, %d topics, %d services\n",
			tick, total, len(sysCtx.Nodes), len(sysCtx.Topics), len(sysCtx.Services))
	}
	return &snap, nil
}

func fastPollTick(ctx context.Context, runner ros.Runner, store *SnapshotStore, w io.Writer, tick, total int) (*LightSnapshot, error) {
	light, err := FastPoll(ctx, runner)
	if err != nil {
		return nil, err
	}
	if store != nil {
		_ = store.PushLight(light)
	}
	fmt.Fprintf(w, "[gim] tick %d/%d | %d nodes, %d topics (light)\n",
		tick, total, len(light.Nodes), len(light.Topics))
	return &light, nil
}
