//go:build e2e

package e2e

import (
	"bytes"
	"context"
	"testing"

	"github.com/paulosergioamorim/networking-quic-go/internal/store"
)

func TestPlaySongWithKeyboard(t *testing.T) {
	st, page, userID, playlist := signedIn(t)
	ctx := context.Background()
	// With no playlists a row has nothing else to focus, so the play button has to
	// be in the tab order before the row is.
	must(t, st.DeletePlaylist(ctx, userID, playlist))
	audio := silentWAV(30)
	_, _, err := st.AddSong(ctx, store.Song{Title: "first", Mime: "audio/wav"}, bytes.NewReader(audio), int64(len(audio)))
	must(t, err)
	must(t, goTo(page, "/"))

	focused := false
	for range 30 {
		must(t, page.Keyboard().Press("Tab"))
		on, err := page.Evaluate(`() => document.activeElement.matches(".play")`)
		must(t, err)
		if focused = on.(bool); focused {
			break
		}
	}
	if !focused {
		t.Fatal("Tab never reached the play button")
	}

	must(t, page.Keyboard().Press("Enter"))
	_, err = page.WaitForFunction(`() => !document.querySelector("#player").paused`, nil)
	must(t, err)
}
