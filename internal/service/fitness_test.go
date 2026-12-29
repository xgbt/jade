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

// --- biz 仓储接口与 Agent 的测试替身 ---
//
// FitnessService 依赖具体的 *biz.*Usecase，因此 service 测试在 fake 仓储与
// fake Agent 之上构建真实用例。biz 层测试覆盖用例规则本身；这里覆盖传输层边界的
// DTO 转换与输入校验。对话相关测试见 ai_test.go。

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
	plan func(context.Context, biz.AgentContext) (*biz.PlanSpec, error)
	chat func(context.Context, biz.AgentChatInput, func(string) error) (string, error)
}

func (a *stubAgent) GeneratePlan(ctx context.Context, input biz.AgentContext) (*biz.PlanSpec, error) {
	if a.plan == nil {
		return nil, errors.New("GeneratePlan not configured in service test")
	}
	return a.plan(ctx, input)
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

// newTestService 在 fake 仓储 / Agent 之上构建真实的域用例，
// 并包装成被测的传输层适配器。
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
	loader := biz.NewContextLoader(deps.profiles, deps.plans, deps.workouts)
	return NewFitnessService(
		biz.NewUserProfileUsecase(deps.profiles),
		biz.NewTrainingPlanUsecase(deps.plans, loader, deps.agent),
		biz.NewWorkoutLogUsecase(deps.workouts, deps.plans),
	)
}

func validProfile(id uuid.UUID) *biz.UserProfile {
	return &biz.UserProfile{
		ID: id, HeightCM: 175, WeightKg: 70, Goal: "增肌", Equipment: "哑铃", DaysPerWeek: 3,
	}
}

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
	if toUserProfileDTO(nil) != nil || toUserProfileDO(nil) != nil {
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
	dto := toUserProfileDTO(do)
	if dto.GetId() != id.String() || dto.GetHeightCm() != 175 || dto.GetDaysPerWeek() != 4 {
		t.Fatalf("toUserProfileDTO() = %+v", dto)
	}
	back := toUserProfileDO(dto)
	if back.HeightCM != 175 || back.WeightKg != 70.5 || back.Goal != "增肌" || back.Equipment != "哑铃" || back.DaysPerWeek != 4 {
		t.Fatalf("toUserProfileDO() = %+v", back)
	}
	if back.ID != uuid.Nil {
		t.Fatalf("toUserProfileDO() id = %v, want nil uuid (server assigned)", back.ID)
	}
}

func TestConvertTrainingPlan(t *testing.T) {
	if toTrainingPlanDTO(nil) != nil {
		t.Fatal("nil plan must convert to nil")
	}
	createdAt := time.Date(2026, 12, 25, 10, 0, 0, 0, time.UTC)
	id := uuid.New()
	do := &biz.TrainingPlan{
		PlanSpec: biz.PlanSpec{
			Name:    "三练计划",
			Summary: "全身基础",
			Days: []biz.PlanDay{{
				Day:   "周一",
				Focus: "下肢",
				Exercises: []biz.PlanExercise{{
					Name: "深蹲", Sets: 4, Reps: 8, WeightKg: 60, Notes: "保持核心收紧",
				}},
			}},
		},
		ID:        id,
		Status:    biz.TrainingPlanStatusActive,
		CreatedAt: createdAt,
	}
	dto := toTrainingPlanDTO(do)
	if dto.GetId() != id.String() || dto.GetName() != "三练计划" || dto.GetStatus() != "active" {
		t.Fatalf("toTrainingPlanDTO() = %+v", dto)
	}
	if !dto.GetCreatedAt().AsTime().Equal(createdAt) {
		t.Fatalf("CreatedAt = %v, want %v", dto.GetCreatedAt().AsTime(), createdAt)
	}
	day := dto.GetDays()[0]
	exercise := day.GetExercises()[0]
	if dto.GetSummary() != "全身基础" || day.GetDay() != "周一" || day.GetFocus() != "下肢" || exercise.GetName() != "深蹲" ||
		exercise.GetSets() != 4 || exercise.GetReps() != 8 || exercise.GetWeightKg() != 60 || exercise.GetNotes() != "保持核心收紧" {
		t.Fatalf("toTrainingPlanDTO() = %+v", dto)
	}
}

