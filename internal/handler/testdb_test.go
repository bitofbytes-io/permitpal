package handler

import (
	"testing"
	"time"

	"github.com/drywaters/permitpal/internal/repository"
	"github.com/drywaters/permitpal/internal/testdb"
)

// forEachBackend runs a test body once against the memory store and once
// against Postgres (skipped when no test database URL is set).
func forEachBackend(t *testing.T, run func(t *testing.T, backend string)) {
	t.Helper()
	for _, backend := range []string{"memory", "postgres"} {
		t.Run(backend, func(t *testing.T) { run(t, backend) })
	}
}

func validationStore(t *testing.T, backend string, now time.Time) repository.Store {
	t.Helper()
	if backend == "memory" {
		return repository.NewMemoryStore(now)
	}
	return repository.NewPostgresStore(testdb.NewWithLegacyData(t))
}
