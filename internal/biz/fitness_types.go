package biz

import (
	"context"
	"time"

	v1 "github.com/xgbt/jade/api/fitness/v1"

	"github.com/go-kratos/kratos/v3/errors"
	"github.com/google/uuid"
)

const (
	// DefaultChatSessionID is used by the single-user mobile client until
	// multiple chat sessions are exposed in the UI.
	DefaultChatSessionID = "default"
	// TrainingPlanStatusActive is the current plan shown to the user.
	TrainingPlanStatusActive = "active"
	// TrainingPlanStatusArchived marks a plan replaced by a newer generation.
	TrainingPlanStatusArchived = "archived"
	// ChatRoleUser is a message authored by the user.
	ChatRoleUser = "user"
	// ChatRoleAssistant is a message authored by the Agent.
	ChatRoleAssistant = "assistant"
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

// UserProfile is the user's fitness profile injected into every Agent prompt.
type UserProfile struct {
	ID          uuid.UUID
	HeightCM    float64
	WeightKg    float64
	Goal        string
	Equipment   string
	DaysPerWeek int
}

// TrainingPlan is a generated weekly plan.
type TrainingPlan struct {
	ID        uuid.UUID
	Name      string
	Status    string
	Content   TrainingPlanContent
	CreatedAt time.Time
}

// TrainingPlanContent is the structured weekly plan persisted as plan_json.
type TrainingPlanContent struct {
	Summary string
	Days    []TrainingPlanDay
}

// TrainingPlanDay is one training day in a weekly plan.
type TrainingPlanDay struct {
	Day       string
	Focus     string
	Exercises []TrainingPlanExercise
}

// TrainingPlanExercise is a prescribed exercise.
type TrainingPlanExercise struct {
	Name     string
	Sets     int
	Reps     int
	WeightKg float64
	Notes    string
}

// GeneratedPlan is the structured result returned by the Agent.
type GeneratedPlan struct {
	Name    string
	Content TrainingPlanContent
}

// WorkoutLog is one completed exercise entry.
type WorkoutLog struct {
	ID       uuid.UUID
	PlanID   uuid.UUID
	Exercise string
	WeightKg float64
	Reps     int
	RPE      float64
	LoggedAt time.Time
}

// ChatMessage is one persisted user or assistant message.
type ChatMessage struct {
	ID        uuid.UUID
	SessionID string
	Role      string
	Content   string
	CreatedAt time.Time
}

// UserProfileRepo persists the single-user fitness profile.
type UserProfileRepo interface {
	FindProfile(context.Context) (*UserProfile, error)
	SaveProfile(context.Context, *UserProfile) (*UserProfile, error)
}

// TrainingPlanRepo persists generated plans and maintains the active plan.
type TrainingPlanRepo interface {
	CreateActivePlan(context.Context, *TrainingPlan) (*TrainingPlan, error)
	FindPlanByID(context.Context, uuid.UUID) (*TrainingPlan, error)
	FindActivePlan(context.Context) (*TrainingPlan, error)
	ListPlans(context.Context, int) ([]*TrainingPlan, error)
}

// WorkoutLogRepo persists completed exercise entries.
type WorkoutLogRepo interface {
	CreateWorkoutLog(context.Context, *WorkoutLog) (*WorkoutLog, error)
	ListWorkoutLogs(context.Context, *uuid.UUID, int) ([]*WorkoutLog, error)
	DeleteWorkoutLog(context.Context, uuid.UUID) error
}

// ChatMessageRepo persists chat history by session.
type ChatMessageRepo interface {
	AppendChatMessage(context.Context, *ChatMessage) (*ChatMessage, error)
	ListChatMessages(context.Context, string, int) ([]*ChatMessage, error)
}

// Agent is the Eino-backed coaching boundary used by the usecase.
type Agent interface {
	Chat(context.Context, AgentChatInput, func(string) error) (string, error)
	GeneratePlan(context.Context, AgentContext) (*GeneratedPlan, error)
}

// AgentContext is the domain context injected into Eino prompts.
type AgentContext struct {
	Profile    *UserProfile
	ActivePlan *TrainingPlan
	RecentLogs []*WorkoutLog
}

// AgentChatInput contains persisted history and the newly persisted user turn.
type AgentChatInput struct {
	AgentContext
	History     []*ChatMessage
	UserContent string
}
