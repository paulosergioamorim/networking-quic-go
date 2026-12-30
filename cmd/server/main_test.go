package main

import (
	"bytes"
	"context"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/tls"
	"crypto/x509"
	"encoding/pem"
	"errors"
	"io"
	"math/big"
	"mime/multipart"
	"net"
	"net/http"
	"net/http/cookiejar"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/paulosergioamorim/networking-quic-go/internal/database"
	"github.com/paulosergioamorim/networking-quic-go/internal/server/servertest"
)

func TestUploadLimitFlags(t *testing.T) {
	// Four silent MPEG-1 Layer III frames, 1668 bytes.
	audio := bytes.Repeat(append([]byte{0xFF, 0xFB, 0x90, 0x00}, make([]byte, 413)...), 4)

	for _, tt := range []struct{ flag, message string }{
		{"-max-upload=1000", "Arquivo grande demais."},
		{"-quota=1000", "Sua cota de armazenamento está cheia."},
	} {
		t.Run(tt.flag, func(t *testing.T) {
			client, base := startServer(t, tt.flag)
			resp, err := client.PostForm(base+"/register", url.Values{"username": {"ana"}, "password": {"correct horse battery"}})
			if err != nil {
				t.Fatal(err)
			}
			resp.Body.Close()

			var body bytes.Buffer
			form := multipart.NewWriter(&body)
			part, err := form.CreateFormFile("file", "song.mp3")
			if err != nil {
				t.Fatal(err)
			}
			part.Write(audio)
			form.Close()
			resp, err = client.Post(base+"/songs", form.FormDataContentType(), &body)
			if err != nil {
				t.Fatal(err)
			}
			defer resp.Body.Close()
			got, err := io.ReadAll(resp.Body)
			if err != nil {
				t.Fatal(err)
			}

			if resp.StatusCode != http.StatusRequestEntityTooLarge || !strings.Contains(string(got), tt.message) {
				t.Fatalf("POST /songs: got %d %q, want 413 containing %q", resp.StatusCode, got, tt.message)
			}
		})
	}
}

// startServer runs "server flags..." with a fresh database and certificate, and
// returns a client that trusts it once it answers.
func startServer(t *testing.T, flags ...string) (*http.Client, string) {
	t.Helper()
	dir := t.TempDir()

	key, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	tmpl := &x509.Certificate{
		SerialNumber: big.NewInt(1),
		IPAddresses:  []net.IP{net.IPv4(127, 0, 0, 1)},
		NotBefore:    time.Now().Add(-time.Hour),
		NotAfter:     time.Now().Add(time.Hour),
	}
	der, err := x509.CreateCertificate(rand.Reader, tmpl, tmpl, &key.PublicKey, key)
	if err != nil {
		t.Fatal(err)
	}
	keyDER, err := x509.MarshalECPrivateKey(key)
	if err != nil {
		t.Fatal(err)
	}
	for name, block := range map[string]*pem.Block{
		"cert.pem": {Type: "CERTIFICATE", Bytes: der},
		"key.pem":  {Type: "EC PRIVATE KEY", Bytes: keyDER},
	} {
		if err := os.WriteFile(filepath.Join(dir, name), pem.EncodeToMemory(block), 0o600); err != nil {
			t.Fatal(err)
		}
	}

	// The command does not report a port of its own choosing, so one is found
	// free here and released to it.
	l, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	addr := l.Addr().String()
	l.Close()

	var out bytes.Buffer
	cmd := exec.Command(os.Args[0], append([]string{"-addr", addr}, flags...)...)
	cmd.Env = append(os.Environ(), runMain+"=1")
	cmd.Dir = dir
	cmd.Stdout, cmd.Stderr = &out, &out
	if err := cmd.Start(); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		cmd.Process.Kill()
		cmd.Wait()
		if t.Failed() {
			t.Logf("server output:\n%s", out.String())
		}
	})

	leaf, err := x509.ParseCertificate(der)
	if err != nil {
		t.Fatal(err)
	}
	pool := x509.NewCertPool()
	pool.AddCert(leaf)
	jar, err := cookiejar.New(nil)
	if err != nil {
		t.Fatal(err)
	}
	transport := &http.Transport{TLSClientConfig: &tls.Config{RootCAs: pool}}
	t.Cleanup(transport.CloseIdleConnections)
	client := &http.Client{Transport: transport, Jar: jar, Timeout: 10 * time.Second}

	base := "https://" + addr
	for deadline := time.Now().Add(10 * time.Second); ; {
		resp, err := client.Get(base + "/login")
		if err == nil {
			resp.Body.Close()
			return client, base
		}
		if time.Now().After(deadline) {
			t.Fatalf("server did not answer: %v", err)
		}
		time.Sleep(20 * time.Millisecond)
	}
}

// The test binary doubles as the server command, so that tests see its real
// arguments and exit status.
const runMain = "TEST_RUN_MAIN"

func TestMain(m *testing.M) {
	if os.Getenv(runMain) != "" {
		main()
		return
	}
	os.Exit(m.Run())
}

// command runs "server args..." and returns its output and exit error.
func command(t *testing.T, args ...string) ([]byte, error) {
	t.Helper()
	cmd := exec.Command(os.Args[0], args...)
	cmd.Env = append(os.Environ(), runMain+"=1")
	cmd.Dir = t.TempDir()
	return cmd.CombinedOutput()
}

// dbWithUser creates a database holding the user "ana".
func dbWithUser(t *testing.T) (path string, db *database.DB, id int64) {
	t.Helper()
	path = filepath.Join(t.TempDir(), "test.db")
	db, err := database.Open(path)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { db.Close() })
	id, err = servertest.Accounts(db).CreateUser(context.Background(), "ana", "hash")
	if err != nil {
		t.Fatal(err)
	}
	return path, db, id
}

func wantAdmin(t *testing.T, db *database.DB, id int64, want bool) {
	t.Helper()
	token, err := servertest.Accounts(db).CreateSession(context.Background(), id, time.Hour)
	if err != nil {
		t.Fatal(err)
	}
	got, err := servertest.Accounts(db).SessionUser(context.Background(), token)
	if err != nil || got.Admin != want {
		t.Fatalf("admin role: got %v, err %v; want %v", got.Admin, err, want)
	}
}

func TestAdminGrantAndRevoke(t *testing.T) {
	path, db, id := dbWithUser(t)

	for _, step := range []struct {
		action string
		admin  bool
	}{{"grant", true}, {"revoke", false}} {
		if out, err := command(t, "admin", "-db", path, step.action, "ana"); err != nil {
			t.Fatalf("admin %s: %v\n%s", step.action, err, out)
		}
		wantAdmin(t, db, id, step.admin)
	}
}

func TestAdminRejects(t *testing.T) {
	for name, args := range map[string][]string{
		"unknown user":    {"grant", "bia"},
		"unknown action":  {"promote", "ana"},
		"no username":     {"grant"},
		"extra arguments": {"revoke", "ana", "bia"},
		"nothing":         {},
	} {
		t.Run(name, func(t *testing.T) {
			path, db, id := dbWithUser(t)
			if err := servertest.Accounts(db).SetAdmin(context.Background(), "ana", true); err != nil {
				t.Fatal(err)
			}

			out, err := command(t, append([]string{"admin", "-db", path}, args...)...)
			var exit *exec.ExitError
			if !errors.As(err, &exit) {
				t.Fatalf("admin %q: got err %v, want a non-zero exit\n%s", args, err, out)
			}
			// A mistyped command must not change anyone's role.
			wantAdmin(t, db, id, true)
		})
	}
}
