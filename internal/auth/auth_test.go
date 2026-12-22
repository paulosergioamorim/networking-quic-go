package auth_test

import (
	"regexp"
	"testing"

	"github.com/paulosergioamorim/networking-quic-go/internal/auth"
)

// PHC string with OWASP's minimum argon2id parameters; unpadded base64 of a
// 16-byte salt is 22 characters, of a 32-byte hash 43.
var phcFormat = regexp.MustCompile(`^\$argon2id\$v=19\$m=19456,t=2,p=1\$[A-Za-z0-9+/]{22}\$[A-Za-z0-9+/]{43}$`)

func TestHashVerify(t *testing.T) {
	const password = "correct horse battery"
	hash, err := auth.Hash(password)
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
	a, err := auth.Hash("same")
	if err != nil {
		t.Fatal(err)
	}
	b, err := auth.Hash("same")
	if err != nil {
		t.Fatal(err)
	}
	if a == b {
		t.Fatalf("two hashes of the same password are equal: %q", a)
	}
}
