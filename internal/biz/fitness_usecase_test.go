package biz

import (
	"context"
	"testing"

	"github.com/google/uuid"
)

type memProfileRepo struct{ profile *UserProfile }

func (r *memProfileRepo) FindProfile(context.Context) (*UserProfile, error) {
	if r.profile == nil {
		return nil, ErrProfileNotFound
	}
	copy := *r.profile
	return &copy, nil
}

func (r *memProfileRepo) SaveProfile(_ context.Context, profile *UserProfile) (*UserProfile, error) {
	copy := *profile
	if copy.ID == uuid.Nil {
		if r.profile != nil && r.profile.ID != uuid.Nil {
			copy.ID = r.profile.ID
		} else {
			copy.ID = uuid.New()
		}
	}
	r.profile = &copy
	return &copy, nil
}

type memPlanRepo struct{ plans []*TrainingPlan }

func (r *memPlanRepo) CreateActivePlan(_ context.Context, plan *TrainingPlan) (*TrainingPlan, error) {
	for _, existing := range r.plans {
		if existing.Status == TrainingPlanStatusActive {
			existing.Status = TrainingPlanStatusArchived
		}
	}
	copy := *plan
	copy.ID = uuid.New()
	for i := range r.plans {
		if r.plans[i].Status == TrainingPlanStatusActive {
			r.plans[i].Status = TrainingPlanStatusArchived
		}
	}
	r.plans = append([]*TrainingPlan{&copy}, r.plans...)
	return &copy, nil
}

func (r *memPlanRepo) FindPlanByID(_ context.Context, id uuid.UUID) (*TrainingPlan, error) {
	for _, plan := range r.plans {
		if plan.ID == id {
			return plan, nil
		}
	}
	return nil, ErrPlanNotFound
}

func (r *memPlanRepo) FindActivePlan(context.Context) (*TrainingPlan, error) {
	for _, plan := range r.plans {
		if plan.Status == TrainingPlanStatusActive {
			return plan, nil
		}
	}
	return nil, ErrPlanNotFound
}

func (r *memPlanRepo) ListPlans(_ context.Context, limit int) ([]*TrainingPlan, error) {
	if limit > len(r.plans) {
		limit = len(r.plans)
	}
	return r.plans[:limit], nil
}

type memWorkoutRepo struct{ logs []*WorkoutLog }

func (r *memWorkoutRepo) CreateWorkoutLog(_ context.Context, log *WorkoutLog) (*WorkoutLog, error) {
	copy := *log
	copy.ID = uuid.New()
	r.logs = append([]*WorkoutLog{&copy}, r.logs...)
	return &copy, nil
}

func (r *memWorkoutRepo) ListWorkoutLogs(_ context.Context, planID *uuid.UUID, limit int) ([]*WorkoutLog, error) {
	result := make([]*WorkoutLog, 0, len(r.logs))
	for _, log := range r.logs {
		if planID != nil && log.PlanID != *planID {
			continue
		}
		result = append(result, log)
		if len(result) >= limit {
			break
		}
	}
	return result, nil
}

func (r *memWorkoutRepo) DeleteWorkoutLog(_ context.Context, id uuid.UUID) error {
	for i, log := range r.logs {
		if log.ID == id {
			r.logs = append(r.logs[:i], r.logs[i+1:]...)
			return nil
		}
	}
	return ErrWorkoutNotFound
}

type memChatRepo struct{ messages []*ChatMessage }

func (r *memChatRepo) AppendChatMessage(_ context.Context, message *ChatMessage) (*ChatMessage, error) {
	copy := *message
	copy.ID = uuid.New()
	r.messages = append(r.messages, &copy)
	return &copy, nil
}

func (r *memChatRepo) ListChatMessages(_ context.Context, sessionID string, limit int) ([]*ChatMessage, error) {
	result := make([]*ChatMessage, 0)
	start := 0
	for i, message := range r.messages {
		if message.SessionID == sessionID {
			start = i
			break
		}
	}
	for _, message := range r.messages[start:] {
		if message.SessionID != sessionID {
			continue
		}
		result = append(result, message)
	}
	if len(result) > limit {
		result = result[len(result)-limit:]
	}
	return result, nil
}

type fakeFitnessAgent struct {
	nextPlan  *GeneratedPlan
	reply     string
	planCalls []AgentContext
	chatCalls []AgentChatInput
}

func (a *fakeFitnessAgent) GeneratePlan(_ context.Context, input AgentContext) (*GeneratedPlan, error) {
	a.planCalls = append(a.planCalls, input)
	return a.nextPlan, nil
}

