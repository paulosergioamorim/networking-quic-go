package mp3

import (
	"bufio"
	"errors"
	"fmt"
	"io"
	"time"
)

var errBadHeader = errors.New("bad frame header")

// MPEG-1 Layer III bitrates in kbit/s, by bitrate index; 0 is free format.
var bitratesV1L3 = [16]int{0, 32, 40, 48, 56, 64, 80, 96, 112, 128, 160, 192, 224, 256, 320, 0}

var sampleRatesV1 = [4]int{44100, 48000, 32000, 0}

const samplesV1L3 = 1152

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
		if _, err := io.ReadFull(br, h[:]); err == io.EOF {
			break
		} else if err != nil {
			return 0, fmt.Errorf("read frame header: %w", err)
		}
		size, frameRate, err := parseHeader(h)
		if err != nil {
			return 0, err
		}
		if _, err := br.Discard(size - len(h)); err != nil {
			return 0, fmt.Errorf("skip frame: %w", err)
		}
		samples += samplesV1L3
		rate = frameRate
	}
	if rate == 0 {
		return 0, nil
	}
	return time.Duration(samples) * time.Second / time.Duration(rate), nil
}

// parseHeader returns the frame's length in bytes and its sample rate.
func parseHeader(h [4]byte) (size, rate int, err error) {
	if h[0] != 0xFF || h[1]&0xFE != 0xFA { // sync, MPEG-1, Layer III
		return 0, 0, errBadHeader
	}
	bitrate := bitratesV1L3[h[2]>>4] * 1000
	rate = sampleRatesV1[h[2]>>2&0x3]
	if bitrate == 0 || rate == 0 {
		return 0, 0, errBadHeader
	}
	padding := int(h[2] >> 1 & 1)
	return samplesV1L3/8*bitrate/rate + padding, rate, nil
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
	if _, err := br.Discard(10 + size); err != nil {
		return fmt.Errorf("skip ID3v2 tag: %w", err)
	}
	return nil
}
