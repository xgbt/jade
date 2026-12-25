package service

import (
	"context"
	"errors"
	"testing"
	"time"

	v1 "github.com/xgbt/jade/api/fitness/v1"
	"github.com/xgbt/jade/internal/biz"

	"github.com/google/uuid"
	"google.golang.org/grpc"
	"google.golang.org/protobuf/types/known/timestamppb"
)

// --- fakes for the biz repo interfaces and Agent ---
//
// FitnessService takes a concrete *biz.FitnessUsecase, so service tests build
// the real usecase on top of fake repos and a fake Agent. biz tests cover the
// usecase rules themselves; these tests cover DTO conversion, input validation
// and SSE framing at the transport boundary.

type stubProfileRepo struct {
	find func(context.Context) (*biz.UserProfile, error)
	save func(context.Context, *biz.UserProfile) (*biz.UserProfile, error)
}

func (r *stubProfileRepo) FindProfile(ctx context.Context) (*biz.UserProfile, error) {
	if r.find == nil {
		return nil, biz.ErrProfileNotFound
	}
	return r.find(ctx)
}

func (r *stubProfileRepo) SaveProfile(ctx context.Context, profile *biz.UserProfile) (*biz.UserProfile, error) {
	if r.save == nil {
		copy := *profile
		if copy.ID == uuid.Nil {
			copy.ID = uuid.New()
		}
		return &copy, nil
	}
	return r.save(ctx, profile)
}

type stubPlanRepo struct {
	createActive func(context.Context, *biz.TrainingPlan) (*biz.TrainingPlan, error)
	findByID     func(context.Context, uuid.UUID) (*biz.TrainingPlan, error)
	findActive   func(context.Context) (*biz.TrainingPlan, error)
	list         func(context.Context, int) ([]*biz.TrainingPlan, error)
}

func (r *stubPlanRepo) CreateActivePlan(ctx context.Context, plan *biz.TrainingPlan) (*biz.TrainingPlan, error) {
	if r.createActive == nil {
		return plan, nil
	}
	return r.createActive(ctx, plan)
}

func (r *stubPlanRepo) FindPlanByID(ctx context.Context, id uuid.UUID) (*biz.TrainingPlan, error) {
	if r.findByID == nil {
		return nil, biz.ErrPlanNotFound
	}
	return r.findByID(ctx, id)
}

func (r *stubPlanRepo) FindActivePlan(ctx context.Context) (*biz.TrainingPlan, error) {
	if r.findActive == nil {
		return nil, biz.ErrPlanNotFound
	}
	return r.findActive(ctx)
}

func (r *stubPlanRepo) ListPlans(ctx context.Context, limit int) ([]*biz.TrainingPlan, error) {
	if r.list == nil {
		return nil, nil
	}
	return r.list(ctx, limit)
}

type stubWorkoutRepo struct {
	create func(context.Context, *biz.WorkoutLog) (*biz.WorkoutLog, error)
	list   func(context.Context, *uuid.UUID, int) ([]*biz.WorkoutLog, error)
	delete func(context.Context, uuid.UUID) error
}

func (r *stubWorkoutRepo) CreateWorkoutLog(ctx context.Context, log *biz.WorkoutLog) (*biz.WorkoutLog, error) {
	if r.create == nil {
		copy := *log
		if copy.ID == uuid.Nil {
			copy.ID = uuid.New()
		}
		return &copy, nil
	}
	return r.create(ctx, log)
}

func (r *stubWorkoutRepo) ListWorkoutLogs(ctx context.Context, planID *uuid.UUID, limit int) ([]*biz.WorkoutLog, error) {
	if r.list == nil {
		return nil, nil
	}
	return r.list(ctx, planID, limit)
}

func (r *stubWorkoutRepo) DeleteWorkoutLog(ctx context.Context, id uuid.UUID) error {
	if r.delete == nil {
		return nil
	}
	return r.delete(ctx, id)
}

type stubChatRepo struct {
	messages []*biz.ChatMessage
	appendFn func(context.Context, *biz.ChatMessage) (*biz.ChatMessage, error)
	listFn   func(context.Context, string, int) ([]*biz.ChatMessage, error)
}

