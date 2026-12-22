package server

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"time"
	"unicode/utf8"

	"github.com/paulosergioamorim/networking-quic-go/internal/auth"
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

// loginPage is what login.html shows besides its two forms.
type loginPage struct {
	LoginError, RegisterError string
}

// rejectLogin answers an unknown user and a wrong password alike.
func rejectLogin(w http.ResponseWriter) {
	renderStatus(w, http.StatusUnauthorized, "login.html", loginPage{LoginError: "Usuário ou senha inválidos."})
}

func addAuthRoutes(mux *http.ServeMux, st *store.Store, params auth.Params) {
	hasher := auth.NewHasher(params, auth.NewSemaphore(maxConcurrentHashes))
	mux.HandleFunc("GET /login", func(w http.ResponseWriter, r *http.Request) {
		render(w, "login.html", loginPage{})
	})
	attempts := newAttemptLimiter()
	const tooMany = "Muitas tentativas. Aguarde um minuto."
	mux.HandleFunc("POST /register", attempts.limit(register(st, hasher), loginPage{RegisterError: tooMany}))
	mux.HandleFunc("POST /login", attempts.limit(login(st, hasher), loginPage{LoginError: tooMany}))
}

func register(st *store.Store, hasher *auth.Hasher) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		password := r.PostFormValue("password")
		if utf8.RuneCountInString(password) < minPasswordLength {
			renderStatus(w, http.StatusUnprocessableEntity, "login.html", loginPage{
				RegisterError: fmt.Sprintf("A senha precisa de pelo menos %d caracteres.", minPasswordLength),
			})
			return
		}
		hash, err := hasher.Hash(r.Context(), password)
		if err != nil {
			serverError(w, "register", err)
			return
		}
		id, err := st.CreateUser(r.Context(), r.PostFormValue("username"), hash)
		if errors.Is(err, store.ErrUsernameTaken) {
			renderStatus(w, http.StatusConflict, "login.html", loginPage{RegisterError: "Esse usuário já existe."})
			return
		}
		if err != nil {
			serverError(w, "register", err)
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
				serverError(w, "login", err)
				return
			}
			rejectLogin(w)
			return
		}
		if err != nil {
			serverError(w, "login", err)
			return
		}
		ok, err := hasher.Verify(r.Context(), r.PostFormValue("password"), hash)
		if err != nil {
			serverError(w, "login", err)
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

func addLogoutRoute(mux *http.ServeMux, st *store.Store) {
	mux.HandleFunc("POST /logout", logout(st))
}

func logout(st *store.Store) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		// requireSession has already found the cookie.
		c, err := r.Cookie(sessionCookie)
		if err == nil {
			err = st.DeleteSession(r.Context(), c.Value)
		}
		if err != nil {
			serverError(w, "logout", err)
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
		serverError(w, "start session", err)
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

type userIDKey struct{}

// sessionUserID returns the user that requireSession identified.
func sessionUserID(r *http.Request) int64 {
	id, _ := r.Context().Value(userIDKey{}).(int64)
	return id
}

// requireSession lets through requests carrying a live session cookie and
// sends the rest to the login page.
func requireSession(st *store.Store, h http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var userID int64
		c, err := r.Cookie(sessionCookie)
		if err == nil {
			userID, err = st.SessionUser(r.Context(), c.Value)
		}
		if errors.Is(err, http.ErrNoCookie) || errors.Is(err, store.ErrNotFound) {
			if r.Header.Get("HX-Request") == "true" {
				// The XHR would follow a 303 itself; htmx has to move the window.
				w.Header().Set("HX-Redirect", "/login")
				w.WriteHeader(http.StatusUnauthorized)
				return
			}
			http.Redirect(w, r, "/login", http.StatusSeeOther)
			return
		}
		if err != nil {
			serverError(w, "session", err)
			return
		}
		if t := requestConn(r); t != nil {
			t.userID.Store(userID)
		}
		h.ServeHTTP(w, r.WithContext(context.WithValue(r.Context(), userIDKey{}, userID)))
	})
}
