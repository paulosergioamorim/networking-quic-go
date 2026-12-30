package uploads_test

import (
	"bytes"
	"context"
	"crypto/tls"
	"encoding/binary"
	"io"
	"mime/multipart"
	"net/http"
	"net/http/cookiejar"
	"net/http/httptest"
	"net/url"
	"os"
	"regexp"
	"strings"
	"testing"
	"time"

	"github.com/quic-go/quic-go/http3"

	"github.com/paulosergioamorim/networking-quic-go/internal/server"
	"github.com/paulosergioamorim/networking-quic-go/internal/server/servertest"
	"github.com/paulosergioamorim/networking-quic-go/internal/songs"
)

func TestUploadedSongPlaysOverHTTP3(t *testing.T) {
	_, udpAddr, pool := servertest.Serve(t, server.New(servertest.NewStore(t)))
	jar, err := cookiejar.New(nil)
	if err != nil {
		t.Fatal(err)
	}
	transport := &http3.Transport{TLSClientConfig: &tls.Config{RootCAs: pool}}
	t.Cleanup(func() { transport.Close() })
	client := &http.Client{Transport: transport, Jar: jar, Timeout: 5 * time.Second}
	base := "https://" + udpAddr
	resp, err := client.PostForm(base+"/register", url.Values{"username": {"alice"}, "password": {"correct horse battery"}})
	if err != nil {
		t.Fatal(err)
	}
	resp.Body.Close()

	audio := servertest.MP3Audio()
	body, contentType := servertest.UploadForm(t, "Night Drive.mp3", audio)
	resp, err = client.Post(base+"/songs", contentType, body)
	if err != nil {
		t.Fatal(err)
	}
	resp.Body.Close()
	if resp.StatusCode != http.StatusCreated || resp.Proto != "HTTP/3.0" {
		t.Fatalf("POST /songs: got %d %s, want 201 HTTP/3.0", resp.StatusCode, resp.Proto)
	}

	status, catalog := servertest.Get(t, client, base+"/")
	id := regexp.MustCompile(`/player\?song=(\d+)`).FindStringSubmatch(catalog)
	if status != http.StatusOK || id == nil {
		t.Fatalf("GET /: got %d without a play button for Night Drive:\n%s", status, catalog)
	}
	resp, err = client.Get(base + "/songs/" + id[1] + "/audio")
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	got, err := io.ReadAll(resp.Body)
	if err != nil {
		t.Fatal(err)
	}
	if resp.StatusCode != http.StatusOK || resp.Header.Get("Content-Type") != "audio/mpeg" || !bytes.Equal(got, audio) {
		t.Fatalf("GET audio: got %d %q %q, want 200 audio/mpeg %q", resp.StatusCode, resp.Header.Get("Content-Type"), got, audio)
	}
}

func TestUploadOfNonMP3Rejected(t *testing.T) {
	st := servertest.NewStore(t)
	h := servertest.WithSession(t, server.New(st))

	tests := []struct {
		name    string
		content []byte
	}{
		{"text", []byte("just some text, no audio here")},
		{"empty file", nil},
		{"ID3 tag cut short", []byte("ID3\x04\x00\x00\x00\x00\x10\x00")},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			body, contentType := servertest.UploadForm(t, "fake.mp3", tt.content)
			req := httptest.NewRequest(http.MethodPost, "/songs", body)
			req.Header.Set("Content-Type", contentType)
			rec := httptest.NewRecorder()
			h.ServeHTTP(rec, req)

			songs, err := servertest.Songs(st).Page(context.Background(), songs.ByTitle, nil, 10)
			if err != nil {
				t.Fatal(err)
			}
			wantUploadError(t, rec, http.StatusUnprocessableEntity, "O arquivo não é um MP3.")
			if len(songs) != 0 {
				t.Fatalf("got songs %+v, want none", songs)
			}
		})
	}
}

func TestUploadOverSizeLimitRejected(t *testing.T) {
	tests := []struct {
		name  string
		opts  []server.Option
		audio []byte
	}{
		{"configured limit", []server.Option{server.WithMaxUpload(1000)}, servertest.MP3Audio()},
		{"default of 20 MiB", nil, bytes.Repeat(servertest.MP3Audio(), 20<<20/len(servertest.MP3Audio())+1)},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			st := servertest.NewStore(t)
			h := servertest.WithSession(t, server.New(st, tt.opts...))
			body, contentType := servertest.UploadForm(t, "big.mp3", tt.audio)
			req := httptest.NewRequest(http.MethodPost, "/songs", body)
			req.Header.Set("Content-Type", contentType)
			rec := httptest.NewRecorder()
			h.ServeHTTP(rec, req)

			songs, err := servertest.Songs(st).Page(context.Background(), songs.ByTitle, nil, 10)
			if err != nil {
				t.Fatal(err)
			}
			wantUploadError(t, rec, http.StatusRequestEntityTooLarge, "Arquivo grande demais.")
			if len(songs) != 0 {
				t.Fatalf("got songs %+v, want none", songs)
			}
		})
	}
}

