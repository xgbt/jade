package data

import (
	"context"
	stdSQL "database/sql"
	"fmt"

	"github.com/xgbt/spotter/internal/conf"
	"github.com/xgbt/spotter/internal/data/ent"

	"entgo.io/ent/dialect"
	entsql "entgo.io/ent/dialect/sql"
	"github.com/go-kratos/kratos/v3/log"
	"github.com/google/wire"
	_ "github.com/jackc/pgx/v5/stdlib"
	_ "modernc.org/sqlite"
)

var ProviderSet = wire.NewSet(
	NewData,
	NewUserProfileRepo,
	NewTrainingPlanRepo,
	NewWorkoutLogRepo,
	NewChatMessageRepo,
)

// Data 持有各仓储共享的长生命周期存储客户端。
type Data struct {
	db *ent.Client
}

func NewData(c *conf.Data) (*Data, func(), error) {
	dc := c.GetDatabase()
	driver := dc.GetDriver()

	db, err := openClient(driver, dc.GetSource())
	if err != nil {
		return nil, nil, err
	}
	if dc.GetDebug() {
		db = db.Debug()
	}
	// 自动迁移只用于方便本地开发；生产环境必须把 schema 变更作为独立、经评审的步骤执行。
	if dc.GetAutoMigrate() {
		if driver != "sqlite" && driver != "sqlite3" {
			log.Warn("auto_migrate is enabled on a non-sqlite database; disable it in production",
				"driver", driver)
		}
		if err := db.Schema.Create(context.Background()); err != nil {
			_ = db.Close()
			return nil, nil, err
		}
	}
	cleanup := func() {
		log.Info("closing the data resources")
		if err := db.Close(); err != nil {
			log.Error("failed closing the database", "err", err)
		}
	}
	return &Data{db: db}, cleanup, nil
}

// openClient 按方言显式绑定 database/sql 驱动，避免依赖驱动注册名与 SQL 方言名一致。
func openClient(driver, source string) (*ent.Client, error) {
	switch driver {
	case "sqlite", "sqlite3":
		// modernc.org/sqlite 注册的驱动名是 "sqlite"，而 ent 的 SQL 方言名是 "sqlite3"。
		sqlDB, err := stdSQL.Open("sqlite", source)
		if err != nil {
			return nil, err
		}
		return ent.NewClient(ent.Driver(entsql.OpenDB(dialect.SQLite, sqlDB))), nil
	case "postgres", "postgresql":
		// pgx stdlib 注册的驱动名是 "pgx"；生产目标为 PostgreSQL（app schema 由 Ent 管理）。
		sqlDB, err := stdSQL.Open("pgx", source)
		if err != nil {
			return nil, err
		}
		return ent.NewClient(ent.Driver(entsql.OpenDB(dialect.Postgres, sqlDB))), nil
	default:
		return nil, fmt.Errorf("unsupported database driver %q (supported: sqlite, postgres)", driver)
	}
}
