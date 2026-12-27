package server

import (
	"context"
	"crypto/tls"
	"errors"
	"fmt"
	"net"
	"net/http"
	"time"

	"github.com/quic-go/quic-go"
	"github.com/quic-go/quic-go/http3"
	"github.com/quic-go/quic-go/qlog"

	"github.com/paulosergioamorim/networking-quic-go/internal/server/tracking"
	"github.com/paulosergioamorim/networking-quic-go/internal/store"
)

type serveConfig struct {
	samples   *store.Store
	interval  time.Duration
	retention time.Duration

	headerTimeout time.Duration
	idleTimeout   time.Duration
}

// ServeOption changes a default of Serve.
type ServeOption func(*serveConfig)

// WithSampling records in st, every interval, what each QUIC connection with a
// logged in user measures, and discards samples older than retention. An interval
// of zero or less leaves sampling off; a retention of zero or less keeps all.
func WithSampling(st *store.Store, interval, retention time.Duration) ServeOption {
	return func(c *serveConfig) { c.samples, c.interval, c.retention = st, interval, retention }
}

// WithTCPTimeouts sets how long a TCP client may take to send the headers of a
// request, and how long its connection may stay without one.
func WithTCPTimeouts(header, idle time.Duration) ServeOption {
	return func(c *serveConfig) { c.headerTimeout, c.idleTimeout = header, idle }
}

// Serve serves h over HTTP/3 on udp and over HTTP/1.1 and HTTP/2 on tcp, until
// ctx is done or either transport fails. Each request is logged. With QLOGDIR
// set, each QUIC connection is traced to a qlog file there.
func Serve(ctx context.Context, tcp net.Listener, udp net.PacketConn, tlsConf *tls.Config, h http.Handler, opts ...ServeOption) error {
	cfg := serveConfig{headerTimeout: 10 * time.Second, idleTimeout: 2 * time.Minute}
	for _, opt := range opts {
		opt(&cfg)
	}
	conns := &tracking.Registry{}
	h = conns.Provide(logAccess(h))
	h3 := &http3.Server{
		Handler:     h,
		TLSConfig:   http3.ConfigureTLSConfig(tlsConf),
		ConnContext: conns.Track,
		// Writes one qlog file per connection when QLOGDIR is set; a no-op otherwise.
		QUICConfig: &quic.Config{Tracer: qlog.DefaultConnectionTracer},
	}
	// No ReadTimeout or WriteTimeout: they would cut off slow uploads and audio.
	h12 := &http.Server{
		Handler:           advertiseHTTP3(h, udp),
		TLSConfig:         tlsConf.Clone(),
		ReadHeaderTimeout: cfg.headerTimeout,
		IdleTimeout:       cfg.idleTimeout,
	}

	if cfg.interval > 0 {
		// The caller closes the store after Serve returns, so wait for the sampler.
		sampling, stop := context.WithCancel(ctx)
		done := make(chan struct{})
		go func() {
			defer close(done)
			conns.Sample(sampling, cfg.samples, cfg.interval, cfg.retention)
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
	errs := make([]error, 0, 2)
	select {
	case <-ctx.Done():
	case err := <-errc:
		errs = append(errs, err)
		pending--
	}
	h12.Close()
	h3.Close()
	for ; pending > 0; pending-- {
		err := <-errc
		errs = append(errs, err)
	}
	udp.Close()
	if errors.Is(errs[0], http.ErrServerClosed) && errors.Is(errs[1], http.ErrServerClosed) {
		return nil
	}
	return errors.Join(errs...)
}
