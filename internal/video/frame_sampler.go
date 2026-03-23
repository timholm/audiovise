// Package video handles video analysis and feature extraction.
package video

import (
	"math"
)

// SamplingStrategy determines how frames are selected.
type SamplingStrategy int

const (
	// UniformSampling picks frames at regular intervals.
	UniformSampling SamplingStrategy = iota
	// SceneSampling picks frames at scene changes.
	SceneSampling
	// AdaptiveSampling combines uniform and scene-change sampling.
	AdaptiveSampling
)

// FrameSampler selects representative frames from video metadata.
type FrameSampler struct {
	strategy   SamplingStrategy
	targetFPS  float64 // desired samples per second
	minFrames  int
	maxFrames  int
}

// NewFrameSampler creates a sampler with the given strategy and target rate.
func NewFrameSampler(strategy SamplingStrategy, targetFPS float64) *FrameSampler {
	return &FrameSampler{
		strategy:  strategy,
		targetFPS: targetFPS,
		minFrames: 8,
		maxFrames: 512,
	}
}

// SampleTimestamps returns the timestamps (in seconds) at which frames should be sampled
// for a video of the given duration and source frame rate.
func (s *FrameSampler) SampleTimestamps(durationSec, sourceFPS float64) []float64 {
	if durationSec <= 0 || sourceFPS <= 0 {
		return nil
	}

	switch s.strategy {
	case UniformSampling:
		return s.uniform(durationSec)
	case SceneSampling:
		return s.sceneAdaptive(durationSec, sourceFPS)
	case AdaptiveSampling:
		return s.adaptive(durationSec, sourceFPS)
	default:
		return s.uniform(durationSec)
	}
}

func (s *FrameSampler) uniform(durationSec float64) []float64 {
	count := int(durationSec * s.targetFPS)
	if count < s.minFrames {
		count = s.minFrames
	}
	if count > s.maxFrames {
		count = s.maxFrames
	}

	step := durationSec / float64(count)
	ts := make([]float64, count)
	for i := range ts {
		ts[i] = math.Round((float64(i)*step)*1000) / 1000
	}
	return ts
}

// sceneAdaptive places more samples at the start, middle, and end of the video
// since those are typically where significant events occur.
func (s *FrameSampler) sceneAdaptive(durationSec, _ float64) []float64 {
	count := s.clampCount(int(durationSec * s.targetFPS))
	if count == 0 {
		return nil
	}

	ts := make([]float64, 0, count)

	// First and last always included.
	ts = append(ts, 0)
	if count == 1 {
		return ts
	}

	// Distribute remaining frames with denser coverage near boundaries.
	for i := 1; i < count-1; i++ {
		t := float64(i) / float64(count-1)
		// Apply a gentle S-curve weighting.
		weighted := t*t*(3-2*t)
		ts = append(ts, math.Round(weighted*durationSec*1000)/1000)
	}
	ts = append(ts, durationSec)

	return ts
}

func (s *FrameSampler) adaptive(durationSec, sourceFPS float64) []float64 {
	uniform := s.uniform(durationSec)
	scene := s.sceneAdaptive(durationSec, sourceFPS)

	// Merge and deduplicate, keeping sorted order.
	merged := mergeTimestamps(uniform, scene)
	return s.clampSlice(merged)
}

func (s *FrameSampler) clampCount(n int) int {
	if n < s.minFrames {
		return s.minFrames
	}
	if n > s.maxFrames {
		return s.maxFrames
	}
	return n
}

func (s *FrameSampler) clampSlice(ts []float64) []float64 {
	if len(ts) <= s.maxFrames {
		return ts
	}
	// Subsample evenly.
	result := make([]float64, s.maxFrames)
	for i := range result {
		idx := i * (len(ts) - 1) / (s.maxFrames - 1)
		result[i] = ts[idx]
	}
	return result
}

func mergeTimestamps(a, b []float64) []float64 {
	seen := make(map[float64]struct{}, len(a)+len(b))
	for _, v := range a {
		seen[v] = struct{}{}
	}
	for _, v := range b {
		seen[v] = struct{}{}
	}

	merged := make([]float64, 0, len(seen))
	for v := range seen {
		merged = append(merged, v)
	}

	// Insertion sort (slice is small).
	for i := 1; i < len(merged); i++ {
		for j := i; j > 0 && merged[j] < merged[j-1]; j-- {
			merged[j], merged[j-1] = merged[j-1], merged[j]
		}
	}
	return merged
}
