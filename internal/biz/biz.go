package biz

import "github.com/google/wire"

var ProviderSet = wire.NewSet(
	NewContextLoader,
	NewUserProfileUsecase,
	NewTrainingPlanUsecase,
	NewWorkoutLogUsecase,
	NewChatUsecase,
)
