// Command vigil-server collects results from every region, decides whether
// each monitor is up or down, sends alerts and serves the portal.
package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"log/slog"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	"github.com/saivishnu725/vigil/internal/alert"
	"github.com/saivishnu725/vigil/internal/server"
	"github.com/saivishnu725/vigil/internal/store"
)

func main() {
	if err := run(); err != nil {
		fmt.Fprintln(os.Stderr, "vigil-server:", err)
		os.Exit(1)
	}
}

func run() error {
	addr := flag.String("addr", ":8080", "address to listen on")
	dbPath := flag.String("db", "vigil.db", "path of the SQLite database file")
	baseURL := flag.String("base-url", "http://localhost:8080", "address users open the portal at (used in emailed links)")
	heartbeatURL := flag.String("heartbeat-url", "", "URL fetched every minute to prove the server is alive (e.g. a healthchecks.io check)")
	var localTargets []string
	flag.Func("local-target", "allow this exact address for Local checks (repeat for more addresses)", func(target string) error {
		localTargets = append(localTargets, target)
		return nil
	})
	smtpHost := flag.String("smtp-host", "", "SMTP server for email; empty logs emails instead")
	smtpPort := flag.String("smtp-port", "587", "SMTP server port")
	smtpUser := flag.String("smtp-user", "", "SMTP user name (password: VIGIL_SMTP_PASSWORD)")
	smtpFrom := flag.String("smtp-from", "vigil@localhost", "sender address for email")
	flag.Parse()

	log := slog.New(slog.NewTextHandler(os.Stderr, nil))

	var mailer alert.Mailer = alert.LogMailer{Log: log}
	if *smtpHost != "" {
		mailer = alert.SMTPMailer{
			Host:     *smtpHost,
			Port:     *smtpPort,
			Username: *smtpUser,
			// From the environment, so it does not show up in "ps".
			Password: os.Getenv("VIGIL_SMTP_PASSWORD"),
			From:     *smtpFrom,
		}
	}
	sender := &alert.Sender{HTTP: &http.Client{Timeout: 30 * time.Second}, Mail: mailer}

	// Stop cleanly on Ctrl+C or when the service manager asks.
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	st, err := store.Open(ctx, *dbPath)
	if err != nil {
		return fmt.Errorf("open database: %w", err)
	}
	defer st.Close()

	srv, err := server.New(server.Config{
		Store:        st,
		Sender:       sender,
		Log:          log,
		BaseURL:      *baseURL,
		HeartbeatURL: *heartbeatURL,
		LocalTargets: localTargets,
	})
	if err != nil {
		return err
	}
	go srv.Run(ctx)
	httpServer := &http.Server{
		Addr:              *addr,
		Handler:           srv.Handler(),
		ReadHeaderTimeout: 10 * time.Second,
	}

	// Serve in the background; stop when ctx is cancelled.
	errc := make(chan error, 1)
	go func() {
		log.Info("listening", "addr", *addr)
		errc <- httpServer.ListenAndServe()
	}()

	select {
	case err := <-errc:
		return err
	case <-ctx.Done():
	}

	log.Info("shutting down")
	shutdownCtx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	if err := httpServer.Shutdown(shutdownCtx); err != nil && !errors.Is(err, http.ErrServerClosed) {
		return err
	}
	return nil
}
