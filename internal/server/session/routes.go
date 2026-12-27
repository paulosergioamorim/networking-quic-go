package session

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"time"
	"unicode/utf8"

	"github.com/paulosergioamorim/networking-quic-go/internal/auth"
	"github.com/paulosergioamorim/networking-quic-go/internal/server/shared"
	"github.com/paulosergioamorim/networking-quic-go/internal/store"
)

const (
	sessionCookie = "session"
	sessionTTL    = 30 * 24 * time.Hour
	// Each argon2 computation holds its memory parameter (19 MiB by default),
	// so this caps hashing at about 190 MiB however many logins arrive.
	maxConcurrentHashes = 10
	// NIST SP 800-63B minimum for a password that is the only factor,
	// counted in code points.
	minPasswordLength = 15
)

// Routes registers what logging in needs, open to anyone.
func Routes(mux *http.ServeMux, st *store.Store, params auth.Params) {
	hasher := auth.NewHasher(params, auth.NewSemaphore(maxConcurrentHashes))
	mux.HandleFunc("GET /login", func(w http.ResponseWriter, r *http.Request) {
		shared.Render(w, "login.html", loginPage{})
	})
	attempts := newAttemptLimiter()
	const tooMany = "Muitas tentativas. Aguarde um minuto."
	mux.HandleFunc("POST /register", attempts.limit(register(st, hasher), loginPage{RegisterError: tooMany}))
	mux.HandleFunc("POST /login", attempts.limit(login(st, hasher), loginPage{LoginError: tooMany}))
}

// SessionRoutes registers what needs a session.
func SessionRoutes(mux *http.ServeMux, st *store.Store) {
	mux.HandleFunc("POST /logout", logout(st))
}

func register(st *store.Store, hasher *auth.Hasher) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		password := r.PostFormValue("password")
		if utf8.RuneCountInString(password) < minPasswordLength {
			shared.RenderStatus(w, http.StatusUnprocessableEntity, "login.html", loginPage{
				RegisterError: fmt.Sprintf("A senha precisa de pelo menos %d caracteres.", minPasswordLength),
			})
			return
		}
		hash, err := hasher.Hash(r.Context(), password)
		if err != nil {
			shared.ServerError(w, "register", err)
			return
		}
		id, err := st.CreateUser(r.Context(), r.PostFormValue("username"), hash)
		if errors.Is(err, store.ErrUsernameTaken) {
			shared.RenderStatus(w, http.StatusConflict, "login.html", loginPage{RegisterError: "Esse usuário já existe."})
			return
		}
		if err != nil {
			shared.ServerError(w, "register", err)
			return
		}
		startSession(w, r, st, id)
	}
}

func login(st *store.Store, hasher *auth.Hasher) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		id, hash, err := st.PasswordHash(r.Context(), r.PostFormValue("username"))
		if errors.Is(err, store.ErrNotFound) {
			if err := hasher.VerifyMissing(r.Context(), r.PostFormValue("password")); err != nil {
				shared.ServerError(w, "login", err)
				return
			}
			rejectLogin(w)
			return
		}
		if err != nil {
			shared.ServerError(w, "login", err)
			return
		}
		ok, err := hasher.Verify(r.Context(), r.PostFormValue("password"), hash)
		if err != nil {
			shared.ServerError(w, "login", err)
			return
		}
		if !ok {
			rejectLogin(w)
			return
		}
		rehash(r.Context(), st, hasher, id, r.PostFormValue("password"), hash)
		startSession(w, r, st, id)
	}
}

func logout(st *store.Store) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		// RequireSession has already found the cookie.
		c, err := r.Cookie(sessionCookie)
		if err == nil {
			err = st.DeleteSession(r.Context(), c.Value)
		}
		if err != nil {
			shared.ServerError(w, "logout", err)
			return
		}
		http.SetCookie(w, &http.Cookie{Name: sessionCookie, Path: "/", MaxAge: -1, HttpOnly: true, Secure: true, SameSite: http.SameSiteLaxMode})
		http.Redirect(w, r, "/login", http.StatusSeeOther)
	}
}

// rehash upgrades a hash weaker than the current parameters, while the password
// is at hand. A failure only logs: the credentials were right, and the next
// login tries again.
func rehash(ctx context.Context, st *store.Store, hasher *auth.Hasher, userID int64, password, old string) {
	stale, err := hasher.NeedsRehash(old)
	if err == nil && !stale {
		return
	}
	var hash string
	if err == nil {
		hash, err = hasher.Hash(ctx, password)
	}
	if err == nil {
		err = st.SetPasswordHash(ctx, userID, hash)
	}
	if err != nil {
		slog.Error("rehash password", "user", userID, "err", err)
	}
}

// startSession logs userID in: it opens a session, sets its cookie and
// redirects to the catalog.
func startSession(w http.ResponseWriter, r *http.Request, st *store.Store, userID int64) {
	token, err := st.CreateSession(r.Context(), userID, sessionTTL)
	if err != nil {
		shared.ServerError(w, "start session", err)
		return
	}
	http.SetCookie(w, &http.Cookie{
		Name:     sessionCookie,
		Value:    token,
		Path:     "/",
		MaxAge:   int(sessionTTL / time.Second),
		HttpOnly: true,
		Secure:   true,
		SameSite: http.SameSiteLaxMode,
	})
	http.Redirect(w, r, "/", http.StatusSeeOther)
}
