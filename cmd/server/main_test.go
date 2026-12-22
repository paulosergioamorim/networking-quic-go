package main

import (
	"context"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"testing"

	"github.com/paulosergioamorim/networking-quic-go/internal/store"
)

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
func dbWithUser(t *testing.T) (path string, st *store.Store, id int64) {
	t.Helper()
	path = filepath.Join(t.TempDir(), "test.db")
	st, err := store.Open(path)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { st.Close() })
	id, err = st.CreateUser(context.Background(), "ana", "hash")
	if err != nil {
		t.Fatal(err)
	}
	return path, st, id
}

func wantAdmin(t *testing.T, st *store.Store, id int64, want bool) {
	t.Helper()
	got, err := st.IsAdmin(context.Background(), id)
	if err != nil || got != want {
		t.Fatalf("IsAdmin: got %v, err %v; want %v", got, err, want)
	}
}

func TestAdminGrantAndRevoke(t *testing.T) {
	db, st, id := dbWithUser(t)

	for _, step := range []struct {
		action string
		admin  bool
	}{{"grant", true}, {"revoke", false}} {
		if out, err := command(t, "admin", "-db", db, step.action, "ana"); err != nil {
			t.Fatalf("admin %s: %v\n%s", step.action, err, out)
		}
		wantAdmin(t, st, id, step.admin)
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
			db, st, id := dbWithUser(t)
			if err := st.SetAdmin(context.Background(), "ana", true); err != nil {
				t.Fatal(err)
			}

			out, err := command(t, append([]string{"admin", "-db", db}, args...)...)
			var exit *exec.ExitError
			if !errors.As(err, &exit) {
				t.Fatalf("admin %q: got err %v, want a non-zero exit\n%s", args, err, out)
			}
			// A mistyped command must not change anyone's role.
			wantAdmin(t, st, id, true)
		})
	}
}
