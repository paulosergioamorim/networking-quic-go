package server

import (
	"net"
	"net/http"
	"time"

	"github.com/paulosergioamorim/networking-quic-go/internal/auth"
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
			renderStatus(w, http.StatusTooManyRequests, "login.html", denied)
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
