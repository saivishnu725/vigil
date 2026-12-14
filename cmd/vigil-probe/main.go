// Command vigil-probe checks monitored targets from one region
// and reports the results
//
// First run, with the join code shown in the portal when the region was added:
//
//	vigil-probe -server https://vigil.example.com -join <code>
//
// The probe saves its key to -key-file, so later runs need only -server.
package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"io/fs"
	"log/slog"
	"net/http"
	"net/url"
	"os"
	"os/signal"
	"strings"
	"syscall"
	"time"

	"github.com/saivishnu725/vigil/internal/alert"
	"github.com/saivishnu725/vigil/internal/probe"
)

func main() {
	if err := run(); err != nil {
		fmt.Fprintln(os.Stderr, "vigil-probe:", err)
		os.Exit(1)
	}
}

func run() error {
	serverURL := flag.String("server", "", "vigil-server address, e.g. https://vigil.example.com")
	joinCode := flag.String("join", "", "join code from the portal (first run only)")
	keyFile := flag.String("key-file", "vigil-probe.key", "file that stores this region's key")
	canaries := flag.String("canaries", strings.Join(probe.DefaultCanaries, ","),
		"comma-separated host:port list used to check this probe's own internet access")
	fallbackKind := flag.String("fallback-kind", "webhook", "type of -fallback-url: slack, discord or webhook")
	fallbackURL := flag.String("fallback-url", "", "chat or webhook URL alerted when the server is unreachable for 5 minutes")
	flag.Parse()

	if *serverURL == "" {
		return errors.New("-server is required")
	}
	// Check the fallback settings now: a mistake would otherwise only show
	// when the server is down, which is when the alert is needed.
	if *fallbackURL != "" {
		if err := checkFallback(*fallbackKind, *fallbackURL); err != nil {
			return err
		}
	}

	log := slog.New(slog.NewTextHandler(os.Stderr, nil))

	// Stop cleanly on Ctrl+C or when the service manager asks.
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	apiClient := &http.Client{Timeout: 30 * time.Second}
	key, err := loadOrEnroll(ctx, *serverURL, *joinCode, *keyFile, apiClient, log)
	if err != nil {
		return err
	}

	client := probe.NewClient(*serverURL, key, apiClient)
	agent := probe.NewAgent(client, &http.Client{}, strings.Split(*canaries, ","), log)
	if *fallbackURL != "" {
		agent.SetFallback(&alert.Sender{HTTP: apiClient}, *fallbackKind, *fallbackURL)
	}
	agent.Run(ctx)
	return nil
}

// checkFallback reports whether kind and target can be used for the
// "server unreachable" alert. The probe has no mail settings, so email is
// not offered.
func checkFallback(kind, target string) error {
	switch kind {
	case alert.KindSlack, alert.KindDiscord, alert.KindWebhook:
	default:
		return fmt.Errorf("-fallback-kind %q is not supported; use slack, discord or webhook", kind)
	}
	u, err := url.Parse(target)
	if err != nil || (u.Scheme != "http" && u.Scheme != "https") || u.Host == "" {
		return fmt.Errorf("-fallback-url %q must be a web address starting with http:// or https://", target)
	}
	return nil
}

// loadOrEnroll reads the region key from keyFile. If there is no key file
// yet it enrolls with joinCode and saves the new key.
func loadOrEnroll(ctx context.Context, serverURL, joinCode, keyFile string, httpClient *http.Client, log *slog.Logger) (string, error) {
	data, err := os.ReadFile(keyFile)
	if err == nil {
		if joinCode != "" {
			// The key file already belongs to a region. Using it would
			// silently ignore the join code and run as that other region.
			return "", fmt.Errorf("%s already holds a region key, so -join cannot be used with it; "+
				"give this probe its own file with -key-file (e.g. -key-file mumbai.key)", keyFile)
		}
		log.Info("using saved region key", "key_file", keyFile)
		return strings.TrimSpace(string(data)), nil
	}
	if !errors.Is(err, fs.ErrNotExist) {
		return "", err
	}

	if joinCode == "" {
		return "", fmt.Errorf("no key in %s: run once with -join <code> from the portal", keyFile)
	}
	resp, err := probe.NewClient(serverURL, "", httpClient).Enroll(ctx, joinCode)
	if err != nil {
		return "", fmt.Errorf("enroll: %w", err)
	}
	// 0600: only this user may read the key.
	if err := os.WriteFile(keyFile, []byte(resp.Key+"\n"), 0o600); err != nil {
		return "", fmt.Errorf("save key: %w", err)
	}
	log.Info("enrolled; approve this region in the portal", "region", resp.Name, "key_file", keyFile)
	return resp.Key, nil
}
