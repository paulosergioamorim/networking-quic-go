package songs_test

import (
	"testing"

	"github.com/paulosergioamorim/networking-quic-go/internal/songs"
)

func TestParseSortFallsBackToTitle(t *testing.T) {
	tests := []struct {
		name string
		want songs.Sort
	}{
		{"title", songs.ByTitle},
		{"artist", songs.ByArtist},
		{"", songs.ByTitle},
		{"duration", songs.ByTitle},
	}
	for _, tt := range tests {
		if got := songs.ParseSort(tt.name); got != tt.want {
			t.Errorf("ParseSort(%q): got %q, want %q", tt.name, got, tt.want)
		}
	}
}
