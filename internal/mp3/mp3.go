package mp3

import (
	"bufio"
	"errors"
	"fmt"
	"io"
	"time"
)

var ErrNotMP3 = errors.New("not an MP3 stream")

var errBadHeader = fmt.Errorf("%w: bad frame header", ErrNotMP3)

// Layer III bitrates in kbit/s, by bitrate index; 0 is free format.
var (
	bitratesV1L3 = [16]int{0, 32, 40, 48, 56, 64, 80, 96, 112, 128, 160, 192, 224, 256, 320, 0}
	bitratesV2L3 = [16]int{0, 8, 16, 24, 32, 40, 48, 56, 64, 80, 96, 112, 128, 144, 160, 0}
)

var sampleRatesV1 = [4]int{44100, 48000, 32000, 0}

// Duration returns the playing time of the MP3 stream in r.
func Duration(r io.Reader) (time.Duration, error) {
	br := bufio.NewReader(r)
	if err := skipID3v2(br); err != nil {
		return 0, err
	}
	var samples int64
	var rate int
	for {
		var h [4]byte
		// A file cut off mid-frame still plays up to the cut, so a short
		// header or frame at the end ends the walk instead of failing it.
		if _, err := io.ReadFull(br, h[:]); err == io.EOF || err == io.ErrUnexpectedEOF {
			break
		} else if err != nil {
			return 0, fmt.Errorf("read frame header: %w", err)
		}
		if string(h[:3]) == "TAG" { // ID3v1 tag: the last 128 bytes, after the audio
			break
		}
		f, err := parseHeader(h)
		if err != nil {
			return 0, err
		}
		if _, err := br.Discard(f.size - len(h)); err == io.EOF {
			break
		} else if err != nil {
			return 0, fmt.Errorf("skip frame: %w", err)
		}
		samples += int64(f.samples)
		rate = f.rate
	}
	if rate == 0 {
		return 0, fmt.Errorf("%w: no audio frames", ErrNotMP3)
	}
	return time.Duration(samples) * time.Second / time.Duration(rate), nil
}

type frame struct {
	size    int // bytes, header included
	samples int // per channel
	rate    int // Hz
}

// parseHeader decodes a Layer III frame header.
func parseHeader(h [4]byte) (frame, error) {
	if h[0] != 0xFF || h[1]&0xE0 != 0xE0 || h[1]>>1&0x3 != 0x1 { // sync, Layer III
		return frame{}, errBadHeader
	}
	bitrates, samples, rateDivisor := bitratesV1L3, 1152, 1
	switch h[1] >> 3 & 0x3 {
	case 0x3: // MPEG-1
	case 0x2: // MPEG-2
		bitrates, samples, rateDivisor = bitratesV2L3, 576, 2
	case 0x0: // MPEG-2.5
		bitrates, samples, rateDivisor = bitratesV2L3, 576, 4
	default:
		return frame{}, errBadHeader
	}
	bitrate := bitrates[h[2]>>4] * 1000
	rate := sampleRatesV1[h[2]>>2&0x3] / rateDivisor
	if bitrate == 0 || rate == 0 {
		return frame{}, errBadHeader
	}
	padding := int(h[2] >> 1 & 1)
	return frame{size: samples/8*bitrate/rate + padding, samples: samples, rate: rate}, nil
}

// skipID3v2 discards the ID3v2 tag at the start of the stream, if any.
func skipID3v2(br *bufio.Reader) error {
	h, err := br.Peek(10)
	if err != nil || string(h[:3]) != "ID3" {
		return nil // too short for a tag, or no tag: let frame parsing judge it
	}
	size := int(h[6])<<21 | int(h[7])<<14 | int(h[8])<<7 | int(h[9])
	if h[5]&0x10 != 0 { // footer present
		size += 10
	}
	if _, err := br.Discard(10 + size); err == io.EOF {
		return fmt.Errorf("%w: ID3v2 tag cut short", ErrNotMP3)
	} else if err != nil {
		return fmt.Errorf("skip ID3v2 tag: %w", err)
	}
	return nil
}
