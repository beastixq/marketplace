package main

import (
	"context"
	"flag"
	"fmt"
	"log/slog"
	"net/http"
	"os"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/redis/go-redis/v9"

	"github.com/beastixq/marketplace/internal/adapter/mail"
	payment "github.com/beastixq/marketplace/internal/adapter/payment"
	clientv2 "github.com/beastixq/marketplace/internal/apiclient/v2"
	"github.com/beastixq/marketplace/internal/cache"
	"github.com/beastixq/marketplace/internal/config"
	handlerv2 "github.com/beastixq/marketplace/internal/handler/v2"
	"github.com/beastixq/marketplace/internal/logging"
	"github.com/beastixq/marketplace/internal/middleware"
	repo "github.com/beastixq/marketplace/internal/repository"
	svcv2 "github.com/beastixq/marketplace/internal/service/v2"
	"github.com/beastixq/marketplace/internal/web"
)

func main() {
	code, err := run()
	if err != nil {
		_, _ = os.Stderr.WriteString("marketplace api: " + err.Error() + "\n")
		os.Exit(code)
	}
}

func run() (int, error) {
	configPath := flag.String("config", "config/config.yaml", "path to YAML config file")
	flag.Parse()

	cfg, err := config.Load(*configPath)
	if err != nil {
		return 1, fmt.Errorf("load config: %w", err)
	}

	logger, logCloser, err := logging.New(cfg.Logging)
	if err != nil {
		return 1, fmt.Errorf("init logger: %w", err)
	}
	defer logCloser.Close()
	slog.SetDefault(logger)

	logger.Info("marketplace api starting", "addr", cfg.Server.Addr, "log_level", cfg.Logging.Level, "read_only", cfg.Server.ReadOnly)

	dbCtx, dbCancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer dbCancel()
	pool, err := pgxpool.New(dbCtx, cfg.Database.DSN)
	if err != nil {
		return 2, fmt.Errorf("connect database: %w", err)
	}
	defer pool.Close()
	if err = pool.Ping(dbCtx); err != nil {
		return 2, fmt.Errorf("ping database: %w", err)
	}
	logger.Info("database connected")

	paymentTTL := cfg.Payment.TTL.Std()
	gateway := payment.NewMockBankGateway(cfg.Payment.GatewayURL)

	operationTimeout := cfg.Redis.OperationTimeout.Std()
	if operationTimeout <= 0 {
		operationTimeout = 2 * time.Second
	}
	v2Redis := redis.NewClient(&redis.Options{Addr: cfg.Redis.Addr, Password: cfg.Redis.Password, DB: cfg.Redis.DB, DialTimeout: operationTimeout, ReadTimeout: operationTimeout, WriteTimeout: operationTimeout, ContextTimeoutEnabled: true, MaxRetries: -1})
	defer v2Redis.Close()
	redisCtx, cancelRedis := context.WithTimeout(context.Background(), cfg.Redis.DialTimeout.Std())
	err = v2Redis.Ping(redisCtx).Err()
	cancelRedis()
	if err != nil {
		return 2, fmt.Errorf("connect redis: %w", err)
	}

	v2Repo := repo.NewV2Repository(pool, paymentTTL)
	var authMailer svcv2.AuthMailer
	if cfg.Auth.SMTPAddr != "" {
		authMailer = mail.NewSMTP(cfg.Auth.SMTPAddr, cfg.Auth.SMTPFrom, cfg.Auth.SMTPTimeout.Std())
	}
	v2Service := svcv2.New(v2Repo, cache.NewV2TokenBlocklist(v2Redis, operationTimeout), gateway, svcv2.Config{
		JWTSecret: cfg.Auth.JWTSecret, TokenTTL: cfg.Auth.JWTTTL.Std(), BcryptCost: cfg.Auth.BcryptCost,
		PaymentTTL: paymentTTL, ReceiptCache: cache.NewV2ReceiptCache(v2Redis, operationTimeout),
		ProductMetadata: v2Repo, ProductCache: cache.NewV2ProductCache(v2Redis, cfg.Database.DSN, operationTimeout),
		EmailRequired: cfg.Auth.EmailRequired, AuthMailer: authMailer,
		AuthMaxAttempts: cfg.Auth.MaxAttempts, AuthLockDuration: cfg.Auth.LockDuration.Std(),
		AuthCodeTTL: cfg.Auth.CodeTTL.Std(), AuthResendInterval: cfg.Auth.ResendInterval.Std(),
	})

	webHandler := web.NewWebHandler(clientv2.New(cfg.Server.LoopbackURL(), &http.Client{Timeout: 10 * time.Second}), cfg.Server.WebBasePath)
	webRouter := web.NewWebRouter(webHandler)
	webLogger := logger.With("component", "web")
	webHandlerWithLogs := middleware.ActorHolder()(
		middleware.RequestLogger(webLogger)(
			middleware.Recoverer(webLogger)(webRouter),
		),
	)

	mux := http.NewServeMux()
	mux.Handle("/api/", http.NotFoundHandler())
	v2Router, err := handlerv2.NewRouter(v2Service, logger.With("component", "http-v2"), cfg.Server.ReadOnly, cfg.Server.PublicAPIPrefix)
	if err != nil {
		return 1, fmt.Errorf("create v2 router: %w", err)
	}
	mux.Handle("/api/v2/", v2Router)
	swagger, err := handlerv2.Swagger(cfg.Server.PublicAPIPrefix)
	if err != nil {
		return 1, fmt.Errorf("create swagger handler: %w", err)
	}
	mux.Handle("/swagger/", swagger)
	mux.HandleFunc("GET /health", func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Cache-Control", "no-store")
		_, _ = fmt.Fprintln(w, "ok")
	})
	mux.HandleFunc("GET /ready", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Cache-Control", "no-store")
		ctx, cancel := context.WithTimeout(r.Context(), 2*time.Second)
		defer cancel()

		if pool.Ping(ctx) != nil || v2Redis.Ping(ctx).Err() != nil {
			http.Error(w, "not ready", http.StatusServiceUnavailable)
			return
		}
		_, _ = fmt.Fprintln(w, "ready")
	})
	mux.Handle("/", webHandlerWithLogs)

	if !cfg.Server.ReadOnly && !cfg.Orders.DisableExpirationWorker {
		logger.Info("order expiration worker started")
		workerCtx, cancelWorker := context.WithCancel(context.Background())
		workerDone := make(chan struct{})
		go func() {
			defer close(workerDone)
			v2Service.RunExpirationWorker(workerCtx, cfg.Orders.ExpirationCheckInterval.Std(), logger.With("component", "order-expiration-worker"))
		}()
		defer func() {
			cancelWorker()
			<-workerDone
		}()
	}

	logger.Info("listening", "addr", cfg.Server.Addr)
	if err := http.ListenAndServe(cfg.Server.Addr, mux); err != nil {
		return 3, fmt.Errorf("http server stopped: %w", err)
	}
	return 0, nil
}