func TestUploadWithoutFile(t *testing.T) {
	st := servertest.NewStore(t)
	h := servertest.WithSession(t, server.New(st))
	multipartOf := func(write func(*multipart.Writer)) (*bytes.Buffer, string) {
		body := &bytes.Buffer{}
		form := multipart.NewWriter(body)
		write(form)
		form.Close()
		return body, form.FormDataContentType()
	}

	tests := []struct {
		name  string
		write func(*multipart.Writer)
	}{
		{"no fields", func(*multipart.Writer) {}},
		{"only another field", func(f *multipart.Writer) { f.WriteField("title", "Night Drive") }},
		// What a browser sends for a file input left empty.
		{"no file chosen", func(f *multipart.Writer) { f.CreateFormFile("file", "") }},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			body, contentType := multipartOf(tt.write)
			req := httptest.NewRequest(http.MethodPost, "/songs", body)
			req.Header.Set("Content-Type", contentType)
			rec := httptest.NewRecorder()
			h.ServeHTTP(rec, req)
			wantUploadError(t, rec, http.StatusUnprocessableEntity, "Escolha um arquivo MP3.")
		})
	}
}

// wantUploadError checks that rec is the HTML fragment showing msg.
func wantUploadError(t *testing.T, rec *httptest.ResponseRecorder, code int, msg string) {
	t.Helper()
	body := rec.Body.String()
	if rec.Code != code || !strings.HasPrefix(rec.Header().Get("Content-Type"), "text/html") || !strings.Contains(body, msg) {
		t.Fatalf("got %d %q %q, want %d text/html containing %q",
			rec.Code, rec.Header().Get("Content-Type"), body, code, msg)
	}
}

func TestUploadTitleAndArtist(t *testing.T) {
	tagged := append(id3Tag(map[string]string{"TIT2": "Tag Title", "TPE1": "Tag Artist"}), servertest.MP3Audio()...)

	tests := []struct {
		name          string
		audio         []byte
		before, after map[string]string // form fields around the file
		title, artist string
	}{
		{"from the file name", servertest.MP3Audio(), nil, nil, "Night Drive", ""},
		{"from the tags", tagged, nil, nil, "Tag Title", "Tag Artist"},
		{"fields override the tags", tagged,
			map[string]string{"title": "Typed Title", "artist": "Typed Artist"}, nil, "Typed Title", "Typed Artist"},
		{"fields after the file", tagged,
			nil, map[string]string{"title": "Typed Title", "artist": "Typed Artist"}, "Typed Title", "Typed Artist"},
		{"each field on its own", tagged, map[string]string{"artist": "Typed Artist"}, nil, "Tag Title", "Typed Artist"},
		{"blank fields count as absent", tagged, map[string]string{"title": "  ", "artist": ""}, nil, "Tag Title", "Tag Artist"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			st := servertest.NewStore(t)
			h := servertest.WithSession(t, server.New(st))

			body := &bytes.Buffer{}
			form := multipart.NewWriter(body)
			for k, v := range tt.before {
				form.WriteField(k, v)
			}
			part, err := form.CreateFormFile("file", "Night Drive.mp3")
			if err != nil {
				t.Fatal(err)
			}
			part.Write(tt.audio)
			for k, v := range tt.after {
				form.WriteField(k, v)
			}
			form.Close()
			req := httptest.NewRequest(http.MethodPost, "/songs", body)
			req.Header.Set("Content-Type", form.FormDataContentType())
			rec := httptest.NewRecorder()
			h.ServeHTTP(rec, req)

			songs, err := servertest.Songs(st).Page(context.Background(), songs.ByTitle, nil, 10)
			if err != nil {
				t.Fatal(err)
			}
			if rec.Code != http.StatusCreated || len(songs) != 1 ||
				songs[0].Title != tt.title || songs[0].Artist != tt.artist {
				t.Fatalf("got %d and songs %+v, want 201 and %q by %q", rec.Code, songs, tt.title, tt.artist)
			}
		})
	}
}

