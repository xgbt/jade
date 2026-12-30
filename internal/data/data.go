package data

import (
	"context"
	stdSQL "database/sql"

	"github.com/xgbt/spotter/internal/conf"
	"github.com/xgbt/spotter/internal/data/ent"

	"entgo.io/ent/dialect"
	entsql "entgo.io/ent/dialect/sql"
	"github.com/go-kratos/kratos/v3/log"
	_ "github.com/go-sql-driver/mysql"
	"github.com/google/wire"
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

	var (
		db  *ent.Client
		err error
	)
	switch dc.GetDriver() {
	case "sqlite", "sqlite3":
		// modernc.org/sqlite 注册的驱动名是 "sqlite"，而 ent 的 SQL 方言名是 "sqlite3"。
		// 这里显式打开 database/sql 并绑定方言，使本地开发无需 CGO 或外部数据库。
		var sqlDB *stdSQL.DB
		sqlDB, err = stdSQL.Open("sqlite", dc.GetSource())
		if err == nil {
			db = ent.NewClient(ent.Driver(entsql.OpenDB(dialect.SQLite, sqlDB)))
		}
	default:
		db, err = ent.Open(dc.GetDriver(), dc.GetSource())
	}
	if err != nil {
		return nil, nil, err
	}
	if dc.GetDebug() {
		db = db.Debug()
	}
	// 自动迁移只用于方便本地开发；生产环境应把 schema 变更作为独立、经评审的步骤执行。
	if dc.GetAutoMigrate() {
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
