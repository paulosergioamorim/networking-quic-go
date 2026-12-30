package session

import (
	"errors"
	"net"
	"net/http"
	"time"

	"github.com/paulosergioamorim/networking-quic-go/internal/auth"
	"github.com/paulosergioamorim/networking-quic-go/internal/server/tracking"
	"github.com/paulosergioamorim/networking-quic-go/internal/store"
	"github.com/paulosergioamorim/networking-quic-go/internal/web"
)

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
func (l *attemptLimiter) limit(h http.HandlerFunc, denied loginPage) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		now := time.Now()
		// IP first: a client already over its limit must not use up the username's.
		if !l.ip.Allow(clientIP(r), now) || !l.username.Allow(r.PostFormValue("username"), now) {
			views.RenderStatus(w, http.StatusTooManyRequests, "login.html", denied)
			return
		}
		h(w, r)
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
func RequireSession(st *store.Store, h http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var user store.User
		c, err := r.Cookie(sessionCookie)
		if err == nil {
			user, err = st.SessionUser(r.Context(), c.Value)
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
			web.ServerError(w, "session", err)
			return
		}
		if t := tracking.RequestConn(r); t != nil {
			t.UserID.Store(user.ID)
		}
		h.ServeHTTP(w, r.WithContext(web.WithUser(r.Context(), web.User{ID: user.ID, Admin: user.Admin})))
	})
}
