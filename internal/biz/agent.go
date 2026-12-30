package biz

import (
	"context"
	"errors"
)

const contextLogLimit = 30

// PlanGenerator 是计划生成侧对外部 Agent 的端口。
type PlanGenerator interface {
	GeneratePlan(context.Context, AgentContext) (*PlanSpec, error)
}

// Coach 是对话侧对外部 Agent 的端口。
type Coach interface {
	Chat(context.Context, AgentChatInput, func(string) error) (string, error)
}

// AgentChatInput 是对话侧输入：领域上下文、历史消息与本次用户输入。
type AgentChatInput struct {
	AgentContext
	History     []*ChatMessage // 历史对话记录
	UserContent string         // 用户输入的内容
}

// AgentContext 是注入提示词的领域上下文。
type AgentContext struct {
	Profile    *UserProfile  // 用户档案
	ActivePlan *TrainingPlan // 当前生效的训练计划
	RecentLogs []*WorkoutLog // 最近的训练记录
}

// ContextLoader 装配计划生成与对话共用的跨领域读模型：档案、生效计划与近期训练记录。
type ContextLoader struct {
	opts *RepoOptions
}

func NewContextLoader(opts *RepoOptions) *ContextLoader {
	return &ContextLoader{opts: opts}
}

// Load 读取注入 Agent 的上下文；生效计划缺失视为可接受的首次使用状态，其余错误向上返回。
func (l *ContextLoader) Load(ctx context.Context) (AgentContext, error) {
	profile, err := l.opts.UserProfileRepo.FindProfile(ctx)
	if err != nil {
		return AgentContext{}, err
	}
	activePlan, err := l.opts.TrainingPlanRepo.FindActivePlan(ctx)
	if err != nil && !errors.Is(err, ErrPlanNotFound) {
		return AgentContext{}, err
	}
	logs, err := l.opts.WorkoutLogRepo.ListWorkoutLogs(ctx, nil, contextLogLimit)
	if err != nil {
		return AgentContext{}, err
	}
	return AgentContext{Profile: profile, ActivePlan: activePlan, RecentLogs: logs}, nil
}
