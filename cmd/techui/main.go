package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"os"
	"os/signal"
	"syscall"

	client "github.com/beastixq/marketplace/internal/apiclient/v2"
	techuicomponent "github.com/beastixq/marketplace/internal/component/techui"
)

func main() {
	configPath := flag.String("config", "config/client.yaml", "path to standalone HTTP client YAML config")
	flag.Parse()
	cfg, err := client.LoadConfig(*configPath)
	if err != nil {
		fmt.Fprintf(os.Stderr, "load client config: %v\n", err)
		os.Exit(1)
	}
	timeout, err := cfg.TimeoutDuration()
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
	logger := slog.New(slog.NewTextHandler(os.Stderr, nil))
	ctx, cancel := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer cancel()
	transport := client.New(cfg.BaseURL, &http.Client{Timeout: timeout})
	app := techuicomponent.New(transport, os.Stdin, os.Stdout, logger)
	if err := app.Run(ctx); err != nil && !errors.Is(err, io.EOF) && !errors.Is(err, context.Canceled) {
		logger.Error("techui failed", "error", err)
		os.Exit(2)
	}
}