func (r *stubChatRepo) AppendChatMessage(ctx context.Context, message *biz.ChatMessage) (*biz.ChatMessage, error) {
	if r.appendFn != nil {
		return r.appendFn(ctx, message)
	}
	copy := *message
	if copy.ID == uuid.Nil {
		copy.ID = uuid.New()
	}
	if copy.CreatedAt.IsZero() {
		copy.CreatedAt = time.Now()
	}
	r.messages = append(r.messages, &copy)
	return &copy, nil
}

func (r *stubChatRepo) ListChatMessages(ctx context.Context, sessionID string, limit int) ([]*biz.ChatMessage, error) {
	if r.listFn != nil {
		return r.listFn(ctx, sessionID, limit)
	}
	return r.messages, nil
}

type stubAgent struct {
	chat func(context.Context, biz.AgentChatInput, func(string) error) (string, error)
}

func (a *stubAgent) GeneratePlan(context.Context, biz.AgentContext) (*biz.GeneratedPlan, error) {
	return nil, errors.New("GeneratePlan not configured in service test")
}

func (a *stubAgent) Chat(ctx context.Context, input biz.AgentChatInput, emit func(string) error) (string, error) {
	if a.chat == nil {
		return "", errors.New("Chat not configured in service test")
	}
	return a.chat(ctx, input, emit)
}

type testDeps struct {
	profiles *stubProfileRepo
	plans    *stubPlanRepo
	workouts *stubWorkoutRepo
	chat     *stubChatRepo
	agent    *stubAgent
}

// newTestService builds a real biz.FitnessUsecase over fake repos/agent and
// wraps it in the transport adapter under test.
func newTestService(configure func(*testDeps)) *FitnessService {
	deps := &testDeps{
		profiles: &stubProfileRepo{},
		plans:    &stubPlanRepo{},
		workouts: &stubWorkoutRepo{},
		chat:     &stubChatRepo{},
		agent:    &stubAgent{},
	}
	if configure != nil {
		configure(deps)
	}
	uc := biz.NewFitnessUsecase(&biz.RepoOptions{
		UserProfileRepo:  deps.profiles,
		TrainingPlanRepo: deps.plans,
		WorkoutLogRepo:   deps.workouts,
		ChatMessageRepo:  deps.chat,
	}, deps.agent)
	return NewFitnessService(uc)
}

func validProfile(id uuid.UUID) *biz.UserProfile {
	return &biz.UserProfile{
		ID: id, HeightCM: 175, WeightKg: 70, Goal: "增肌", Equipment: "哑铃", DaysPerWeek: 3,
	}
}

// fakeChatStream captures the SSE frames the service emits.
type fakeChatStream struct {
	grpc.ServerStream
	ctx     context.Context
	events  []*v1.SendChatMessageResponse
	sendErr error
	failAt  int // fail Send once len(events) reaches this index; -1 disables
}

func newFakeChatStream() *fakeChatStream {
	return &fakeChatStream{ctx: context.Background(), failAt: -1}
}

func (s *fakeChatStream) Context() context.Context { return s.ctx }

func (s *fakeChatStream) Send(event *v1.SendChatMessageResponse) error {
	if s.sendErr != nil && s.failAt == len(s.events) {
		return s.sendErr
	}
	s.events = append(s.events, event)
	return nil
}

func TestConvertUserProfileRoundTrip(t *testing.T) {
	if convertUserProfile(nil) != nil || convertUserProfileDO(nil) != nil {
		t.Fatal("nil profiles must convert to nil")
	}

	id := uuid.New()
	do := &biz.UserProfile{
		ID:          id,
		HeightCM:    175,
		WeightKg:    70.5,
		Goal:        "增肌",
		Equipment:   "哑铃",
		DaysPerWeek: 4,
	}
	dto := convertUserProfile(do)
	if dto.GetId() != id.String() || dto.GetHeightCm() != 175 || dto.GetDaysPerWeek() != 4 {
		t.Fatalf("convertUserProfile() = %+v", dto)
	}
	back := convertUserProfileDO(dto)
	if back.HeightCM != 175 || back.WeightKg != 70.5 || back.Goal != "增肌" || back.Equipment != "哑铃" || back.DaysPerWeek != 4 {
		t.Fatalf("convertUserProfileDO() = %+v", back)
	}
	if back.ID != uuid.Nil {
		t.Fatalf("convertUserProfileDO() id = %v, want nil uuid (server assigned)", back.ID)
	}
}

