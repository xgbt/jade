package service

import (
	"context"

	v1 "github.com/xgbt/jade/api/fitness/v1"
	"github.com/xgbt/jade/internal/biz"

	"github.com/google/uuid"
	"github.com/samber/lo"
	"google.golang.org/protobuf/types/known/timestamppb"
)

// FitnessService 负责身体档案、训练计划、训练记录的 DTO 与域用例之间的适配；依赖大模型的能力见 AIService。
type FitnessService struct {
	v1.UnimplementedFitnessServiceServer

	profiles *biz.UserProfileUsecase
	plans    *biz.TrainingPlanUsecase
	workouts *biz.WorkoutLogUsecase
}

func NewFitnessService(
	profiles *biz.UserProfileUsecase,
	plans *biz.TrainingPlanUsecase,
	workouts *biz.WorkoutLogUsecase,
) *FitnessService {
	return &FitnessService{profiles: profiles, plans: plans, workouts: workouts}
}

func (s *FitnessService) GetProfile(ctx context.Context, _ *v1.GetProfileRequest) (*v1.GetProfileResponse, error) {
	profile, err := s.profiles.GetProfile(ctx)
	if err != nil {
		return nil, err
	}
	return &v1.GetProfileResponse{Profile: toUserProfileDTO(profile)}, nil
}

func (s *FitnessService) SaveProfile(ctx context.Context, req *v1.SaveProfileRequest) (*v1.SaveProfileResponse, error) {
	profile, err := s.profiles.SaveProfile(ctx, toUserProfileDO(req.GetProfile()))
	if err != nil {
		return nil, err
	}
	return &v1.SaveProfileResponse{Profile: toUserProfileDTO(profile)}, nil
}

func (s *FitnessService) ListTrainingPlans(ctx context.Context, req *v1.ListTrainingPlansRequest) (*v1.ListTrainingPlansResponse, error) {
	plans, err := s.plans.ListPlans(ctx, int(req.GetPageSize()))
	if err != nil {
		return nil, err
	}
	return &v1.ListTrainingPlansResponse{
		Plans: lo.Map(plans, func(plan *biz.TrainingPlan, _ int) *v1.TrainingPlan {
			return toTrainingPlanDTO(plan)
		}),
	}, nil
}

func (s *FitnessService) GetTrainingPlan(ctx context.Context, req *v1.GetTrainingPlanRequest) (*v1.GetTrainingPlanResponse, error) {
	id, err := uuid.Parse(req.GetId())
	if err != nil {
		return nil, biz.ErrPlanInvalid
	}
	plan, err := s.plans.GetPlan(ctx, id)
	if err != nil {
		return nil, err
	}
	return &v1.GetTrainingPlanResponse{Plan: toTrainingPlanDTO(plan)}, nil
}

func (s *FitnessService) CreateWorkoutLog(ctx context.Context, req *v1.CreateWorkoutLogRequest) (*v1.CreateWorkoutLogResponse, error) {
	log, err := toWorkoutLogDO(req.GetLog())
	if err != nil {
		return nil, err
	}
	log, err = s.workouts.CreateWorkoutLog(ctx, log)
	if err != nil {
		return nil, err
	}
	return &v1.CreateWorkoutLogResponse{Log: toWorkoutLogDTO(log)}, nil
}

func (s *FitnessService) ListWorkoutLogs(ctx context.Context, req *v1.ListWorkoutLogsRequest) (*v1.ListWorkoutLogsResponse, error) {
	var planID *uuid.UUID
	if req.GetPlanId() != "" {
		parsed, err := uuid.Parse(req.GetPlanId())
		if err != nil {
			return nil, biz.ErrPlanInvalid
		}
		planID = &parsed
	}
	logs, err := s.workouts.ListWorkoutLogs(ctx, planID, int(req.GetPageSize()))
	if err != nil {
		return nil, err
	}
	return &v1.ListWorkoutLogsResponse{
		Logs: lo.Map(logs, func(log *biz.WorkoutLog, _ int) *v1.WorkoutLog {
			return toWorkoutLogDTO(log)
		}),
	}, nil
}

