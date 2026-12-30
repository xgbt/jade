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
	ErrWorkoutNotFound = errors.NotFound(v1.ErrorReason_ERROR_REASON_WORKOUT_NOT_FOUND.String(), "训练记录不存在")
	ErrWorkoutInvalid  = errors.BadRequest(v1.ErrorReason_ERROR_REASON_WORKOUT_INVALID.String(), "训练记录参数无效")
)

const defaultLogLimit = 100

type WorkoutLog struct {
	ID       uuid.UUID
	PlanID   uuid.UUID
	Exercise string
	WeightKg float64
	Reps     int
	RPE      float64
	LoggedAt time.Time
}

type WorkoutLogRepo interface {
	CreateWorkoutLog(context.Context, *WorkoutLog) (*WorkoutLog, error)
	ListWorkoutLogs(context.Context, *uuid.UUID, int) ([]*WorkoutLog, error)
	DeleteWorkoutLog(context.Context, uuid.UUID) error
}

// WorkoutLogUsecase 负责训练记录的校验、读写与计划归属解析。
type WorkoutLogUsecase struct {
	opts *RepoOptions
}

func NewWorkoutLogUsecase(opts *RepoOptions) *WorkoutLogUsecase {
	return &WorkoutLogUsecase{opts: opts}
}

// CreateWorkoutLog 校验并保存训练记录；未指定 plan_id 时挂到当前生效计划。
func (uc *WorkoutLogUsecase) CreateWorkoutLog(ctx context.Context, log *WorkoutLog) (*WorkoutLog, error) {
	if err := log.Validate(); err != nil {
		return nil, err
	}
	if log.PlanID == uuid.Nil {
		active, err := uc.opts.TrainingPlanRepo.FindActivePlan(ctx)
		if err != nil {
			return nil, err
		}
		log.PlanID = active.ID
	} else if _, err := uc.opts.TrainingPlanRepo.FindPlanByID(ctx, log.PlanID); err != nil {
		return nil, err
	}
	if log.LoggedAt.IsZero() {
		log.LoggedAt = time.Now()
	}
	return uc.opts.WorkoutLogRepo.CreateWorkoutLog(ctx, log)
}

func (uc *WorkoutLogUsecase) ListWorkoutLogs(ctx context.Context, planID *uuid.UUID, limit int) ([]*WorkoutLog, error) {
	if limit <= 0 || limit > 200 {
		limit = defaultLogLimit
	}
	if planID != nil && *planID == uuid.Nil {
		return nil, ErrPlanInvalid
	}
	return uc.opts.WorkoutLogRepo.ListWorkoutLogs(ctx, planID, limit)
}

func (uc *WorkoutLogUsecase) DeleteWorkoutLog(ctx context.Context, id uuid.UUID) error {
	if id == uuid.Nil {
		return ErrWorkoutInvalid
	}
	return uc.opts.WorkoutLogRepo.DeleteWorkoutLog(ctx, id)
}

// Validate 校验训练记录字段范围；nil 接收者视为无效。
func (l *WorkoutLog) Validate() error {
	if l == nil {
		return fmt.Errorf("%w: 训练记录不能为空", ErrWorkoutInvalid)
	}
	if strings.TrimSpace(l.Exercise) == "" || utf8.RuneCountInString(l.Exercise) > 80 {
		return fmt.Errorf("%w: 动作名称不能为空且不超过 80 字", ErrWorkoutInvalid)
	}
	if l.WeightKg < 0 || l.WeightKg > 500 {
		return fmt.Errorf("%w: 重量需在 0-500kg 之间", ErrWorkoutInvalid)
	}
	if l.Reps < 1 || l.Reps > 100 {
		return fmt.Errorf("%w: 次数需在 1-100 之间", ErrWorkoutInvalid)
	}
	if l.RPE < 1 || l.RPE > 10 {
		return fmt.Errorf("%w: RPE 需在 1-10 之间", ErrWorkoutInvalid)
	}
	return nil
}
