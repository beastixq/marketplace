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

	payment "github.com/beastixq/marketplace/internal/adapter/payment"
	clientv2 "github.com/beastixq/marketplace/internal/apiclient/v2"
	"github.com/beastixq/marketplace/internal/cache"
	"github.com/beastixq/marketplace/internal/config"
	"github.com/beastixq/marketplace/internal/handler"
	handlerv2 "github.com/beastixq/marketplace/internal/handler/v2"
	"github.com/beastixq/marketplace/internal/logging"
	"github.com/beastixq/marketplace/internal/middleware"
	repo "github.com/beastixq/marketplace/internal/repository"
	svc "github.com/beastixq/marketplace/internal/service"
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

	logger.Info("marketplace api starting", "addr", cfg.Server.Addr, "log_level", cfg.Logging.Level)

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

	// Redis (optional cache layer)
	var rdb *redis.Client
	if cfg.Redis.Enabled {
		var err error
		rdb, err = cache.NewRedisClient(context.Background(), cfg.Redis)
		if err != nil {
			return 2, fmt.Errorf("connect redis: %w", err)
		}
		defer rdb.Close()
		logger.Info("redis connected", "addr", cfg.Redis.Addr)
	}

	userRepo := repo.NewUserRepo(pool)
	sellerRepo := repo.NewSellerRepo(pool)
	addressRepo := repo.NewAddressRepo(pool)
	reviewRepo := repo.NewReviewRepo(pool)

	var productRepo svc.ProductRepo = repo.NewProductRepo(pool)
	if rdb != nil {
		productRepo = cache.NewProductRepoCache(productRepo, rdb, 5*time.Minute)
	}

	orderRepo := repo.NewOrderRepo(pool)
	orderItemRepo := repo.NewOrderItemRepo(pool)
	categoryRepo := repo.NewCategoryRepo(pool)
	txManager := repo.NewPgxTxManager(pool)

	userService := svc.NewUserService(userRepo, cfg.Auth.BcryptCost)
	sellerService := svc.NewSellerService(sellerRepo)
	addressService := svc.NewAddressService(addressRepo)
	reviewService := svc.NewReviewService(reviewRepo, reviewRepo, productRepo)
	productService := svc.NewProductService(productRepo, reviewRepo, sellerRepo, txManager)
	orderService := svc.NewOrderService(orderRepo, orderItemRepo, productRepo, addressRepo, sellerRepo, txManager)
	categoryService := svc.NewCategoryService(categoryRepo)
	// Legacy authentication deliberately retains its original token semantics.
	authService := svc.NewAuthService(userService, nil, cfg.Auth.JWTSecret, cfg.Auth.JWTTTL.Std())

	paymentTTL := cfg.Payment.TTL.Std()
	gateway := payment.NewMockBankGateway(cfg.Payment.GatewayURL)
	paymentService := svc.NewPaymentService(orderRepo, gateway, paymentTTL)

	operationTimeout := cfg.Redis.OperationTimeout.Std()
	if operationTimeout <= 0 {
		operationTimeout = 2 * time.Second
	}
	v2Redis := redis.NewClient(&redis.Options{Addr: cfg.Redis.Addr, Password: cfg.Redis.Password, DB: cfg.Redis.DB, DialTimeout: operationTimeout, ReadTimeout: operationTimeout, WriteTimeout: operationTimeout, ContextTimeoutEnabled: true, MaxRetries: -1})
	defer v2Redis.Close()
	v2Repo := repo.NewV2Repository(pool, paymentTTL)
	v2Service := svcv2.New(v2Repo, cache.NewV2TokenBlocklist(v2Redis, operationTimeout), gateway, svcv2.Config{JWTSecret: cfg.Auth.JWTSecret, TokenTTL: cfg.Auth.JWTTTL.Std(), PaymentTTL: paymentTTL, BcryptCost: cfg.Auth.BcryptCost, ReceiptCache: cache.NewV2ReceiptCache(v2Redis, operationTimeout), LegacyPayments: paymentService, ProductMetadata: v2Repo, ProductCache: cache.NewV2ProductCache(v2Redis, cfg.Database.DSN, operationTimeout)})

	authHandler := handler.NewAuthHandler(authService)
	userHandler := handler.NewUserHandler(userService)
	sellerHandler := handler.NewSellerHandler(sellerService, orderService)
	addressHandler := handler.NewAddressHandler(addressService)
	productHandler := handler.NewProductHandler(productService)
	orderHandler := handler.NewOrderHandler(orderService)
	paymentHandler := handler.NewPaymentHandlerWithCallback(paymentService, svcv2.PaymentDispatcher{Modern: v2Service, Legacy: paymentService})
	categoryHandler := handler.NewCategoryHandler(categoryService)
	reviewHandler := handler.NewReviewHandler(reviewService)
	adminHandler := handler.NewAdminHandler(userService, sellerService)

	apiRouter := handler.NewRouter(
		logger.With("component", "http"),
		authService,
		authHandler,
		userHandler,
		sellerHandler,
		addressHandler,
		productHandler,
		orderHandler,
		paymentHandler,
		categoryHandler,
		reviewHandler,
		adminHandler,
	)

	webHandler := web.NewWebHandler(clientv2.New(cfg.Server.LoopbackURL(), &http.Client{Timeout: 10 * time.Second}))
	webRouter := web.NewWebRouter(webHandler)
	webLogger := logger.With("component", "web")
	webHandlerWithLogs := middleware.ActorHolder()(
		middleware.RequestLogger(webLogger)(
			middleware.Recoverer(webLogger)(webRouter),
		),
	)

	// API routes already include /api/v1/ prefix, so mount both at root.
	// chi matches the most specific route, so no conflicts between
	// /api/v1/* (API) and /* (web).
	mux := http.NewServeMux()
	mux.Handle("/api/v1/", apiRouter)
	v2Router, err := handlerv2.NewRouter(v2Service, logger.With("component", "http-v2"))
	if err != nil {
		return 1, fmt.Errorf("create v2 router: %w", err)
	}
	mux.Handle("/api/v2/", v2Router)
	mux.Handle("/swagger/", handlerv2.Swagger())
	mux.Handle("/", webHandlerWithLogs)

	worker := svc.NewOrderExpirationWorker(
		svcv2.ExpirationDispatcher{Modern: v2Service, Legacy: orderService},
		cfg.Orders.ExpirationCheckInterval.Std(),
		paymentTTL,
		logger.With("component", "order-expiration-worker"),
	)

	workerCtx, cancelWorker := context.WithCancel(context.Background())
	workerDone := make(chan struct{})
	go func() {
		defer close(workerDone)
		worker.Run(workerCtx)
	}()
	defer func() {
		cancelWorker()
		<-workerDone
	}()

	logger.Info("listening", "addr", cfg.Server.Addr)
	if err := http.ListenAndServe(cfg.Server.Addr, mux); err != nil {
		return 3, fmt.Errorf("http server stopped: %w", err)
	}
	return 0, nil
}
