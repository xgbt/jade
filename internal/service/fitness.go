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

	uc *biz.FitnessUsecase
}

func NewFitnessService(uc *biz.FitnessUsecase) *FitnessService {
	return &FitnessService{uc: uc}
}

func (s *FitnessService) GetProfile(ctx context.Context, _ *v1.GetProfileRequest) (*v1.GetProfileResponse, error) {
	profile, err := s.uc.GetProfile(ctx)
	if err != nil {
		return nil, err
	}
	return &v1.GetProfileResponse{Profile: toUserProfileDTO(profile)}, nil
}

func (s *FitnessService) SaveProfile(ctx context.Context, req *v1.SaveProfileRequest) (*v1.SaveProfileResponse, error) {
	profile, err := s.uc.SaveProfile(ctx, toUserProfileDO(req.GetProfile()))
	if err != nil {
		return nil, err
	}
	return &v1.SaveProfileResponse{Profile: toUserProfileDTO(profile)}, nil
}

func (s *FitnessService) ListTrainingPlans(ctx context.Context, req *v1.ListTrainingPlansRequest) (*v1.ListTrainingPlansResponse, error) {
	plans, err := s.uc.ListPlans(ctx, int(req.GetPageSize()))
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
	id, err := parseUUID(req.GetId())
	if err != nil {
		return nil, biz.ErrPlanInvalid
	}
	plan, err := s.uc.GetPlan(ctx, id)
	if err != nil {
		return nil, err
	}
	return &v1.GetTrainingPlanResponse{Plan: toTrainingPlanDTO(plan)}, nil
}

func (s *FitnessService) CreateWorkoutLog(ctx context.Context, req *v1.CreateWorkoutLogRequest) (*v1.CreateWorkoutLogResponse, error) {
	log, err := s.uc.CreateWorkoutLog(ctx, toWorkoutLogDO(req.GetLog()))
	if err != nil {
		return nil, err
	}
	return &v1.CreateWorkoutLogResponse{Log: toWorkoutLogDTO(log)}, nil
}

func (s *FitnessService) ListWorkoutLogs(ctx context.Context, req *v1.ListWorkoutLogsRequest) (*v1.ListWorkoutLogsResponse, error) {
	var planID *uuid.UUID
	if req.GetPlanId() != "" {
		parsed, err := parseUUID(req.GetPlanId())
		if err != nil {
			return nil, biz.ErrPlanInvalid
		}
		planID = &parsed
	}
	logs, err := s.uc.ListWorkoutLogs(ctx, planID, int(req.GetPageSize()))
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
	id, err := parseUUID(req.GetId())
	if err != nil {
		return nil, biz.ErrWorkoutInvalid
	}
	if err := s.uc.DeleteWorkoutLog(ctx, id); err != nil {
		return nil, err
	}
	return &v1.DeleteWorkoutLogResponse{}, nil
}

func parseUUID(raw string) (uuid.UUID, error) {
	if raw == "" {
		return uuid.Nil, biz.ErrPlanInvalid
	}
	return uuid.Parse(raw)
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
		Content:   toTrainingPlanContentDTO(in.Content),
		CreatedAt: timestamppb.New(in.CreatedAt),
	}
}

func toTrainingPlanContentDTO(in biz.TrainingPlanContent) *v1.TrainingPlanContent {
	return &v1.TrainingPlanContent{
		Summary: in.Summary,
		Days: lo.Map(in.Days, func(day biz.TrainingPlanDay, _ int) *v1.TrainingPlanDay {
			return &v1.TrainingPlanDay{
				Day:   day.Day,
				Focus: day.Focus,
				Exercises: lo.Map(day.Exercises, func(exercise biz.TrainingPlanExercise, _ int) *v1.TrainingPlanExercise {
					return &v1.TrainingPlanExercise{
						Name:     exercise.Name,
						Sets:     int32(exercise.Sets),
						Reps:     int32(exercise.Reps),
						WeightKg: exercise.WeightKg,
						Notes:    exercise.Notes,
					}
				}),
			}
		}),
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

func toWorkoutLogDO(in *v1.WorkoutLog) *biz.WorkoutLog {
	if in == nil {
		return nil
	}
	planID, _ := uuid.Parse(in.GetPlanId())
	return &biz.WorkoutLog{
		PlanID:   planID,
		Exercise: in.GetExercise(),
		WeightKg: in.GetWeightKg(),
		Reps:     int(in.GetReps()),
		RPE:      in.GetRpe(),
	}
}
