package biz

import (
	"context"
	"errors"
)

const contextLogLimit = 30

// AgentContext 是注入提示词的领域上下文。
type AgentContext struct {
	Profile    *UserProfile
	ActivePlan *TrainingPlan
	RecentLogs []*WorkoutLog
}

// ContextLoader 装配计划生成与对话共用的跨领域读模型：档案、生效计划与近期训练记录。
type ContextLoader struct {
	profiles UserProfileRepo
	plans    TrainingPlanRepo
	logs     WorkoutLogRepo
}

func NewContextLoader(profiles UserProfileRepo, plans TrainingPlanRepo, logs WorkoutLogRepo) *ContextLoader {
	return &ContextLoader{profiles: profiles, plans: plans, logs: logs}
}

// Load 读取注入 Agent 的上下文；生效计划缺失视为可接受的首次使用状态，其余错误向上返回。
func (l *ContextLoader) Load(ctx context.Context) (AgentContext, error) {
	profile, err := l.profiles.FindProfile(ctx)
	if err != nil {
		return AgentContext{}, err
	}
	activePlan, err := l.plans.FindActivePlan(ctx)
	if err != nil && !errors.Is(err, ErrPlanNotFound) {
		return AgentContext{}, err
	}
	logs, err := l.logs.ListWorkoutLogs(ctx, nil, contextLogLimit)
	if err != nil {
		return AgentContext{}, err
	}
	return AgentContext{Profile: profile, ActivePlan: activePlan, RecentLogs: logs}, nil
}
