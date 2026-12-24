package schema

import (
	"encoding/json"
	"time"

	"entgo.io/ent"
	"entgo.io/ent/schema/field"
	"entgo.io/ent/schema/index"
)

// TrainingPlan stores an Eino-generated structured weekly plan as JSON.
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
	}
}
