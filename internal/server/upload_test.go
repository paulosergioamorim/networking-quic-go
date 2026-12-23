package server_test

import (
	"bytes"
	"crypto/tls"
	"io"
	"mime/multipart"
	"net/http"
	"net/http/cookiejar"
	"net/url"
	"regexp"
	"testing"
	"time"

	"github.com/quic-go/quic-go/http3"

	"github.com/paulosergioamorim/networking-quic-go/internal/server"
)

func TestUploadedSongPlaysOverHTTP3(t *testing.T) {
	_, udpAddr, pool := serve(t, server.New(newStore(t)))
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

	audio := []byte("ID3\x04uploaded mp3 bytes")
	var body bytes.Buffer
	form := multipart.NewWriter(&body)
	part, err := form.CreateFormFile("file", "Night Drive.mp3")
	if err != nil {
		t.Fatal(err)
	}
	part.Write(audio)
	form.Close()

	resp, err = client.Post(base+"/songs", form.FormDataContentType(), &body)
	if err != nil {
		t.Fatal(err)
	}
	resp.Body.Close()
	if resp.StatusCode != http.StatusCreated || resp.Proto != "HTTP/3.0" {
		t.Fatalf("POST /songs: got %d %s, want 201 HTTP/3.0", resp.StatusCode, resp.Proto)
	}

	status, catalog := get(t, client, base+"/")
	id := regexp.MustCompile(`hx-get="/player\?song=(\d+)"[^>]*aria-label="Tocar Night Drive"`).FindStringSubmatch(catalog)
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