func TestConvertTrainingPlan(t *testing.T) {
	if convertTrainingPlan(nil) != nil {
		t.Fatal("nil plan must convert to nil")
	}
	createdAt := time.Date(2026, 12, 25, 10, 0, 0, 0, time.UTC)
	id := uuid.New()
	do := &biz.TrainingPlan{
		ID:        id,
		Name:      "三练计划",
		Status:    biz.TrainingPlanStatusActive,
		CreatedAt: createdAt,
		Content: biz.TrainingPlanContent{
			Summary: "全身基础",
			Days: []biz.TrainingPlanDay{{
				Day:   "周一",
				Focus: "下肢",
				Exercises: []biz.TrainingPlanExercise{{
					Name: "深蹲", Sets: 4, Reps: 8, WeightKg: 60, Notes: "保持核心收紧",
				}},
			}},
		},
	}
	dto := convertTrainingPlan(do)
	if dto.GetId() != id.String() || dto.GetName() != "三练计划" || dto.GetStatus() != "active" {
		t.Fatalf("convertTrainingPlan() = %+v", dto)
	}
	if !dto.GetCreatedAt().AsTime().Equal(createdAt) {
		t.Fatalf("CreatedAt = %v, want %v", dto.GetCreatedAt().AsTime(), createdAt)
	}
	day := dto.GetContent().GetDays()[0]
	exercise := day.GetExercises()[0]
	if day.GetDay() != "周一" || day.GetFocus() != "下肢" || exercise.GetName() != "深蹲" ||
		exercise.GetSets() != 4 || exercise.GetReps() != 8 || exercise.GetWeightKg() != 60 || exercise.GetNotes() != "保持核心收紧" {
		t.Fatalf("convertTrainingPlan() content = %+v", dto.GetContent())
	}
}

func TestConvertWorkoutLog(t *testing.T) {
	if convertWorkoutLog(nil) != nil || convertWorkoutLogDO(nil) != nil {
		t.Fatal("nil workout logs must convert to nil")
	}
	id := uuid.New()
	planID := uuid.New()
	loggedAt := time.Date(2026, 12, 25, 11, 0, 0, 0, time.UTC)
	do := &biz.WorkoutLog{
		ID: id, PlanID: planID, Exercise: "卧推", WeightKg: 50, Reps: 10, RPE: 8.5, LoggedAt: loggedAt,
	}
	dto := convertWorkoutLog(do)
	if dto.GetId() != id.String() || dto.GetPlanId() != planID.String() || dto.GetExercise() != "卧推" ||
		dto.GetWeightKg() != 50 || dto.GetReps() != 10 || dto.GetRpe() != 8.5 || !dto.GetLoggedAt().AsTime().Equal(loggedAt) {
		t.Fatalf("convertWorkoutLog() = %+v", dto)
	}

	back := convertWorkoutLogDO(dto)
	if back.PlanID != planID || back.Exercise != "卧推" || back.WeightKg != 50 || back.Reps != 10 || back.RPE != 8.5 {
		t.Fatalf("convertWorkoutLogDO() = %+v", back)
	}
	if !back.LoggedAt.IsZero() {
		t.Fatalf("convertWorkoutLogDO() LoggedAt = %v, want zero so the usecase sets now()", back.LoggedAt)
	}

	invalid := convertWorkoutLogDO(&v1.WorkoutLog{PlanId: "not-a-uuid", Exercise: "深蹲", Reps: 5})
	if invalid.PlanID != uuid.Nil {
		t.Fatalf("convertWorkoutLogDO(invalid plan id) = %v, want nil uuid", invalid.PlanID)
	}
}

func TestConvertChatMessage(t *testing.T) {
	if convertChatMessage(nil) != nil {
		t.Fatal("nil message must convert to nil")
	}
	id := uuid.New()
	createdAt := time.Date(2026, 12, 25, 12, 0, 0, 0, time.UTC)
	dto := convertChatMessage(&biz.ChatMessage{
		ID: id, SessionID: "default", Role: biz.ChatRoleAssistant, Content: "你好", CreatedAt: createdAt,
	})
	if dto.GetId() != id.String() || dto.GetSessionId() != "default" || dto.GetRole() != biz.ChatRoleAssistant ||
		dto.GetContent() != "你好" || !dto.GetCreatedAt().AsTime().Equal(createdAt) {
		t.Fatalf("convertChatMessage() = %+v", dto)
	}
}