// id3Tag is an ID3v2.3 tag holding the given text frames in ISO-8859-1.
func id3Tag(frames map[string]string) []byte {
	var body []byte
	for id, text := range frames {
		body = append(body, id...)
		body = binary.BigEndian.AppendUint32(body, uint32(len(text)+1))
		body = append(body, 0, 0, 0) // flags, encoding
		body = append(body, text...)
	}
	n := len(body) // the header size is syncsafe: 7 bits per byte
	header := []byte{'I', 'D', '3', 3, 0, 0, byte(n >> 21 & 0x7F), byte(n >> 14 & 0x7F), byte(n >> 7 & 0x7F), byte(n & 0x7F)}
	return append(header, body...)
}

func TestUploadOfExistingAudioReturnsTheSong(t *testing.T) {
	st := servertest.NewStore(t)
	h := servertest.WithSession(t, server.New(st))
	send := func(title string) *httptest.ResponseRecorder {
		body := &bytes.Buffer{}
		form := multipart.NewWriter(body)
		form.WriteField("title", title)
		part, err := form.CreateFormFile("file", "song.mp3")
		if err != nil {
			t.Fatal(err)
		}
		part.Write(servertest.MP3Audio())
		form.Close()
		req := httptest.NewRequest(http.MethodPost, "/songs", body)
		req.Header.Set("Content-Type", form.FormDataContentType())
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, req)
		return rec
	}

	tests := []struct {
		title string
		code  int
		want  string
	}{
		{"First Title", http.StatusCreated, "Adicionada: First Title"},
		{"Second Title", http.StatusOK, "Já estava no catálogo: First Title"},
	}
	for _, tt := range tests {
		rec := send(tt.title)
		if rec.Code != tt.code || !strings.Contains(rec.Body.String(), tt.want) {
			t.Fatalf("upload as %q: got %d %q, want %d containing %q", tt.title, rec.Code, rec.Body.String(), tt.code, tt.want)
		}
	}

	songs, err := servertest.Songs(st).Page(context.Background(), songs.ByTitle, nil, 10)
	if err != nil {
		t.Fatal(err)
	}
	if len(songs) != 1 || songs[0].Title != "First Title" {
		t.Fatalf("got songs %+v, want only First Title", songs)
	}
}

func TestUploadRecordsWhoSentTheSong(t *testing.T) {
	st := servertest.NewStore(t)
	h := servertest.WithSession(t, server.New(st))
	body, contentType := servertest.UploadForm(t, "song.mp3", servertest.MP3Audio())
	req := httptest.NewRequest(http.MethodPost, "/songs", body)
	req.Header.Set("Content-Type", contentType)
	h.ServeHTTP(httptest.NewRecorder(), req)

	ctx := context.Background()
	tester, _, err := servertest.Accounts(st).PasswordHash(ctx, "tester")
	if err != nil {
		t.Fatal(err)
	}
	songs, err := servertest.Songs(st).Page(ctx, songs.ByTitle, nil, 10)
	if err != nil {
		t.Fatal(err)
	}
	if len(songs) != 1 || songs[0].UploadedBy != tester {
		t.Fatalf("got songs %+v, want one uploaded by user %d", songs, tester)
	}
}

func TestUploadOverQuotaRejected(t *testing.T) {
	st := servertest.NewStore(t)
	size := int64(len(servertest.MP3Audio()))
	h := servertest.WithSession(t, server.New(st, server.WithQuota(2*size)))

	// The last byte is frame payload, so changing it makes another song of the
	// same size.
	for i, wantCode := range []int{http.StatusCreated, http.StatusCreated, http.StatusRequestEntityTooLarge} {
		audio := servertest.MP3Audio()
		audio[len(audio)-1] = byte(i)
		body, contentType := servertest.UploadForm(t, "song.mp3", audio)
		req := httptest.NewRequest(http.MethodPost, "/songs", body)
		req.Header.Set("Content-Type", contentType)
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, req)

		if wantCode == http.StatusRequestEntityTooLarge {
			wantUploadError(t, rec, wantCode, "Sua cota de armazenamento está cheia.")
		} else if rec.Code != wantCode {
			t.Fatalf("upload %d: got %d %q, want %d", i, rec.Code, rec.Body.String(), wantCode)
		}
	}

	songs, err := servertest.Songs(st).Page(context.Background(), songs.ByTitle, nil, 10)
	if err != nil {
		t.Fatal(err)
	}
	if len(songs) != 2 {
		t.Fatalf("got songs %+v, want the two within the quota", songs)
	}
}

func TestOnlyAnAddedSongReloadsTheCatalog(t *testing.T) {
	h := servertest.WithSession(t, server.New(servertest.NewStore(t)))
	send := func() string {
		body, contentType := servertest.UploadForm(t, "Night Drive.mp3", servertest.MP3Audio())
		req := httptest.NewRequest(http.MethodPost, "/songs", body)
		req.Header.Set("Content-Type", contentType)
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, req)
		return rec.Header().Get("HX-Trigger")
	}

	// The catalog is in an order, so the answer does not say where a new song
	// goes: it has the list load itself again.
	if added := send(); added != "catalog-changed" {
		t.Errorf("added: got HX-Trigger %q, want catalog-changed", added)
	}
	if again := send(); again != "" {
		t.Errorf("already there: got HX-Trigger %q, want none", again)
	}
}

