package server_test

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strconv"
	"strings"
	"testing"

	"github.com/paulosergioamorim/networking-quic-go/internal/server"
	"github.com/paulosergioamorim/networking-quic-go/internal/store"
)

func TestDeleteSong(t *testing.T) {
	st := newStore(t)
	h := withSession(t, server.New(st))
	body, contentType := uploadForm(t, "Mine.mp3", mp3Audio())
	req := httptest.NewRequest(http.MethodPost, "/songs", body)
	req.Header.Set("Content-Type", contentType)
	h.ServeHTTP(httptest.NewRecorder(), req)
	ctx := context.Background()
	songs, err := st.SongsPage(ctx, store.ByTitle, nil, 10)
	if err != nil {
		t.Fatal(err)
	}
	mine := songs[0].ID
	imported, _, err := st.AddSong(ctx, store.Song{Title: "Imported", Mime: "audio/mpeg"}, strings.NewReader("x"), 1)
	if err != nil {
		t.Fatal(err)
	}
	do := func(method, path string) (int, string) {
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, httptest.NewRequest(method, path, nil))
		return rec.Code, rec.Body.String()
	}
	remove := func(id int64) string { return `hx-delete="/songs/` + strconv.FormatInt(id, 10) + `"` }

	_, catalog := do(http.MethodGet, "/")
	if !strings.Contains(catalog, remove(mine)) || strings.Contains(catalog, remove(imported)) {
		t.Fatalf("catalog should offer to remove only the user's own song:\n%s", catalog)
	}

	if code, _ := do(http.MethodDelete, "/songs/"+strconv.FormatInt(imported, 10)); code != http.StatusNotFound {
		t.Errorf("DELETE of a song of someone else: got %d, want 404", code)
	}
	code, page := do(http.MethodDelete, "/songs/"+strconv.FormatInt(mine, 10))
	if code != http.StatusOK || !strings.Contains(page, "1 música<") {
		t.Fatalf("DELETE of an own song: got %d, want 200 with the new count:\n%s", code, page)
	}
	if _, catalog := do(http.MethodGet, "/"); strings.Contains(catalog, "Mine") || !strings.Contains(catalog, "Imported") {
		t.Errorf("catalog should lack only the removed song:\n%s", catalog)
	}
	if code, _ := do(http.MethodGet, "/songs/"+strconv.FormatInt(mine, 10)+"/audio"); code != http.StatusNotFound {
		t.Errorf("audio of the removed song: got %d, want 404", code)
	}
}