func TestConvertTrainingPlanTimestamp(t *testing.T) {
	createdAt := time.Date(2026, 12, 25, 8, 30, 0, 0, time.UTC)
	dto := convertTrainingPlan(&biz.TrainingPlan{CreatedAt: createdAt})
	if dto.GetCreatedAt() == nil || !dto.GetCreatedAt().AsTime().Equal(createdAt) {
		t.Fatalf("CreatedAt = %v, want %v", dto.GetCreatedAt(), timestamppb.New(createdAt))
	}
}

func TestGetProfile(t *testing.T) {
	svc := newTestService(func(d *testDeps) {
		d.profiles.find = func(context.Context) (*biz.UserProfile, error) {
			return nil, biz.ErrProfileNotFound
		}
	})
	if _, err := svc.GetProfile(context.Background(), &v1.GetProfileRequest{}); !errors.Is(err, biz.ErrProfileNotFound) {
		t.Fatalf("GetProfile() error = %v, want ErrProfileNotFound", err)
	}

	id := uuid.New()
	svc = newTestService(func(d *testDeps) {
		d.profiles.find = func(context.Context) (*biz.UserProfile, error) {
			return &biz.UserProfile{ID: id, HeightCM: 170, WeightKg: 60, Goal: "减脂", Equipment: "自重", DaysPerWeek: 3}, nil
		}
	})
	got, err := svc.GetProfile(context.Background(), &v1.GetProfileRequest{})
	profile := got.GetProfile()
	if err != nil || profile.GetId() != id.String() || profile.GetGoal() != "减脂" {
		t.Fatalf("GetProfile() = %+v, %v", got, err)
	}
}

func TestSaveProfilePassesDomainObject(t *testing.T) {
	var captured *biz.UserProfile
	svc := newTestService(func(d *testDeps) {
		d.profiles.save = func(_ context.Context, profile *biz.UserProfile) (*biz.UserProfile, error) {
			captured = profile
			copy := *profile
			copy.ID = uuid.New()
			return &copy, nil
		}
	})
	got, err := svc.SaveProfile(context.Background(), &v1.SaveProfileRequest{
		Profile: &v1.UserProfile{
			HeightCm: 178, WeightKg: 80, Goal: "力量", Equipment: "杠铃", DaysPerWeek: 5,
		},
	})
	if err != nil {
		t.Fatalf("SaveProfile() error = %v", err)
	}
	if captured == nil || captured.HeightCM != 178 || captured.WeightKg != 80 || captured.Goal != "力量" ||
		captured.Equipment != "杠铃" || captured.DaysPerWeek != 5 {
		t.Fatalf("SaveProfile() captured = %+v", captured)
	}
	if got.GetProfile().GetId() == "" || got.GetProfile().GetWeightKg() != 80 {
		t.Fatalf("SaveProfile() = %+v", got)
	}
}

func TestGetTrainingPlanValidatesID(t *testing.T) {
	called := false
	svc := newTestService(func(d *testDeps) {
		d.plans.findByID = func(context.Context, uuid.UUID) (*biz.TrainingPlan, error) {
			called = true
			return &biz.TrainingPlan{Name: "计划"}, nil
		}
	})
	for _, raw := range []string{"", "not-a-uuid"} {
		if _, err := svc.GetTrainingPlan(context.Background(), &v1.GetTrainingPlanRequest{Id: raw}); !errors.Is(err, biz.ErrPlanInvalid) {
			t.Fatalf("GetTrainingPlan(%q) error = %v, want ErrPlanInvalid", raw, err)
		}
	}
	if called {
		t.Fatal("GetTrainingPlan() must not reach the repo with an invalid id")
	}

	id := uuid.New()
	got, err := svc.GetTrainingPlan(context.Background(), &v1.GetTrainingPlanRequest{Id: id.String()})
	if err != nil || got.GetPlan().GetName() != "计划" {
		t.Fatalf("GetTrainingPlan(valid) = %+v, %v", got, err)
	}
}

