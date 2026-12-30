package schema

import (
	"entgo.io/ent"
	"entgo.io/ent/dialect/entsql"
	entschema "entgo.io/ent/schema"
	"entgo.io/ent/schema/field"
)

// UserProfile 保存注入 Agent 提示词的唯一用户身体档案。
type UserProfile struct {
	ent.Schema
}

// Mixin of the UserProfile.
func (UserProfile) Mixin() []ent.Mixin {
	return []ent.Mixin{IDMixin{}}
}

// Fields of the UserProfile.
func (UserProfile) Fields() []ent.Field {
	return []ent.Field{
		field.Float("height_cm"),
		field.Float("weight_kg"),
		field.String("goal").Default(""),
		field.String("equipment").Default(""),
		field.Int("days_per_week"),
	}
}

// Annotations 固定产品约定的单数表名 user_profile。
func (UserProfile) Annotations() []entschema.Annotation {
	return []entschema.Annotation{entsql.Annotation{Table: "user_profile"}}
}
