// Package app wires configuration, dependencies and the HTTP server.
package app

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

	"github.com/redis/go-redis/v9"

	"github.com/AbdelrahmanKhatab9/IOT_project/backend/internal/config"
	"github.com/AbdelrahmanKhatab9/IOT_project/backend/internal/handlers"
	"github.com/AbdelrahmanKhatab9/IOT_project/backend/internal/migrate"
	"github.com/AbdelrahmanKhatab9/IOT_project/backend/internal/queue"
	"github.com/AbdelrahmanKhatab9/IOT_project/backend/internal/repository"
	"github.com/AbdelrahmanKhatab9/IOT_project/backend/internal/service"
	"github.com/AbdelrahmanKhatab9/IOT_project/cache"
)

// Dependencies bundles the optional infrastructure clients.
type Dependencies struct {
	Config config.Config
	DB     *repository.Postgres
	Mongo  *repository.Mongo
	Cache  *cache.Client
	Broker queue.Broker
	Redis  *redis.Client
}

// SetupLogger configures the default structured logger.
func SetupLogger(level string) {
	var lvl slog.Level
	switch level {
	case "debug":
		lvl = slog.LevelDebug
	case "warn":
		lvl = slog.LevelWarn
	case "error":
		lvl = slog.LevelError
	default:
		lvl = slog.LevelInfo
	}
	slog.SetDefault(slog.New(slog.NewTextHandler(os.Stdout, &slog.HandlerOptions{Level: lvl})))
}

// Connect builds every dependency, degrading gracefully unless
// STRICT_DEPENDENCIES=1 is set.
func Connect(ctx context.Context, cfg config.Config) (*Dependencies, error) {
	deps := &Dependencies{Config: cfg}

	// PostgreSQL.
	db, err := repository.NewPostgres(ctx, cfg.DatabaseURL)
	if err != nil {
		if cfg.StrictDependencies {
			return nil, fmt.Errorf("postgres: %w", err)
		}
		slog.Warn("postgres unavailable; data routes will return 503", "error", err)
	} else {
		deps.DB = db
		slog.Info("postgres connected")
	}

	if deps.DB != nil && cfg.AutoMigrate {
		if err := migrate.Run(ctx, deps.DB.Pool(), cfg.MigrationsDir); err != nil {
			if cfg.StrictDependencies {
				return nil, fmt.Errorf("migrate: %w", err)
			}
			slog.Warn("migrations failed; continuing", "error", err)
		}
		if cfg.AutoSeed {
			if err := migrate.Seed(ctx, deps.DB.Pool(), cfg.MigrationsDir); err != nil {
				slog.Warn("seed failed; continuing", "error", err)
			}
		}
	}

	// Redis.
	deps.Redis = redis.NewClient(&redis.Options{
		Addr:     cfg.RedisAddr,
		Password: cfg.RedisPassword,
		DB:       cfg.RedisDB,
	})
	deps.Cache = cache.NewClient(deps.Redis)
	pingCtx, cancel := context.WithTimeout(ctx, 2*time.Second)
	if err := deps.Redis.Ping(pingCtx).Err(); err != nil {
		if cfg.StrictDependencies {
			cancel()
			return nil, fmt.Errorf("redis: %w", err)
		}
		slog.Warn("redis unavailable; ranking falls back to postgres", "error", err)
	} else {
		slog.Info("redis connected", "addr", cfg.RedisAddr)
	}
	cancel()

	// MongoDB.
	mongo, err := repository.NewMongo(ctx, cfg.MongoURI, cfg.MongoDB)
	if err != nil {
		if cfg.StrictDependencies {
			return nil, fmt.Errorf("mongo: %w", err)
		}
		slog.Warn("mongo unavailable; CV documents will not be stored", "error", err)
		deps.Mongo = &repository.Mongo{}
	} else {
		deps.Mongo = mongo
		slog.Info("mongo connected", "database", cfg.MongoDB)
	}

	// Queue (Kafka with in-memory fallback).
	deps.Broker = queue.NewBroker(ctx, cfg.QueueDriver, cfg.KafkaBrokers, cfg.KafkaGroup, cfg.KafkaDLQ,
		[]string{cfg.KafkaApps, cfg.KafkaRescore, cfg.KafkaDLQ}, cfg.KafkaParts)

	return deps, nil
}

// NewService builds the application core from connected dependencies.
func NewService(deps *Dependencies) *service.Service {
	return service.New(deps.Config, deps.DB, deps.Mongo, deps.Cache, deps.Broker)
}

// Run starts the API (and optionally the in-process worker) then blocks until
// SIGINT/SIGTERM.
func Run() error {
	cfg := config.Load()
	SetupLogger(cfg.LogLevel)
	slog.Info("starting smart hiring api", "config", cfg.String())

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	deps, err := Connect(ctx, cfg)
	if err != nil {
		return err
	}
	defer func() {
		if deps.DB != nil {
			deps.DB.Close()
		}
		if deps.Mongo != nil {
			deps.Mongo.Close(context.Background())
		}
		if deps.Redis != nil {
			_ = deps.Redis.Close()
		}
		_ = deps.Broker.Close()
	}()

	svc := NewService(deps)
	if cfg.InProcess {
		go func() {
			if err := svc.RunWorker(ctx); err != nil && ctx.Err() == nil {
				slog.Error("in-process worker stopped", "error", err)
			}
		}()
	}

	handler := handlers.New(svc)
	server := &http.Server{
		Addr:              cfg.HTTPAddr,
		Handler:           handler.Router(),
		ReadHeaderTimeout: 10 * time.Second,
		ReadTimeout:       cfg.ReadTimeout,
		WriteTimeout:      cfg.WriteTimeout,
		IdleTimeout:       120 * time.Second,
	}

	errCh := make(chan error, 1)
	go func() {
		slog.Info("http server listening", "addr", cfg.HTTPAddr)
		if err := server.ListenAndServe(); err != nil && !errors.Is(err, http.ErrServerClosed) {
			errCh <- err
		}
	}()

	select {
	case err := <-errCh:
		return err
	case <-ctx.Done():
		slog.Info("shutting down")
	}

	shutdownCtx, cancel := context.WithTimeout(context.Background(), cfg.ShutdownTimeout)
	defer cancel()
	return server.Shutdown(shutdownCtx)
}

// RunWorker runs only the scoring worker, used by cmd/worker.
func RunWorker() error {
	cfg := config.Load()
	SetupLogger(cfg.LogLevel)
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	deps, err := Connect(ctx, cfg)
	if err != nil {
		return err
	}
	defer func() {
		if deps.DB != nil {
			deps.DB.Close()
		}
		if deps.Mongo != nil {
			deps.Mongo.Close(context.Background())
		}
		if deps.Redis != nil {
			_ = deps.Redis.Close()
		}
		_ = deps.Broker.Close()
	}()

	svc := NewService(deps)
	if err := svc.RunWorker(ctx); err != nil && !errors.Is(err, context.Canceled) {
		return err
	}
	return nil
}

// RunMigrate applies migrations and optionally seeds sample data.
func RunMigrate(seed bool) error {
	cfg := config.Load()
	SetupLogger(cfg.LogLevel)
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Minute)
	defer cancel()

	db, err := repository.NewPostgres(ctx, cfg.DatabaseURL)
	if err != nil {
		return fmt.Errorf("connect: %w", err)
	}
	defer db.Close()
	if err := migrate.Run(ctx, db.Pool(), cfg.MigrationsDir); err != nil {
		return err
	}
	if seed {
		return migrate.Seed(ctx, db.Pool(), cfg.MigrationsDir)
	}
	return nil
}
