package accounts

import (
	"embed"
	"errors"
	"fmt"
	"net"
	"net/http"
	"time"

	"github.com/paulosergioamorim/networking-quic-go/internal/apperr"
	"github.com/paulosergioamorim/networking-quic-go/internal/auth"
	"github.com/paulosergioamorim/networking-quic-go/internal/connections"
	"github.com/paulosergioamorim/networking-quic-go/internal/web"
)

const sessionCookie = "session"

//go:embed templates
var templateFS embed.FS

var views = web.NewViews(templateFS)

// loginPage is what login.html shows besides its two forms.
type loginPage struct {
	LoginError, RegisterError string
}

// PublicRoutes registers what logging in needs, open to anyone.
func PublicRoutes(mux *http.ServeMux, svc *Service) {
	mux.HandleFunc("GET /login", func(w http.ResponseWriter, r *http.Request) {
		views.Render(w, "login.html", loginPage{})
	})
	attempts := newAttemptLimiter()
	const tooMany = "Muitas tentativas. Aguarde um minuto."
	mux.Handle("POST /register", attempts.limit(register(svc), loginPage{RegisterError: tooMany}))
	mux.Handle("POST /login", attempts.limit(login(svc), loginPage{LoginError: tooMany}))
}

// Routes registers what needs a session.
func Routes(mux *http.ServeMux, svc *Service) {
	mux.Handle("POST /logout", logout(svc))
}

func register(svc *Service) web.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) error {
		token, err := svc.Register(r.Context(), r.PostFormValue("username"), r.PostFormValue("password"))
		switch {
		case err == nil:
			logIn(w, r, token)
		case errors.Is(err, ErrPasswordTooShort):
			views.RenderStatus(w, http.StatusUnprocessableEntity, "login.html", loginPage{
				RegisterError: fmt.Sprintf("A senha precisa de pelo menos %d caracteres.", minPasswordLength),
			})
		case errors.Is(err, ErrUsernameTaken):
			views.RenderStatus(w, http.StatusConflict, "login.html", loginPage{RegisterError: "Esse usuário já existe."})
		default:
			return err
		}
		return nil
	}
}

func login(svc *Service) web.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) error {
		token, err := svc.Login(r.Context(), r.PostFormValue("username"), r.PostFormValue("password"))
		if errors.Is(err, ErrBadCredentials) {
			views.RenderStatus(w, http.StatusUnauthorized, "login.html", loginPage{LoginError: "Usuário ou senha inválidos."})
			return nil
		}
		if err != nil {
			return err
		}
		logIn(w, r, token)
		return nil
	}
}

func logout(svc *Service) web.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) error {
		// RequireSession has already found the cookie.
		c, err := r.Cookie(sessionCookie)
		if err == nil {
			err = svc.DeleteSession(r.Context(), c.Value)
		}
		if err != nil {
			return err
		}
		http.SetCookie(w, &http.Cookie{Name: sessionCookie, Path: "/", MaxAge: -1, HttpOnly: true, Secure: true, SameSite: http.SameSiteLaxMode})
		http.Redirect(w, r, "/login", http.StatusSeeOther)
		return nil
	}
}

// logIn hands the browser the session token and sends it to the catalog.
func logIn(w http.ResponseWriter, r *http.Request, token string) {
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

// Attempts a minute, over /login and /register together.
const (
	attemptsPerIP       = 10
	attemptsPerUsername = 5
)

// attemptLimiter bounds the password attempts a client can make.
type attemptLimiter struct {
	ip, username *auth.Limiter
}

func newAttemptLimiter() *attemptLimiter {
	return &attemptLimiter{
		ip:       auth.NewLimiter(attemptsPerIP, time.Minute),
		username: auth.NewLimiter(attemptsPerUsername, time.Minute),
	}
}

// limit passes to h the requests within the limit, and answers the rest with
// the denied page.
func (l *attemptLimiter) limit(h http.Handler, denied loginPage) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		now := time.Now()
		// IP first: a client already over its limit must not use up the username's.
		if !l.ip.Allow(clientIP(r), now) || !l.username.Allow(r.PostFormValue("username"), now) {
			views.RenderStatus(w, http.StatusTooManyRequests, "login.html", denied)
			return
		}
		h.ServeHTTP(w, r)
	}
}

func clientIP(r *http.Request) string {
	host, _, err := net.SplitHostPort(r.RemoteAddr)
	if err != nil {
		return r.RemoteAddr
	}
	return host
}

// RequireSession lets through requests carrying a live session cookie and
// sends the rest to the login page.
func RequireSession(svc *Service, h http.Handler) http.Handler {
	return web.HandlerFunc(func(w http.ResponseWriter, r *http.Request) error {
		var user User
		c, err := r.Cookie(sessionCookie)
		if err == nil {
			user, err = svc.SessionUser(r.Context(), c.Value)
		}
		if errors.Is(err, http.ErrNoCookie) || errors.Is(err, apperr.ErrNotFound) {
			if r.Header.Get("HX-Request") == "true" {
				// The XHR would follow a 303 itself; htmx has to move the window.
				w.Header().Set("HX-Redirect", "/login")
				w.WriteHeader(http.StatusUnauthorized)
				return nil
			}
			http.Redirect(w, r, "/login", http.StatusSeeOther)
			return nil
		}
		if err != nil {
			return err
		}
		if t := connections.RequestConn(r); t != nil {
			t.UserID.Store(user.ID)
		}
		h.ServeHTTP(w, r.WithContext(web.WithUser(r.Context(), web.User{ID: user.ID, Admin: user.Admin})))
		return nil
	})
}
