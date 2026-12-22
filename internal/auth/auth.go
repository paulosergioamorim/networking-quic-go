// Package auth hashes and verifies passwords with argon2id.
package auth

import (
	"crypto/rand"
	"crypto/subtle"
	"encoding/base64"
	"errors"
	"fmt"
	"strings"

	"golang.org/x/crypto/argon2"
)

const (
	saltLen = 16
	hashLen = 32
)

var ErrMalformedHash = errors.New("malformed password hash")

var b64 = base64.RawStdEncoding

// Params are argon2id's cost parameters.
type Params struct {
	MemoryKiB uint32
	Time      uint32 // passes over memory
	Threads   uint8  // lanes
}

// DefaultParams is OWASP's minimum argon2id configuration: 19 MiB of memory,
// 2 passes, 1 lane.
var DefaultParams = Params{MemoryKiB: 19 * 1024, Time: 2, Threads: 1}

// Hash returns password's argon2id hash under p in PHC string format:
// $argon2id$v=19$m=19456,t=2,p=1$<salt>$<hash>.
func Hash(password string, p Params) (string, error) {
	salt := make([]byte, saltLen)
	if _, err := rand.Read(salt); err != nil {
		return "", fmt.Errorf("hash password: %w", err)
	}
	key := argon2.IDKey([]byte(password), salt, p.Time, p.MemoryKiB, p.Threads, hashLen)
	return encode(p, salt, key), nil
}

// encode writes the PHC string that parse reads.
func encode(p Params, salt, key []byte) string {
	return fmt.Sprintf("$argon2id$v=%d$m=%d,t=%d,p=%d$%s$%s",
		argon2.Version, p.MemoryKiB, p.Time, p.Threads, b64.EncodeToString(salt), b64.EncodeToString(key))
}

// Verify reports whether password matches encoded, a hash from Hash.
func Verify(password, encoded string) (bool, error) {
	h, err := parse(encoded)
	if err != nil {
		return false, err
	}
	got := argon2.IDKey([]byte(password), h.salt, h.params.Time, h.params.MemoryKiB, h.params.Threads, uint32(len(h.key)))
	return subtle.ConstantTimeCompare(got, h.key) == 1, nil
}

// NeedsRehash reports whether encoded was hashed with any parameter below p.
func NeedsRehash(encoded string, p Params) (bool, error) {
	h, err := parse(encoded)
	if err != nil {
		return false, err
	}
	return h.params.MemoryKiB < p.MemoryKiB || h.params.Time < p.Time || h.params.Threads < p.Threads, nil
}

type phc struct {
	params    Params
	salt, key []byte
}

func parse(encoded string) (phc, error) {
	parts := strings.Split(encoded, "$")
	if len(parts) != 6 || parts[0] != "" || parts[1] != "argon2id" {
		return phc{}, ErrMalformedHash
	}
	if parts[2] != fmt.Sprintf("v=%d", argon2.Version) {
		return phc{}, ErrMalformedHash
	}
	var h phc
	p := &h.params
	// Sscanf ignores whatever follows the last verb; re-encoding rejects trailing
	// or non-canonical fields.
	_, err := fmt.Sscanf(parts[3], "m=%d,t=%d,p=%d", &p.MemoryKiB, &p.Time, &p.Threads)
	if err != nil || parts[3] != fmt.Sprintf("m=%d,t=%d,p=%d", p.MemoryKiB, p.Time, p.Threads) {
		return phc{}, ErrMalformedHash
	}
	// argon2.IDKey panics on zero passes or threads.
	if p.Time < 1 || p.Threads < 1 {
		return phc{}, ErrMalformedHash
	}
	if h.salt, err = b64.DecodeString(parts[4]); err != nil {
		return phc{}, ErrMalformedHash
	}
	if h.key, err = b64.DecodeString(parts[5]); err != nil || len(h.key) == 0 {
		return phc{}, ErrMalformedHash
	}
	return h, nil
}
