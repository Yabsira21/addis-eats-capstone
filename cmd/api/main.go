// Addis Eats API — Module 4 Go Backend Capstone
//
// @title           Addis Eats API
// @version         1.0.0
// @description     Food-delivery REST API for Addis Ababa serving customers, couriers, restaurants, and operators.
// @BasePath        /v1
// @securityDefinitions.apikey  bearerAuth
// @in              header
// @name            Authorization
package main

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	"github.com/addis-eats/addis-eats-capstone/internal/ai"
	"github.com/addis-eats/addis-eats-capstone/internal/auth"
	"github.com/addis-eats/addis-eats-capstone/internal/complaint"
	"github.com/addis-eats/addis-eats-capstone/internal/config"
	"github.com/addis-eats/addis-eats-capstone/internal/jobs"
	"github.com/addis-eats/addis-eats-capstone/internal/menu"
	"github.com/addis-eats/addis-eats-capstone/internal/metrics"
	"github.com/addis-eats/addis-eats-capstone/internal/notify"
	"github.com/addis-eats/addis-eats-capstone/internal/order"
	"github.com/addis-eats/addis-eats-capstone/internal/storage"
	"github.com/addis-eats/addis-eats-capstone/internal/stream"
	"github.com/addis-eats/addis-eats-capstone/internal/user"
)

type application struct {
	cfg           config.Config
	logger        *slog.Logger
	metrics       *metrics.Collector
	users         user.Store
	refreshTokens auth.RefreshStore
	dishes        menu.Store
	orders        order.Store
	complaints    complaint.Store
	storage       storage.Store
	outbox        *notify.Outbox
	ai            ai.Client
	tickets       stream.TicketStore
	hub           *stream.Hub
	pool          *jobs.Pool
	globalLimiter *ipLimiter
	loginLimiter  *ipLimiter
}

func main() {
	logger := slog.New(slog.NewJSONHandler(os.Stdout, &slog.HandlerOptions{Level: slog.LevelInfo}))

	cfg, err := config.Load()
	if err != nil {
		logger.Error("invalid configuration", "error", err)
		os.Exit(1)
	}

	app, err := newApplication(cfg, logger)
	if err != nil {
		logger.Error("failed to initialize application", "error", err)
		os.Exit(1)
	}

	ctx, stop := signal.NotifyContext(context.Background(), syscall.SIGINT, syscall.SIGTERM)
	defer stop()

	app.startSweeps(ctx)

	srv := &http.Server{
		Addr:              fmt.Sprintf(":%d", cfg.Port),
		Handler:           app.routes(),
		IdleTimeout:       time.Minute,
		ReadHeaderTimeout: 5 * time.Second,
		ReadTimeout:       15 * time.Second,
		WriteTimeout:      30 * time.Second,
	}

	errCh := make(chan error, 1)
	go func() {
		logger.Info("starting server", "addr", srv.Addr, "env", cfg.Env)
		if err := srv.ListenAndServe(); err != nil && !errors.Is(err, http.ErrServerClosed) {
			errCh <- err
		}
		close(errCh)
	}()

	select {
	case err := <-errCh:
		if err != nil {
			logger.Error("server error", "error", err)
			os.Exit(1)
		}
	case <-ctx.Done():
		logger.Info("shutdown signal received")
	}

	shutdownCtx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancel()

	// Reverse-order shutdown: stop HTTP listener first, then drain worker pool and outbox.
	if err := srv.Shutdown(shutdownCtx); err != nil {
		logger.Error("http shutdown error", "error", err)
	}
	if err := app.pool.Shutdown(shutdownCtx); err != nil {
		logger.Error("worker pool shutdown error", "error", err)
	}
	app.outbox.Drain(shutdownCtx)
	logger.Info("shutdown complete")
}

func newApplication(cfg config.Config, logger *slog.Logger) (*application, error) {
	m := metrics.New()
	users := user.NewMemoryStore()
	dishes := menu.NewMemoryStore()
	orders := order.NewMemoryStore()

	if cfg.Env == "development" {
		ctx := context.Background()
		if err := user.Seed(ctx, users, cfg.SeedPassword); err != nil {
			return nil, err
		}
		if err := menu.Seed(ctx, dishes); err != nil {
			return nil, err
		}
		if err := order.Seed(ctx, orders); err != nil {
			return nil, err
		}
	}

	store, err := storage.NewLocalStore(cfg.UploadDir)
	if err != nil {
		return nil, err
	}

	var notifier notify.Notifier = notify.NewLogNotifier(logger)
	if cfg.SMTPHost != "" {
		notifier = notify.NewSMTPNotifier(cfg.SMTPHost, cfg.SMTPPort, cfg.SMTPFrom)
	}

	var aiClient ai.Client = ai.StubClient{}
	if cfg.AIEnabled {
		aiClient = ai.NewOpenAIClient(cfg.AIAPIKey, cfg.AIModel, cfg.AIDailyCapUSD)
	}

	return &application{
		cfg:           cfg,
		logger:        logger,
		metrics:       m,
		users:         users,
		refreshTokens: auth.NewMemoryRefreshStore(),
		dishes:        dishes,
		orders:        orders,
		complaints:    complaint.NewMemoryStore(),
		storage:       store,
		outbox:        notify.NewOutbox(notifier, 500),
		ai:            aiClient,
		tickets:       stream.NewMemoryTicketStore(),
		hub:           stream.NewHub(),
		pool:          jobs.NewPool(cfg.Workers, cfg.QueueSize, logger, m),
		globalLimiter: newIPLimiter(cfg.RateLimitRPS, cfg.RateLimitBurst),
		loginLimiter:  newIPLimiter(float64(cfg.LoginRatePerMin)/60.0, cfg.LoginRatePerMin),
	}, nil
}

func (app *application) startSweeps(ctx context.Context) {
	jobs.StartSweep(ctx, time.Minute, func(c context.Context) {
		app.refreshTokens.PurgeExpired(c, time.Now().UTC())
	})
	jobs.StartSweep(ctx, time.Minute, func(c context.Context) {
		app.tickets.PurgeExpired(c, time.Now().UTC())
	})
	jobs.StartSweep(ctx, 2*time.Minute, func(_ context.Context) {
		app.globalLimiter.cleanup(5 * time.Minute)
	})
	jobs.StartSweep(ctx, 2*time.Minute, func(_ context.Context) {
		app.loginLimiter.cleanup(10 * time.Minute)
	})
	jobs.StartSweep(ctx, 30*time.Second, func(c context.Context) {
		app.outbox.Drain(c)
	})
}
