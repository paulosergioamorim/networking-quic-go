package auth_test

import (
	"errors"
	"fmt"
	"regexp"
	"strings"
	"testing"

	"github.com/paulosergioamorim/networking-quic-go/internal/auth"
)

// PHC string with OWASP's minimum argon2id parameters; unpadded base64 of a
// 16-byte salt is 22 characters, of a 32-byte hash 43.
var phcFormat = regexp.MustCompile(`^\$argon2id\$v=19\$m=19456,t=2,p=1\$[A-Za-z0-9+/]{22}\$[A-Za-z0-9+/]{43}$`)

func TestHashVerify(t *testing.T) {
	const password = "correct horse battery"
	hash, err := auth.Hash(password, auth.DefaultParams)
	if err != nil {
		t.Fatal(err)
	}
	if !phcFormat.MatchString(hash) {
		t.Errorf("Hash = %q, want PHC format %s", hash, phcFormat)
	}

	tests := []struct {
		name     string
		password string
		want     bool
	}{
		{"right password", password, true},
		{"wrong password", "correct horse battery!", false},
		{"empty password", "", false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := auth.Verify(tt.password, hash)
			if err != nil || got != tt.want {
				t.Fatalf("Verify(%q) = %v, %v; want %v, nil", tt.password, got, err, tt.want)
			}
		})
	}
}

func TestHashSaltsEachPassword(t *testing.T) {
	a, err := auth.Hash("same", auth.DefaultParams)
	if err != nil {
		t.Fatal(err)
	}
	b, err := auth.Hash("same", auth.DefaultParams)
	if err != nil {
		t.Fatal(err)
	}
	if a == b {
		t.Fatalf("two hashes of the same password are equal: %q", a)
	}
}

func TestNeedsRehash(t *testing.T) {
	// phc builds a well-formed hash string with the given parameters; NeedsRehash
	// only reads them, so the salt and hash bytes are arbitrary.
	phc := func(m, t, p int) string {
		return fmt.Sprintf("$argon2id$v=19$m=%d,t=%d,p=%d$c2FsdHNhbHRzYWx0c2FsdA$%s", m, t, p, strings.Repeat("A", 43))
	}
	owasp := auth.Params{MemoryKiB: 19456, Time: 2, Threads: 1}

	tests := []struct {
		name    string
		encoded string
		current auth.Params
		want    bool
	}{
		{"same parameters", phc(19456, 2, 1), owasp, false},
		{"all above", phc(65536, 3, 2), owasp, false},
		{"less memory", phc(12288, 2, 1), owasp, true},
		{"fewer passes", phc(19456, 1, 1), owasp, true},
		{"fewer passes despite more memory", phc(47104, 1, 1), owasp, true},
		{"fewer threads", phc(19456, 2, 1), auth.Params{MemoryKiB: 19456, Time: 2, Threads: 2}, true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := auth.NeedsRehash(tt.encoded, tt.current)
			if err != nil || got != tt.want {
				t.Fatalf("NeedsRehash(%q, %+v) = %v, %v; want %v, nil", tt.encoded, tt.current, got, err, tt.want)
			}
		})
	}
}

func TestDefaultParamsAreOWASPMinimum(t *testing.T) {
	want := auth.Params{MemoryKiB: 19456, Time: 2, Threads: 1}
	if auth.DefaultParams != want {
		t.Fatalf("DefaultParams = %+v, want %+v", auth.DefaultParams, want)
	}
}

func TestMalformedHash(t *testing.T) {
	const salt, key = "c2FsdHNhbHRzYWx0c2FsdA", "AAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAA"
	tests := []struct {
		name    string
		encoded string
	}{
		{"empty", ""},
		{"plain text", "hunter2"},
		{"other algorithm", "$argon2i$v=19$m=19456,t=2,p=1$" + salt + "$" + key},
		{"other version", "$argon2id$v=16$m=19456,t=2,p=1$" + salt + "$" + key},
		{"missing parameters", "$argon2id$v=19$" + salt + "$" + key},
		{"non-numeric memory", "$argon2id$v=19$m=lots,t=2,p=1$" + salt + "$" + key},
		{"trailing parameter", "$argon2id$v=19$m=19456,t=2,p=1,x=9$" + salt + "$" + key},
		{"zero passes", "$argon2id$v=19$m=19456,t=0,p=1$" + salt + "$" + key},
		{"zero threads", "$argon2id$v=19$m=19456,t=2,p=0$" + salt + "$" + key},
		{"threads overflow", "$argon2id$v=19$m=19456,t=2,p=256$" + salt + "$" + key},
		{"salt not base64", "$argon2id$v=19$m=19456,t=2,p=1$not*base64$" + key},
		{"empty hash", "$argon2id$v=19$m=19456,t=2,p=1$" + salt + "$"},
		{"extra field", "$argon2id$v=19$m=19456,t=2,p=1$" + salt + "$" + key + "$x"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if ok, err := auth.Verify("password", tt.encoded); ok || !errors.Is(err, auth.ErrMalformedHash) {
				t.Errorf("Verify(%q) = %v, %v; want false, ErrMalformedHash", tt.encoded, ok, err)
			}
			if _, err := auth.NeedsRehash(tt.encoded, auth.DefaultParams); !errors.Is(err, auth.ErrMalformedHash) {
				t.Errorf("NeedsRehash(%q) error = %v, want ErrMalformedHash", tt.encoded, err)
			}
		})
	}
}
