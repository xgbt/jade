package data

import (
	"context"
	"os"
	"testing"

	"github.com/xgbt/jade/internal/data/ent"

	"entgo.io/ent/dialect"
)

// TestFitnessRepoContractPostgres runs the same driver-agnostic repo contract
// against PostgreSQL. It is opt-in so local SQLite runs stay self-contained:
//
//	JADE_TEST_PG_DSN='postgres://user:pass@localhost:5432/jade_test?sslmode=disable' \
//	    go test ./internal/data -run TestFitnessRepoContractPostgres -v
//
// Point the DSN at a disposable database. When internal/data switches to
// PostgreSQL (see ROADMAP.md), register the PostgreSQL driver (for example
// pgx stdlib) and keep this test as the contract gate.
func TestFitnessRepoContractPostgres(t *testing.T) {
	dsn := os.Getenv("JADE_TEST_PG_DSN")
	if dsn == "" {
		t.Skip("set JADE_TEST_PG_DSN to run the PostgreSQL repo contract test")
	}
	runFitnessRepoContract(t, func(t *testing.T) *Data {
		t.Helper()
		client, err := ent.Open(dialect.Postgres, dsn)
		if err != nil {
			t.Fatalf("open postgres (register a PostgreSQL driver in internal/data first): %v", err)
		}
		t.Cleanup(func() {
			_ = client.Close()
		})
		if err := client.Schema.Create(context.Background()); err != nil {
			t.Fatalf("create postgres schema: %v", err)
		}
		return &Data{db: client}
	})
}
