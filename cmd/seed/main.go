package main

import (
	"context"
	"flag"
	"fmt"
	"log"
	"os"
	"time"

	"github.com/beastixq/marketplace/cmd/seed/generators"
	"github.com/beastixq/marketplace/internal/config"
	"github.com/jackc/pgx/v5/pgxpool"
)

func main() {
	if err := run(); err != nil {
		log.Print(err)
		os.Exit(1)
	}
}

func run() error {
	configPath := flag.String("config", "config/config.yaml", "path to YAML config file")
	profile := flag.String("profile", "demo", "seed profile: demo, bulk or large-catalog")
	flag.Parse()
	if flag.NArg() != 0 {
		return fmt.Errorf("unexpected positional arguments: %v", flag.Args())
	}
	if *profile != "demo" && *profile != "bulk" && *profile != "large-catalog" {
		return fmt.Errorf("unknown seed profile %q: use demo, bulk or large-catalog", *profile)
	}
	cfg, err := config.Load(*configPath)
	if err != nil {
		return err
	}
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Minute)
	defer cancel()
	pool, err := pgxpool.New(ctx, cfg.Database.DSN)
	if err != nil {
		return fmt.Errorf("open seed database: %w", err)
	}
	defer pool.Close()
	counts, err := generators.Seed(ctx, pool, *profile, cfg.Auth.BcryptCost, cfg.Payment.TTL.Std())
	if err != nil {
		return fmt.Errorf("seed %s: %w", *profile, err)
	}
	log.Printf("Seed %s committed: %+v (users exclude migration 008 accounts)", *profile, counts)
	return nil
}
