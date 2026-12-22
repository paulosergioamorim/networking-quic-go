package server

import (
	"net"
	"net/http"
	"time"

	"github.com/paulosergioamorim/networking-quic-go/internal/auth"
)

const attemptsPerIP = 10 // a minute, over /login and /register together

// attemptLimiter bounds the password attempts a client can make.
type attemptLimiter struct {
	ip *auth.Limiter
}

func newAttemptLimiter() *attemptLimiter {
	return &attemptLimiter{ip: auth.NewLimiter(attemptsPerIP, time.Minute)}
}

// limit passes to h the requests within the limit, and answers the rest with
// the denied page.
func (l *attemptLimiter) limit(h http.HandlerFunc, denied loginPage) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if !l.ip.Allow(clientIP(r), time.Now()) {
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
