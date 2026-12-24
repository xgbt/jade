package data

import (
	"context"
	stdSQL "database/sql"

	"github.com/xgbt/jade/internal/conf"
	"github.com/xgbt/jade/internal/data/ent"

	"entgo.io/ent/dialect"
	entsql "entgo.io/ent/dialect/sql"
	"github.com/go-kratos/kratos/v3/log"
	_ "github.com/go-sql-driver/mysql"
	"github.com/google/wire"
	_ "modernc.org/sqlite"
)

// ProviderSet is data providers.
var ProviderSet = wire.NewSet(
	NewData,
	NewUserProfileRepo,
	NewTrainingPlanRepo,
	NewWorkoutLogRepo,
	NewChatMessageRepo,
)

// Data holds the long-lived storage clients shared by repos.
type Data struct {
	db *ent.Client
}

// NewData opens the database client and returns it with a cleanup function.
func NewData(c *conf.Data) (*Data, func(), error) {
	dc := c.GetDatabase()

	var (
		db  *ent.Client
		err error
	)
	switch dc.GetDriver() {
	case "sqlite", "sqlite3":
		// modernc.org/sqlite registers the driver name "sqlite", while ent's
		// SQL dialect is named "sqlite3". Open database/sql explicitly and bind
		// the dialect so local development needs no CGO or external database.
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
	// Auto migration is a convenience for local development. In production,
	// apply schema changes as a separate reviewed step instead.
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
