// Command tourgarden runs the TourGarden API server and the worker that reads booking emails.
package main

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"os"
	"os/signal"
	"sync"
	"syscall"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	// Time zones are validated with time.LoadLocation: embed the database so it works in minimal images.
	_ "time/tzdata"

	"github.com/zontiqlabs/tourgarden/internal/api"
	"github.com/zontiqlabs/tourgarden/internal/config"
	"github.com/zontiqlabs/tourgarden/internal/db"
	"github.com/zontiqlabs/tourgarden/internal/extract"
	"github.com/zontiqlabs/tourgarden/internal/portal"
	"github.com/zontiqlabs/tourgarden/internal/worker"
)

func main() {
	log := slog.New(slog.NewJSONHandler(os.Stdout, nil))
	if err := run(log); err != nil {
		log.Error("exiting", "error", err)
		os.Exit(1)
	}
}

func run(log *slog.Logger) error {
	cfg, err := config.FromEnv()
	if err != nil {
		return fmt.Errorf("configuration: %w", err)
	}

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	pool, err := pgxpool.New(ctx, cfg.DatabaseURL)
	if err != nil {
		return fmt.Errorf("connect to database: %w", err)
	}
	defer pool.Close()
	if err := db.Migrate(ctx, pool); err != nil {
		return err
	}

	store := db.NewStore(pool)
	handler, err := api.NewHandler(api.Deps{
		Store:           store,
		MasterKey:       cfg.MasterKey,
		InboundEmailKey: cfg.InboundEmailKey,
		Log:             log,
	})
	if err != nil {
		return err
	}

	// The API answers everything under /v1; the web portal is served from every other path.
	mux := http.NewServeMux()
	mux.Handle("/v1/", handler)
	mux.Handle("/", portal.Handler())

	srv := &http.Server{
		Addr:              cfg.ListenAddr,
		Handler:           mux,
		ReadHeaderTimeout: 10 * time.Second,
		ReadTimeout:       2 * time.Minute,
		WriteTimeout:      2 * time.Minute,
		IdleTimeout:       2 * time.Minute,
	}
	// The worker stops when ctx is done; run waits for it before returning.
	workerCtx, stopWorker := context.WithCancel(ctx)
	var wg sync.WaitGroup
	wg.Go(func() {
		w := worker.New(store, extract.NewClaude(cfg.AnthropicAPIKey, cfg.AnthropicModel), log)
		w.Run(workerCtx)
	})
	defer wg.Wait()
	defer stopWorker()

	errc := make(chan error, 1)
	go func() {
		log.Info("listening", "addr", cfg.ListenAddr)
		errc <- srv.ListenAndServe()
	}()

	select {
	case err := <-errc:
		return err
	case <-ctx.Done():
	}
	log.Info("shutting down")
	shutdownCtx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	if err := srv.Shutdown(shutdownCtx); err != nil && !errors.Is(err, http.ErrServerClosed) {
		return err
	}
	return nil
}