func TestListWorkoutLogsValidatesPlanID(t *testing.T) {
	called := false
	svc := newTestService(func(d *testDeps) {
		d.workouts.list = func(context.Context, *uuid.UUID, int) ([]*biz.WorkoutLog, error) {
			called = true
			return nil, nil
		}
	})
	if _, err := svc.ListWorkoutLogs(context.Background(), &v1.ListWorkoutLogsRequest{PlanId: "bad"}); !errors.Is(err, biz.ErrPlanInvalid) {
		t.Fatalf("ListWorkoutLogs(bad plan id) error = %v, want ErrPlanInvalid", err)
	}
	if called {
		t.Fatal("ListWorkoutLogs() must not reach the repo with an invalid plan id")
	}

	var gotPlan *uuid.UUID
	var gotLimit int
	planID := uuid.New()
	svc = newTestService(func(d *testDeps) {
		d.workouts.list = func(_ context.Context, planID *uuid.UUID, limit int) ([]*biz.WorkoutLog, error) {
			gotPlan, gotLimit = planID, limit
			return []*biz.WorkoutLog{{Exercise: "硬拉", Reps: 5, WeightKg: 100}}, nil
		}
	})
	got, err := svc.ListWorkoutLogs(context.Background(), &v1.ListWorkoutLogsRequest{PlanId: planID.String(), PageSize: 20})
	if err != nil {
		t.Fatalf("ListWorkoutLogs() error = %v", err)
	}
	if gotPlan == nil || *gotPlan != planID || gotLimit != 20 {
		t.Fatalf("ListWorkoutLogs() passed plan=%v limit=%d", gotPlan, gotLimit)
	}
	if len(got.GetLogs()) != 1 || got.GetLogs()[0].GetExercise() != "硬拉" {
		t.Fatalf("ListWorkoutLogs() = %+v", got)
	}

	svc = newTestService(func(d *testDeps) {
		d.workouts.list = func(_ context.Context, planID *uuid.UUID, _ int) ([]*biz.WorkoutLog, error) {
			gotPlan = planID
			return nil, nil
		}
	})
	if _, err := svc.ListWorkoutLogs(context.Background(), &v1.ListWorkoutLogsRequest{}); err != nil {
		t.Fatalf("ListWorkoutLogs(empty plan id) error = %v", err)
	}
	if gotPlan != nil {
		t.Fatalf("ListWorkoutLogs(empty plan id) plan = %v, want nil", gotPlan)
	}
}

func TestDeleteWorkoutLogValidatesID(t *testing.T) {
	called := false
	svc := newTestService(func(d *testDeps) {
		d.workouts.delete = func(context.Context, uuid.UUID) error {
			called = true
			return nil
		}
	})
	if _, err := svc.DeleteWorkoutLog(context.Background(), &v1.DeleteWorkoutLogRequest{Id: "bad"}); !errors.Is(err, biz.ErrWorkoutInvalid) {
		t.Fatalf("DeleteWorkoutLog(bad id) error = %v, want ErrWorkoutInvalid", err)
	}
	if called {
		t.Fatal("DeleteWorkoutLog() must not reach the repo with an invalid id")
	}

	id := uuid.New()
	var gotID uuid.UUID
	svc = newTestService(func(d *testDeps) {
		d.workouts.delete = func(_ context.Context, id uuid.UUID) error {
			gotID = id
			return nil
		}
	})
	if _, err := svc.DeleteWorkoutLog(context.Background(), &v1.DeleteWorkoutLogRequest{Id: id.String()}); err != nil {
		t.Fatalf("DeleteWorkoutLog() error = %v", err)
	}
	if gotID != id {
		t.Fatalf("DeleteWorkoutLog() id = %v, want %v", gotID, id)
	}
}

func TestCreateWorkoutLogPassthrough(t *testing.T) {
	planID := uuid.New()
	var captured *biz.WorkoutLog
	svc := newTestService(func(d *testDeps) {
		d.plans.findByID = func(_ context.Context, id uuid.UUID) (*biz.TrainingPlan, error) {
			if id != planID {
				t.Fatalf("FindPlanByID(%s), want %s", id, planID)
			}
			return &biz.TrainingPlan{ID: planID, Name: "计划"}, nil
		}
		d.workouts.create = func(_ context.Context, log *biz.WorkoutLog) (*biz.WorkoutLog, error) {
			captured = log
			copy := *log
			copy.ID = uuid.New()
			return &copy, nil
		}
	})
	got, err := svc.CreateWorkoutLog(context.Background(), &v1.CreateWorkoutLogRequest{
		Log: &v1.WorkoutLog{PlanId: planID.String(), Exercise: "卧推", WeightKg: 40, Reps: 12, Rpe: 7},
	})
	if err != nil {
		t.Fatalf("CreateWorkoutLog() error = %v", err)
	}
	if captured == nil || captured.PlanID != planID || captured.Exercise != "卧推" || captured.Reps != 12 || captured.RPE != 7 {
		t.Fatalf("CreateWorkoutLog() captured = %+v", captured)
	}
	if captured.LoggedAt.IsZero() {
		t.Fatal("CreateWorkoutLog() did not set LoggedAt for an omitted timestamp")
	}
	if got.GetLog().GetId() == "" || got.GetLog().GetPlanId() != planID.String() || got.GetLog().GetRpe() != 7 {
		t.Fatalf("CreateWorkoutLog() = %+v", got)
	}
}

