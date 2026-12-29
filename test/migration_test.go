package test

import (
	"context"
	"log/slog"
	"os"
	"strings"
	"sync"
	"testing"

	"github.com/pplmx/caelum/internal/data"
)

func TestPostgresMigrationStatus(t *testing.T) {
	t.Parallel()
	dsn := strings.TrimSpace(os.Getenv(postgresTestDSNEnv))
	if dsn == "" {
		t.Skipf("%s is not set", postgresTestDSNEnv)
	}
	cfg := newPostgresTestConfig(t, dsn)
	logger := slog.New(slog.DiscardHandler)
	db, cleanup, err := data.NewDBConnContext(t.Context(), cfg, logger)
	if err != nil {
		t.Fatalf("NewDBConnContext() error = %v", err)
	}
	t.Cleanup(cleanup)

	statuses, err := data.MigrationStatuses(t.Context(), db, "postgres")
	if err != nil {
		t.Fatalf("MigrationStatuses() error = %v", err)
	}
	if len(statuses) != 1 {
		t.Fatalf("status count = %d, want 1", len(statuses))
	}
	if statuses[0].Version != 1 || statuses[0].Name != "00001_init.sql" ||
		statuses[0].State != "applied" || statuses[0].AppliedAt.IsZero() {
		t.Fatalf("migration = %+v, want version 1 00001_init.sql applied with timestamp", statuses[0])
	}
	readOnlyStatuses, err := data.ReadOnlyMigrationStatuses(t.Context(), cfg, logger)
	if err != nil {
		t.Fatalf("ReadOnlyMigrationStatuses() error = %v", err)
	}
	if len(readOnlyStatuses) != 1 || readOnlyStatuses[0].Version != 1 ||
		readOnlyStatuses[0].Name != "00001_init.sql" ||
		readOnlyStatuses[0].State != "applied" || readOnlyStatuses[0].AppliedAt.IsZero() {
		t.Fatalf(
			"read-only migrations = %+v, want version 1 00001_init.sql applied with timestamp",
			readOnlyStatuses,
		)
	}
}

func TestConcurrentPostgresMigrations(t *testing.T) {
	t.Parallel()
	dsn := strings.TrimSpace(os.Getenv(postgresTestDSNEnv))
	if dsn == "" {
		t.Skipf("%s is not set", postgresTestDSNEnv)
	}
	cfg := newPostgresTestConfig(t, dsn)
	logger := slog.New(slog.DiscardHandler)

	const workers = 8
	start := make(chan struct{})
	errs := make(chan error, workers)
	var wg sync.WaitGroup
	for range workers {
		wg.Go(func() {
			workerCfg := *cfg
			<-start
			_, cleanup, err := data.NewDBConnContext(context.Background(), &workerCfg, logger)
			if err != nil {
				errs <- err
				return
			}
			cleanup()
		})
	}
	close(start)
	wg.Wait()
	close(errs)
	for err := range errs {
		t.Errorf("concurrent NewDBConnContext() error = %v", err)
	}
}