func (a *fakeFitnessAgent) Chat(_ context.Context, input AgentChatInput, emit func(string) error) (string, error) {
	a.chatCalls = append(a.chatCalls, input)
	if err := emit("好的，"); err != nil {
		return "", err
	}
	if err := emit(a.reply); err != nil {
		return "", err
	}
	return "好的，" + a.reply, nil
}

func TestFitnessUsecaseCoreLoop(t *testing.T) {
	ctx := context.Background()
	profiles := &memProfileRepo{}
	plans := &memPlanRepo{}
	logs := &memWorkoutRepo{}
	chat := &memChatRepo{}
	agent := &fakeFitnessAgent{
		nextPlan: &GeneratedPlan{
			Name: "三练计划",
			Content: TrainingPlanContent{
				Summary: "全身基础",
				Days: []TrainingPlanDay{{
					Day: "周一", Focus: "全身",
					Exercises: []TrainingPlanExercise{{Name: "深蹲", Sets: 3, Reps: 10}},
				}},
			},
		},
		reply: "下周加 2.5kg",
	}
	uc := NewFitnessUsecase(&RepoOptions{
		UserProfileRepo:  profiles,
		TrainingPlanRepo: plans,
		WorkoutLogRepo:   logs,
		ChatMessageRepo:  chat,
	}, agent)

	profile, err := uc.SaveProfile(ctx, &UserProfile{
		HeightCM: 175, WeightKg: 70, Goal: "提升力量", Equipment: "杠铃", DaysPerWeek: 3,
	})
	if err != nil {
		t.Fatalf("SaveProfile() error = %v", err)
	}
	if profile.ID == uuid.Nil {
		t.Fatal("SaveProfile() did not assign an id")
	}

	firstPlan, err := uc.GeneratePlan(ctx)
	if err != nil {
		t.Fatalf("GeneratePlan(first) error = %v", err)
	}
	if len(agent.planCalls) != 1 || agent.planCalls[0].Profile == nil || len(agent.planCalls[0].RecentLogs) != 0 {
		t.Fatalf("first GeneratePlan agent context = %+v", agent.planCalls)
	}

	workout, err := uc.CreateWorkoutLog(ctx, &WorkoutLog{
		PlanID: firstPlan.ID, Exercise: "深蹲", WeightKg: 60, Reps: 8, RPE: 8,
	})
	if err != nil {
		t.Fatalf("CreateWorkoutLog() error = %v", err)
	}
	if workout.ID == uuid.Nil || workout.LoggedAt.IsZero() {
		t.Fatalf("CreateWorkoutLog() = %+v, want generated id and timestamp", workout)
	}

	secondPlan, err := uc.GeneratePlan(ctx)
	if err != nil {
		t.Fatalf("GeneratePlan(second) error = %v", err)
	}
	if len(agent.planCalls) != 2 || len(agent.planCalls[1].RecentLogs) != 1 {
		t.Fatalf("second GeneratePlan did not receive workout log: %+v", agent.planCalls)
	}
	if agent.planCalls[1].ActivePlan == nil || agent.planCalls[1].ActivePlan.ID != firstPlan.ID {
		t.Fatalf("second GeneratePlan active plan = %+v, want first plan", agent.planCalls[1].ActivePlan)
	}
	if secondPlan.Status != TrainingPlanStatusActive || plans.plans[1].Status != TrainingPlanStatusArchived {
		t.Fatalf("plans after regeneration = %+v, want new active and old archived", plans.plans)
	}

	var streamed string
	assistant, err := uc.Chat(ctx, "", "请复盘我的训练", func(delta string) error {
		streamed += delta
		return nil
	})
	if err != nil {
		t.Fatalf("Chat() error = %v", err)
	}
	if streamed == "" || assistant.Role != ChatRoleAssistant || assistant.Content != "好的，下周加 2.5kg" {
		t.Fatalf("Chat() streamed=%q assistant=%+v", streamed, assistant)
	}
	if len(agent.chatCalls) != 1 || len(agent.chatCalls[0].RecentLogs) != 1 || agent.chatCalls[0].ActivePlan == nil {
		t.Fatalf("Chat agent context = %+v, want profile/plan/logs", agent.chatCalls)
	}
	messages, err := uc.ListChatMessages(ctx, "", 10)
	if err != nil || len(messages) != 2 || messages[0].Role != ChatRoleUser || messages[1].Role != ChatRoleAssistant {
		t.Fatalf("ListChatMessages() = %+v, %v", messages, err)
	}
}