func TestUploadLeavesNoTempFile(t *testing.T) {
	complete, contentType := servertest.UploadForm(t, "song.mp3", servertest.MP3Audio())
	notMP3, notMP3Type := servertest.UploadForm(t, "fake.mp3", []byte("just some text"))

	tests := []struct {
		name        string
		body        []byte
		contentType string
		code        int
	}{
		{"added", complete.Bytes(), contentType, http.StatusCreated},
		{"not an MP3", notMP3.Bytes(), notMP3Type, http.StatusUnprocessableEntity},
		{"body cut short", complete.Bytes()[:complete.Len()/2], contentType, http.StatusInternalServerError},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			h := servertest.WithSession(t, server.New(servertest.NewStore(t)))
			spool := t.TempDir()
			t.Setenv("TMPDIR", spool)

			req := httptest.NewRequest(http.MethodPost, "/songs", bytes.NewReader(tt.body))
			req.Header.Set("Content-Type", tt.contentType)
			rec := httptest.NewRecorder()
			h.ServeHTTP(rec, req)

			if rec.Code != tt.code {
				t.Fatalf("got %d %q, want %d", rec.Code, rec.Body.String(), tt.code)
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

// Text fields are held in memory, so they have a limit of their own, below the
// one for the whole upload.
func TestUploadWithOversizedFieldRejected(t *testing.T) {
	h := servertest.WithSession(t, server.New(servertest.NewStore(t), server.WithMaxUpload(32<<20)))
	body := &bytes.Buffer{}
	form := multipart.NewWriter(body)
	form.WriteField("title", strings.Repeat("a", 11<<20))
	form.Close()
	req := httptest.NewRequest(http.MethodPost, "/songs", body)
	req.Header.Set("Content-Type", form.FormDataContentType())
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)

	wantUploadError(t, rec, http.StatusRequestEntityTooLarge, "Formulário grande demais.")
}

func TestUploadWithLongTitleOrArtistRejected(t *testing.T) {
	h := servertest.WithSession(t, server.New(servertest.NewStore(t)))
	for field, msg := range map[string]string{
		"title":  "Título grande demais.",
		"artist": "Nome do artista grande demais.",
	} {
		body := &bytes.Buffer{}
		form := multipart.NewWriter(body)
		form.WriteField(field, strings.Repeat("a", 201))
		part, err := form.CreateFormFile("file", "song.mp3")
		if err != nil {
			t.Fatal(err)
		}
		part.Write(servertest.MP3Audio())
		form.Close()
		req := httptest.NewRequest(http.MethodPost, "/songs", body)
		req.Header.Set("Content-Type", form.FormDataContentType())
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, req)
		wantUploadError(t, rec, http.StatusUnprocessableEntity, msg)
	}
}

// Each file picked is sent by upload.js in its own POST /songs, so that the size
// limit, the quota and the errors stay per file.
func TestCatalogUploadsFilesAndFolders(t *testing.T) {
	h := servertest.WithSession(t, server.New(servertest.NewStore(t)))
	page := func(path string) (int, string) {
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, path, nil))
		return rec.Code, rec.Body.String()
	}

	_, catalog := page("/")
	for _, want := range []*regexp.Regexp{
		regexp.MustCompile(`<input type="file" [^>]*multiple`),
		regexp.MustCompile(`<input type="file" [^>]*webkitdirectory`),
		regexp.MustCompile(`<script src="/static/upload\.js"`),
	} {
		if !want.MatchString(catalog) {
			t.Errorf("catalog lacks %s", want)
		}
	}
	if code, _ := page("/static/upload.js"); code != http.StatusOK {
		t.Errorf("GET /static/upload.js: got %d, want 200", code)
	}
}

// The queue itself lives in the browser, kept by upload.js: the page only gives
// it a place.
func TestUploadQueuePage(t *testing.T) {
	h := servertest.WithSession(t, server.New(servertest.NewStore(t)))
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/uploads", nil))

	if rec.Code != http.StatusOK {
		t.Fatalf("GET /uploads: got %d, want 200", rec.Code)
	}
	for _, want := range []string{`<a href="/uploads" aria-current="page">Envios</a>`, `id="upload-queue"`} {
		if !strings.Contains(rec.Body.String(), want) {
			t.Errorf("page lacks %s", want)
		}
	}
}
