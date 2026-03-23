package video

import (
	"context"
	"fmt"
	"io"
	"net/http"
	"time"
)

// Metadata describes the properties of a video file.
type Metadata struct {
	DurationSec float64
	FPS         float64
	Width       int
	Height      int
	HasAudio    bool
	Format      string
}

// RawFrame holds a compressed or raw frame at a given timestamp.
type RawFrame struct {
	Timestamp float64 // seconds
	Data      []byte
	Width     int
	Height    int
}

// Decoder fetches video data and extracts frames.
type Decoder struct {
	httpClient *http.Client
	sampler    *FrameSampler
}

// NewDecoder creates a decoder with the given frame sampling configuration.
func NewDecoder(sampler *FrameSampler) *Decoder {
	return &Decoder{
		httpClient: &http.Client{Timeout: 60 * time.Second},
		sampler:    sampler,
	}
}

// Probe fetches metadata for a video at the given URL.
// In production this would call ffprobe; here we derive synthetic metadata
// from HTTP content-length and headers.
func (d *Decoder) Probe(ctx context.Context, videoURL string) (*Metadata, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodHead, videoURL, nil)
	if err != nil {
		return nil, fmt.Errorf("probe request: %w", err)
	}

	resp, err := d.httpClient.Do(req)
	if err != nil {
		return nil, fmt.Errorf("probe: %w", err)
	}
	resp.Body.Close()

	if resp.StatusCode >= 400 {
		return nil, fmt.Errorf("probe: server returned %d", resp.StatusCode)
	}

	// Estimate duration from file size: 1 MB/s bitrate assumption for a 720p video.
	contentLength := resp.ContentLength
	estimatedDuration := 30.0 // fallback: 30 seconds
	if contentLength > 0 {
		bitrateBytes := 1_000_000.0
		estimatedDuration = float64(contentLength) / bitrateBytes
		if estimatedDuration < 1 {
			estimatedDuration = 1
		}
		if estimatedDuration > 3600 {
			estimatedDuration = 3600
		}
	}

	return &Metadata{
		DurationSec: estimatedDuration,
		FPS:         24,
		Width:       1280,
		Height:      720,
		HasAudio:    false,
		Format:      contentTypeToFormat(resp.Header.Get("Content-Type")),
	}, nil
}

// ExtractFrames downloads the video and extracts sampled frames.
func (d *Decoder) ExtractFrames(ctx context.Context, videoURL string, meta *Metadata) ([]*RawFrame, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, videoURL, nil)
	if err != nil {
		return nil, fmt.Errorf("download request: %w", err)
	}

	resp, err := d.httpClient.Do(req)
	if err != nil {
		return nil, fmt.Errorf("download video: %w", err)
	}
	defer resp.Body.Close()

	if resp.StatusCode >= 400 {
		return nil, fmt.Errorf("download: server returned %d", resp.StatusCode)
	}

	data, err := io.ReadAll(resp.Body)
	if err != nil {
		return nil, fmt.Errorf("reading video: %w", err)
	}

	return d.extractFromBytes(data, meta), nil
}

// extractFromBytes extracts frames from raw video bytes using the configured sampler.
// In production this decodes with libav; here we synthesise frame data from
// chunks of the video bytes to ensure each frame is distinct.
func (d *Decoder) extractFromBytes(data []byte, meta *Metadata) []*RawFrame {
	timestamps := d.sampler.SampleTimestamps(meta.DurationSec, meta.FPS)
	if len(timestamps) == 0 {
		return nil
	}

	frames := make([]*RawFrame, 0, len(timestamps))
	chunkSize := len(data) / len(timestamps)
	if chunkSize < 1 {
		chunkSize = 1
	}

	for i, ts := range timestamps {
		start := i * chunkSize
		end := start + chunkSize
		if end > len(data) {
			end = len(data)
		}

		var frameData []byte
		if start < len(data) {
			frameData = make([]byte, end-start)
			copy(frameData, data[start:end])
		} else {
			frameData = []byte{byte(i)}
		}

		frames = append(frames, &RawFrame{
			Timestamp: ts,
			Data:      frameData,
			Width:     meta.Width,
			Height:    meta.Height,
		})
	}
	return frames
}

func contentTypeToFormat(ct string) string {
	switch ct {
	case "video/mp4":
		return "mp4"
	case "video/webm":
		return "webm"
	case "video/quicktime":
		return "mov"
	case "video/x-matroska":
		return "mkv"
	default:
		return "unknown"
	}
}
