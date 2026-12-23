package mp3_test

import (
	"bytes"
	"errors"
	"testing"

	"github.com/paulosergioamorim/networking-quic-go/internal/mp3"
)

// MPEG-1 Layer III, 128 kbit/s, 44.1 kHz, no CRC, no padding: 417-byte frames
// of 1152 samples.
var mpeg1Header = []byte{0xFF, 0xFB, 0x90, 0x64}

// ID3v2.3 header declaring a 300-byte tag body: 300 = 2<<7 + 44, syncsafe 0x02 0x2C.
var id3v2Tag = append([]byte{'I', 'D', '3', 3, 0, 0, 0, 0, 0x02, 0x2C}, make([]byte, 300)...)

func TestDuration(t *testing.T) {
	tests := []struct {
		name   string
		data   []byte
		wantMs int64
	}{
		// 100 frames * 1152 samples / 44100 Hz = 2.6122 s
		{"constant bitrate", frames(100, mpeg1Header, 417), 2612},
		{"leading ID3v2 tag", concat(id3v2Tag, frames(100, mpeg1Header, 417)), 2612},
		// Padding bit set (0x92 = 0x90 | 0x02): each frame is one byte longer.
		// ID3v1: the last 128 bytes, starting with "TAG".
		{"trailing ID3v1 tag", concat(frames(100, mpeg1Header, 417), []byte("TAG"), make([]byte, 125)), 2612},
		// A cut-off end counts only the complete frames.
		{"truncated last frame", concat(frames(100, mpeg1Header, 417), frames(1, mpeg1Header, 200)), 2612},
		{"truncated last header", concat(frames(100, mpeg1Header, 417), mpeg1Header[:2]), 2612},
		{"padded frames", frames(100, []byte{0xFF, 0xFB, 0x92, 0x64}, 418), 2612},
		// MPEG-2 Layer III, 64 kbit/s, 22.05 kHz: 208-byte frames of 576 samples;
		// 50 * 576 / 22050 Hz = 1.3061 s
		{"MPEG-2", frames(50, []byte{0xFF, 0xF3, 0x80, 0x64}, 208), 1306},
		// MPEG-2.5 Layer III, 32 kbit/s, 11.025 kHz: 208-byte frames of 576 samples;
		// 25 * 576 / 11025 Hz = 1.3061 s
		{"MPEG-2.5", frames(25, []byte{0xFF, 0xE3, 0x40, 0x64}, 208), 1306},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := mp3.Duration(bytes.NewReader(tt.data))
			if err != nil {
				t.Fatal(err)
			}
			if got.Milliseconds() != tt.wantMs {
				t.Fatalf("got %v, want %dms", got, tt.wantMs)
			}
		})
	}
}

func TestDurationNotMP3(t *testing.T) {
	tests := []struct {
		name string
		data []byte
	}{
		{"text", []byte("just some text, no audio here")},
		{"empty", nil},
		{"tag without frames", id3v2Tag},
		{"tag cut short", []byte("ID3\x04\x00\x00\x00\x00\x10\x00")},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			_, err := mp3.Duration(bytes.NewReader(tt.data))
			if !errors.Is(err, mp3.ErrNotMP3) {
				t.Fatalf("got err %v, want ErrNotMP3", err)
			}
		})
	}
}

// frames returns n copies of a frame that starts with header and is size bytes long.
func frames(n int, header []byte, size int) []byte {
	frame := make([]byte, size)
	copy(frame, header)
	return bytes.Repeat(frame, n)
}

func concat(parts ...[]byte) []byte {
	return bytes.Join(parts, nil)
}
