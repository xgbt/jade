package schema

import (
	"time"

	"entgo.io/ent"
	"entgo.io/ent/schema/field"
	"entgo.io/ent/schema/index"

	"github.com/google/uuid"
)

// WorkoutLog 保存一条已完成的训练记录，供 Agent 复盘使用。
type WorkoutLog struct {
	ent.Schema
}

// Mixin of the WorkoutLog.
func (WorkoutLog) Mixin() []ent.Mixin {
	return []ent.Mixin{IDMixin{}}
}

// Fields of the WorkoutLog.
func (WorkoutLog) Fields() []ent.Field {
	return []ent.Field{
		field.UUID("plan_id", uuid.Nil),
		field.String("exercise").Default(""),
		field.Float("weight_kg").Default(0),
		field.Int("reps"),
		field.Float("rpe").Default(0),
		field.Time("logged_at").Default(time.Now),
	}
}

// Indexes of the WorkoutLog.
func (WorkoutLog) Indexes() []ent.Index {
	return []ent.Index{
		index.Fields("plan_id"),
		index.Fields("logged_at"),
	}
}
