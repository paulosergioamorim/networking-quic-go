package mp3_test

import (
	"bytes"
	"testing"

	"github.com/paulosergioamorim/networking-quic-go/internal/mp3"
)

// MPEG-1 Layer III, 128 kbit/s, 44.1 kHz, no CRC, no padding: 417-byte frames
// of 1152 samples.
var mpeg1Header = []byte{0xFF, 0xFB, 0x90, 0x64}

func TestDurationCBR(t *testing.T) {
	data := frames(100, mpeg1Header, 417)

	got, err := mp3.Duration(bytes.NewReader(data))
	if err != nil {
		t.Fatal(err)
	}
	// 100 frames * 1152 samples / 44100 Hz = 2.6122 s
	if got.Milliseconds() != 2612 {
		t.Fatalf("got %v, want 2.612s", got)
	}
}

// frames returns n copies of a frame that starts with header and is size bytes long.
func frames(n int, header []byte, size int) []byte {
	frame := make([]byte, size)
	copy(frame, header)
	return bytes.Repeat(frame, n)
}
