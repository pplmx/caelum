package test

import (
	"log/slog"
	"os"
	"strings"
	"sync"
	"testing"

	"github.com/pplmx/caelum/internal/data"
)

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
			_, cleanup, err := data.NewDBConn(&workerCfg, logger)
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
		t.Errorf("concurrent NewDBConn() error = %v", err)
	}
}
