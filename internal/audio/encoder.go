// Package audio handles audio encoding, mixing, and synchronization.
package audio

import (
	"bytes"
	"encoding/binary"
	"fmt"
	"math"
)

const (
	// SampleRate is the output sample rate (Hz).
	SampleRate = 44100
	// Channels is the number of output channels (stereo).
	Channels = 2
	// BitDepth is the bit depth of PCM samples.
	BitDepth = 16
)

// Encoder converts float32 PCM samples to WAV format.
type Encoder struct {
	sampleRate int
	channels   int
}

// NewEncoder creates an encoder with the default audio parameters.
func NewEncoder() *Encoder {
	return &Encoder{
		sampleRate: SampleRate,
		channels:   Channels,
	}
}

// Encode writes PCM samples as a WAV file into a byte slice.
// samples contains interleaved stereo float32 values in [-1, 1].
func (e *Encoder) Encode(samples []float32) ([]byte, error) {
	if len(samples) == 0 {
		return nil, fmt.Errorf("no samples to encode")
	}
	if len(samples)%e.channels != 0 {
		return nil, fmt.Errorf("sample count %d not divisible by channel count %d", len(samples), e.channels)
	}

	pcm := floatToPCM16(samples)
	return writeWAV(pcm, e.sampleRate, e.channels), nil
}

// Decode reads WAV data and returns interleaved float32 PCM samples.
func Decode(data []byte) ([]float32, int, error) {
	if len(data) < 44 {
		return nil, 0, fmt.Errorf("WAV data too short")
	}

	if string(data[0:4]) != "RIFF" || string(data[8:12]) != "WAVE" {
		return nil, 0, fmt.Errorf("not a WAV file")
	}

	sampleRate := int(binary.LittleEndian.Uint32(data[24:28]))
	numChannels := int(binary.LittleEndian.Uint16(data[22:24]))
	bitsPerSample := int(binary.LittleEndian.Uint16(data[34:36]))

	if bitsPerSample != 16 {
		return nil, 0, fmt.Errorf("unsupported bit depth %d (expected 16)", bitsPerSample)
	}

	// Find data chunk.
	dataStart := 36
	for dataStart+8 < len(data) {
		chunkID := string(data[dataStart : dataStart+4])
		chunkSize := int(binary.LittleEndian.Uint32(data[dataStart+4 : dataStart+8]))
		if chunkID == "data" {
			dataStart += 8
			break
		}
		dataStart += 8 + chunkSize
	}

	pcm := data[dataStart:]
	samples := make([]float32, len(pcm)/2)
	for i := range samples {
		raw := int16(binary.LittleEndian.Uint16(pcm[i*2 : i*2+2]))
		samples[i] = float32(raw) / float32(math.MaxInt16)
	}

	_ = numChannels
	return samples, sampleRate, nil
}

// SilentSamples generates interleaved stereo silence of the given duration.
func SilentSamples(durationSec float64) []float32 {
	n := int(durationSec*float64(SampleRate)) * Channels
	return make([]float32, n)
}

func floatToPCM16(samples []float32) []byte {
	out := make([]byte, len(samples)*2)
	for i, s := range samples {
		// Clamp to [-1, 1].
		if s > 1 {
			s = 1
		} else if s < -1 {
			s = -1
		}
		v := int16(s * math.MaxInt16)
		binary.LittleEndian.PutUint16(out[i*2:], uint16(v))
	}
	return out
}

func writeWAV(pcm []byte, sampleRate, channels int) []byte {
	var buf bytes.Buffer

	byteRate := sampleRate * channels * (BitDepth / 8)
	blockAlign := channels * (BitDepth / 8)
	dataSize := len(pcm)
	fileSize := 36 + dataSize

	// RIFF header
	buf.WriteString("RIFF")
	write32(&buf, uint32(fileSize))
	buf.WriteString("WAVE")

	// fmt chunk
	buf.WriteString("fmt ")
	write32(&buf, 16) // chunk size
	write16(&buf, 1)  // PCM
	write16(&buf, uint16(channels))
	write32(&buf, uint32(sampleRate))
	write32(&buf, uint32(byteRate))
	write16(&buf, uint16(blockAlign))
	write16(&buf, uint16(BitDepth))

	// data chunk
	buf.WriteString("data")
	write32(&buf, uint32(dataSize))
	buf.Write(pcm)

	return buf.Bytes()
}

func write16(buf *bytes.Buffer, v uint16) {
	b := [2]byte{}
	binary.LittleEndian.PutUint16(b[:], v)
	buf.Write(b[:])
}

func write32(buf *bytes.Buffer, v uint32) {
	b := [4]byte{}
	binary.LittleEndian.PutUint32(b[:], v)
	buf.Write(b[:])
}