func TestListTrainingPlansAndChatMessages(t *testing.T) {
	svc := newTestService(func(d *testDeps) {
		d.plans.list = func(_ context.Context, limit int) ([]*biz.TrainingPlan, error) {
			if limit != 5 {
				t.Fatalf("ListPlans() limit = %d, want 5", limit)
			}
			return []*biz.TrainingPlan{{Name: "计划A", Status: biz.TrainingPlanStatusActive}}, nil
		}
		d.chat.listFn = func(_ context.Context, sessionID string, limit int) ([]*biz.ChatMessage, error) {
			if sessionID != "abc" || limit != 30 {
				t.Fatalf("ListChatMessages() session=%q limit=%d", sessionID, limit)
			}
			return []*biz.ChatMessage{{Role: biz.ChatRoleUser, Content: "你好"}}, nil
		}
	})
	plans, err := svc.ListTrainingPlans(context.Background(), &v1.ListTrainingPlansRequest{PageSize: 5})
	if err != nil || len(plans.GetPlans()) != 1 || plans.GetPlans()[0].GetName() != "计划A" {
		t.Fatalf("ListTrainingPlans() = %+v, %v", plans, err)
	}
	messages, err := svc.ListChatMessages(context.Background(), &v1.ListChatMessagesRequest{SessionId: "abc", PageSize: 30})
	if err != nil || len(messages.GetMessages()) != 1 || messages.GetMessages()[0].GetContent() != "你好" {
		t.Fatalf("ListChatMessages() = %+v, %v", messages, err)
	}
}

func TestSendChatMessageStreamsDeltasThenFinal(t *testing.T) {
	createdAt := time.Date(2026, 12, 25, 12, 0, 0, 0, time.UTC)
	var appended []*biz.ChatMessage
	var gotInput biz.AgentChatInput

	svc := newTestService(func(d *testDeps) {
		d.profiles.find = func(context.Context) (*biz.UserProfile, error) {
			return validProfile(uuid.New()), nil
		}
		d.chat.appendFn = func(_ context.Context, message *biz.ChatMessage) (*biz.ChatMessage, error) {
			copy := *message
			copy.ID = uuid.New()
			copy.CreatedAt = createdAt
			appended = append(appended, &copy)
			return &copy, nil
		}
		d.chat.listFn = func(context.Context, string, int) ([]*biz.ChatMessage, error) {
			return appended, nil
		}
		d.agent.chat = func(_ context.Context, input biz.AgentChatInput, emit func(string) error) (string, error) {
			gotInput = input
			for _, delta := range []string{"好", "", "的"} {
				if err := emit(delta); err != nil {
					return "", err
				}
			}
			return "好的", nil
		}
	})
	stream := newFakeChatStream()
	err := svc.SendChatMessage(&v1.SendChatMessageRequest{SessionId: "s1", Content: "复盘我的训练"}, stream)
	if err != nil {
		t.Fatalf("SendChatMessage() error = %v", err)
	}

	// The user turn is persisted before the Agent runs; the assistant turn is
	// persisted after it replies.
	if len(appended) != 2 {
		t.Fatalf("AppendChatMessage() called %d times, want 2: %+v", len(appended), appended)
	}
	if appended[0].Role != biz.ChatRoleUser || appended[0].Content != "复盘我的训练" || appended[0].SessionID != "s1" {
		t.Fatalf("first appended message = %+v", appended[0])
	}
	if appended[1].Role != biz.ChatRoleAssistant || appended[1].Content != "好的" || appended[1].SessionID != "s1" {
		t.Fatalf("second appended message = %+v", appended[1])
	}
	if gotInput.UserContent != "复盘我的训练" || gotInput.Profile == nil || len(gotInput.History) != 1 {
		t.Fatalf("agent input = %+v, want content/profile/one history message", gotInput)
	}

	if len(stream.events) != 3 {
		t.Fatalf("SendChatMessage() emitted %d events, want 3 (2 deltas + final): %+v", len(stream.events), stream.events)
	}
	if stream.events[0].GetDelta() != "好" || stream.events[1].GetDelta() != "的" {
		t.Fatalf("delta events = %+v", stream.events[:2])
	}
	for i, event := range stream.events[:2] {
		if event.GetMessage() != nil || event.GetDone() {
			t.Fatalf("delta event %d = %+v, want only delta", i, event)
		}
	}

	final := stream.events[2]
	if !final.GetDone() || final.GetDelta() != "" || final.GetMessage() == nil {
		t.Fatalf("final event = %+v", final)
	}
	if final.GetMessage().GetId() != appended[1].ID.String() || final.GetMessage().GetRole() != biz.ChatRoleAssistant ||
		final.GetMessage().GetContent() != "好的" || !final.GetMessage().GetCreatedAt().AsTime().Equal(createdAt) {
		t.Fatalf("final message = %+v", final.GetMessage())
	}
}

