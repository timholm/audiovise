package inference

import (
	"math"

	"github.com/factory/audiovise/internal/audio"
	"github.com/factory/audiovise/internal/video"
)

// RouteConfig controls how the condition router splits audio generation.
type RouteConfig struct {
	// SFXThreshold is the minimum motion score to trigger SFX generation.
	SFXThreshold float64
	// SpeechWindowSec is the minimum gap between speech segments (seconds).
	SpeechWindowSec float64
	// MaxSFXDuration is the maximum duration of a single SFX event (seconds).
	MaxSFXDuration float64
}

// DefaultRouteConfig returns sensible defaults.
func DefaultRouteConfig() RouteConfig {
	return RouteConfig{
		SFXThreshold:    0.05,
		SpeechWindowSec: 0.5,
		MaxSFXDuration:  2.0,
	}
}

// ConditionRouter analyses video features and decides which audio type
// (SFX vs speech) to generate at each timestamp.
type ConditionRouter struct {
	cfg RouteConfig
}

// NewConditionRouter creates a router with the given config.
func NewConditionRouter(cfg RouteConfig) *ConditionRouter {
	return &ConditionRouter{cfg: cfg}
}

// Route partitions the video features into SFX and speech segments.
func (r *ConditionRouter) Route(features *video.Features) (sfxSegs, speechSegs []RouteSegment) {
	if features == nil || len(features.Timestamps) == 0 {
		return nil, nil
	}

	n := len(features.Timestamps)

	// Compute per-frame motion energy from temporal features.
	motionScores := r.computeMotionScores(features.Temporal)

	// Compute per-frame semantic salience to detect speech-like content.
	speechProbs := r.computeSpeechProbability(features.Semantic)

	// Segment into contiguous regions.
	var sfx, speech []RouteSegment

	inSFX := false
	inSpeech := false
	sfxStart := 0.0
	speechStart := 0.0
	lastSpeechEnd := -r.cfg.SpeechWindowSec

	for i := 0; i < n; i++ {
		ts := features.Timestamps[i]
		var nextTs float64
		if i+1 < n {
			nextTs = features.Timestamps[i+1]
		} else {
			nextTs = features.DurationSec
		}
		segDur := nextTs - ts

		motion := 0.0
		if i < len(motionScores) {
			motion = motionScores[i]
		}
		speechP := 0.0
		if i < len(speechProbs) {
			speechP = speechProbs[i]
		}

		isSFX := motion > r.cfg.SFXThreshold
		isSpeech := speechP > 0.5

		// SFX segmentation.
		if isSFX && !inSFX {
			inSFX = true
			sfxStart = ts
		} else if !isSFX && inSFX {
			dur := ts - sfxStart
			if dur > r.cfg.MaxSFXDuration {
				dur = r.cfg.MaxSFXDuration
			}
			sfx = append(sfx, RouteSegment{StartSec: sfxStart, DurationSec: dur})
			inSFX = false
		}

		// Speech segmentation with minimum gap enforcement.
		if isSpeech && !inSpeech && (ts-lastSpeechEnd) >= r.cfg.SpeechWindowSec {
			inSpeech = true
			speechStart = ts
		} else if !isSpeech && inSpeech {
			dur := ts - speechStart
			speech = append(speech, RouteSegment{StartSec: speechStart, DurationSec: dur})
			lastSpeechEnd = ts
			inSpeech = false
		}

		_ = segDur
	}

	// Close any open segments at the end.
	if inSFX {
		dur := features.DurationSec - sfxStart
		if dur > r.cfg.MaxSFXDuration {
			dur = r.cfg.MaxSFXDuration
		}
		sfx = append(sfx, RouteSegment{StartSec: sfxStart, DurationSec: dur})
	}
	if inSpeech {
		speech = append(speech, RouteSegment{
			StartSec:    speechStart,
			DurationSec: features.DurationSec - speechStart,
		})
	}

	return sfx, speech
}

// ToAudioSegments converts routed segments into audio.Segment placeholders
// with the correct type and timing.
func (r *ConditionRouter) ToAudioSegments(routed []RouteSegment, segType audio.SegmentType) []*audio.Segment {
	segs := make([]*audio.Segment, len(routed))
	for i, rs := range routed {
		n := int(rs.DurationSec*float64(audio.SampleRate)) * audio.Channels
		segs[i] = &audio.Segment{
			Type:        segType,
			StartSec:    rs.StartSec,
			DurationSec: rs.DurationSec,
			Samples:     make([]float32, n),
		}
	}
	return segs
}

// RouteSegment describes a temporal region assigned to an audio type.
type RouteSegment struct {
	StartSec    float64
	DurationSec float64
}

// computeMotionScores derives a per-frame motion energy from temporal features.
func (r *ConditionRouter) computeMotionScores(temporal [][]float32) []float64 {
	scores := make([]float64, len(temporal))
	for i, vec := range temporal {
		var energy float64
		for _, v := range vec {
			energy += float64(v * v)
		}
		if len(vec) > 0 {
			energy /= float64(len(vec))
		}
		scores[i] = math.Sqrt(energy)
	}
	return scores
}

// computeSpeechProbability estimates the likelihood that a frame contains speech
// by analysing the semantic feature vector's spectral properties.
func (r *ConditionRouter) computeSpeechProbability(semantic [][]float32) []float64 {
	probs := make([]float64, len(semantic))
	for i, vec := range semantic {
		if len(vec) == 0 {
			continue
		}
		// In production this would be a lightweight classifier on CLIP embeddings.
		// Here: use the L∞ norm of the high-frequency components as a proxy.
		var highFreq float64
		halfLen := len(vec) / 2
		for _, v := range vec[halfLen:] {
			f := math.Abs(float64(v))
			if f > highFreq {
				highFreq = f
			}
		}
		// Sigmoid activation to produce a probability.
		probs[i] = 1 / (1 + math.Exp(-10*(highFreq-0.3)))
	}
	return probs
}
