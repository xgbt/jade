package biz

import (
	"context"
	"fmt"
	"strings"
	"time"
	"unicode/utf8"

	v1 "github.com/xgbt/spotter/api/fitness/v1"

	"github.com/go-kratos/kratos/v3/errors"
	"github.com/google/uuid"
)

var (
	ErrChatInvalid = errors.BadRequest(v1.ErrorReason_ERROR_REASON_CHAT_INVALID.String(), "对话消息无效")
	ErrChatFailed  = errors.InternalServer(v1.ErrorReason_ERROR_REASON_CHAT_FAILED.String(), "AI 教练暂时无法回复")

	// ErrChatEmptyReply 仅作为错误 cause 用于诊断，不直接返回给客户端。
	ErrChatEmptyReply = fmt.Errorf("coach returned empty reply")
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
	DeleteChatMessage(context.Context, uuid.UUID) error
	ListChatMessages(context.Context, string, int) ([]*ChatMessage, error)
}

type ChatUsecase struct {
	opts    *RepoOptions
	context *ContextLoader
	coach   Coach
}

func NewChatUsecase(opts *RepoOptions, context *ContextLoader, coach Coach) *ChatUsecase {
	return &ChatUsecase{opts: opts, context: context, coach: coach}
}

func (uc *ChatUsecase) ListChatMessages(ctx context.Context, sessionID string, limit int) ([]*ChatMessage, error) {
	sessionID = normalizeSessionID(sessionID)
	if limit <= 0 || limit > 200 {
		limit = defaultChatLimit
	}
	return uc.opts.ChatMessageRepo.ListChatMessages(ctx, sessionID, limit)
}

// Chat 持久化用户消息，把档案/计划/训练记录上下文注入 Agent，
// 流式返回增量内容，并持久化最终的助手回复。
// 若 Agent 调用失败、未产出回复或客户端中途断开，会回滚已写入的用户消息，
// 避免历史里留下没有回复的孤立提问（失败后客户端重试不会重复堆积）。
func (uc *ChatUsecase) Chat(
	ctx context.Context,
	sessionID string,
	content string,
	emit func(string) error,
) (*ChatMessage, error) {
	sessionID = normalizeSessionID(sessionID)
	content = strings.TrimSpace(content)
	if content == "" || utf8.RuneCountInString(content) > maxChatInputLength {
		return nil, fmt.Errorf("%w: 消息不能为空且不超过 %d 字", ErrChatInvalid, maxChatInputLength)
	}

	agentCtx, err := uc.context.Load(ctx)
	if err != nil {
		return nil, err
	}

	userMessage, err := uc.opts.ChatMessageRepo.AppendChatMessage(ctx, &ChatMessage{
		SessionID: sessionID,
		Role:      ChatRoleUser,
		Content:   content,
	})
	if err != nil {
		return nil, err
	}
	rollbackUserMessage := func() {
		// 失败路径可能由客户端断开触发，ctx 已取消，清理需用独立上下文。
		_ = uc.opts.ChatMessageRepo.DeleteChatMessage(context.WithoutCancel(ctx), userMessage.ID)
	}

	history, err := uc.opts.ChatMessageRepo.ListChatMessages(ctx, sessionID, defaultChatLimit)
	if err != nil {
		rollbackUserMessage()
		return nil, err
	}

	reply, err := uc.coach.Chat(ctx, AgentChatInput{
		AgentContext: agentCtx,
		History:      history,
		UserContent:  content,
	}, emit)
	if err != nil {
		rollbackUserMessage()
		return nil, ErrChatFailed.WithCause(err)
	}
	reply = strings.TrimSpace(reply)
	if reply == "" {
		rollbackUserMessage()
		return nil, ErrChatFailed.WithCause(ErrChatEmptyReply)
	}

	assistant, err := uc.opts.ChatMessageRepo.AppendChatMessage(ctx, &ChatMessage{
		SessionID: sessionID,
		Role:      ChatRoleAssistant,
		Content:   reply,
	})
	if err != nil {
		rollbackUserMessage()
		return nil, err
	}
	return assistant, nil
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