func TestSendChatMessageReturnsUsecaseError(t *testing.T) {
	// Missing profile fails before the Agent runs and before any frame is sent.
	svc := newTestService(nil)
	stream := newFakeChatStream()
	err := svc.SendChatMessage(&v1.SendChatMessageRequest{Content: "你好"}, stream)
	if !errors.Is(err, biz.ErrProfileNotFound) {
		t.Fatalf("SendChatMessage(no profile) error = %v, want ErrProfileNotFound", err)
	}
	if len(stream.events) != 0 {
		t.Fatalf("SendChatMessage() emitted %+v, want no events on failure", stream.events)
	}

	// Agent failure is wrapped as ErrChatFailed and also emits no frames.
	svc = newTestService(func(d *testDeps) {
		d.profiles.find = func(context.Context) (*biz.UserProfile, error) {
			return validProfile(uuid.New()), nil
		}
		d.agent.chat = func(context.Context, biz.AgentChatInput, func(string) error) (string, error) {
			return "", errors.New("provider down")
		}
	})
	stream = newFakeChatStream()
	err = svc.SendChatMessage(&v1.SendChatMessageRequest{Content: "你好"}, stream)
	if !errors.Is(err, biz.ErrChatFailed) {
		t.Fatalf("SendChatMessage(agent error) error = %v, want ErrChatFailed", err)
	}
	if len(stream.events) != 0 {
		t.Fatalf("SendChatMessage() emitted %+v, want no events on failure", stream.events)
	}
}

func TestSendChatMessageStopsWhenStreamSendFails(t *testing.T) {
	sendErr := errors.New("client disconnected")
	var appended []*biz.ChatMessage
	svc := newTestService(func(d *testDeps) {
		d.profiles.find = func(context.Context) (*biz.UserProfile, error) {
			return validProfile(uuid.New()), nil
		}
		d.chat.appendFn = func(_ context.Context, message *biz.ChatMessage) (*biz.ChatMessage, error) {
			copy := *message
			copy.ID = uuid.New()
			appended = append(appended, &copy)
			return &copy, nil
		}
		d.agent.chat = func(_ context.Context, _ biz.AgentChatInput, emit func(string) error) (string, error) {
			if err := emit("第一段"); err != nil {
				return "", err
			}
			if err := emit("第二段"); err != nil {
				return "", err
			}
			return "第一段第二段", nil
		}
	})
	stream := newFakeChatStream()
	stream.sendErr = sendErr
	stream.failAt = 1
	err := svc.SendChatMessage(&v1.SendChatMessageRequest{Content: "你好"}, stream)
	if !errors.Is(err, biz.ErrChatFailed) {
		t.Fatalf("SendChatMessage() error = %v, want ErrChatFailed", err)
	}
	if len(stream.events) != 1 {
		t.Fatalf("SendChatMessage() emitted %d events, want 1 before failure", len(stream.events))
	}
	if len(appended) != 1 || appended[0].Role != biz.ChatRoleUser {
		t.Fatalf("aborted stream persisted %+v, want only the user turn", appended)
	}
}
