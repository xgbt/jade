package schema

import (
	"encoding/json"
	"time"

	"entgo.io/ent"
	"entgo.io/ent/dialect/entsql"
	"entgo.io/ent/schema/field"
	"entgo.io/ent/schema/index"
)

// TrainingPlan 保存一版训练计划；结构化周计划以 JSON 存于 plan_json。
type TrainingPlan struct {
	ent.Schema
}

// Mixin of the TrainingPlan.
func (TrainingPlan) Mixin() []ent.Mixin {
	return []ent.Mixin{IDMixin{}}
}

// Fields of the TrainingPlan.
func (TrainingPlan) Fields() []ent.Field {
	return []ent.Field{
		field.String("name").Default(""),
		field.String("status").Default("active"),
		field.JSON("plan_json", json.RawMessage{}),
		field.Time("created_at").Immutable().Default(time.Now),
	}
}

// Indexes of the TrainingPlan.
func (TrainingPlan) Indexes() []ent.Index {
	return []ent.Index{
		index.Fields("status", "created_at"),
		// 同一时间只允许一条 active 计划；由部分唯一索引在数据库层兜底，
		// 避免并发生成时出现两条生效计划（SQLite 与 PostgreSQL 均支持）。
		index.Fields("status").
			Unique().
			Annotations(entsql.IndexWhere("status = 'active'")),
	}
}
