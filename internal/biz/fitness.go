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

const (
	DefaultChatSessionID       = "default"
	TrainingPlanStatusActive   = "active"
	TrainingPlanStatusArchived = "archived"
	ChatRoleUser               = "user"
	ChatRoleAssistant          = "assistant"
)

var (
	ErrProfileNotFound = errors.NotFound(v1.ErrorReason_ERROR_REASON_PROFILE_NOT_FOUND.String(), "尚未创建身体档案")
	ErrProfileInvalid  = errors.BadRequest(v1.ErrorReason_ERROR_REASON_PROFILE_INVALID.String(), "身体档案参数无效")
	ErrPlanNotFound    = errors.NotFound(v1.ErrorReason_ERROR_REASON_PLAN_NOT_FOUND.String(), "训练计划不存在")
	ErrPlanInvalid     = errors.BadRequest(v1.ErrorReason_ERROR_REASON_PLAN_INVALID.String(), "训练计划参数无效")
	ErrPlanGeneration  = errors.InternalServer(v1.ErrorReason_ERROR_REASON_PLAN_GENERATION_FAILED.String(), "生成训练计划失败")
	ErrWorkoutNotFound = errors.NotFound(v1.ErrorReason_ERROR_REASON_WORKOUT_NOT_FOUND.String(), "训练记录不存在")
	ErrWorkoutInvalid  = errors.BadRequest(v1.ErrorReason_ERROR_REASON_WORKOUT_INVALID.String(), "训练记录参数无效")
	ErrChatInvalid     = errors.BadRequest(v1.ErrorReason_ERROR_REASON_CHAT_INVALID.String(), "对话消息无效")
	ErrChatFailed      = errors.InternalServer(v1.ErrorReason_ERROR_REASON_CHAT_FAILED.String(), "AI 教练暂时无法回复")
)

// UserProfile 是用户的身体档案，会注入每次 Agent 提示词。
type UserProfile struct {
	ID          uuid.UUID
	HeightCM    float64
	WeightKg    float64
	Goal        string
	Equipment   string
	DaysPerWeek int
}

type TrainingPlan struct {
	ID        uuid.UUID
	Name      string
	Status    string
	Content   TrainingPlanContent
	CreatedAt time.Time
}

// TrainingPlanContent 是持久化为 plan_json 的结构化周计划。
type TrainingPlanContent struct {
	Summary string
	Days    []TrainingPlanDay
}

type TrainingPlanDay struct {
	Day       string
	Focus     string
	Exercises []TrainingPlanExercise
}

type TrainingPlanExercise struct {
	Name     string
	Sets     int
	Reps     int
	WeightKg float64
	Notes    string
}

type GeneratedPlan struct {
	Name    string
	Content TrainingPlanContent
}

type WorkoutLog struct {
	ID       uuid.UUID
	PlanID   uuid.UUID
	Exercise string
	WeightKg float64
	Reps     int
	RPE      float64
	LoggedAt time.Time
}

type ChatMessage struct {
	ID        uuid.UUID
	SessionID string
	Role      string
	Content   string
	CreatedAt time.Time
}

type UserProfileRepo interface {
	FindProfile(context.Context) (*UserProfile, error)
	SaveProfile(context.Context, *UserProfile) (*UserProfile, error)
}

type TrainingPlanRepo interface {
	CreateActivePlan(context.Context, *TrainingPlan) (*TrainingPlan, error)
	FindPlanByID(context.Context, uuid.UUID) (*TrainingPlan, error)
	FindActivePlan(context.Context) (*TrainingPlan, error)
	ListPlans(context.Context, int) ([]*TrainingPlan, error)
}

type WorkoutLogRepo interface {
	CreateWorkoutLog(context.Context, *WorkoutLog) (*WorkoutLog, error)
	ListWorkoutLogs(context.Context, *uuid.UUID, int) ([]*WorkoutLog, error)
	DeleteWorkoutLog(context.Context, uuid.UUID) error
}

type ChatMessageRepo interface {
	AppendChatMessage(context.Context, *ChatMessage) (*ChatMessage, error)
	ListChatMessages(context.Context, string, int) ([]*ChatMessage, error)
}

const (
	defaultPlanLimit = 20
	defaultLogLimit  = 100
)

// FitnessUsecase 编排身体档案、训练计划与训练记录，不依赖 AI。
type FitnessUsecase struct {
	opts *RepoOptions
}

func NewFitnessUsecase(opts *RepoOptions) *FitnessUsecase {
	return &FitnessUsecase{opts: opts}
}

func (uc *FitnessUsecase) GetProfile(ctx context.Context) (*UserProfile, error) {
	return uc.opts.UserProfileRepo.FindProfile(ctx)
}

func (uc *FitnessUsecase) SaveProfile(ctx context.Context, profile *UserProfile) (*UserProfile, error) {
	if err := validateProfile(profile); err != nil {
		return nil, err
	}
	return uc.opts.UserProfileRepo.SaveProfile(ctx, profile)
}

func (uc *FitnessUsecase) ListPlans(ctx context.Context, limit int) ([]*TrainingPlan, error) {
	if limit <= 0 || limit > 100 {
		limit = defaultPlanLimit
	}
	return uc.opts.TrainingPlanRepo.ListPlans(ctx, limit)
}

func (uc *FitnessUsecase) GetPlan(ctx context.Context, id uuid.UUID) (*TrainingPlan, error) {
	if id == uuid.Nil {
		return nil, ErrPlanInvalid
	}
	return uc.opts.TrainingPlanRepo.FindPlanByID(ctx, id)
}

// CreateWorkoutLog 校验并保存训练记录；未指定 plan_id 时挂到当前生效计划。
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

func (uc *FitnessUsecase) ListWorkoutLogs(ctx context.Context, planID *uuid.UUID, limit int) ([]*WorkoutLog, error) {
	if limit <= 0 || limit > 200 {
		limit = defaultLogLimit
	}
	if planID != nil && *planID == uuid.Nil {
		return nil, ErrPlanInvalid
	}
	return uc.opts.WorkoutLogRepo.ListWorkoutLogs(ctx, planID, limit)
}

func (uc *FitnessUsecase) DeleteWorkoutLog(ctx context.Context, id uuid.UUID) error {
	if id == uuid.Nil {
		return ErrWorkoutInvalid
	}
	return uc.opts.WorkoutLogRepo.DeleteWorkoutLog(ctx, id)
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
