// Package inference implements the audio generation inference pipeline.
package inference

import (
	"math"
	"math/rand"
)

// FlowMatchingConfig controls the ODE solver used for audio generation.
type FlowMatchingConfig struct {
	// Steps is the number of Euler integration steps.
	Steps int
	// SigmaMin is the minimum noise level.
	SigmaMin float64
	// SigmaMax is the initial noise level.
	SigmaMax float64
	// Guidance controls classifier-free guidance scale.
	Guidance float64
}

// DefaultFlowMatchingConfig returns production-tuned defaults.
func DefaultFlowMatchingConfig() FlowMatchingConfig {
	return FlowMatchingConfig{
		Steps:    50,
		SigmaMin: 0.001,
		SigmaMax: 1.0,
		Guidance: 3.5,
	}
}

// AudioLatent is a sequence of latent audio frames to be decoded into waveform.
type AudioLatent struct {
	// Data holds [n_frames][latent_dim] coefficients.
	Data [][]float32
	// FrameRate is the number of latent frames per second.
	FrameRate float64
}

// FlowMatcher implements flow-matching based audio generation.
// In production this wraps a DiT (Diffusion Transformer) backbone;
// here we implement the Euler ODE solver with a learned-style velocity field.
type FlowMatcher struct {
	cfg FlowMatchingConfig
	rng *rand.Rand
}

// NewFlowMatcher creates a flow matcher with the given config.
func NewFlowMatcher(cfg FlowMatchingConfig) *FlowMatcher {
	return &FlowMatcher{
		cfg: cfg,
		rng: rand.New(rand.NewSource(42)),
	}
}

// Generate runs flow-matching inference conditioned on semantic and temporal features.
// Returns a sequence of latent audio frames.
func (fm *FlowMatcher) Generate(semantic, temporal [][]float32, durationSec float64) *AudioLatent {
	latentFPS := 25.0 // 25 latent frames per second
	nFrames := int(durationSec * latentFPS)
	if nFrames <= 0 {
		nFrames = 1
	}
	latentDim := 64

	// Initialise x_T ~ N(0, sigma_max^2).
	xt := fm.initNoise(nFrames, latentDim)

	// Linear noise schedule: sigma decreases from SigmaMax to SigmaMin.
	sigmas := fm.noiseSchedule()

	// Euler ODE integration: dx = velocity(x_t, t, cond) * dt.
	for step := 0; step < fm.cfg.Steps; step++ {
		sigma := sigmas[step]
		t := 1.0 - float64(step)/float64(fm.cfg.Steps-1)*(1-fm.cfg.SigmaMin/fm.cfg.SigmaMax)

		vel := fm.velocity(xt, t, sigma, semantic, temporal)

		dt := -(sigmas[step] - sigmas[step+1])
		for i, row := range xt {
			for j := range row {
				xt[i][j] += float32(dt) * vel[i][j]
			}
		}
	}

	return &AudioLatent{
		Data:      xt,
		FrameRate: latentFPS,
	}
}

// Decode converts latent frames to waveform samples at the given sample rate.
func (fm *FlowMatcher) Decode(latent *AudioLatent, sampleRate int, channels int) []float32 {
	if len(latent.Data) == 0 {
		return nil
	}

	// Each latent frame decodes to upsamplingFactor PCM samples.
	upsamplingFactor := int(math.Round(float64(sampleRate) / latent.FrameRate))
	totalSamples := len(latent.Data) * upsamplingFactor * channels

	out := make([]float32, totalSamples)

	for fi, frame := range latent.Data {
		frameStart := fi * upsamplingFactor * channels
		// Decode each latent coefficient into a short audio segment using a
		// basis function (similar to iSTFT / vocoders in production).
		for ci := 0; ci < channels; ci++ {
			chStart := frameStart + ci
			coeff := frame[ci%len(frame)]
			freq := 440.0 * math.Pow(2, float64(ci)/12.0) // A440 harmonic
			for s := 0; s < upsamplingFactor; s++ {
				sampleIdx := chStart + s*channels
				if sampleIdx >= len(out) {
					break
				}
				t := float64(fi*upsamplingFactor+s) / float64(sampleRate)
				out[sampleIdx] += float32(coeff) * float32(math.Sin(2*math.Pi*freq*t))
			}
		}
	}

	// Apply a gentle limiter.
	limit(out, 0.95)

	return out
}

