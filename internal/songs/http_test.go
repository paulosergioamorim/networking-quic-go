package songs_test

import (
	"context"
	"fmt"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/paulosergioamorim/networking-quic-go/internal/database"
	"github.com/paulosergioamorim/networking-quic-go/internal/server"
	"github.com/paulosergioamorim/networking-quic-go/internal/server/servertest"
	"github.com/paulosergioamorim/networking-quic-go/internal/songs"
)

func TestCatalogListsSongs(t *testing.T) {
	db, err := database.Open(filepath.Join(t.TempDir(), "test.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { db.Close() })
	want := []songs.Song{
		{Title: "First Song", Artist: "Some Band", Duration: 3*time.Minute + 25*time.Second + 400*time.Millisecond},
		{Title: "<b>Bold</b> & Co", Artist: "Other", Duration: 61 * time.Second},
	}
	for i, song := range want {
		song.Mime = "audio/mpeg"
		audio := fmt.Sprintf("audio %d", i) // distinct, or the store would deduplicate them
		if _, _, err := servertest.Songs(db).Add(context.Background(), song, strings.NewReader(audio), int64(len(audio))); err != nil {
			t.Fatal(err)
		}
	}

	rec := httptest.NewRecorder()
	servertest.WithSession(t, server.New(db)).ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/", nil))

	if rec.Code != http.StatusOK || !strings.HasPrefix(rec.Header().Get("Content-Type"), "text/html") {
		t.Fatalf("GET /: got %d %q, want 200 text/html", rec.Code, rec.Header().Get("Content-Type"))
	}
	body := rec.Body.String()
	for _, want := range []string{
		"First Song", "Some Band", "3:25",
		"&lt;b&gt;Bold&lt;/b&gt; &amp; Co", "Other", "1:01",
	} {
		if !strings.Contains(body, want) {
			t.Errorf("GET / body lacks %q", want)
		}
	}
	if strings.Contains(body, "<b>Bold</b>") {
		t.Error("GET / body has an unescaped title")
	}
}

func TestDeleteSong(t *testing.T) {
	db := servertest.NewDB(t)
	h := servertest.WithSession(t, server.New(db))
	body, contentType := servertest.UploadForm(t, "Mine.mp3", servertest.MP3Audio())
	req := httptest.NewRequest(http.MethodPost, "/songs", body)
	req.Header.Set("Content-Type", contentType)
	h.ServeHTTP(httptest.NewRecorder(), req)
	ctx := context.Background()
	listed, err := servertest.Songs(db).Page(ctx, songs.ByTitle, nil, 10)
	if err != nil {
		t.Fatal(err)
	}
	mine := listed[0].ID
	imported, _, err := servertest.Songs(db).Add(ctx, songs.Song{Title: "Imported", Mime: "audio/mpeg"}, strings.NewReader("x"), 1)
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

func TestCatalogIsPagedBy50(t *testing.T) {
	db := servertest.NewDB(t)
	h := servertest.WithSession(t, server.New(db))
	servertest.AddNumberedSongs(t, db, 51)

	tests := []struct {
		name, path string
		want       [][]string
	}{
		{"by title by default", "/", [][]string{servertest.SongTitles(1, 50), servertest.SongTitles(51, 51)}},
		{"by artist", "/?sort=artist", [][]string{servertest.SongTitles(51, 2), servertest.SongTitles(1, 1)}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := servertest.Walk(t, h, tt.path)
			if !slices.EqualFunc(got, tt.want, slices.Equal) {
				t.Fatalf("got pages %v, want %v", got, tt.want)
			}
		})
	}
}
