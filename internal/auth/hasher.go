package auth

import "context"

// Hasher hashes and verifies passwords under fixed parameters, running at most
// as many argon2 computations at once as its semaphore admits.
type Hasher struct {
	params Params
	sem    *Semaphore
}

func NewHasher(p Params, sem *Semaphore) *Hasher {
	return &Hasher{params: p, sem: sem}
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
