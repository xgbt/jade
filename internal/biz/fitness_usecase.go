package biz

import (
	"context"
	"fmt"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/google/uuid"
)

const (
	defaultPlanLimit   = 20
	defaultLogLimit    = 100
	defaultChatLimit   = 50
	contextLogLimit    = 30
	maxChatInputLength = 4000
)

// FitnessUsecase coordinates profile, plans, workouts, chat persistence and
// Eino Agent calls.
type FitnessUsecase struct {
	opts  *RepoOptions
	agent Agent
}

// NewFitnessUsecase creates the core fitness usecase.
func NewFitnessUsecase(opts *RepoOptions, agent Agent) *FitnessUsecase {
	return &FitnessUsecase{
		opts:  opts,
		agent: agent,
	}
}

// GetProfile returns the current profile.
func (uc *FitnessUsecase) GetProfile(ctx context.Context) (*UserProfile, error) {
	return uc.opts.UserProfileRepo.FindProfile(ctx)
}

// SaveProfile creates or updates the current profile.
func (uc *FitnessUsecase) SaveProfile(ctx context.Context, profile *UserProfile) (*UserProfile, error) {
	if err := validateProfile(profile); err != nil {
		return nil, err
	}
	return uc.opts.UserProfileRepo.SaveProfile(ctx, profile)
}

// GeneratePlan generates and activates a new training plan using Eino.
func (uc *FitnessUsecase) GeneratePlan(ctx context.Context) (*TrainingPlan, error) {
	profile, err := uc.opts.UserProfileRepo.FindProfile(ctx)
	if err != nil {
		return nil, err
	}
	logs, err := uc.opts.WorkoutLogRepo.ListWorkoutLogs(ctx, nil, contextLogLimit)
	if err != nil {
		return nil, err
	}
	activePlan, err := uc.opts.TrainingPlanRepo.FindActivePlan(ctx)
	if err != nil && err != ErrPlanNotFound {
		return nil, err
	}

	generated, err := uc.agent.GeneratePlan(ctx, AgentContext{
		Profile:    profile,
		ActivePlan: activePlan,
		RecentLogs: logs,
	})
	if err != nil {
		return nil, fmt.Errorf("%w: %v", ErrPlanGeneration, err)
	}
	if err := validateGeneratedPlan(generated); err != nil {
		return nil, fmt.Errorf("%w: %v", ErrPlanGeneration, err)
	}

	return uc.opts.TrainingPlanRepo.CreateActivePlan(ctx, &TrainingPlan{
		Name:    strings.TrimSpace(generated.Name),
		Status:  TrainingPlanStatusActive,
		Content: generated.Content,
	})
}

// ListPlans lists plans newest first.
func (uc *FitnessUsecase) ListPlans(ctx context.Context, limit int) ([]*TrainingPlan, error) {
	if limit <= 0 || limit > 100 {
		limit = defaultPlanLimit
	}
	return uc.opts.TrainingPlanRepo.ListPlans(ctx, limit)
}

// GetPlan returns a plan by id.
func (uc *FitnessUsecase) GetPlan(ctx context.Context, id uuid.UUID) (*TrainingPlan, error) {
	if id == uuid.Nil {
		return nil, ErrPlanInvalid
	}
	return uc.opts.TrainingPlanRepo.FindPlanByID(ctx, id)
}

// CreateWorkoutLog validates and stores one exercise entry.
func (uc *FitnessUsecase) CreateWorkoutLog(ctx context.Context, log *WorkoutLog) (*WorkoutLog, error) {
	if err := validateWorkoutLog(log); err != nil {
		return nil, err
	}
	if log.PlanID == uuid.Nil {
		active, err := uc.opts.TrainingPlanRepo.FindActivePlan(ctx)
		if err != nil {
			return nil, err
		}
		log.PlanID = active.ID
	}
	if _, err := uc.opts.TrainingPlanRepo.FindPlanByID(ctx, log.PlanID); err != nil {
		return nil, err
	}
	if log.LoggedAt.IsZero() {
		log.LoggedAt = time.Now()
	}
	return uc.opts.WorkoutLogRepo.CreateWorkoutLog(ctx, log)
}

// ListWorkoutLogs lists recent workouts, optionally filtered by plan.
func (uc *FitnessUsecase) ListWorkoutLogs(ctx context.Context, planID *uuid.UUID, limit int) ([]*WorkoutLog, error) {
	if limit <= 0 || limit > 200 {
		limit = defaultLogLimit
	}
	if planID != nil && *planID == uuid.Nil {
		return nil, ErrPlanInvalid
	}
	return uc.opts.WorkoutLogRepo.ListWorkoutLogs(ctx, planID, limit)
}

