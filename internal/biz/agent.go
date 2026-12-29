package biz

import "context"

// Agent 封装 AI 对话与计划生成的调用边界，由 internal/agent 注入具体实现。
type Agent interface {
	Chat(context.Context, AgentChatInput, func(string) error) (string, error)
	GeneratePlan(context.Context, AgentContext) (*PlanSpec, error)
}

// AgentContext 是注入提示词的领域上下文。
type AgentContext struct {
	Profile    *UserProfile
	ActivePlan *TrainingPlan
	RecentLogs []*WorkoutLog
}

type AgentChatInput struct {
	AgentContext
	History     []*ChatMessage
	UserContent string
}