func (s *FitnessService) DeleteWorkoutLog(ctx context.Context, req *v1.DeleteWorkoutLogRequest) (*v1.DeleteWorkoutLogResponse, error) {
	id, err := uuid.Parse(req.GetId())
	if err != nil {
		return nil, biz.ErrWorkoutInvalid
	}
	if err := s.workouts.DeleteWorkoutLog(ctx, id); err != nil {
		return nil, err
	}
	return &v1.DeleteWorkoutLogResponse{}, nil
}

func toUserProfileDTO(in *biz.UserProfile) *v1.UserProfile {
	if in == nil {
		return nil
	}
	return &v1.UserProfile{
		Id:          in.ID.String(),
		HeightCm:    in.HeightCM,
		WeightKg:    in.WeightKg,
		Goal:        in.Goal,
		Equipment:   in.Equipment,
		DaysPerWeek: int32(in.DaysPerWeek),
	}
}

func toUserProfileDO(in *v1.UserProfile) *biz.UserProfile {
	if in == nil {
		return nil
	}
	return &biz.UserProfile{
		HeightCM:    in.GetHeightCm(),
		WeightKg:    in.GetWeightKg(),
		Goal:        in.GetGoal(),
		Equipment:   in.GetEquipment(),
		DaysPerWeek: int(in.GetDaysPerWeek()),
	}
}

func toTrainingPlanDTO(in *biz.TrainingPlan) *v1.TrainingPlan {
	if in == nil {
		return nil
	}
	return &v1.TrainingPlan{
		Id:        in.ID.String(),
		Name:      in.Name,
		Status:    in.Status,
		Summary:   in.Summary,
		Days:      lo.Map(in.Days, func(day biz.PlanDay, _ int) *v1.PlanDay { return toPlanDayDTO(day) }),
		CreatedAt: timestamppb.New(in.CreatedAt),
	}
}

func toPlanDayDTO(in biz.PlanDay) *v1.PlanDay {
	return &v1.PlanDay{
		Day:   in.Day,
		Focus: in.Focus,
		Exercises: lo.Map(in.Exercises, func(exercise biz.PlanExercise, _ int) *v1.PlanExercise {
			return toPlanExerciseDTO(exercise)
		}),
	}
}

func toPlanExerciseDTO(in biz.PlanExercise) *v1.PlanExercise {
	return &v1.PlanExercise{
		Name:     in.Name,
		Sets:     int32(in.Sets),
		Reps:     int32(in.Reps),
		WeightKg: in.WeightKg,
		Notes:    in.Notes,
	}
}

func toWorkoutLogDTO(in *biz.WorkoutLog) *v1.WorkoutLog {
	if in == nil {
		return nil
	}
	return &v1.WorkoutLog{
		Id:       in.ID.String(),
		PlanId:   in.PlanID.String(),
		Exercise: in.Exercise,
		WeightKg: in.WeightKg,
		Reps:     int32(in.Reps),
		Rpe:      in.RPE,
		LoggedAt: timestamppb.New(in.LoggedAt),
	}
}

// toWorkoutLogDO 转换训练记录；plan_id 留空表示挂到当前生效计划，非空则必须是合法 UUID。
func toWorkoutLogDO(in *v1.WorkoutLog) (*biz.WorkoutLog, error) {
	if in == nil {
		return nil, nil
	}
	var planID uuid.UUID
	if raw := in.GetPlanId(); raw != "" {
		parsed, err := uuid.Parse(raw)
		if err != nil {
			return nil, biz.ErrPlanInvalid
		}
		planID = parsed
	}
	return &biz.WorkoutLog{
		PlanID:   planID,
		Exercise: in.GetExercise(),
		WeightKg: in.GetWeightKg(),
		Reps:     int(in.GetReps()),
		RPE:      in.GetRpe(),
	}, nil
}