// DeleteWorkoutLog removes an incorrect workout entry.
func (uc *FitnessUsecase) DeleteWorkoutLog(ctx context.Context, id uuid.UUID) error {
	if id == uuid.Nil {
		return ErrWorkoutInvalid
	}
	return uc.opts.WorkoutLogRepo.DeleteWorkoutLog(ctx, id)
}

// ListChatMessages lists persisted messages in chronological order.
func (uc *FitnessUsecase) ListChatMessages(ctx context.Context, sessionID string, limit int) ([]*ChatMessage, error) {
	sessionID = normalizeSessionID(sessionID)
	if limit <= 0 || limit > 200 {
		limit = defaultChatLimit
	}
	return uc.opts.ChatMessageRepo.ListChatMessages(ctx, sessionID, limit)
}

// Chat persists the user turn, injects profile/plan/log context into the Eino
// Agent, streams deltas, and persists the final assistant reply.
func (uc *FitnessUsecase) Chat(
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

	profile, err := uc.opts.UserProfileRepo.FindProfile(ctx)
	if err != nil {
		return nil, err
	}
	activePlan, err := uc.opts.TrainingPlanRepo.FindActivePlan(ctx)
	if err != nil && err != ErrPlanNotFound {
		return nil, err
	}
	logs, err := uc.opts.WorkoutLogRepo.ListWorkoutLogs(ctx, nil, contextLogLimit)
	if err != nil {
		return nil, err
	}

	if _, err := uc.opts.ChatMessageRepo.AppendChatMessage(ctx, &ChatMessage{
		SessionID: sessionID,
		Role:      ChatRoleUser,
		Content:   content,
	}); err != nil {
		return nil, err
	}

	history, err := uc.opts.ChatMessageRepo.ListChatMessages(ctx, sessionID, defaultChatLimit)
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

	return uc.opts.ChatMessageRepo.AppendChatMessage(ctx, &ChatMessage{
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

func validateProfile(profile *UserProfile) error {
	if profile == nil {
		return ErrProfileInvalid
	}
	if profile.HeightCM < 100 || profile.HeightCM > 250 {
		return fmt.Errorf("%w: 身高需在 100-250cm 之间", ErrProfileInvalid)
	}
	if profile.WeightKg < 30 || profile.WeightKg > 350 {
		return fmt.Errorf("%w: 体重需在 30-350kg 之间", ErrProfileInvalid)
	}
	if strings.TrimSpace(profile.Goal) == "" || utf8.RuneCountInString(profile.Goal) > 80 {
		return fmt.Errorf("%w: 训练目标不能为空且不超过 80 字", ErrProfileInvalid)
	}
	if strings.TrimSpace(profile.Equipment) == "" || utf8.RuneCountInString(profile.Equipment) > 160 {
		return fmt.Errorf("%w: 可用器械不能为空且不超过 160 字", ErrProfileInvalid)
	}
	if profile.DaysPerWeek < 1 || profile.DaysPerWeek > 7 {
		return fmt.Errorf("%w: 每周训练天数需在 1-7 之间", ErrProfileInvalid)
	}
	return nil
}

func validateGeneratedPlan(plan *GeneratedPlan) error {
	if plan == nil || strings.TrimSpace(plan.Name) == "" {
		return ErrPlanInvalid
	}
	if len(plan.Content.Days) == 0 || len(plan.Content.Days) > 7 {
		return fmt.Errorf("%w: 训练日数量需在 1-7 之间", ErrPlanInvalid)
	}
	for i := range plan.Content.Days {
		day := &plan.Content.Days[i]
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

func validateWorkoutLog(log *WorkoutLog) error {
	if log == nil {
		return ErrWorkoutInvalid
	}
	if strings.TrimSpace(log.Exercise) == "" || utf8.RuneCountInString(log.Exercise) > 80 {
		return fmt.Errorf("%w: 动作名称不能为空且不超过 80 字", ErrWorkoutInvalid)
	}
	if log.WeightKg < 0 || log.WeightKg > 500 {
		return fmt.Errorf("%w: 重量需在 0-500kg 之间", ErrWorkoutInvalid)
	}
	if log.Reps < 1 || log.Reps > 100 {
		return fmt.Errorf("%w: 次数需在 1-100 之间", ErrWorkoutInvalid)
	}
	if log.RPE < 1 || log.RPE > 10 {
		return fmt.Errorf("%w: RPE 需在 1-10 之间", ErrWorkoutInvalid)
	}
	return nil
}
