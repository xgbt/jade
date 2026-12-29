package biz

import (
	"context"
	"fmt"
	"strings"
	"unicode/utf8"
)

const (
	defaultChatLimit   = 50
	maxChatInputLength = 4000
	contextLogLimit    = 30
)

// AIUsecase 编排依赖大模型的用例：AI 训练计划生成与 AI 教练对话。
type AIUsecase struct {
	profileRepo UserProfileRepo
	planRepo    TrainingPlanRepo
	logRepo     WorkoutLogRepo
	chatRepo    ChatMessageRepo
	agent       Agent
}

func NewAIUsecase(opts *RepoOptions, agent Agent) *AIUsecase {
	return &AIUsecase{
		profileRepo: opts.UserProfileRepo,
		planRepo:    opts.TrainingPlanRepo,
		logRepo:     opts.WorkoutLogRepo,
		chatRepo:    opts.ChatMessageRepo,
		agent:       agent,
	}
}

// GeneratePlan 生成并激活新计划，旧计划自动归档。
func (uc *AIUsecase) GeneratePlan(ctx context.Context) (*TrainingPlan, error) {
	profile, err := uc.profileRepo.FindProfile(ctx)
	if err != nil {
		return nil, err
	}
	logs, err := uc.logRepo.ListWorkoutLogs(ctx, nil, contextLogLimit)
	if err != nil {
		return nil, err
	}
	activePlan, err := uc.planRepo.FindActivePlan(ctx)
	if err != nil && err != ErrPlanNotFound {
		return nil, err
	}

	spec, err := uc.agent.GeneratePlan(ctx, AgentContext{
		Profile:    profile,
		ActivePlan: activePlan,
		RecentLogs: logs,
	})
	if err != nil {
		return nil, fmt.Errorf("%w: %v", ErrPlanGeneration, err)
	}
	if err := validatePlanSpec(spec); err != nil {
		return nil, fmt.Errorf("%w: %v", ErrPlanGeneration, err)
	}

	return uc.planRepo.CreateActivePlan(ctx, toTrainingPlan(spec))
}

// toTrainingPlan 把通过校验的计划规格包装为生效计划记录。
func toTrainingPlan(spec *PlanSpec) *TrainingPlan {
	return &TrainingPlan{
		PlanSpec: PlanSpec{
			Name:    strings.TrimSpace(spec.Name),
			Summary: spec.Summary,
			Days:    spec.Days,
		},
		Status: TrainingPlanStatusActive,
	}
}

func validatePlanSpec(spec *PlanSpec) error {
	if spec == nil || strings.TrimSpace(spec.Name) == "" {
		return ErrPlanInvalid
	}
	if len(spec.Days) == 0 || len(spec.Days) > 7 {
		return fmt.Errorf("%w: 训练日数量需在 1-7 之间", ErrPlanInvalid)
	}
	for i := range spec.Days {
		day := &spec.Days[i]
		if strings.TrimSpace(day.Day) == "" || strings.TrimSpace(day.Focus) == "" || len(day.Exercises) == 0 {
			return fmt.Errorf("%w: 第 %d 个训练日信息不完整", ErrPlanInvalid, i+1)
		}
		for j := range day.Exercises {
			exercise := &day.Exercises[j]
			if strings.TrimSpace(exercise.Name) == "" {
				return fmt.Errorf("%w: %s 存在空动作名称", ErrPlanInvalid, day.Day)
			}
			if exercise.Sets < 1 || exercise.Sets > 10 {
				return fmt.Errorf("%w: %s 的组数需在 1-10 之间", ErrPlanInvalid, exercise.Name)
			}
			if exercise.Reps < 1 || exercise.Reps > 100 {
				return fmt.Errorf("%w: %s 的次数需在 1-100 之间", ErrPlanInvalid, exercise.Name)
			}
			if exercise.WeightKg < 0 || exercise.WeightKg > 500 {
				return fmt.Errorf("%w: %s 的重量需在 0-500kg 之间", ErrPlanInvalid, exercise.Name)
			}
		}
	}
	return nil
}

func (uc *AIUsecase) ListChatMessages(ctx context.Context, sessionID string, limit int) ([]*ChatMessage, error) {
	sessionID = normalizeSessionID(sessionID)
	if limit <= 0 || limit > 200 {
		limit = defaultChatLimit
	}
	return uc.chatRepo.ListChatMessages(ctx, sessionID, limit)
}

// Chat 持久化用户消息，把档案/计划/训练记录上下文注入 Eino Agent，
// 流式返回增量内容，并持久化最终的助手回复。
func (uc *AIUsecase) Chat(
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

	profile, err := uc.profileRepo.FindProfile(ctx)
	if err != nil {
		return nil, err
	}
	activePlan, err := uc.planRepo.FindActivePlan(ctx)
	if err != nil && err != ErrPlanNotFound {
		return nil, err
	}
	logs, err := uc.logRepo.ListWorkoutLogs(ctx, nil, contextLogLimit)
	if err != nil {
		return nil, err
	}

	if _, err := uc.chatRepo.AppendChatMessage(ctx, &ChatMessage{
		SessionID: sessionID,
		Role:      ChatRoleUser,
		Content:   content,
	}); err != nil {
		return nil, err
	}

	history, err := uc.chatRepo.ListChatMessages(ctx, sessionID, defaultChatLimit)
	if err != nil {
		return nil, err
	}

	reply, err := uc.agent.Chat(ctx, AgentChatInput{
		AgentContext: AgentContext{
			Profile:    profile,
			ActivePlan: activePlan,
			RecentLogs: logs,
		},
		History:     history,
		UserContent: content,
	}, emit)
	if err != nil {
		return nil, fmt.Errorf("%w: %v", ErrChatFailed, err)
	}
	reply = strings.TrimSpace(reply)
	if reply == "" {
		return nil, ErrChatFailed
	}

	return uc.chatRepo.AppendChatMessage(ctx, &ChatMessage{
		SessionID: sessionID,
		Role:      ChatRoleAssistant,
		Content:   reply,
	})
}

func normalizeSessionID(sessionID string) string {
	sessionID = strings.TrimSpace(sessionID)
	if sessionID == "" {
		return DefaultChatSessionID
	}
	if len(sessionID) > 64 {
		return sessionID[:64]
	}
	return sessionID
}
