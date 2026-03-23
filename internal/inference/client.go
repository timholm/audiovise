package inference

import (
	"context"
	"fmt"
	"time"

	"github.com/factory/audiovise/internal/audio"
	"github.com/factory/audiovise/internal/video"
	"github.com/factory/audiovise/pkg/sdk"
)

// Request is the input to the inference pipeline.
type Request struct {
	JobID       string
	ProjectID   string
	Features    *video.Features
	Options     sdk.JobOptions
}

// Result is the output from the inference pipeline.
type Result struct {
	JobID       string
	Samples     []float32     // interleaved stereo PCM
	SFXSegments []*audio.Segment
	SpeechSegs  []*audio.Segment
	DurationSec float64
	ComputeMs   int64
}

// Client is the interface for running inference.
type Client interface {
	Run(ctx context.Context, req *Request) (*Result, error)
}

// LocalClient runs inference in-process using the flow matching engine.
type LocalClient struct {
	fm      *FlowMatcher
	router  *ConditionRouter
	mixer   *audio.Mixer
	encoder *audio.Encoder
	syncer  *audio.Synchroniser
}

// NewLocalClient creates an in-process inference client.
func NewLocalClient() *LocalClient {
	return &LocalClient{
		fm:      NewFlowMatcher(DefaultFlowMatchingConfig()),
		router:  NewConditionRouter(DefaultRouteConfig()),
		mixer:   audio.NewMixer(),
		encoder: audio.NewEncoder(),
		syncer:  audio.NewSynchroniser(),
	}
}

// Run executes the full inference pipeline for the given request.
func (c *LocalClient) Run(ctx context.Context, req *Request) (*Result, error) {
	if req.Features == nil {
		return nil, fmt.Errorf("missing video features")
	}

	start := time.Now()

	// 1. Route features into SFX and speech segments.
	sfxRoutes, speechRoutes := c.router.Route(req.Features)

	var sfxSegments, speechSegments []*audio.Segment

	// 2. Generate SFX audio via flow matching.
	if req.Options.GenerateSFX && len(sfxRoutes) > 0 {
		for _, r := range sfxRoutes {
			if err := ctx.Err(); err != nil {
				return nil, err
			}
			seg, err := c.generateSegment(ctx, req.Features, r, audio.SegmentSFX)
			if err != nil {
				return nil, fmt.Errorf("SFX generation: %w", err)
			}
			sfxSegments = append(sfxSegments, seg)
		}
	}

	// 3. Generate speech audio via flow matching.
	if req.Options.GenerateSpeech && len(speechRoutes) > 0 {
		for _, r := range speechRoutes {
			if err := ctx.Err(); err != nil {
				return nil, err
			}
			seg, err := c.generateSegment(ctx, req.Features, r, audio.SegmentSpeech)
			if err != nil {
				return nil, fmt.Errorf("speech generation: %w", err)
			}
			speechSegments = append(speechSegments, seg)
		}
	}

	// 4. Synchronise segments to video timestamps.
	if len(req.Features.Timestamps) > 0 {
		sfxSegments = c.syncer.Align(sfxSegments, req.Features.Timestamps, 0.05)
		speechSegments = c.syncer.Align(speechSegments, req.Features.Timestamps, 0.05)
	}

	// 5. Mix into final stereo output.
	allSegments := append(sfxSegments, speechSegments...)
	sfxVol := req.Options.SFXVolume
	if sfxVol == 0 {
		sfxVol = 0.7
	}
	speechVol := req.Options.SpeechVolume
	if speechVol == 0 {
		speechVol = 1.0
	}
	mixed := c.mixer.Mix(allSegments, req.Features.DurationSec, audio.MixOptions{
		SFXVolume:    sfxVol,
		SpeechVolume: speechVol,
		NormPeak:     0.9,
	})

	if mixed == nil {
		mixed = audio.SilentSamples(req.Features.DurationSec)
	}

	return &Result{
		JobID:       req.JobID,
		Samples:     mixed,
		SFXSegments: sfxSegments,
		SpeechSegs:  speechSegments,
		DurationSec: req.Features.DurationSec,
		ComputeMs:   time.Since(start).Milliseconds(),
	}, nil
}

func (c *LocalClient) generateSegment(ctx context.Context, features *video.Features, route RouteSegment, segType audio.SegmentType) (*audio.Segment, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}

	// Crop feature slices to the segment's time window.
	semantic, temporal := cropFeatures(features, route.StartSec, route.StartSec+route.DurationSec)

	// Generate latent audio.
	latent := c.fm.Generate(semantic, temporal, route.DurationSec)

	// Decode to waveform.
	samples := c.fm.Decode(latent, audio.SampleRate, audio.Channels)

	// Apply fades.
	seg := &audio.Segment{
		Type:        segType,
		StartSec:    route.StartSec,
		DurationSec: route.DurationSec,
		Samples:     samples,
	}
	fadeSec := 0.01
	if route.DurationSec > 0.1 {
		fadeSec = 0.05
	}
	seg = audio.FadeIn(seg, fadeSec)
	seg = audio.FadeOut(seg, fadeSec)

	return seg, nil
}

// cropFeatures returns the semantic and temporal feature slices for a time window.
func cropFeatures(features *video.Features, startSec, endSec float64) (semantic, temporal [][]float32) {
	for i, ts := range features.Timestamps {
		if ts >= startSec && ts <= endSec {
			if i < len(features.Semantic) {
				semantic = append(semantic, features.Semantic[i])
			}
			if i < len(features.Temporal) {
				temporal = append(temporal, features.Temporal[i])
			}
		}
	}
	return semantic, temporal
}

// RemoteClient calls an external HTTP inference server.
type RemoteClient struct {
	addr string
}

// NewRemoteClient creates a client targeting the given inference server address.
func NewRemoteClient(addr string) *RemoteClient {
	return &RemoteClient{addr: addr}
}

// Run is not yet implemented for remote inference.
func (c *RemoteClient) Run(_ context.Context, _ *Request) (*Result, error) {
	return nil, fmt.Errorf("remote inference not implemented: configure inference server at %s", c.addr)
}
