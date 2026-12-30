package schema

import (
	"time"

	"entgo.io/ent"
	"entgo.io/ent/schema/field"
	"entgo.io/ent/schema/index"
	"entgo.io/ent/schema/mixin"
	"github.com/google/uuid"
)

// IDMixin 为所有表提供应用侧生成的 UUIDv7 主键。
type IDMixin struct {
	mixin.Schema
}

// Fields of the IDMixin.
func (IDMixin) Fields() []ent.Field {
	return []ent.Field{
		// 不指定 SchemaType：ent 会按方言映射（SQLite 为 char(36)，Postgres 为原生 uuid），
		// Go 侧始终是 uuid.UUID。
		field.UUID("id", uuid.Nil).Default(newUUID).Immutable(),
	}
}

// newUUID 返回应用侧生成的 UUIDv7，按时间大致有序，利于分页与索引。
func newUUID() uuid.UUID {
	return uuid.Must(uuid.NewV7())
}

// TimeMixin 为表补充 created_at / updated_at 审计时间戳。
type TimeMixin struct {
	mixin.Schema
}

// Fields of the TimeMixin.
func (TimeMixin) Fields() []ent.Field {
	return []ent.Field{
		field.Time("created_at").Immutable().Default(time.Now),
		field.Time("updated_at").Default(time.Now).UpdateDefault(time.Now),
	}
}

// Indexes of the TimeMixin.
func (TimeMixin) Indexes() []ent.Index {
	return []ent.Index{
		index.Fields("updated_at"),
	}
}
