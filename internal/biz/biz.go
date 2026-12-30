package biz

import "github.com/google/wire"

// RepoOptions 聚合 biz 声明的仓储接口，由 Wire 按字段类型注入。
type RepoOptions struct {
	UserProfileRepo  UserProfileRepo
	TrainingPlanRepo TrainingPlanRepo
	WorkoutLogRepo   WorkoutLogRepo
	ChatMessageRepo  ChatMessageRepo
}

var ProviderSet = wire.NewSet(
	wire.Struct(new(RepoOptions), "*"),
	NewContextLoader,
	NewUserProfileUsecase,
	NewTrainingPlanUsecase,
	NewWorkoutLogUsecase,
	NewChatUsecase,
)
