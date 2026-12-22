package server

import (
	"errors"
	"fmt"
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

func addAuthRoutes(mux *http.ServeMux, st *store.Store) {
	hasher := auth.NewHasher(auth.DefaultParams, auth.NewSemaphore(maxConcurrentHashes))
	mux.HandleFunc("GET /login", func(w http.ResponseWriter, r *http.Request) {
		render(w, "login.html", loginPage{})
	})
	mux.HandleFunc("POST /register", register(st, hasher))
	mux.HandleFunc("POST /login", login(st, hasher))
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
		startSession(w, r, st, id)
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

// requireSession lets through requests carrying a live session cookie and
// sends the rest to the login page.
func requireSession(st *store.Store, h http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		c, err := r.Cookie(sessionCookie)
		if err == nil {
			_, err = st.SessionUser(r.Context(), c.Value)
		}
		if errors.Is(err, http.ErrNoCookie) || errors.Is(err, store.ErrNotFound) {
			http.Redirect(w, r, "/login", http.StatusSeeOther)
			return
		}
		if err != nil {
			serverError(w, "session", err)
			return
		}
		h.ServeHTTP(w, r)
	})
}
