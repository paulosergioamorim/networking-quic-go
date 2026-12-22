package main

import (
	"context"
	"crypto/tls"
	"flag"
	"fmt"
	"log/slog"
	"net"
	"os"
	"os/signal"
	"syscall"

	"github.com/paulosergioamorim/networking-quic-go/internal/server"
	"github.com/paulosergioamorim/networking-quic-go/internal/store"
)

func main() {
	if err := run(); err != nil {
		slog.Error("server", "err", err)
		os.Exit(1)
	}
}

func run() error {
	addr := flag.String("addr", ":8443", "TCP and UDP address to listen on")
	dbPath := flag.String("db", "music.db", "SQLite database file")
	certFile := flag.String("cert", "cert.pem", "TLS certificate (browsers refuse self-signed ones over QUIC; use mkcert)")
	keyFile := flag.String("key", "key.pem", "TLS private key")
	flag.Parse()

	cert, err := tls.LoadX509KeyPair(*certFile, *keyFile)
	if err != nil {
		return fmt.Errorf("load certificate: %w", err)
	}
	st, err := store.Open(*dbPath)
	if err != nil {
		return err
	}
	defer st.Close()

	tcp, err := net.Listen("tcp", *addr)
	if err != nil {
		return fmt.Errorf("listen tcp: %w", err)
	}
	udp, err := net.ListenPacket("udp", *addr)
	if err != nil {
		tcp.Close()
		return fmt.Errorf("listen udp: %w", err)
	}

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	slog.Info("listening", "addr", *addr, "db", *dbPath)
	return server.Serve(ctx, tcp, udp, &tls.Config{Certificates: []tls.Certificate{cert}}, server.New(st))
}
