package data

import (
	"context"
	stdsql "database/sql"
	"fmt"
	"testing"
	"time"

	"github.com/xgbt/jade/internal/data/ent"

	"entgo.io/ent/dialect"
	entsql "entgo.io/ent/dialect/sql"
	_ "modernc.org/sqlite"
)

// newSQLiteTestData opens a private in-memory SQLite database with the Ent
// schema applied. It is the SQLite side of the driver-parameterized repo
// contract suite (see contract_test.go).
func newSQLiteTestData(t *testing.T) *Data {
	t.Helper()
	data, _ := newSQLiteTestDataWithDB(t)
	return data
}

func newSQLiteTestDataWithDB(t *testing.T) (*Data, *stdsql.DB) {
	t.Helper()
	dsn := fmt.Sprintf("file:jade-data-test-%d?mode=memory&cache=shared&_pragma=foreign_keys(1)", time.Now().UnixNano())
	sqlDB, err := stdsql.Open("sqlite", dsn)
	if err != nil {
		t.Fatalf("open sqlite: %v", err)
	}
	client := ent.NewClient(ent.Driver(entsql.OpenDB(dialect.SQLite, sqlDB)))
	t.Cleanup(func() {
		_ = client.Close()
	})
	if err := client.Schema.Create(context.Background()); err != nil {
		t.Fatalf("create schema: %v", err)
	}
	return &Data{db: client}, sqlDB
}

func TestSchemaHasOnlyFourCoreTables(t *testing.T) {
	_, sqlDB := newSQLiteTestDataWithDB(t)
	rows, err := sqlDB.QueryContext(context.Background(),
		`SELECT name FROM sqlite_master WHERE type = 'table' AND name NOT LIKE 'sqlite_%' ORDER BY name`)
	if err != nil {
		t.Fatalf("query sqlite_master: %v", err)
	}
	defer rows.Close()

	var tables []string
	for rows.Next() {
		var name string
		if err := rows.Scan(&name); err != nil {
			t.Fatalf("scan table: %v", err)
		}
		tables = append(tables, name)
	}
	want := []string{"chat_messages", "training_plans", "user_profile", "workout_logs"}
	if len(tables) != len(want) {
		t.Fatalf("tables = %v, want %v", tables, want)
	}
	for i := range want {
		if tables[i] != want[i] {
			t.Fatalf("tables = %v, want %v", tables, want)
		}
	}
}

func TestFitnessRepoContractSQLite(t *testing.T) {
	runFitnessRepoContract(t, newSQLiteTestData)
}
