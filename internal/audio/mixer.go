package audio

import "math"

// MixOptions controls how segments are combined.
type MixOptions struct {
	SFXVolume    float64 // linear gain for SFX segments [0, 2]
	SpeechVolume float64 // linear gain for speech segments [0, 2]
	NormPeak     float64 // target peak amplitude for the final mix [0, 1]
}

// DefaultMixOptions returns sensible defaults.
func DefaultMixOptions() MixOptions {
	return MixOptions{
		SFXVolume:    0.7,
		SpeechVolume: 1.0,
		NormPeak:     0.9,
	}
}

// Mixer combines audio segments into a single stereo output.
type Mixer struct{}

// NewMixer creates a mixer.
func NewMixer() *Mixer {
	return &Mixer{}
}

// Mix writes all segments into a timeline of totalDurationSec, applies per-type
// gain, and peak-normalises the result.
func (m *Mixer) Mix(segments []*Segment, totalDurationSec float64, opts MixOptions) []float32 {
	totalSamples := int(totalDurationSec*float64(SampleRate)) * Channels
	if totalSamples <= 0 {
		return nil
	}

	out := make([]float32, totalSamples)

	for _, seg := range segments {
		if seg == nil || len(seg.Samples) == 0 {
			continue
		}

		gain := gainForType(seg.Type, opts)
		startIdx := int(seg.StartSec*float64(SampleRate)) * Channels

		for i, s := range seg.Samples {
			pos := startIdx + i
			if pos < 0 || pos >= len(out) {
				continue
			}
			out[pos] += s * float32(gain)
		}
	}

	// Peak-normalise to avoid clipping.
	if opts.NormPeak > 0 {
		peak := peakAmplitude(out)
		if peak > float32(opts.NormPeak) {
			scale := float32(opts.NormPeak) / peak
			for i := range out {
				out[i] *= scale
			}
		}
	}

	return out
}

// MixStereo downmixes a mono segment to stereo by duplicating the channel.
func MixStereo(mono []float32) []float32 {
	stereo := make([]float32, len(mono)*2)
	for i, s := range mono {
		stereo[i*2] = s
		stereo[i*2+1] = s
	}
	return stereo
}

// Pan applies stereo panning. position is in [-1, 1] where -1 = hard left, 0 = center.
func Pan(samples []float32, position float64) []float32 {
	if len(samples)%2 != 0 {
		return samples
	}
	// Constant-power panning.
	angle := (position + 1) * math.Pi / 4
	leftGain := float32(math.Cos(angle))
	rightGain := float32(math.Sin(angle))

	out := make([]float32, len(samples))
	for i := 0; i < len(samples)-1; i += 2 {
		l := (samples[i] + samples[i+1]) / 2
		out[i] = l * leftGain
		out[i+1] = l * rightGain
	}
	return out
}

func gainForType(t SegmentType, opts MixOptions) float64 {
	switch t {
	case SegmentSFX:
		return opts.SFXVolume
	case SegmentSpeech:
		return opts.SpeechVolume
	default:
		return 1.0
	}
}

func peakAmplitude(samples []float32) float32 {
	peak := float32(0)
	for _, s := range samples {
		if s < 0 {
			s = -s
		}
		if s > peak {
			peak = s
		}
	}
	return peak
}
