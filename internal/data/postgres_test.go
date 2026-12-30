package data

import (
	"context"
	"os"
	"testing"

	"github.com/xgbt/spotter/internal/data/ent"

	"entgo.io/ent/dialect"
)

// TestFitnessRepoContractPostgres 对 PostgreSQL 运行同一套驱动无关的仓储契约测试。
// 该测试默认按需开启，保证本地 SQLite 测试自包含：
//
//	SPOTTER_TEST_PG_DSN='postgres://user:pass@localhost:5432/spotter_test?sslmode=disable' \
//	    go test ./internal/data -run TestFitnessRepoContractPostgres -v
//
// DSN 必须指向一次性测试库。internal/data 切换到 PostgreSQL（见 ROADMAP.md）时，
// 注册 PostgreSQL 驱动（例如 pgx stdlib），并继续用本测试作为契约门禁。
func TestFitnessRepoContractPostgres(t *testing.T) {
	dsn := os.Getenv("SPOTTER_TEST_PG_DSN")
	if dsn == "" {
		t.Skip("set SPOTTER_TEST_PG_DSN to run the PostgreSQL repo contract test")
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
