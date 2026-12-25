// Command server is the central monitoring server: it receives run events
// from jobrun, stores history and exposes the HTTP API for the web panel.
package main

import (
	"context"
	"errors"
	"fmt"
	"log"
	"net"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/kewldan/Wozniak/internal/api"
	"github.com/kewldan/Wozniak/internal/checker"
	"github.com/kewldan/Wozniak/internal/config"
	"github.com/kewldan/Wozniak/internal/hostcheck"
	"github.com/kewldan/Wozniak/internal/notify"
	"github.com/kewldan/Wozniak/internal/store"
)

const (
	startupTimeout = 15 * time.Second
	// Docker kills a container 10 s after SIGTERM. Requests get this long;
	// an alert being sent may need up to 8 s (notify.Telegram.Run).
	shutdownTimeout = 5 * time.Second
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

	file, err := config.LoadFile(cfg.JobsFile)
	if err != nil {
		return err
	}
	specs, hosts := file.Jobs, file.Hosts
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

	if err := store.MigrateURL(ctx, cfg.DatabaseURL); err != nil {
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

	// Take the port before the background work: a second server started by
	// mistake must not send alerts.
	listener, err := net.Listen("tcp", cfg.ListenAddr)
	if err != nil {
		return fmt.Errorf("listen: %w", err)
	}
	defer func() { _ = listener.Close() }()

	queries := store.New(pool)
	eventService := store.NewEventService(pool)
	var observe checker.Observer
	telegramDone := make(chan struct{})
	if cfg.TelegramToken == "" {
		close(telegramDone)
	} else {
		eventService = eventService.WithNotifications()
		observe = store.NewNotificationObserver(pool).Observe
		go func() {
			defer close(telegramDone)
			notify.NewTelegram(cfg.TelegramToken, cfg.TelegramChat).Run(ctx, queries)
		}()
	}
	checkDone := make(chan struct{})
	go func() {
		defer close(checkDone)
		checker.New(queries.JobStatuses, observe, checkInterval, checker.LogChange).Run(ctx)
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
		Handler:           api.New(pool, eventService, cfg.Token).Handler(),
		ReadHeaderTimeout: 5 * time.Second,
		ReadTimeout:       30 * time.Second,
		WriteTimeout:      30 * time.Second,
		IdleTimeout:       60 * time.Second,
	}

	log.Printf("listening on %s", cfg.ListenAddr)
	return serve(ctx, srv, listener, shutdownTimeout)
}

// serve runs srv until ctx is done, then lets the active requests finish
// within timeout and cuts off the rest.
func serve(ctx context.Context, srv *http.Server, listener net.Listener, timeout time.Duration) error {
	serveErr := make(chan error, 1)
	go func() {
		serveErr <- srv.Serve(listener)
	}()

	select {
	case err := <-serveErr:
		return fmt.Errorf("http server: %w", err)
	case <-ctx.Done():
	}

	log.Print("shutdown signal received")

	shutdownCtx, cancel := context.WithTimeout(context.Background(), timeout)
	defer cancel()

	if err := srv.Shutdown(shutdownCtx); err != nil {
		// Closing the connections cancels their requests. Otherwise the pool
		// would wait for the connections they hold.
		return errors.Join(fmt.Errorf("shutdown http server: %w", err), srv.Close())
	}
	return nil
}

func openPool(ctx context.Context, databaseURL string) (*pgxpool.Pool, error) {
	poolConfig, err := store.PoolConfig(databaseURL)
	if err != nil {
		return nil, fmt.Errorf("parse database URL: %w", err)
	}
	pool, err := pgxpool.NewWithConfig(ctx, poolConfig)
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
