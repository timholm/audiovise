package video

import (
	"crypto/sha256"
	"math"
)

const (
	SemanticDim = 512 // dimension of semantic feature vectors
	TemporalDim = 128 // dimension of temporal feature vectors
)

// Features holds disentangled semantic and temporal representations of a video.
type Features struct {
	// Semantic captures what is happening in each frame (content-based).
	Semantic [][]float32 // [n_frames][SemanticDim]
	// Temporal captures the timing and motion dynamics.
	Temporal [][]float32 // [n_frames][TemporalDim]
	// Timestamps in seconds corresponding to each frame.
	Timestamps []float64
	// DurationSec is the total video duration.
	DurationSec float64
}

// FeatureExtractor converts raw frames into conditioning vectors.
type FeatureExtractor struct{}

// NewFeatureExtractor creates a feature extractor.
func NewFeatureExtractor() *FeatureExtractor {
	return &FeatureExtractor{}
}

// Extract computes semantic and temporal feature vectors for a set of frames.
func (fe *FeatureExtractor) Extract(frames []*RawFrame, durationSec float64) *Features {
	n := len(frames)
	if n == 0 {
		return &Features{DurationSec: durationSec}
	}

	semantic := make([][]float32, n)
	temporal := make([][]float32, n)
	timestamps := make([]float64, n)

	for i, f := range frames {
		timestamps[i] = f.Timestamp
		semantic[i] = semanticVector(f.Data, f.Timestamp)
		temporal[i] = temporalVector(f.Timestamp, durationSec, i, n)
	}

	// Compute inter-frame motion approximation and fold into temporal vectors.
	for i := 1; i < n; i++ {
		motion := motionScore(frames[i-1].Data, frames[i].Data)
		for j := range temporal[i] {
			temporal[i][j] += float32(motion) * 0.1
		}
	}

	return &Features{
		Semantic:    semantic,
		Temporal:    temporal,
		Timestamps:  timestamps,
		DurationSec: durationSec,
	}
}

// semanticVector derives a SemanticDim-dimensional vector from frame bytes.
// In production this would run through a CLIP or similar vision encoder.
func semanticVector(data []byte, ts float64) []float32 {
	v := make([]float32, SemanticDim)

	// Hash-based seeding for deterministic pseudo-features.
	h := sha256.Sum256(data)
	seed := uint64(0)
	for i, b := range h {
		seed ^= uint64(b) << (uint(i%8) * 8)
	}

	// Fill with values derived from the hash and timestamp.
	for i := range v {
		// Linear congruential generator for cheap deterministic noise.
		seed = seed*6364136223846793005 + 1442695040888963407
		base := float32(int64(seed>>33)) / float32(1<<31)
		// Modulate with timestamp to make features time-varying.
		phase := math.Sin(ts * float64(i+1) * 0.01)
		v[i] = base + float32(phase)*0.1
	}

	normalise(v)
	return v
}

// temporalVector encodes position and temporal context.
func temporalVector(ts, duration float64, frameIdx, totalFrames int) []float32 {
	v := make([]float32, TemporalDim)

	relPos := ts / duration
	if duration == 0 {
		relPos = 0
	}

	// Sinusoidal positional encoding (standard transformer encoding).
	for i := 0; i < TemporalDim; i += 2 {
		freq := math.Pow(10000, -float64(i)/float64(TemporalDim))
		v[i] = float32(math.Sin(relPos * freq * math.Pi * 2))
		if i+1 < TemporalDim {
			v[i+1] = float32(math.Cos(relPos * freq * math.Pi * 2))
		}
	}

	// Frame-relative position.
	if totalFrames > 1 {
		framePos := float32(frameIdx) / float32(totalFrames-1)
		v[0] = (v[0] + framePos) / 2
	}

	return v
}

// motionScore estimates inter-frame motion as the L1 norm of the pixel diff.
func motionScore(prev, curr []byte) float64 {
	if len(prev) == 0 || len(curr) == 0 {
		return 0
	}
	n := len(prev)
	if len(curr) < n {
		n = len(curr)
	}
	var sum float64
	for i := 0; i < n; i++ {
		d := int(prev[i]) - int(curr[i])
		if d < 0 {
			d = -d
		}
		sum += float64(d)
	}
	return sum / float64(n) / 255.0
}

// normalise divides v by its L2 norm in-place.
func normalise(v []float32) {
	var sum float64
	for _, x := range v {
		sum += float64(x) * float64(x)
	}
	if sum == 0 {
		return
	}
	scale := float32(1 / math.Sqrt(sum))
	for i := range v {
		v[i] *= scale
	}
}
