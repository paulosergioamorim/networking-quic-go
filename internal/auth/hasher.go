package auth

import "context"

// Hasher hashes and verifies passwords under fixed parameters, running at most
// as many argon2 computations at once as its semaphore admits.
type Hasher struct {
	params Params
	sem    *Semaphore
	decoy  string // a hash under params that no password is expected to match
}

func NewHasher(p Params, sem *Semaphore) *Hasher {
	// Verify derives a key from the parameters, salt and key length alone, so
	// zeros cost as much as a real hash without computing one here.
	decoy := encode(p, make([]byte, saltLen), make([]byte, hashLen))
	return &Hasher{params: p, sem: sem, decoy: decoy}
}

// Hash is Hash under h's parameters, once a slot is free or ctx ends.
func (h *Hasher) Hash(ctx context.Context, password string) (string, error) {
	if err := h.sem.Acquire(ctx); err != nil {
		return "", err
	}
	defer h.sem.Release()
	return Hash(password, h.params)
}

// Verify is Verify, once a slot is free or ctx ends.
func (h *Hasher) Verify(ctx context.Context, password, encoded string) (bool, error) {
	if err := h.sem.Acquire(ctx); err != nil {
		return false, err
	}
	defer h.sem.Release()
	return Verify(password, encoded)
}

// VerifyMissing does the work of Verify for a user that does not exist, so
// response times do not tell which usernames are taken.
func (h *Hasher) VerifyMissing(ctx context.Context, password string) error {
	_, err := h.Verify(ctx, password, h.decoy)
	return err
}

// NeedsRehash reports whether encoded is weaker than what h produces. It only
// parses, so it takes no semaphore slot.
func (h *Hasher) NeedsRehash(encoded string) (bool, error) {
	return NeedsRehash(encoded, h.params)
}
