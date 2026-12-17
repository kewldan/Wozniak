// Command server is the central monitoring server: it receives run events
// from jobrun, stores history and exposes the HTTP API for the web panel.
package main

import (
	"context"
	"errors"
	"fmt"
	"log"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/jackc/pgx/v5/stdlib"

	"github.com/kewldan/Wozniak/internal/api"
	"github.com/kewldan/Wozniak/internal/checker"
	"github.com/kewldan/Wozniak/internal/config"
	"github.com/kewldan/Wozniak/internal/hostcheck"
	"github.com/kewldan/Wozniak/internal/notify"
	"github.com/kewldan/Wozniak/internal/store"
)

const (
	startupTimeout  = 15 * time.Second
	shutdownTimeout = 10 * time.Second
	checkInterval   = 15 * time.Second
)

func main() {
	if err := run(); err != nil {
		log.Fatal(err)
	}
}

func run() error {
	cfg, err := config.LoadConfig()
	if err != nil {
		return err
	}

	specs, err := config.LoadJobsFile(cfg.JobsFile)
	if err != nil {
		return err
	}

	hosts, err := config.LoadHostsFile(cfg.JobsFile)
	if err != nil {
		return err
	}
	if len(hosts) > 0 && cfg.AgentToken == "" {
		return fmt.Errorf("%s lists %d hosts: set WOZNIAK_AGENT_TOKEN to poll their agents", cfg.JobsFile, len(hosts))
	}

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	pool, err := openPool(ctx, cfg.DatabaseURL)
	if err != nil {
		return err
	}
	defer pool.Close()

	if err := migrate(ctx, pool); err != nil {
		return err
	}

	removed, err := store.SyncJobs(ctx, pool, specs)
	if err != nil {
		return err
	}
	log.Printf("synced %d jobs from %s, removed %d", len(specs), cfg.JobsFile, removed)

	removedHosts, err := store.SyncHosts(ctx, pool, hosts)
	if err != nil {
		return err
	}
	log.Printf("synced %d hosts, removed %d; polling agents every %s", len(hosts), removedHosts, cfg.AgentPoll)

	queries := store.New(pool)
	eventService := store.NewEventService(pool)
	jobStatuses := queries.JobStatuses
	telegramDone := make(chan struct{})
	if cfg.TelegramToken == "" {
		close(telegramDone)
	} else {
		eventService = eventService.WithNotifications()
		jobStatuses = func(ctx context.Context, now time.Time) ([]store.JobStatus, error) {
			statuses, err := queries.JobStatuses(ctx, now)
			if err == nil {
				if notifyErr := queries.ObserveNotifications(ctx, now, statuses); notifyErr != nil && ctx.Err() == nil {
					log.Printf("queue telegram notifications: %v", notifyErr)
				}
			}
			return statuses, err
		}
		go func() {
			defer close(telegramDone)
			notify.NewTelegram(cfg.TelegramToken, cfg.TelegramChat).Run(ctx, queries)
		}()
	}
	checkDone := make(chan struct{})
	go func() {
		defer close(checkDone)
		checker.New(jobStatuses, checkInterval, checker.LogChange).Run(ctx)
	}()
	hostsDone := make(chan struct{})
	go func() {
		defer close(hostsDone)
		prober := hostcheck.NewProber(cfg.AgentToken, min(hostcheck.DefaultTimeout, cfg.AgentPoll))
		hostcheck.New(hosts, queries, prober.Probe, cfg.AgentPoll, hostcheck.LogChange).Run(ctx)
	}()
	defer func() {
		stop()
		<-checkDone
		<-hostsDone
		<-telegramDone
	}()

	srv := &http.Server{
		Addr:              cfg.ListenAddr,
		Handler:           api.New(pool, eventService, cfg.Token).Handler(),
		ReadHeaderTimeout: 5 * time.Second,
		ReadTimeout:       30 * time.Second,
		WriteTimeout:      30 * time.Second,
		IdleTimeout:       60 * time.Second,
	}

	serveErr := make(chan error, 1)
	go func() {
		serveErr <- srv.ListenAndServe()
	}()

	log.Printf("listening on %s", cfg.ListenAddr)

	select {
	case err := <-serveErr:
		if err != nil && !errors.Is(err, http.ErrServerClosed) {
			return fmt.Errorf("http server: %w", err)
		}
		return nil
	case <-ctx.Done():
	}

	log.Print("shutdown signal received")

	shutdownCtx, cancel := context.WithTimeout(context.Background(), shutdownTimeout)
	defer cancel()

	if err := srv.Shutdown(shutdownCtx); err != nil {
		return fmt.Errorf("shutdown http server: %w", err)
	}

	return nil
}

func openPool(ctx context.Context, databaseURL string) (*pgxpool.Pool, error) {
	pool, err := pgxpool.New(ctx, databaseURL)
	if err != nil {
		return nil, fmt.Errorf("connect to database: %w", err)
	}

	pingCtx, cancel := context.WithTimeout(ctx, startupTimeout)
	defer cancel()

	if err := pool.Ping(pingCtx); err != nil {
		pool.Close()
		return nil, fmt.Errorf("ping database: %w", err)
	}

	return pool, nil
}

func migrate(ctx context.Context, pool *pgxpool.Pool) error {
	sqlDB := stdlib.OpenDBFromPool(pool)
	defer func() {
		if err := sqlDB.Close(); err != nil {
			log.Printf("close database/sql handle: %v", err)
		}
	}()

	return store.Migrate(ctx, sqlDB)
}
