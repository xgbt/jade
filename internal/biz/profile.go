package biz

import (
	"context"
	"fmt"
	"strings"
	"unicode/utf8"

	v1 "github.com/xgbt/spotter/api/fitness/v1"

	"github.com/go-kratos/kratos/v3/errors"
	"github.com/google/uuid"
)

var (
	ErrProfileNotFound = errors.NotFound(v1.ErrorReason_ERROR_REASON_PROFILE_NOT_FOUND.String(), "尚未创建身体档案")
	ErrProfileInvalid  = errors.BadRequest(v1.ErrorReason_ERROR_REASON_PROFILE_INVALID.String(), "身体档案参数无效")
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

type UserProfileRepo interface {
	FindProfile(context.Context) (*UserProfile, error)
	SaveProfile(context.Context, *UserProfile) (*UserProfile, error)
}

// UserProfileUsecase 负责身体档案的读写与校验。
type UserProfileUsecase struct {
	opts *RepoOptions
}

func NewUserProfileUsecase(opts *RepoOptions) *UserProfileUsecase {
	return &UserProfileUsecase{opts: opts}
}

func (uc *UserProfileUsecase) GetProfile(ctx context.Context) (*UserProfile, error) {
	return uc.opts.UserProfileRepo.FindProfile(ctx)
}

func (uc *UserProfileUsecase) SaveProfile(ctx context.Context, profile *UserProfile) (*UserProfile, error) {
	if err := profile.Validate(); err != nil {
		return nil, err
	}
	return uc.opts.UserProfileRepo.SaveProfile(ctx, profile)
}

// Validate 校验档案字段范围；nil 接收者视为无效。
func (p *UserProfile) Validate() error {
	if p == nil {
		return fmt.Errorf("%w: 档案不能为空", ErrProfileInvalid)
	}
	if p.HeightCM < 100 || p.HeightCM > 250 {
		return fmt.Errorf("%w: 身高需在 100-250cm 之间", ErrProfileInvalid)
	}
	if p.WeightKg < 30 || p.WeightKg > 350 {
		return fmt.Errorf("%w: 体重需在 30-350kg 之间", ErrProfileInvalid)
	}
	if strings.TrimSpace(p.Goal) == "" || utf8.RuneCountInString(p.Goal) > 80 {
		return fmt.Errorf("%w: 训练目标不能为空且不超过 80 字", ErrProfileInvalid)
	}
	if strings.TrimSpace(p.Equipment) == "" || utf8.RuneCountInString(p.Equipment) > 160 {
		return fmt.Errorf("%w: 可用器械不能为空且不超过 160 字", ErrProfileInvalid)
	}
	if p.DaysPerWeek < 1 || p.DaysPerWeek > 7 {
		return fmt.Errorf("%w: 每周训练天数需在 1-7 之间", ErrProfileInvalid)
	}
	return nil
}
