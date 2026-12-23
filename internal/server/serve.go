package server

import (
	"context"
	"crypto/tls"
	"errors"
	"fmt"
	"net"
	"net/http"

	"github.com/quic-go/quic-go"
	"github.com/quic-go/quic-go/http3"
	"github.com/quic-go/quic-go/qlog"
)

// Serve serves h over HTTP/3 on udp and over HTTP/1.1 and HTTP/2 on tcp, until
// ctx is done or either transport fails. Each request is logged. With QLOGDIR
// set, each QUIC connection is traced to a qlog file there.
func Serve(ctx context.Context, tcp net.Listener, udp net.PacketConn, tlsConf *tls.Config, h http.Handler, opts ...ServeOption) error {
	var cfg serveConfig
	for _, opt := range opts {
		opt(&cfg)
	}
	conns := &connRegistry{}
	h = conns.provide(logAccess(h))
	h3 := &http3.Server{
		Handler:     h,
		TLSConfig:   http3.ConfigureTLSConfig(tlsConf),
		ConnContext: conns.track,
		// Writes one qlog file per connection when QLOGDIR is set; a no-op otherwise.
		QUICConfig: &quic.Config{Tracer: qlog.DefaultConnectionTracer},
	}
	h12 := &http.Server{Handler: advertiseHTTP3(h, udp), TLSConfig: tlsConf.Clone()}

	if cfg.interval > 0 {
		// The caller closes the store after Serve returns, so wait for the sampler.
		sampling, stop := context.WithCancel(ctx)
		done := make(chan struct{})
		go func() {
			defer close(done)
			sample(sampling, conns, cfg.samples, cfg.interval)
		}()
		defer func() {
			stop()
			<-done
		}()
	}

	errc := make(chan error, 2)
	go func() { errc <- fmt.Errorf("serve http/3: %w", h3.Serve(udp)) }()
	go func() { errc <- fmt.Errorf("serve tcp: %w", h12.ServeTLS(tcp, "", "")) }()

	pending := 2
	var err error
	select {
	case <-ctx.Done():
	case err = <-errc:
		pending--
	}
	h12.Close()
	h3.Close()
	for ; pending > 0; pending-- {
		<-errc
	}
	udp.Close()
	if errors.Is(err, http.ErrServerClosed) {
		return nil
	}
	return err
}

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