// velocity computes the flow-matching velocity field v(x_t, t, cond).
// This is where the DiT neural network would be evaluated in production.
func (fm *FlowMatcher) velocity(xt [][]float32, t, sigma float64, semantic, temporal [][]float32) [][]float32 {
	nFrames := len(xt)
	latentDim := len(xt[0])

	vel := make([][]float32, nFrames)
	for i := range vel {
		vel[i] = make([]float32, latentDim)
	}

	// Simulate the velocity field by:
	// 1. Computing a conditioning signal from semantic/temporal features.
	// 2. Combining it with the current noisy latent.
	// 3. Applying guidance scaling.

	for fi := 0; fi < nFrames; fi++ {
		// Interpolate condition vectors to match latent frame rate.
		cond := fm.interpolateCond(fi, nFrames, semantic, temporal)

		// Unconditional (noise removal) component.
		uncond := make([]float32, latentDim)
		for j := range uncond {
			// Predict x_0 from x_t: standard flow matching velocity = (x_0 - x_t) / t.
			// Here x_0 is approximated from the conditioning signal.
			x0 := cond[j%len(cond)] * float32(1-sigma)
			uncond[j] = (x0 - xt[fi][j]) / float32(t+1e-8)
		}

		// Conditional component (augmented with guidance).
		for j := range vel[fi] {
			vel[fi][j] = uncond[j] * float32(fm.cfg.Guidance)
		}
	}

	return vel
}

// interpolateCond linearly interpolates condition vectors to a given latent frame.
func (fm *FlowMatcher) interpolateCond(fi, nFrames int, semantic, temporal [][]float32) []float32 {
	dim := 64
	if len(semantic) > 0 {
		dim = len(semantic[0])
	}
	if dim > 64 {
		dim = 64
	}

	cond := make([]float32, dim)

	if len(semantic) == 0 && len(temporal) == 0 {
		return cond
	}

	// Bilinear interpolation over semantic features.
	if len(semantic) > 0 {
		srcIdx := float64(fi) / float64(nFrames) * float64(len(semantic)-1)
		lo := int(srcIdx)
		hi := lo + 1
		frac := float32(srcIdx - float64(lo))

		if hi >= len(semantic) {
			hi = len(semantic) - 1
		}
		for j := 0; j < dim && j < len(semantic[lo]); j++ {
			cond[j] = semantic[lo][j]*(1-frac) + semantic[hi][j]*frac
		}
	}

	// Fold in temporal features.
	if len(temporal) > 0 {
		srcIdx := float64(fi) / float64(nFrames) * float64(len(temporal)-1)
		lo := int(srcIdx)
		hi := lo + 1
		frac := float32(srcIdx - float64(lo))

		if hi >= len(temporal) {
			hi = len(temporal) - 1
		}
		tDim := len(temporal[lo])
		if tDim > dim {
			tDim = dim
		}
		for j := 0; j < tDim; j++ {
			t := temporal[lo][j]*(1-frac) + temporal[hi][j]*frac
			cond[j] = (cond[j] + t) / 2
		}
	}

	return cond
}

func (fm *FlowMatcher) initNoise(nFrames, latentDim int) [][]float32 {
	x := make([][]float32, nFrames)
	for i := range x {
		x[i] = make([]float32, latentDim)
		for j := range x[i] {
			x[i][j] = float32(fm.rng.NormFloat64()) * float32(fm.cfg.SigmaMax)
		}
	}
	return x
}

func (fm *FlowMatcher) noiseSchedule() []float64 {
	// Karras-style cosine noise schedule.
	n := fm.cfg.Steps + 1
	sigmas := make([]float64, n)
	for i := range sigmas {
		t := float64(i) / float64(fm.cfg.Steps)
		sigmas[i] = fm.cfg.SigmaMax*math.Pow(fm.cfg.SigmaMin/fm.cfg.SigmaMax, t) +
			fm.cfg.SigmaMin*(1-math.Pow(fm.cfg.SigmaMin/fm.cfg.SigmaMax, t))*
				math.Cos(math.Pi*t/2)
	}
	return sigmas
}

func limit(samples []float32, threshold float32) {
	for i, s := range samples {
		if s > threshold {
			samples[i] = threshold
		} else if s < -threshold {
			samples[i] = -threshold
		}
	}
}
