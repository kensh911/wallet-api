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

	"github.com/jackc/pgx/v5/pgxpool"

	"wallet-api/internal/handler"
	"wallet-api/internal/repository"
	"wallet-api/internal/service"
)

func main() {
	log := slog.New(slog.NewJSONHandler(os.Stdout, nil))
	if err := run(log); err != nil {
		log.Error("server stopped with error", "error", err)
		os.Exit(1)
	}
}

func run(log *slog.Logger) error {
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	port := getenv("PORT", "8080")

	repo, ready, closeRepo, err := newRepository(ctx, log, os.Getenv("DATABASE_URL"))
	if err != nil {
		return err
	}
	defer closeRepo()

	svc := service.NewWalletService(repo)
	h := handler.NewWalletHandler(svc, log)

	mux := http.NewServeMux()
	h.RegisterRoutes(mux)
	handler.RegisterSystemRoutes(mux, ready)

	server := &http.Server{
		Addr:              ":" + port,
		Handler:           handler.Chain(mux, handler.RequestID, handler.Logging(log), handler.Recover(log)),
		ReadHeaderTimeout: 5 * time.Second,
		ReadTimeout:       5 * time.Second,
		WriteTimeout:      10 * time.Second,
		IdleTimeout:       60 * time.Second,
	}

	errCh := make(chan error, 1)
	go func() {
		log.Info("wallet-api listening", "addr", server.Addr)
		if err := server.ListenAndServe(); err != nil && !errors.Is(err, http.ErrServerClosed) {
			errCh <- err
		}
		close(errCh)
	}()

	select {
	case err := <-errCh:
		return err
	case <-ctx.Done():
	}

	log.Info("shutting down")
	shutdownCtx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()
	return server.Shutdown(shutdownCtx)
}

func newRepository(ctx context.Context, log *slog.Logger, dsn string) (repository.WalletRepository, func(context.Context) error, func(), error) {
	if dsn == "" {
		log.Warn("DATABASE_URL is not set, using in-memory storage (data is lost on restart)")
		return repository.NewInMemoryWalletRepository(), nil, func() {}, nil
	}

	pool, err := pgxpool.New(ctx, dsn)
	if err != nil {
		return nil, nil, nil, err
	}

	connectCtx, cancel := context.WithTimeout(ctx, 30*time.Second)
	defer cancel()
	if err := waitForDB(connectCtx, pool); err != nil {
		pool.Close()
		return nil, nil, nil, err
	}
	if err := repository.Migrate(connectCtx, pool); err != nil {
		pool.Close()
		return nil, nil, nil, err
	}
	log.Info("connected to PostgreSQL, migrations applied")

	return repository.NewPostgresWalletRepository(pool), pool.Ping, pool.Close, nil
}

func waitForDB(ctx context.Context, pool *pgxpool.Pool) error {
	for {
		err := pool.Ping(ctx)
		if err == nil {
			return nil
		}
		select {
		case <-ctx.Done():
			return errors.Join(ctx.Err(), err)
		case <-time.After(time.Second):
		}
	}
}

func getenv(key, fallback string) string {
	if v := os.Getenv(key); v != "" {
		return v
	}
	return fallback
}