func TestConvertWorkoutLog(t *testing.T) {
	if toWorkoutLogDTO(nil) != nil {
		t.Fatal("nil workout logs must convert to nil")
	}
	if got, err := toWorkoutLogDO(nil); got != nil || err != nil {
		t.Fatalf("toWorkoutLogDO(nil) = %v, %v, want nil, nil", got, err)
	}
	id := uuid.New()
	planID := uuid.New()
	loggedAt := time.Date(2026, 12, 25, 11, 0, 0, 0, time.UTC)
	do := &biz.WorkoutLog{
		ID: id, PlanID: planID, Exercise: "卧推", WeightKg: 50, Reps: 10, RPE: 8.5, LoggedAt: loggedAt,
	}
	dto := toWorkoutLogDTO(do)
	if dto.GetId() != id.String() || dto.GetPlanId() != planID.String() || dto.GetExercise() != "卧推" ||
		dto.GetWeightKg() != 50 || dto.GetReps() != 10 || dto.GetRpe() != 8.5 || !dto.GetLoggedAt().AsTime().Equal(loggedAt) {
		t.Fatalf("toWorkoutLogDTO() = %+v", dto)
	}

	back, err := toWorkoutLogDO(dto)
	if err != nil {
		t.Fatalf("toWorkoutLogDO() error = %v", err)
	}
	if back.PlanID != planID || back.Exercise != "卧推" || back.WeightKg != 50 || back.Reps != 10 || back.RPE != 8.5 {
		t.Fatalf("toWorkoutLogDO() = %+v", back)
	}
	if !back.LoggedAt.IsZero() {
		t.Fatalf("toWorkoutLogDO() LoggedAt = %v, want zero so the usecase sets now()", back.LoggedAt)
	}

	// plan_id 留空时由用例挂到当前生效计划；非空但非法必须被拒绝。
	withoutPlan, err := toWorkoutLogDO(&v1.WorkoutLog{Exercise: "深蹲", Reps: 5})
	if err != nil || withoutPlan.PlanID != uuid.Nil {
		t.Fatalf("toWorkoutLogDO(empty plan id) = %+v, %v, want nil uuid and no error", withoutPlan, err)
	}
	if got, err := toWorkoutLogDO(&v1.WorkoutLog{PlanId: "not-a-uuid", Exercise: "深蹲", Reps: 5}); !errors.Is(err, biz.ErrPlanInvalid) || got != nil {
		t.Fatalf("toWorkoutLogDO(invalid plan id) = %+v, %v, want ErrPlanInvalid", got, err)
	}
}

func TestConvertTrainingPlanTimestamp(t *testing.T) {
	createdAt := time.Date(2026, 12, 25, 8, 30, 0, 0, time.UTC)
	dto := toTrainingPlanDTO(&biz.TrainingPlan{CreatedAt: createdAt})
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
			return &biz.TrainingPlan{PlanSpec: biz.PlanSpec{Name: "计划"}}, nil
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
			return &biz.TrainingPlan{ID: planID, PlanSpec: biz.PlanSpec{Name: "计划"}}, nil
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

func TestCreateWorkoutLogRejectsMalformedPlanID(t *testing.T) {
	svc := newTestService(func(d *testDeps) {
		d.workouts.create = func(context.Context, *biz.WorkoutLog) (*biz.WorkoutLog, error) {
			t.Fatal("CreateWorkoutLog() must not reach the repo with a malformed plan id")
			return nil, nil
		}
	})
	_, err := svc.CreateWorkoutLog(context.Background(), &v1.CreateWorkoutLogRequest{
		Log: &v1.WorkoutLog{PlanId: "bad", Exercise: "卧推", Reps: 8},
	})
	if !errors.Is(err, biz.ErrPlanInvalid) {
		t.Fatalf("CreateWorkoutLog(bad plan id) error = %v, want ErrPlanInvalid", err)
	}
}

func TestCreateWorkoutLogWithoutPlanIDUsesActivePlan(t *testing.T) {
	activeID := uuid.New()
	var captured *biz.WorkoutLog
	svc := newTestService(func(d *testDeps) {
		d.plans.findActive = func(context.Context) (*biz.TrainingPlan, error) {
			return &biz.TrainingPlan{ID: activeID, PlanSpec: biz.PlanSpec{Name: "当前计划"}}, nil
		}
		d.workouts.create = func(_ context.Context, log *biz.WorkoutLog) (*biz.WorkoutLog, error) {
			captured = log
			copy := *log
			copy.ID = uuid.New()
			return &copy, nil
		}
	})
	got, err := svc.CreateWorkoutLog(context.Background(), &v1.CreateWorkoutLogRequest{
		Log: &v1.WorkoutLog{Exercise: "深蹲", Reps: 10, Rpe: 7},
	})
	if err != nil {
		t.Fatalf("CreateWorkoutLog() error = %v", err)
	}
	if captured == nil || captured.PlanID != activeID {
		t.Fatalf("CreateWorkoutLog() plan = %v, want active plan %s", captured, activeID)
	}
	if got.GetLog().GetPlanId() != activeID.String() {
		t.Fatalf("CreateWorkoutLog() = %+v", got)
	}
}

func TestListTrainingPlans(t *testing.T) {
	svc := newTestService(func(d *testDeps) {
		d.plans.list = func(_ context.Context, limit int) ([]*biz.TrainingPlan, error) {
			if limit != 5 {
				t.Fatalf("ListPlans() limit = %d, want 5", limit)
			}
			return []*biz.TrainingPlan{{PlanSpec: biz.PlanSpec{Name: "计划A"}, Status: biz.TrainingPlanStatusActive}}, nil
		}
	})
	plans, err := svc.ListTrainingPlans(context.Background(), &v1.ListTrainingPlansRequest{PageSize: 5})
	if err != nil || len(plans.GetPlans()) != 1 || plans.GetPlans()[0].GetName() != "计划A" {
		t.Fatalf("ListTrainingPlans() = %+v, %v", plans, err)
	}
}
