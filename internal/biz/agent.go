package biz

import "context"

// PlanGenerator 是计划生成侧对外部 Agent 的端口。
type PlanGenerator interface {
	GeneratePlan(context.Context, AgentContext) (*PlanSpec, error)
}

// Coach 是对话侧对外部 Agent 的端口。
type Coach interface {
	Chat(context.Context, AgentChatInput, func(string) error) (string, error)
}

type AgentChatInput struct {
	AgentContext
	History     []*ChatMessage
	UserContent string
}
