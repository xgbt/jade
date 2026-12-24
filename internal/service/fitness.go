package service

import (
	"context"

	v1 "github.com/xgbt/jade/api/fitness/v1"
	"github.com/xgbt/jade/internal/biz"

	"github.com/google/uuid"
	"google.golang.org/protobuf/types/known/emptypb"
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
func (s *FitnessService) GetProfile(ctx context.Context, _ *v1.GetProfileRequest) (*v1.UserProfile, error) {
	profile, err := s.uc.GetProfile(ctx)
	if err != nil {
		return nil, err
	}
	return convertUserProfile(profile), nil
}

// SaveProfile creates or updates the current profile.
func (s *FitnessService) SaveProfile(ctx context.Context, req *v1.SaveProfileRequest) (*v1.UserProfile, error) {
	profile, err := s.uc.SaveProfile(ctx, convertUserProfileDO(req.GetProfile()))
	if err != nil {
		return nil, err
	}
	return convertUserProfile(profile), nil
}

// GenerateTrainingPlan generates and activates a plan.
func (s *FitnessService) GenerateTrainingPlan(ctx context.Context, _ *v1.GenerateTrainingPlanRequest) (*v1.TrainingPlan, error) {
	plan, err := s.uc.GeneratePlan(ctx)
	if err != nil {
		return nil, err
	}
	return convertTrainingPlan(plan), nil
}

// ListTrainingPlans returns plans newest first.
func (s *FitnessService) ListTrainingPlans(ctx context.Context, req *v1.ListTrainingPlansRequest) (*v1.TrainingPlanSet, error) {
	plans, err := s.uc.ListPlans(ctx, int(req.GetPageSize()))
	if err != nil {
		return nil, err
	}
	set := &v1.TrainingPlanSet{Plans: make([]*v1.TrainingPlan, 0, len(plans))}
	for _, plan := range plans {
		set.Plans = append(set.Plans, convertTrainingPlan(plan))
	}
	return set, nil
}

// GetTrainingPlan returns one plan by id.
func (s *FitnessService) GetTrainingPlan(ctx context.Context, req *v1.GetTrainingPlanRequest) (*v1.TrainingPlan, error) {
	id, err := parseUUID(req.GetId())
	if err != nil {
		return nil, biz.ErrPlanInvalid
	}
	plan, err := s.uc.GetPlan(ctx, id)
	if err != nil {
		return nil, err
	}
	return convertTrainingPlan(plan), nil
}

// CreateWorkoutLog persists one workout entry.
func (s *FitnessService) CreateWorkoutLog(ctx context.Context, req *v1.CreateWorkoutLogRequest) (*v1.WorkoutLog, error) {
	log, err := s.uc.CreateWorkoutLog(ctx, convertWorkoutLogDO(req.GetLog()))
	if err != nil {
		return nil, err
	}
	return convertWorkoutLog(log), nil
}

// ListWorkoutLogs returns recent workout entries.
func (s *FitnessService) ListWorkoutLogs(ctx context.Context, req *v1.ListWorkoutLogsRequest) (*v1.WorkoutLogSet, error) {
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
	set := &v1.WorkoutLogSet{Logs: make([]*v1.WorkoutLog, 0, len(logs))}
	for _, log := range logs {
		set.Logs = append(set.Logs, convertWorkoutLog(log))
	}
	return set, nil
}

// DeleteWorkoutLog removes a workout entry.
func (s *FitnessService) DeleteWorkoutLog(ctx context.Context, req *v1.DeleteWorkoutLogRequest) (*emptypb.Empty, error) {
	id, err := parseUUID(req.GetId())
	if err != nil {
		return nil, biz.ErrWorkoutInvalid
	}
	if err := s.uc.DeleteWorkoutLog(ctx, id); err != nil {
		return nil, err
	}
	return &emptypb.Empty{}, nil
}

// ListChatMessages returns chronological chat history.
func (s *FitnessService) ListChatMessages(ctx context.Context, req *v1.ListChatMessagesRequest) (*v1.ChatMessageSet, error) {
	messages, err := s.uc.ListChatMessages(ctx, req.GetSessionId(), int(req.GetPageSize()))
	if err != nil {
		return nil, err
	}
	set := &v1.ChatMessageSet{Messages: make([]*v1.ChatMessage, 0, len(messages))}
	for _, message := range messages {
		set.Messages = append(set.Messages, convertChatMessage(message))
	}
	return set, nil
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
			return stream.Send(&v1.ChatEvent{Delta: delta})
		},
	)
	if err != nil {
		return err
	}
	return stream.Send(&v1.ChatEvent{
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
	out := &v1.TrainingPlanContent{
		Summary: in.Summary,
		Days:    make([]*v1.TrainingPlanDay, 0, len(in.Days)),
	}
	for _, day := range in.Days {
		convertedDay := &v1.TrainingPlanDay{
			Day:       day.Day,
			Focus:     day.Focus,
			Exercises: make([]*v1.TrainingPlanExercise, 0, len(day.Exercises)),
		}
		for _, exercise := range day.Exercises {
			convertedDay.Exercises = append(convertedDay.Exercises, &v1.TrainingPlanExercise{
				Name:     exercise.Name,
				Sets:     int32(exercise.Sets),
				Reps:     int32(exercise.Reps),
				WeightKg: exercise.WeightKg,
				Notes:    exercise.Notes,
			})
		}
		out.Days = append(out.Days, convertedDay)
	}
	return out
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
