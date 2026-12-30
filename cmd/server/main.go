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
	"time"

	"github.com/paulosergioamorim/networking-quic-go/internal/accounts"
	"github.com/paulosergioamorim/networking-quic-go/internal/auth"
	"github.com/paulosergioamorim/networking-quic-go/internal/connections"
	"github.com/paulosergioamorim/networking-quic-go/internal/playlists"
	"github.com/paulosergioamorim/networking-quic-go/internal/server"
	"github.com/paulosergioamorim/networking-quic-go/internal/songs"
	"github.com/paulosergioamorim/networking-quic-go/internal/store"
	"github.com/paulosergioamorim/networking-quic-go/internal/uploads"
)

// Usage:
//
//	server [-addr :8443] [-db music.db] [-cert cert.pem] [-key key.pem] [-keylog file] [-metrics-interval 10s] [-metrics-retention 24h] [-max-upload bytes] [-quota bytes]
//	server import [-db music.db] <dir>
//	server admin [-db music.db] grant|revoke <username>
func main() {
	var command string
	if len(os.Args) > 1 {
		command = os.Args[1]
	}
	var err error
	switch command {
	case "import":
		err = runImport(os.Args[2:])
	case "admin":
		err = runAdmin(os.Args[2:])
	default:
		err = runServe(os.Args[1:])
	}
	if err != nil {
		slog.Error("server", "err", err)
		os.Exit(1)
	}
}

func runImport(args []string) error {
	fs := flag.NewFlagSet("import", flag.ExitOnError)
	dbPath := fs.String("db", "music.db", "SQLite database file")
	_ = fs.Parse(args)
	if fs.NArg() != 1 {
		return fmt.Errorf("usage: server import [-db music.db] <dir>")
	}

	st, err := store.Open(*dbPath)
	if err != nil {
		return err
	}
	defer st.Close()
	catalog := songs.NewService(st.DB(), playlists.ForgetSong)
	report, err := uploads.NewService(catalog, server.DefaultQuota).ImportDir(context.Background(), fs.Arg(0))
	for _, skip := range report.Skipped {
		slog.Warn("skipped", "file", skip.Path, "err", skip.Err)
	}
	slog.Info("import done", "added", report.Added, "existing", report.Existing, "skipped", len(report.Skipped))
	return err
}

func runAdmin(args []string) error {
	fs := flag.NewFlagSet("admin", flag.ExitOnError)
	dbPath := fs.String("db", "music.db", "SQLite database file")
	_ = fs.Parse(args)
	action := fs.Arg(0)
	if fs.NArg() != 2 || action != "grant" && action != "revoke" {
		return fmt.Errorf("usage: server admin [-db music.db] grant|revoke <username>")
	}

	st, err := store.Open(*dbPath)
	if err != nil {
		return err
	}
	defer st.Close()
	return accounts.NewService(st.DB(), auth.DefaultParams).SetAdmin(context.Background(), fs.Arg(1), action == "grant")
}

func runServe(args []string) error {
	fs := flag.NewFlagSet("server", flag.ExitOnError)
	addr := fs.String("addr", ":8443", "TCP and UDP address to listen on")
	dbPath := fs.String("db", "music.db", "SQLite database file")
	certFile := fs.String("cert", "cert.pem", "TLS certificate (browsers refuse self-signed ones over QUIC; use mkcert)")
	keyFile := fs.String("key", "key.pem", "TLS private key")
	keyLog := fs.String("keylog", "", "append TLS secrets to this file, for Wireshark (development only: it decrypts all traffic)")
	metricsInterval := fs.Duration("metrics-interval", 0, "record the metrics of each QUIC connection this often, as in 10s (0: off)")
	metricsRetention := fs.Duration("metrics-retention", 24*time.Hour, "while sampling, discard metrics older than this (0: keep all)")
	maxUpload := fs.Int64("max-upload", server.DefaultMaxUpload, "largest upload accepted, in bytes")
	quota := fs.Int64("quota", server.DefaultQuota, "bytes of audio each user may upload")
	_ = fs.Parse(args)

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

	tlsConf := &tls.Config{Certificates: []tls.Certificate{cert}}
	if *keyLog != "" {
		f, err := os.OpenFile(*keyLog, os.O_WRONLY|os.O_CREATE|os.O_APPEND, 0o600)
		if err != nil {
			return fmt.Errorf("open key log: %w", err)
		}
		defer f.Close()
		tlsConf.KeyLogWriter = f
		slog.Warn("writing TLS secrets: anyone with this file can decrypt the traffic", "keylog", *keyLog)
	}

	slog.Info("listening", "addr", *addr, "db", *dbPath)
	return server.Serve(ctx, tcp, udp, tlsConf, server.New(st, server.WithMaxUpload(*maxUpload), server.WithQuota(*quota)),
		server.WithSampling(connections.NewService(st.DB()), *metricsInterval, *metricsRetention))
}
