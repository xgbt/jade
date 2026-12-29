package biz

import "github.com/google/wire"

// RepoOptions 聚合各仓储接口。
type RepoOptions struct {
	UserProfileRepo  UserProfileRepo
	TrainingPlanRepo TrainingPlanRepo
	WorkoutLogRepo   WorkoutLogRepo
	ChatMessageRepo  ChatMessageRepo
}

var ProviderSet = wire.NewSet(
	wire.Struct(new(RepoOptions), "*"),
	NewFitnessUsecase,
	NewAIUsecase,
	NewFitnessAgent,
)
