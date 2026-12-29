package biz

import (
	"context"
	"fmt"
	"strings"
	"time"
	"unicode/utf8"

	v1 "github.com/xgbt/jade/api/fitness/v1"

	"github.com/go-kratos/kratos/v3/errors"
	"github.com/google/uuid"
)

var (
	ErrChatInvalid = errors.BadRequest(v1.ErrorReason_ERROR_REASON_CHAT_INVALID.String(), "对话消息无效")
	ErrChatFailed  = errors.InternalServer(v1.ErrorReason_ERROR_REASON_CHAT_FAILED.String(), "AI 教练暂时无法回复")
)

const (
	DefaultChatSessionID = "default"
	ChatRoleUser         = "user"
	ChatRoleAssistant    = "assistant"

	defaultChatLimit   = 50
	maxChatInputLength = 4000
	maxSessionIDRunes  = 64
)

type ChatMessage struct {
	ID        uuid.UUID
	SessionID string
	Role      string
	Content   string
	CreatedAt time.Time
}

type ChatMessageRepo interface {
	AppendChatMessage(context.Context, *ChatMessage) (*ChatMessage, error)
	ListChatMessages(context.Context, string, int) ([]*ChatMessage, error)
}

// ChatUsecase 负责教练会话的消息持久化与流式对话编排。
type ChatUsecase struct {
	messages ChatMessageRepo
	context  *ContextLoader
	coach    Coach
}

func NewChatUsecase(messages ChatMessageRepo, context *ContextLoader, coach Coach) *ChatUsecase {
	return &ChatUsecase{messages: messages, context: context, coach: coach}
}

func (uc *ChatUsecase) ListChatMessages(ctx context.Context, sessionID string, limit int) ([]*ChatMessage, error) {
	sessionID = normalizeSessionID(sessionID)
	if limit <= 0 || limit > 200 {
		limit = defaultChatLimit
	}
	return uc.messages.ListChatMessages(ctx, sessionID, limit)
}

// Chat 持久化用户消息，把档案/计划/训练记录上下文注入 Agent，
// 流式返回增量内容，并持久化最终的助手回复。
func (uc *ChatUsecase) Chat(
	ctx context.Context,
	sessionID string,
	content string,
	emit func(string) error,
) (*ChatMessage, error) {
	sessionID = normalizeSessionID(sessionID)
	content = strings.TrimSpace(content)
	if content == "" || utf8.RuneCountInString(content) > maxChatInputLength {
		return nil, ErrChatInvalid
	}

	agentCtx, err := uc.context.Load(ctx)
	if err != nil {
		return nil, err
	}

	if _, err := uc.messages.AppendChatMessage(ctx, &ChatMessage{
		SessionID: sessionID,
		Role:      ChatRoleUser,
		Content:   content,
	}); err != nil {
		return nil, err
	}

	history, err := uc.messages.ListChatMessages(ctx, sessionID, defaultChatLimit)
	if err != nil {
		return nil, err
	}

	reply, err := uc.coach.Chat(ctx, AgentChatInput{
		AgentContext: agentCtx,
		History:      history,
		UserContent:  content,
	}, emit)
	if err != nil {
		return nil, fmt.Errorf("%w: %v", ErrChatFailed, err)
	}
	reply = strings.TrimSpace(reply)
	if reply == "" {
		return nil, ErrChatFailed
	}

	return uc.messages.AppendChatMessage(ctx, &ChatMessage{
		SessionID: sessionID,
		Role:      ChatRoleAssistant,
		Content:   reply,
	})
}

// normalizeSessionID 归一化会话 ID；按 rune 截断避免切坏多字节字符。
func normalizeSessionID(sessionID string) string {
	sessionID = strings.TrimSpace(sessionID)
	if sessionID == "" {
		return DefaultChatSessionID
	}
	runes := []rune(sessionID)
	if len(runes) > maxSessionIDRunes {
		return string(runes[:maxSessionIDRunes])
	}
	return sessionID
}
