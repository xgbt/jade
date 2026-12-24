package biz

import "github.com/google/wire"

// RepoOptions aggregates the repository interfaces declared by biz and
// implemented by data. Wire populates every field by type.
type RepoOptions struct {
	UserProfileRepo  UserProfileRepo
	TrainingPlanRepo TrainingPlanRepo
	WorkoutLogRepo   WorkoutLogRepo
	ChatMessageRepo  ChatMessageRepo
}

// ProviderSet is biz providers.
var ProviderSet = wire.NewSet(
	wire.Struct(new(RepoOptions), "*"),
	NewFitnessUsecase,
	NewFitnessAgent,
)
