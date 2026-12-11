// Command harper-pad-admin is the admin UI of Harper Pad: Go and HTMX behind Cloudflare Access (docs/sync.md, "The admin UI").
// `serve` (the default) is the UI. By default it is also the table owner and applies the schema migrations at start; /readyz is 503
// until they are applied. With MIGRATIONS=wait it only waits for them, so it can log in as a role without DDL rights, and
// `migrate` applies them once as the owner and exits. Metrics are on a separate port. See internal/server.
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

	"github.com/casperthygesen/harper-pad/backend/internal/admin"
	"github.com/casperthygesen/harper-pad/backend/internal/config"
	"github.com/casperthygesen/harper-pad/backend/internal/metrics"
	"github.com/casperthygesen/harper-pad/backend/internal/server"
	"github.com/casperthygesen/harper-pad/backend/internal/store"
	"github.com/jackc/pgx/v5/pgxpool"
)

func main() {
	if err := run(os.Args[1:]); err != nil {
		slog.Error("harper-pad-admin", "err", err)
		os.Exit(1)
	}
}

func run(args []string) error {
	if len(args) > 1 || (len(args) == 1 && args[0] != "serve" && args[0] != "migrate") {
		return fmt.Errorf("usage: harper-pad-admin [serve|migrate]")
	}
	if len(args) == 1 && args[0] == "migrate" {
		return migrate()
	}
	cfg, err := config.LoadAdmin()
	if err != nil {
		return err
	}
	db, err := store.Open(context.Background(), cfg.DatabaseURL)
	if err != nil {
		return err
	}
	defer db.Close()

	m := metrics.New("admin")
	m.RegisterPool(db)
	health := server.NewHealth(db)
	// PostgreSQL does not have to be up at start, so retry in the background; /readyz is 503 ("starting") until the schema is current.
	health.SetStarting(true)
	ctx, stop := context.WithCancel(context.Background())
	defer stop()
	if cfg.WaitForMigrations {
		// `harper-pad-admin migrate` applies them as the owner; this process has no DDL rights.
		go waitForSchema(ctx, db, health)
	} else {
		// This service owns the tables (harper_admin) and applies the migrations; harper-pad-sync, which has no DDL rights, waits for them.
		go func() {
			if store.MigrateWithRetry(ctx, db, store.Migrations) {
				health.SetStarting(false)
			}
		}()
	}
	mux := http.NewServeMux()
	// The probes are on the metrics listener, off the public port; only without one do they use the public port.
	if cfg.MetricsAddr == "" {
		health.Register(mux)
	}

	mux.Handle("/", admin.New(store.NewAdmin(db), admin.Config{SyncURL: cfg.SyncPublicURL}))
	return server.Run(cfg.ListenAddr, m.Instrument(mux), health, cfg.MetricsAddr, m.Handler())
}

// migrate applies the migrations as the schema owner (harper_admin) and exits, retrying while PostgreSQL is unreachable or a file fails,
// until they are applied or the process is stopped.
func migrate() error {
	cfg := config.LoadMigrate()
	db, err := store.Open(context.Background(), cfg.DatabaseURL)
	if err != nil {
		return err
	}
	defer db.Close()
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	if !store.MigrateWithRetry(ctx, db, store.Migrations) {
		return errors.New("migrations were not applied")
	}
	return nil
}

// waitForSchema keeps /readyz at 503 until the schema is current. With MIGRATIONS=wait this process has no DDL rights and only
// waits for `harper-pad-admin migrate`, so it never serves a database that lacks its tables or its grants. It checks every 2 s, so it
// also copes with the database being down at start.
func waitForSchema(ctx context.Context, db *pgxpool.Pool, health *server.Health) {
	var lastErr string
	waiting := false
	for {
		ok, err := store.SchemaCurrent(ctx, db, store.Migrations)
		if ok {
			slog.Info("schema is current")
			health.SetStarting(false)
			return
		}
		if ctx.Err() != nil {
			return
		}
		switch {
		case err != nil && err.Error() != lastErr:
			lastErr = err.Error()
			slog.Warn("waiting for the schema: cannot check it", "err", err)
		case err == nil && !waiting:
			slog.Info("waiting for harper-pad-admin migrate to apply the migrations")
		}
		waiting = true
		select {
		case <-ctx.Done():
			return
		case <-time.After(2 * time.Second):
		}
	}
}
