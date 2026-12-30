package biz

import (
	"context"
	"fmt"
	"strings"
	"sync/atomic"
	"time"

	v1 "github.com/xgbt/spotter/api/fitness/v1"

	"github.com/go-kratos/kratos/v3/errors"
	"github.com/google/uuid"
)

var (
	ErrPlanNotFound   = errors.NotFound(v1.ErrorReason_ERROR_REASON_PLAN_NOT_FOUND.String(), "训练计划不存在")
	ErrPlanInvalid    = errors.BadRequest(v1.ErrorReason_ERROR_REASON_PLAN_INVALID.String(), "训练计划参数无效")
	ErrPlanGeneration = errors.InternalServer(v1.ErrorReason_ERROR_REASON_PLAN_GENERATION_FAILED.String(), "生成训练计划失败")
	ErrPlanConflict   = errors.Conflict(v1.ErrorReason_ERROR_REASON_PLAN_CONFLICT.String(), "已有训练计划正在生成，请稍后再试")
)

const (
	TrainingPlanStatusActive   = "active"
	TrainingPlanStatusArchived = "archived"

	defaultPlanLimit = 20
)

// PlanSpec 是计划规格（名称、摘要与结构化周计划），AI 生成草稿与持久化记录共用。
type PlanSpec struct {
	Name    string
	Summary string
	Days    []PlanDay
}

// TrainingPlan 是已持久化的计划记录，包含规格与记录元数据。
type TrainingPlan struct {
	PlanSpec
	ID        uuid.UUID
	Status    string
	CreatedAt time.Time
}

type PlanDay struct {
	Day       string
	Focus     string
	Exercises []PlanExercise
}

type PlanExercise struct {
	Name     string
	Sets     int
	Reps     int
	WeightKg float64
	Notes    string
}

type TrainingPlanRepo interface {
	// CreateActivePlan 激活新计划并把旧的生效计划归档，两步在同一事务内完成。
	CreateActivePlan(context.Context, *TrainingPlan) (*TrainingPlan, error)
	FindPlanByID(context.Context, uuid.UUID) (*TrainingPlan, error)
	FindActivePlan(context.Context) (*TrainingPlan, error)
	ListPlans(context.Context, int) ([]*TrainingPlan, error)
}

// TrainingPlanUsecase 负责训练计划的查询与生成；生成失败或计划不合法时不会落库。
type TrainingPlanUsecase struct {
	opts      *RepoOptions
	context   *ContextLoader
	generator PlanGenerator
	// generating 标记本实例内是否有生成任务在跑，避免并发请求同时调用模型并互相覆盖生效计划。
	generating atomic.Bool
}

func NewTrainingPlanUsecase(opts *RepoOptions, context *ContextLoader, generator PlanGenerator) *TrainingPlanUsecase {
	return &TrainingPlanUsecase{opts: opts, context: context, generator: generator}
}

func (uc *TrainingPlanUsecase) ListPlans(ctx context.Context, limit int) ([]*TrainingPlan, error) {
	if limit <= 0 || limit > 100 {
		limit = defaultPlanLimit
	}
	return uc.opts.TrainingPlanRepo.ListPlans(ctx, limit)
}

func (uc *TrainingPlanUsecase) GetPlan(ctx context.Context, id uuid.UUID) (*TrainingPlan, error) {
	if id == uuid.Nil {
		return nil, ErrPlanInvalid
	}
	return uc.opts.TrainingPlanRepo.FindPlanByID(ctx, id)
}

// GeneratePlan 生成并激活新计划，旧计划自动归档。
func (uc *TrainingPlanUsecase) GeneratePlan(ctx context.Context) (*TrainingPlan, error) {
	if !uc.generating.CompareAndSwap(false, true) {
		return nil, ErrPlanConflict
	}
	defer uc.generating.Store(false)

	agentCtx, err := uc.context.Load(ctx)
	if err != nil {
		return nil, err
	}

	spec, err := uc.generator.GeneratePlan(ctx, agentCtx)
	if err != nil {
		// 底层模型错误只作为 cause 记录，不拼进返回给客户端的 message。
		return nil, ErrPlanGeneration.WithCause(err)
	}
	if err := spec.Validate(); err != nil {
		// 模型产出未通过领域校验，属于生成失败；具体规则作为 cause 记录，不透出给客户端。
		return nil, ErrPlanGeneration.WithCause(err)
	}

	return uc.opts.TrainingPlanRepo.CreateActivePlan(ctx, toTrainingPlan(spec))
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

// Validate 校验计划规格；规则与 agent 侧的 JSON Schema 约束保持一致。
func (s *PlanSpec) Validate() error {
	if s == nil || strings.TrimSpace(s.Name) == "" {
		return fmt.Errorf("%w: 计划名称不能为空", ErrPlanInvalid)
	}
	if len(s.Days) == 0 || len(s.Days) > 7 {
		return fmt.Errorf("%w: 训练日数量需在 1-7 之间", ErrPlanInvalid)
	}
	for i := range s.Days {
		day := &s.Days[i]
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
