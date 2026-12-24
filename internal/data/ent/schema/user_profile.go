package schema

import (
	"entgo.io/ent"
	"entgo.io/ent/dialect/entsql"
	entschema "entgo.io/ent/schema"
	"entgo.io/ent/schema/field"
)

// UserProfile stores the single-user fitness profile injected into Agent prompts.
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

// Annotations pins the singular table name required by the product schema.
func (UserProfile) Annotations() []entschema.Annotation {
	return []entschema.Annotation{entsql.Annotation{Table: "user_profile"}}
}
