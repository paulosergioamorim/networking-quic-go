package upload_test

import (
	"bytes"
	"context"
	"errors"
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"testing/iotest"

	"github.com/paulosergioamorim/networking-quic-go/internal/store"
	"github.com/paulosergioamorim/networking-quic-go/internal/upload"
)

const (
	invalidTitle  = "aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa"
	invalidArtist = "aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa"
)

func TestNoSpoolFileLeft(t *testing.T) {
	// One silent MPEG-1 Layer III frame, 128 kbit/s at 44.1 kHz.
	mp3 := append([]byte{0xFF, 0xFB, 0x90, 0x00}, make([]byte, 413)...)

	tests := []struct {
		name    string
		content io.Reader
		wantErr bool
	}{
		{"added", bytes.NewReader(mp3), false},
		{"not an MP3", strings.NewReader("just some text"), true},
		{"read fails", iotest.ErrReader(errors.New("connection lost")), true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			st, err := store.Open(filepath.Join(t.TempDir(), "test.db"))
			if err != nil {
				t.Fatal(err)
			}
			t.Cleanup(func() { st.Close() })
			spool := t.TempDir()
			t.Setenv("TMPDIR", spool)

			file, err := upload.Receive("song.mp3", tt.content)
			if err == nil {
				_, _, err = file.Add(context.Background(), st, 0, "", "")
				err = errors.Join(err, file.Close())
			}

			if (err != nil) != tt.wantErr {
				t.Fatalf("upload: got err %v, want error %t", err, tt.wantErr)
			}
			left, err := os.ReadDir(spool)
			if err != nil {
				t.Fatal(err)
			}
			if len(left) != 0 {
				t.Fatalf("upload left %v in the temporary directory", left)
			}
		})
	}
}

func TestTitleTooLong(t *testing.T) {
	tests := []struct {
		name, title string
		wantErr     bool
	}{
		{"valid title len", "Marty Robbins", false},
		{"invalid title len", invalidTitle, true},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if err := upload.ValidateTitle(tt.title); (err != nil) != tt.wantErr {
				t.Fatalf("validate: got err %v, want error %t", err, tt.wantErr)
			}
		})
	}
}

func TestArtistTooLong(t *testing.T) {
	tests := []struct {
		name, artist string
		wantErr      bool
	}{
		{"valid title len", "Marty Robbins", false},
		{"invalid title len", invalidTitle, true},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if err := upload.ValidateArtist(tt.artist); (err != nil) != tt.wantErr {
				t.Fatalf("validate: got err %v, want error %t", err, tt.wantErr)
			}
		})
	}
}
