package audio

import "math"

// Segment is a slice of audio (SFX or speech) with temporal placement.
type Segment struct {
	Type       SegmentType
	StartSec   float64
	DurationSec float64
	Samples    []float32 // interleaved stereo
}

// SegmentType categorises what kind of audio a segment contains.
type SegmentType string

const (
	SegmentSFX    SegmentType = "sfx"
	SegmentSpeech SegmentType = "speech"
)

// Synchroniser aligns audio segments to video timestamps.
type Synchroniser struct{}

// NewSynchroniser creates a synchroniser.
func NewSynchroniser() *Synchroniser {
	return &Synchroniser{}
}

// Align adjusts segment start times to snap to the nearest video keyframe timestamp.
// timestamps must be sorted ascending.
func (s *Synchroniser) Align(segments []*Segment, timestamps []float64, tolerance float64) []*Segment {
	if len(timestamps) == 0 || tolerance <= 0 {
		return segments
	}

	aligned := make([]*Segment, len(segments))
	for i, seg := range segments {
		nearest := nearestTimestamp(seg.StartSec, timestamps)
		diff := math.Abs(seg.StartSec - nearest)
		if diff <= tolerance {
			cp := *seg
			cp.StartSec = nearest
			aligned[i] = &cp
		} else {
			cp := *seg
			aligned[i] = &cp
		}
	}
	return aligned
}

// Trim removes the leading and trailing silence from a segment's samples.
func Trim(seg *Segment, silenceThreshold float32) *Segment {
	samples := seg.Samples
	if len(samples) == 0 {
		return seg
	}

	start := 0
	for start < len(samples) && absF32(samples[start]) <= silenceThreshold {
		start++
	}

	end := len(samples) - 1
	for end > start && absF32(samples[end]) <= silenceThreshold {
		end--
	}

	if start >= end {
		cp := *seg
		cp.Samples = []float32{}
		return &cp
	}

	// Align to stereo channel boundary.
	if start%Channels != 0 {
		start -= start % Channels
	}
	if (end+1)%Channels != 0 {
		end += Channels - (end+1)%Channels - 1
		if end >= len(samples) {
			end = len(samples) - 1
		}
	}

	cp := *seg
	cp.Samples = make([]float32, end-start+1)
	copy(cp.Samples, samples[start:end+1])
	cp.DurationSec = float64(len(cp.Samples)/Channels) / float64(SampleRate)
	return &cp
}

// FadeIn applies a linear fade-in over the first fadeSec seconds of a segment.
func FadeIn(seg *Segment, fadeSec float64) *Segment {
	samples := seg.Samples
	fadeSamples := int(fadeSec*float64(SampleRate)) * Channels
	if fadeSamples > len(samples) {
		fadeSamples = len(samples)
	}

	cp := *seg
	cp.Samples = make([]float32, len(samples))
	copy(cp.Samples, samples)

	for i := 0; i < fadeSamples; i++ {
		gain := float32(i) / float32(fadeSamples)
		cp.Samples[i] *= gain
	}
	return &cp
}

// FadeOut applies a linear fade-out over the last fadeSec seconds of a segment.
func FadeOut(seg *Segment, fadeSec float64) *Segment {
	samples := seg.Samples
	fadeSamples := int(fadeSec*float64(SampleRate)) * Channels
	if fadeSamples > len(samples) {
		fadeSamples = len(samples)
	}

	cp := *seg
	cp.Samples = make([]float32, len(samples))
	copy(cp.Samples, samples)

	start := len(samples) - fadeSamples
	for i := start; i < len(samples); i++ {
		gain := float32(len(samples)-i) / float32(fadeSamples)
		cp.Samples[i] *= gain
	}
	return &cp
}

func nearestTimestamp(t float64, timestamps []float64) float64 {
	if len(timestamps) == 0 {
		return t
	}
	nearest := timestamps[0]
	minDiff := math.Abs(t - nearest)
	for _, ts := range timestamps[1:] {
		if d := math.Abs(t - ts); d < minDiff {
			minDiff = d
			nearest = ts
		}
	}
	return nearest
}

func absF32(v float32) float32 {
	if v < 0 {
		return -v
	}
	return v
}
