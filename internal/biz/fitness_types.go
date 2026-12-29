package biz

import (
	"context"
	"time"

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

// Agent 封装 Eino 对话与计划生成的调用边界。
type Agent interface {
	Chat(context.Context, AgentChatInput, func(string) error) (string, error)
	GeneratePlan(context.Context, AgentContext) (*GeneratedPlan, error)
}

// AgentContext 是注入 Eino 提示词的领域上下文。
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
