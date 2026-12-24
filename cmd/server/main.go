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

	"github.com/amiinnoriizade-lang/luxury-panell/internal/config"
	"github.com/amiinnoriizade-lang/luxury-panell/internal/httpapi"
	"github.com/amiinnoriizade-lang/luxury-panell/internal/protocol/xray"
	"github.com/amiinnoriizade-lang/luxury-panell/internal/secure"
	"github.com/amiinnoriizade-lang/luxury-panell/internal/store"
	"github.com/jackc/pgx/v5/pgxpool"
)

func main() {
	cfg, err := config.Load()
	if err != nil {
		slog.Error("configuration error", "error", err)
		os.Exit(1)
	}
	logger := slog.New(slog.NewJSONHandler(os.Stdout, nil))
	var pool *pgxpool.Pool
	var secretRepository *store.SecretRepository
	if cfg.DatabaseURL != "" {
		ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
		pool, err = pgxpool.New(ctx, cfg.DatabaseURL)
		if err == nil {
			err = pool.Ping(ctx)
		}
		if err == nil {
			err = store.Migrate(ctx, pool)
		}
		if err == nil && cfg.SetupToken == "" {
			var administrators int
			err = pool.QueryRow(ctx, "SELECT count(*) FROM administrators").Scan(&administrators)
			if err == nil && administrators == 0 {
				err = errors.New("LUXURY_SETUP_TOKEN is required until the first administrator is created")
			}
		}
		cancel()
		if err != nil {
			if pool != nil {
				pool.Close()
			}
			logger.Error("database initialization failed", "error", err)
			os.Exit(1)
		}
		vault, vaultErr := secure.NewVault(cfg.MasterKey)
		if vaultErr != nil {
			pool.Close()
			logger.Error("secret vault initialization failed", "error", vaultErr)
			os.Exit(1)
		}
		secretRepository, err = store.NewSecretRepository(pool, vault)
		if err != nil {
			pool.Close()
			logger.Error("secret repository initialization failed", "error", err)
			os.Exit(1)
		}
		logger.Info("database connected, migrations applied and secret vault initialized")
	}
	if pool != nil {
		defer pool.Close()
	}
	app, handler := httpapi.NewServer(logger, httpapi.Dependencies{DB: pool, SetupToken: cfg.SetupToken, SecureCookies: cfg.SecureCookies, WebPath: cfg.WebPath, Secrets: secretRepository, Xray: &xray.Manager{BinaryPath: "/usr/local/lib/luxury-panel/xray", ConfigPath: "/var/lib/luxury-panel/xray/config.json"}})
	server := &http.Server{Addr: cfg.ListenAddress, Handler: handler, ReadHeaderTimeout: 5 * time.Second, ReadTimeout: 15 * time.Second, WriteTimeout: 30 * time.Second, IdleTimeout: 60 * time.Second}
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	if pool != nil {
		go app.RunAccountLifecycle(ctx)
		go (&xray.Manager{BinaryPath: "/usr/local/lib/luxury-panel/xray", ConfigPath: "/var/lib/luxury-panel/xray/config.json"}).RunTrafficSampler(ctx, 3*time.Second, logger)
	}
	go func() {
		logger.Info("LUXURY PANEL API starting", "address", cfg.ListenAddress)
		if err := server.ListenAndServe(); err != nil && !errors.Is(err, http.ErrServerClosed) {
			logger.Error("HTTP server failed", "error", err)
			stop()
		}
	}()
	<-ctx.Done()
	shutdownCtx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	if err := server.Shutdown(shutdownCtx); err != nil {
		logger.Error("graceful shutdown failed", "error", err)
	}
}
