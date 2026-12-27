package upload_test

import (
	"testing"

	"github.com/paulosergioamorim/networking-quic-go/internal/upload"
)

const (
	invalidTitle  = "aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa"
	invalidArtist = "aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa"
)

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
