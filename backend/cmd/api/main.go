// Command api runs the marketplace REST API.
package main

import (
	"context"
	"errors"
	"log/slog"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	"eneba-marketplace/backend/internal/auth"
	"eneba-marketplace/backend/internal/catalog"
	"eneba-marketplace/backend/internal/checkout"
	"eneba-marketplace/backend/internal/config"
	"eneba-marketplace/backend/internal/db"
	"eneba-marketplace/backend/internal/homepage"
	"eneba-marketplace/backend/internal/httpapi"
	"eneba-marketplace/backend/internal/keys"
	"eneba-marketplace/backend/internal/payment"
)

func main() {
	if err := run(); err != nil {
		slog.Error("fatal", "err", err)
		os.Exit(1)
	}
}

func run() error {
	cfg, err := config.Load()
	if err != nil {
		return err
	}

	var handler slog.Handler = slog.NewTextHandler(os.Stdout, &slog.HandlerOptions{Level: slog.LevelDebug})
	if cfg.IsProduction() {
		handler = slog.NewJSONHandler(os.Stdout, nil)
	}
	log := slog.New(handler)
	slog.SetDefault(log)

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	pool, err := db.NewPool(ctx, cfg.DatabaseURL)
	if err != nil {
		return err
	}
	defer pool.Close()

	if err := db.Migrate(ctx, pool, log); err != nil {
		return err
	}

	queries := db.New(pool)
	store := catalog.NewStore(pool)

	cipher, err := keys.NewCipher(cfg.KeyEncryptionKey)
	if err != nil {
		return err
	}
	tokens := auth.NewTokens(cfg.JWTSecret)
	// At most 4 argon2id hashes at once: 4 × 32 MiB fits a 512 MB instance.
	authSvc, err := auth.NewService(queries, auth.NewHasher(auth.DefaultParams, 4), tokens)
	if err != nil {
		return err
	}

	gateway := payment.NewSimulatedGateway(cfg.WebhookSecret, cfg.WebhookURL, cfg.PaymentDelay, log)
	defer gateway.Close()
	checkoutSvc := checkout.NewService(pool, cipher, gateway, log)

	if cfg.ReaperInterval > 0 {
		go checkoutSvc.RunReaper(ctx, cfg.ReaperInterval)
	}

	router := httpapi.NewRouter(httpapi.Deps{
		Logger:           log,
		CORSOrigins:      cfg.CORSOrigins,
		TrustedProxyHops: cfg.TrustedProxyHops,
		Tokens:           tokens,
		Auth:             auth.NewHandler(authSvc),
		Catalog:          catalog.NewHandler(queries, store),
		Checkout:         checkout.NewHandler(checkoutSvc, cfg.WebhookSecret),
		Homepage:         homepage.NewHandler(queries, homepage.DefaultRegistry(queries, store), log),
	})

	srv := &http.Server{
		Addr:              ":" + cfg.Port,
		Handler:           router,
		ReadHeaderTimeout: 5 * time.Second,
		ReadTimeout:       15 * time.Second,
		WriteTimeout:      30 * time.Second,
		IdleTimeout:       120 * time.Second,
	}

	errCh := make(chan error, 1)
	go func() {
		log.Info("api listening", "addr", srv.Addr, "env", cfg.Env, "reaper_interval", cfg.ReaperInterval)
		errCh <- srv.ListenAndServe()
	}()

	select {
	case err := <-errCh:
		if !errors.Is(err, http.ErrServerClosed) {
			return err
		}
	case <-ctx.Done():
		log.Info("shutting down")
	}

	shutdownCtx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	return srv.Shutdown(shutdownCtx)
}
