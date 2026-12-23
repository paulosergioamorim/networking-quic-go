package server

import (
	"fmt"
	"log/slog"
	"net"
	"net/http"
	"time"

	"github.com/quic-go/quic-go/http3"
)

// logAccess logs each request h answers. The query string is left out, so that
// whatever a URL carries does not end up in the log.
func logAccess(h http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		start := time.Now()
		rec := &statusRecorder{ResponseWriter: w}
		h.ServeHTTP(rec, r)
		status := rec.status
		if status == 0 {
			status = http.StatusOK // the server sends it for a handler that wrote nothing
		}
		slog.Info("request",
			"method", r.Method,
			"path", r.URL.Path,
			"proto", r.Proto,
			"status", status,
			"duration", time.Since(start),
			"remote", r.RemoteAddr)
	})
}

// statusRecorder remembers the status code of the response.
type statusRecorder struct {
	http.ResponseWriter
	status int
}

func (r *statusRecorder) WriteHeader(code int) {
	// 1xx responses come before the final status.
	if r.status == 0 && code >= http.StatusOK {
		r.status = code
	}
	r.ResponseWriter.WriteHeader(code)
}

func (r *statusRecorder) Write(p []byte) (int, error) {
	if r.status == 0 {
		r.status = http.StatusOK
	}
	return r.ResponseWriter.Write(p)
}

// Unwrap lets http.ResponseController reach the original writer.
func (r *statusRecorder) Unwrap() http.ResponseWriter { return r.ResponseWriter }

// advertiseHTTP3 adds the Alt-Svc header through which browsers discover the
// HTTP/3 endpoint (RFC 9114, section 3.1.1). It is built from the UDP port
// rather than with http3.Server.SetQUICHeaders, which has no value until
// Serve registers the listener in its goroutine: early TCP responses would race it.
func advertiseHTTP3(h http.Handler, udp net.PacketConn) http.Handler {
	altSvc := fmt.Sprintf(`%s=":%d"; ma=2592000`, http3.NextProtoH3, udp.LocalAddr().(*net.UDPAddr).Port)
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Alt-Svc", altSvc)
		h.ServeHTTP(w, r)
	})
}
