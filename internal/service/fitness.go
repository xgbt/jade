package service

import (
	"context"

	v1 "github.com/xgbt/jade/api/fitness/v1"
	"github.com/xgbt/jade/internal/biz"

	"github.com/google/uuid"
	"github.com/samber/lo"
	"google.golang.org/protobuf/types/known/timestamppb"
)

// FitnessService adapts fitness DTOs to the domain usecase.
type FitnessService struct {
	v1.UnimplementedFitnessServiceServer

	uc *biz.FitnessUsecase
}

// NewFitnessService creates the fitness transport adapter.
func NewFitnessService(uc *biz.FitnessUsecase) *FitnessService {
	return &FitnessService{uc: uc}
}

// GetProfile returns the current profile.
func (s *FitnessService) GetProfile(ctx context.Context, _ *v1.GetProfileRequest) (*v1.GetProfileResponse, error) {
	profile, err := s.uc.GetProfile(ctx)
	if err != nil {
		return nil, err
	}
	return &v1.GetProfileResponse{Profile: convertUserProfile(profile)}, nil
}

// SaveProfile creates or updates the current profile.
func (s *FitnessService) SaveProfile(ctx context.Context, req *v1.SaveProfileRequest) (*v1.SaveProfileResponse, error) {
	profile, err := s.uc.SaveProfile(ctx, convertUserProfileDO(req.GetProfile()))
	if err != nil {
		return nil, err
	}
	return &v1.SaveProfileResponse{Profile: convertUserProfile(profile)}, nil
}

// GenerateTrainingPlan generates and activates a plan.
func (s *FitnessService) GenerateTrainingPlan(ctx context.Context, _ *v1.GenerateTrainingPlanRequest) (*v1.GenerateTrainingPlanResponse, error) {
	plan, err := s.uc.GeneratePlan(ctx)
	if err != nil {
		return nil, err
	}
	return &v1.GenerateTrainingPlanResponse{Plan: convertTrainingPlan(plan)}, nil
}

// ListTrainingPlans returns plans newest first.
func (s *FitnessService) ListTrainingPlans(ctx context.Context, req *v1.ListTrainingPlansRequest) (*v1.ListTrainingPlansResponse, error) {
	plans, err := s.uc.ListPlans(ctx, int(req.GetPageSize()))
	if err != nil {
		return nil, err
	}
	return &v1.ListTrainingPlansResponse{
		Plans: lo.Map(plans, func(plan *biz.TrainingPlan, _ int) *v1.TrainingPlan {
			return convertTrainingPlan(plan)
		}),
	}, nil
}

// GetTrainingPlan returns one plan by id.
func (s *FitnessService) GetTrainingPlan(ctx context.Context, req *v1.GetTrainingPlanRequest) (*v1.GetTrainingPlanResponse, error) {
	id, err := parseUUID(req.GetId())
	if err != nil {
		return nil, biz.ErrPlanInvalid
	}
	plan, err := s.uc.GetPlan(ctx, id)
	if err != nil {
		return nil, err
	}
	return &v1.GetTrainingPlanResponse{Plan: convertTrainingPlan(plan)}, nil
}

// CreateWorkoutLog persists one workout entry.
func (s *FitnessService) CreateWorkoutLog(ctx context.Context, req *v1.CreateWorkoutLogRequest) (*v1.CreateWorkoutLogResponse, error) {
	log, err := s.uc.CreateWorkoutLog(ctx, convertWorkoutLogDO(req.GetLog()))
	if err != nil {
		return nil, err
	}
	return &v1.CreateWorkoutLogResponse{Log: convertWorkoutLog(log)}, nil
}

// ListWorkoutLogs returns recent workout entries.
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
			return convertWorkoutLog(log)
		}),
	}, nil
}

// DeleteWorkoutLog removes a workout entry.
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

// ListChatMessages returns chronological chat history.
func (s *FitnessService) ListChatMessages(ctx context.Context, req *v1.ListChatMessagesRequest) (*v1.ListChatMessagesResponse, error) {
	messages, err := s.uc.ListChatMessages(ctx, req.GetSessionId(), int(req.GetPageSize()))
	if err != nil {
		return nil, err
	}
	return &v1.ListChatMessagesResponse{
		Messages: lo.Map(messages, func(message *biz.ChatMessage, _ int) *v1.ChatMessage {
			return convertChatMessage(message)
		}),
	}, nil
}

// SendChatMessage streams assistant deltas and a final persisted message.
func (s *FitnessService) SendChatMessage(
	req *v1.SendChatMessageRequest,
	stream v1.FitnessService_SendChatMessageServer,
) error {
	assistant, err := s.uc.Chat(
		stream.Context(),
		req.GetSessionId(),
		req.GetContent(),
		func(delta string) error {
			if delta == "" {
				return nil
			}
			return stream.Send(&v1.SendChatMessageResponse{Delta: delta})
		},
	)
	if err != nil {
		return err
	}
	return stream.Send(&v1.SendChatMessageResponse{
		Message: convertChatMessage(assistant),
		Done:    true,
	})
}

func parseUUID(raw string) (uuid.UUID, error) {
	if raw == "" {
		return uuid.Nil, biz.ErrPlanInvalid
	}
	return uuid.Parse(raw)
}

func convertUserProfile(in *biz.UserProfile) *v1.UserProfile {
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

func convertUserProfileDO(in *v1.UserProfile) *biz.UserProfile {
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

func convertTrainingPlan(in *biz.TrainingPlan) *v1.TrainingPlan {
	if in == nil {
		return nil
	}
	return &v1.TrainingPlan{
		Id:        in.ID.String(),
		Name:      in.Name,
		Status:    in.Status,
		Content:   convertTrainingPlanContent(in.Content),
		CreatedAt: timestamppb.New(in.CreatedAt),
	}
}

func convertTrainingPlanContent(in biz.TrainingPlanContent) *v1.TrainingPlanContent {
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

func convertWorkoutLog(in *biz.WorkoutLog) *v1.WorkoutLog {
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

func convertWorkoutLogDO(in *v1.WorkoutLog) *biz.WorkoutLog {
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

func convertChatMessage(in *biz.ChatMessage) *v1.ChatMessage {
	if in == nil {
		return nil
	}
	return &v1.ChatMessage{
		Id:        in.ID.String(),
		SessionId: in.SessionID,
		Role:      in.Role,
		Content:   in.Content,
		CreatedAt: timestamppb.New(in.CreatedAt),
	}
}
