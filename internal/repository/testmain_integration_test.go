//go:build integration

package repository_test

import (
	"context"
	"testing"

	"github.com/beastixq/marketplace/internal/testsupport"
	"github.com/jackc/pgx/v5/pgxpool"
)

var testPool *pgxpool.Pool

func cleanupExec(t *testing.T, query string, args ...any) {
	t.Helper()
	if _, err := testPool.Exec(context.Background(), query, args...); err != nil {
		t.Errorf("clean integration fixture: %v", err)
	}
}

func init() {
	setupIntegrationDatabase = setupPostgresIntegrationDatabase
}

func setupPostgresIntegrationDatabase() (func(), error) {
	pool, err := testsupport.OpenIntegrationPostgres()
	if err != nil {
		return nil, err
	}
	if pool == nil {
		return func() {}, nil
	}
	testPool = pool
	return pool.Close, nil
}

func requireIntegrationDatabase(t *testing.T) {
	t.Helper()
	if testPool == nil {
		t.Skip("set DATABASE_URL to run PostgreSQL integration tests")
	}
}
