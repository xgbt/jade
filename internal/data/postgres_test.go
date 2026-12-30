package data

import (
	"context"
	stdSQL "database/sql"
	"os"
	"testing"

	"github.com/xgbt/spotter/internal/data/ent"

	"entgo.io/ent/dialect"
	entsql "entgo.io/ent/dialect/sql"
)

// TestFitnessRepoContractPostgres 对 PostgreSQL 运行同一套驱动无关的仓储契约测试。
// 该测试默认按需开启，保证本地 SQLite 测试自包含：
//
//	SPOTTER_TEST_PG_DSN='postgres://user:pass@localhost:5432/spotter_test?sslmode=disable' \
//	    go test ./internal/data -run TestFitnessRepoContractPostgres -v
//
// DSN 必须指向一次性测试库。
func TestFitnessRepoContractPostgres(t *testing.T) {
	dsn := os.Getenv("SPOTTER_TEST_PG_DSN")
	if dsn == "" {
		t.Skip("set SPOTTER_TEST_PG_DSN to run the PostgreSQL repo contract test")
	}
	runFitnessRepoContract(t, func(t *testing.T) *Data {
		t.Helper()
		sqlDB, err := stdSQL.Open("pgx", dsn)
		if err != nil {
			t.Fatalf("open postgres: %v", err)
		}
		client := ent.NewClient(ent.Driver(entsql.OpenDB(dialect.Postgres, sqlDB)))
		t.Cleanup(func() {
			_ = client.Close()
		})
		if err := client.Schema.Create(context.Background()); err != nil {
			t.Fatalf("create postgres schema: %v", err)
		}
		return &Data{db: client}
	})
}
