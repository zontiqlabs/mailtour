// Package dbtest runs tests against a migrated PostgreSQL in Docker (testcontainers).
package dbtest

import (
	"context"
	"fmt"
	"os"
	"testing"

	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/testcontainers/testcontainers-go"
	tcpostgres "github.com/testcontainers/testcontainers-go/modules/postgres"

	"github.com/zontiqlabs/tourgarden/internal/db"
)

// Run starts PostgreSQL, applies the migrations, sets *pool and runs the tests. It returns the exit
// code for os.Exit. Tests share the database, so each should create its own tenants.
func Run(m *testing.M, pool **pgxpool.Pool) int {
	ctx := context.Background()
	container, err := tcpostgres.Run(ctx, "postgres:18",
		tcpostgres.WithDatabase("tourgarden"),
		tcpostgres.BasicWaitStrategies(),
	)
	if err != nil {
		fmt.Fprintln(os.Stderr, "start postgres (is Docker running?):", err)
		return 1
	}
	defer func() {
		if err := testcontainers.TerminateContainer(container); err != nil {
			fmt.Fprintln(os.Stderr, "terminate postgres:", err)
		}
	}()

	dsn, err := container.ConnectionString(ctx, "sslmode=disable")
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		return 1
	}
	p, err := pgxpool.New(ctx, dsn)
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		return 1
	}
	defer p.Close()
	if err := db.Migrate(ctx, p); err != nil {
		fmt.Fprintln(os.Stderr, err)
		return 1
	}
	*pool = p
	return m.Run()
}
