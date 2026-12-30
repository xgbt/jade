package biz

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"testing"
	"time"
	"unicode/utf8"

	"github.com/google/uuid"
)

// --- 内存仓储与 Agent 替身，供用例规则测试使用 ---

type fakeProfileRepo struct {
	profile *UserProfile
	findErr error
}

func (r *fakeProfileRepo) FindProfile(context.Context) (*UserProfile, error) {
	if r.findErr != nil {
		return nil, r.findErr
	}
	if r.profile == nil {
		return nil, ErrProfileNotFound
	}
	copy := *r.profile
	return &copy, nil
}

func (r *fakeProfileRepo) SaveProfile(_ context.Context, profile *UserProfile) (*UserProfile, error) {
	copy := *profile
	if r.profile != nil {
		copy.ID = r.profile.ID
	} else {
		copy.ID = uuid.New()
	}
	r.profile = &copy
	saved := copy
	return &saved, nil
}

type fakePlanRepo struct {
	plans        []*TrainingPlan
	findActiveN  int // FindActivePlan 调用次数
	lastListSize int
}

func (r *fakePlanRepo) CreateActivePlan(_ context.Context, plan *TrainingPlan) (*TrainingPlan, error) {
	for _, existing := range r.plans {
		if existing.Status == TrainingPlanStatusActive {
			existing.Status = TrainingPlanStatusArchived
		}
	}
	copy := *plan
	copy.ID = uuid.New()
	copy.Status = TrainingPlanStatusActive
	copy.CreatedAt = time.Now()
	r.plans = append(r.plans, &copy)
	saved := copy
	return &saved, nil
}

func (r *fakePlanRepo) FindPlanByID(_ context.Context, id uuid.UUID) (*TrainingPlan, error) {
	for _, plan := range r.plans {
		if plan.ID == id {
			copy := *plan
			return &copy, nil
		}
	}
	return nil, ErrPlanNotFound
}

func (r *fakePlanRepo) FindActivePlan(context.Context) (*TrainingPlan, error) {
	r.findActiveN++
	for i := len(r.plans) - 1; i >= 0; i-- {
		if r.plans[i].Status == TrainingPlanStatusActive {
			copy := *r.plans[i]
			return &copy, nil
		}
	}
	return nil, ErrPlanNotFound
}

func (r *fakePlanRepo) ListPlans(_ context.Context, limit int) ([]*TrainingPlan, error) {
	r.lastListSize = limit
	var out []*TrainingPlan
	for i := len(r.plans) - 1; i >= 0 && len(out) < limit; i-- {
		copy := *r.plans[i]
		out = append(out, &copy)
	}
	return out, nil
}

type fakeWorkoutRepo struct {
	logs           []*WorkoutLog
	lastListLimit  int
	lastListPlanID *uuid.UUID
}

func (r *fakeWorkoutRepo) CreateWorkoutLog(_ context.Context, log *WorkoutLog) (*WorkoutLog, error) {
	copy := *log
	copy.ID = uuid.New()
	r.logs = append(r.logs, &copy)
	saved := copy
	return &saved, nil
}

func (r *fakeWorkoutRepo) ListWorkoutLogs(_ context.Context, planID *uuid.UUID, limit int) ([]*WorkoutLog, error) {
	r.lastListLimit = limit
	r.lastListPlanID = planID
	var out []*WorkoutLog
	for i := len(r.logs) - 1; i >= 0 && len(out) < limit; i-- {
		if planID != nil && r.logs[i].PlanID != *planID {
			continue
		}
		copy := *r.logs[i]
		out = append(out, &copy)
	}
	return out, nil
}

func (r *fakeWorkoutRepo) DeleteWorkoutLog(_ context.Context, id uuid.UUID) error {
	for i, log := range r.logs {
		if log.ID == id {
			r.logs = append(r.logs[:i], r.logs[i+1:]...)
			return nil
		}
	}
	return ErrWorkoutNotFound
}

type fakeChatRepo struct {
	messages      []*ChatMessage
	appendErr     error
	lastListLimit int
}

func (r *fakeChatRepo) AppendChatMessage(_ context.Context, message *ChatMessage) (*ChatMessage, error) {
	if r.appendErr != nil {
		return nil, r.appendErr
	}
	copy := *message
	copy.ID = uuid.New()
	if copy.CreatedAt.IsZero() {
		copy.CreatedAt = time.Now()
	}
	r.messages = append(r.messages, &copy)
	saved := copy
	return &saved, nil
}

func (r *fakeChatRepo) ListChatMessages(_ context.Context, sessionID string, limit int) ([]*ChatMessage, error) {
	r.lastListLimit = limit
	var out []*ChatMessage
	for _, message := range r.messages {
		if message.SessionID == sessionID {
			copy := *message
			out = append(out, &copy)
		}
	}
	if len(out) > limit {
		out = out[len(out)-limit:]
	}
	return out, nil
}

type fakeAgent struct {
	planInputs []AgentContext
	chatInputs []AgentChatInput
	plan       func(AgentContext) (*PlanSpec, error)
	chat       func(AgentChatInput, func(string) error) (string, error)
}

func (a *fakeAgent) GeneratePlan(_ context.Context, input AgentContext) (*PlanSpec, error) {
	a.planInputs = append(a.planInputs, input)
	if a.plan != nil {
		return a.plan(input)
	}
	return &PlanSpec{
		Name: "基础计划",
		Days: []PlanDay{{
			Day: "周一", Focus: "全身",
			Exercises: []PlanExercise{{Name: "深蹲", Sets: 3, Reps: 10}},
		}},
	}, nil
}

func (a *fakeAgent) Chat(_ context.Context, input AgentChatInput, emit func(string) error) (string, error) {
	a.chatInputs = append(a.chatInputs, input)
	if a.chat != nil {
		return a.chat(input, emit)
	}
	if err := emit("好的"); err != nil {
		return "", err
	}
	return "好的", nil
}

type fakeDeps struct {
	profiles *fakeProfileRepo
	plans    *fakePlanRepo
	workouts *fakeWorkoutRepo
	chat     *fakeChatRepo
	agent    *fakeAgent
}

func newFakeDeps() *fakeDeps {
	return &fakeDeps{
		profiles: &fakeProfileRepo{},
		plans:    &fakePlanRepo{},
		workouts: &fakeWorkoutRepo{},
		chat:     &fakeChatRepo{},
		agent:    &fakeAgent{},
	}
}

// fakeUsecases 在共享的 fake 仓储 / Agent 之上装配各领域用例。
type fakeUsecases struct {
	profiles *UserProfileUsecase
	plans    *TrainingPlanUsecase
	workouts *WorkoutLogUsecase
	chat     *ChatUsecase
}

func (d *fakeDeps) usecases() fakeUsecases {
	opts := &RepoOptions{
		UserProfileRepo:  d.profiles,
		TrainingPlanRepo: d.plans,
		WorkoutLogRepo:   d.workouts,
		ChatMessageRepo:  d.chat,
	}
	loader := NewContextLoader(opts)
	return fakeUsecases{
		profiles: NewUserProfileUsecase(opts),
		plans:    NewTrainingPlanUsecase(opts, loader, d.agent),
		workouts: NewWorkoutLogUsecase(opts),
		chat:     NewChatUsecase(opts, loader, d.agent),
	}
}

func validProfile() *UserProfile {
	return &UserProfile{
		HeightCM: 175, WeightKg: 70, Goal: "增肌", Equipment: "哑铃", DaysPerWeek: 3,
	}
}

// --- 核心闭环 ---

// TestCoreLoop 覆盖：档案 → 生成计划 → 记录训练 → 对话 → 再生成计划。
func TestCoreLoop(t *testing.T) {
	ctx := context.Background()
	deps := newFakeDeps()
	ucs := deps.usecases()

	// 1. 保存档案。
	profile, err := ucs.profiles.SaveProfile(ctx, validProfile())
	if err != nil {
		t.Fatalf("SaveProfile() error = %v", err)
	}
	if profile.ID == uuid.Nil {
		t.Fatal("SaveProfile() did not assign an id")
	}

	// 2. 首次生成计划：Agent 拿到档案，但无当前计划与训练记录。
	var planSeq int
	deps.agent.plan = func(input AgentContext) (*PlanSpec, error) {
		planSeq++
		if input.Profile == nil || input.Profile.Goal != "增肌" {
			t.Fatalf("agent profile = %+v", input.Profile)
		}
		if planSeq == 1 && (input.ActivePlan != nil || len(input.RecentLogs) != 0) {
			t.Fatalf("first GeneratePlan context = %+v, want no active plan/logs", input)
		}
		if planSeq == 2 && (input.ActivePlan == nil || len(input.RecentLogs) != 1) {
			t.Fatalf("second GeneratePlan context = %+v, want active plan and one log", input)
		}
		return &PlanSpec{
			Name: fmt.Sprintf(" 第%d版 ", planSeq),
			Days: []PlanDay{{
				Day: "周一", Focus: "全身",
				Exercises: []PlanExercise{{Name: "深蹲", Sets: 3, Reps: 10}},
			}},
		}, nil
	}
	firstPlan, err := ucs.plans.GeneratePlan(ctx)
	if err != nil {
		t.Fatalf("first GeneratePlan() error = %v", err)
	}
	if firstPlan.ID == uuid.Nil || firstPlan.Status != TrainingPlanStatusActive || firstPlan.Name != "第1版" {
		t.Fatalf("first GeneratePlan() = %+v", firstPlan)
	}
	if deps.workouts.lastListLimit != contextLogLimit {
		t.Fatalf("GeneratePlan() log limit = %d, want %d", deps.workouts.lastListLimit, contextLogLimit)
	}

	// 3. 记录训练：未指定计划时挂到当前生效计划，并补 now()。
	log, err := ucs.workouts.CreateWorkoutLog(ctx, &WorkoutLog{Exercise: "深蹲", WeightKg: 40, Reps: 10, RPE: 8})
	if err != nil {
		t.Fatalf("CreateWorkoutLog() error = %v", err)
	}
	if log.PlanID != firstPlan.ID || log.LoggedAt.IsZero() {
		t.Fatalf("CreateWorkoutLog() = %+v, want active plan and non-zero LoggedAt", log)
	}

	// 4. 对话：Agent 拿到同一份上下文，用户与助手消息都持久化。
	var streamed strings.Builder
	reply, err := ucs.chat.Chat(ctx, "", "帮我复盘", func(delta string) error {
		streamed.WriteString(delta)
		return nil
	})
	if err != nil {
		t.Fatalf("Chat() error = %v", err)
	}
	if reply.Role != ChatRoleAssistant || reply.SessionID != DefaultChatSessionID || reply.Content != "好的" {
		t.Fatalf("Chat() reply = %+v", reply)
	}
	if streamed.String() != "好的" {
		t.Fatalf("Chat() streamed = %q, want 好的", streamed.String())
	}
	chatInput := deps.agent.chatInputs[0]
	if chatInput.Profile == nil || chatInput.ActivePlan == nil || chatInput.ActivePlan.ID != firstPlan.ID ||
		len(chatInput.RecentLogs) != 1 || chatInput.RecentLogs[0].ID != log.ID {
		t.Fatalf("Chat() agent context = %+v", chatInput)
	}
	if chatInput.UserContent != "帮我复盘" || len(chatInput.History) != 1 || chatInput.History[0].Role != ChatRoleUser {
		t.Fatalf("Chat() agent input = %+v", chatInput)
	}
	if len(deps.chat.messages) != 2 || deps.chat.messages[0].Role != ChatRoleUser || deps.chat.messages[1].Role != ChatRoleAssistant {
		t.Fatalf("persisted messages = %+v, want user then assistant", deps.chat.messages)
	}

	// 5. 再生成计划：旧计划归档，新计划激活，Agent 看到生效计划与训练记录。
	secondPlan, err := ucs.plans.GeneratePlan(ctx)
	if err != nil {
		t.Fatalf("second GeneratePlan() error = %v", err)
	}
	plans, err := ucs.plans.ListPlans(ctx, 0)
	if err != nil {
		t.Fatalf("ListPlans() error = %v", err)
	}
	if len(plans) != 2 || plans[0].ID != secondPlan.ID || plans[0].Status != TrainingPlanStatusActive ||
		plans[1].ID != firstPlan.ID || plans[1].Status != TrainingPlanStatusArchived {
		t.Fatalf("ListPlans() = %+v, want new active then archived first plan", plans)
	}
	if deps.plans.lastListSize != defaultPlanLimit {
		t.Fatalf("ListPlans(0) limit = %d, want %d", deps.plans.lastListSize, defaultPlanLimit)
	}
}

// --- 领域校验 ---

func TestProfileValidation(t *testing.T) {
	uc := newFakeDeps().usecases().profiles
	cases := []struct {
		name    string
		mutate  func(*UserProfile)
		wantErr bool
	}{
		{"valid", func(*UserProfile) {}, false},
		{"height low", func(p *UserProfile) { p.HeightCM = 99 }, true},
		{"height high", func(p *UserProfile) { p.HeightCM = 251 }, true},
		{"weight low", func(p *UserProfile) { p.WeightKg = 29 }, true},
		{"weight high", func(p *UserProfile) { p.WeightKg = 351 }, true},
		{"empty goal", func(p *UserProfile) { p.Goal = "  " }, true},
		{"long goal", func(p *UserProfile) { p.Goal = strings.Repeat("增", 81) }, true},
		{"empty equipment", func(p *UserProfile) { p.Equipment = "" }, true},
		{"long equipment", func(p *UserProfile) { p.Equipment = strings.Repeat("械", 161) }, true},
		{"days low", func(p *UserProfile) { p.DaysPerWeek = 0 }, true},
		{"days high", func(p *UserProfile) { p.DaysPerWeek = 8 }, true},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			profile := validProfile()
			tc.mutate(profile)
			_, err := uc.SaveProfile(context.Background(), profile)
			if tc.wantErr {
				if !errors.Is(err, ErrProfileInvalid) {
					t.Fatalf("SaveProfile() error = %v, want ErrProfileInvalid", err)
				}
				return
			}
			if err != nil {
				t.Fatalf("SaveProfile() error = %v", err)
			}
		})
	}
	if _, err := uc.SaveProfile(context.Background(), nil); !errors.Is(err, ErrProfileInvalid) {
		t.Fatalf("SaveProfile(nil) error = %v, want ErrProfileInvalid", err)
	}
}

func TestWorkoutLogValidation(t *testing.T) {
	cases := []struct {
		name    string
		log     *WorkoutLog
		wantErr bool
	}{
		{"valid", &WorkoutLog{Exercise: "深蹲", WeightKg: 40, Reps: 10, RPE: 8}, false},
		{"zero weight", &WorkoutLog{Exercise: "俯卧撑", WeightKg: 0, Reps: 10, RPE: 7}, false},
		{"empty exercise", &WorkoutLog{Exercise: " ", WeightKg: 40, Reps: 10, RPE: 8}, true},
		{"long exercise", &WorkoutLog{Exercise: strings.Repeat("蹲", 81), WeightKg: 40, Reps: 10, RPE: 8}, true},
		{"negative weight", &WorkoutLog{Exercise: "深蹲", WeightKg: -1, Reps: 10, RPE: 8}, true},
		{"heavy weight", &WorkoutLog{Exercise: "深蹲", WeightKg: 501, Reps: 10, RPE: 8}, true},
		{"zero reps", &WorkoutLog{Exercise: "深蹲", WeightKg: 40, Reps: 0, RPE: 8}, true},
		{"too many reps", &WorkoutLog{Exercise: "深蹲", WeightKg: 40, Reps: 101, RPE: 8}, true},
		{"rpe low", &WorkoutLog{Exercise: "深蹲", WeightKg: 40, Reps: 10, RPE: 0}, true},
		{"rpe high", &WorkoutLog{Exercise: "深蹲", WeightKg: 40, Reps: 10, RPE: 11}, true},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			err := tc.log.Validate()
			if tc.wantErr != (err != nil) {
				t.Fatalf("Validate() error = %v, wantErr %v", err, tc.wantErr)
			}
			if tc.wantErr && !errors.Is(err, ErrWorkoutInvalid) {
				t.Fatalf("Validate() error = %v, want ErrWorkoutInvalid", err)
			}
		})
	}
	var nilLog *WorkoutLog
	if err := nilLog.Validate(); !errors.Is(err, ErrWorkoutInvalid) {
		t.Fatalf("nil Validate() error = %v, want ErrWorkoutInvalid", err)
	}
}

func TestPlanSpecValidation(t *testing.T) {
	valid := func() *PlanSpec {
		return &PlanSpec{
			Name: "计划",
			Days: []PlanDay{{
				Day: "周一", Focus: "全身",
				Exercises: []PlanExercise{{Name: "深蹲", Sets: 3, Reps: 10, WeightKg: 20}},
			}},
		}
	}
	cases := []struct {
		name    string
		mutate  func(*PlanSpec)
		wantErr bool
	}{
		{"valid", func(*PlanSpec) {}, false},
		{"empty name", func(p *PlanSpec) { p.Name = "  " }, true},
		{"no days", func(p *PlanSpec) { p.Days = nil }, true},
		{"too many days", func(p *PlanSpec) {
			p.Days = make([]PlanDay, 8)
			for i := range p.Days {
				p.Days[i] = valid().Days[0]
			}
		}, true},
		{"missing day", func(p *PlanSpec) { p.Days[0].Day = "" }, true},
		{"missing focus", func(p *PlanSpec) { p.Days[0].Focus = "" }, true},
		{"no exercises", func(p *PlanSpec) { p.Days[0].Exercises = nil }, true},
		{"empty exercise name", func(p *PlanSpec) { p.Days[0].Exercises[0].Name = "" }, true},
		{"sets low", func(p *PlanSpec) { p.Days[0].Exercises[0].Sets = 0 }, true},
		{"sets high", func(p *PlanSpec) { p.Days[0].Exercises[0].Sets = 11 }, true},
		{"reps low", func(p *PlanSpec) { p.Days[0].Exercises[0].Reps = 0 }, true},
		{"reps high", func(p *PlanSpec) { p.Days[0].Exercises[0].Reps = 101 }, true},
		{"weight low", func(p *PlanSpec) { p.Days[0].Exercises[0].WeightKg = -1 }, true},
		{"weight high", func(p *PlanSpec) { p.Days[0].Exercises[0].WeightKg = 501 }, true},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			spec := valid()
			tc.mutate(spec)
			err := spec.Validate()
			if tc.wantErr != (err != nil) {
				t.Fatalf("Validate() error = %v, wantErr %v", err, tc.wantErr)
			}
			if tc.wantErr && !errors.Is(err, ErrPlanInvalid) {
				t.Fatalf("Validate() error = %v, want ErrPlanInvalid", err)
			}
		})
	}
	var nilSpec *PlanSpec
	if err := nilSpec.Validate(); !errors.Is(err, ErrPlanInvalid) {
		t.Fatalf("nil Validate() error = %v, want ErrPlanInvalid", err)
	}
}

func TestUsecasesRejectNilIDsAndClampLimits(t *testing.T) {
	ctx := context.Background()
	deps := newFakeDeps()
	ucs := deps.usecases()

	if _, err := ucs.plans.GetPlan(ctx, uuid.Nil); !errors.Is(err, ErrPlanInvalid) {
		t.Fatalf("GetPlan(nil) error = %v, want ErrPlanInvalid", err)
	}
	if err := ucs.workouts.DeleteWorkoutLog(ctx, uuid.Nil); !errors.Is(err, ErrWorkoutInvalid) {
		t.Fatalf("DeleteWorkoutLog(nil) error = %v, want ErrWorkoutInvalid", err)
	}
	nilID := uuid.Nil
	if _, err := ucs.workouts.ListWorkoutLogs(ctx, &nilID, 10); !errors.Is(err, ErrPlanInvalid) {
		t.Fatalf("ListWorkoutLogs(nil plan id) error = %v, want ErrPlanInvalid", err)
	}

	for _, limit := range []int{0, -1, 101} {
		if _, err := ucs.plans.ListPlans(ctx, limit); err != nil {
			t.Fatalf("ListPlans(%d) error = %v", limit, err)
		}
		if deps.plans.lastListSize != defaultPlanLimit {
			t.Fatalf("ListPlans(%d) limit = %d, want %d", limit, deps.plans.lastListSize, defaultPlanLimit)
		}
	}
	for _, limit := range []int{0, 201} {
		if _, err := ucs.workouts.ListWorkoutLogs(ctx, nil, limit); err != nil {
			t.Fatalf("ListWorkoutLogs(%d) error = %v", limit, err)
		}
		if deps.workouts.lastListLimit != defaultLogLimit {
			t.Fatalf("ListWorkoutLogs(%d) limit = %d, want %d", limit, deps.workouts.lastListLimit, defaultLogLimit)
		}
	}
}

// --- AI 用例 ---

func TestGeneratePlanErrors(t *testing.T) {
	ctx := context.Background()

	t.Run("profile not found", func(t *testing.T) {
		deps := newFakeDeps()
		uc := deps.usecases().plans
		if _, err := uc.GeneratePlan(ctx); !errors.Is(err, ErrProfileNotFound) {
			t.Fatalf("GeneratePlan() error = %v, want ErrProfileNotFound", err)
		}
	})

	t.Run("agent error wrapped", func(t *testing.T) {
		deps := newFakeDeps()
		deps.profiles.profile = validProfile()
		deps.agent.plan = func(AgentContext) (*PlanSpec, error) { return nil, errors.New("provider down") }
		uc := deps.usecases().plans
		if _, err := uc.GeneratePlan(ctx); !errors.Is(err, ErrPlanGeneration) {
			t.Fatalf("GeneratePlan() error = %v, want ErrPlanGeneration", err)
		}
	})

	t.Run("invalid plan wrapped", func(t *testing.T) {
		deps := newFakeDeps()
		deps.profiles.profile = validProfile()
		deps.agent.plan = func(AgentContext) (*PlanSpec, error) { return &PlanSpec{Name: "空计划"}, nil }
		uc := deps.usecases().plans
		_, err := uc.GeneratePlan(ctx)
		if !errors.Is(err, ErrPlanGeneration) {
			t.Fatalf("GeneratePlan() error = %v, want ErrPlanGeneration", err)
		}
		if len(deps.plans.plans) != 0 {
			t.Fatalf("invalid plan persisted: %+v", deps.plans.plans)
		}
	})
}

func TestChatValidationAndPersistence(t *testing.T) {
	ctx := context.Background()

	t.Run("empty content rejected before persistence", func(t *testing.T) {
		deps := newFakeDeps()
		deps.profiles.profile = validProfile()
		uc := deps.usecases().chat
		for _, content := range []string{"", "   ", strings.Repeat("练", maxChatInputLength+1)} {
			if _, err := uc.Chat(ctx, "", content, func(string) error { return nil }); !errors.Is(err, ErrChatInvalid) {
				t.Fatalf("Chat(len %d) error = %v, want ErrChatInvalid", utf8.RuneCountInString(content), err)
			}
		}
		if len(deps.chat.messages) != 0 {
			t.Fatalf("invalid chat persisted messages: %+v", deps.chat.messages)
		}
	})

	t.Run("profile missing fails before user message persisted", func(t *testing.T) {
		deps := newFakeDeps()
		uc := deps.usecases().chat
		if _, err := uc.Chat(ctx, "", "你好", func(string) error { return nil }); !errors.Is(err, ErrProfileNotFound) {
			t.Fatalf("Chat() error = %v, want ErrProfileNotFound", err)
		}
		if len(deps.chat.messages) != 0 {
			t.Fatalf("Chat() persisted %+v, want no messages", deps.chat.messages)
		}
	})

	t.Run("agent error wraps and leaves no assistant message", func(t *testing.T) {
		deps := newFakeDeps()
		deps.profiles.profile = validProfile()
		deps.agent.chat = func(AgentChatInput, func(string) error) (string, error) {
			return "", errors.New("provider down")
		}
		uc := deps.usecases().chat
		if _, err := uc.Chat(ctx, "s1", "你好", func(string) error { return nil }); !errors.Is(err, ErrChatFailed) {
			t.Fatalf("Chat() error = %v, want ErrChatFailed", err)
		}
		if len(deps.chat.messages) != 1 || deps.chat.messages[0].Role != ChatRoleUser {
			t.Fatalf("Chat() persisted %+v, want only the user turn", deps.chat.messages)
		}
	})

	t.Run("empty agent reply fails", func(t *testing.T) {
		deps := newFakeDeps()
		deps.profiles.profile = validProfile()
		deps.agent.chat = func(AgentChatInput, func(string) error) (string, error) {
			return "   ", nil
		}
		uc := deps.usecases().chat
		if _, err := uc.Chat(ctx, "", "你好", func(string) error { return nil }); !errors.Is(err, ErrChatFailed) {
			t.Fatalf("Chat() error = %v, want ErrChatFailed", err)
		}
	})

	t.Run("emit error aborts and persists only user turn", func(t *testing.T) {
		deps := newFakeDeps()
		deps.profiles.profile = validProfile()
		emitErr := errors.New("client disconnected")
		deps.agent.chat = func(_ AgentChatInput, emit func(string) error) (string, error) {
			if err := emit("第一段"); err != nil {
				return "", err
			}
			return "", emitErr
		}
		uc := deps.usecases().chat
		if _, err := uc.Chat(ctx, "", "你好", func(string) error { return emitErr }); !errors.Is(err, ErrChatFailed) {
			t.Fatalf("Chat() error = %v, want ErrChatFailed", err)
		}
		if len(deps.chat.messages) != 1 || deps.chat.messages[0].Role != ChatRoleUser {
			t.Fatalf("Chat() persisted %+v, want only the user turn", deps.chat.messages)
		}
	})

	t.Run("assistant reply trimmed", func(t *testing.T) {
		deps := newFakeDeps()
		deps.profiles.profile = validProfile()
		deps.agent.chat = func(AgentChatInput, func(string) error) (string, error) {
			return "  好的  ", nil
		}
		uc := deps.usecases().chat
		reply, err := uc.Chat(ctx, "s1", "你好", func(string) error { return nil })
		if err != nil {
			t.Fatalf("Chat() error = %v", err)
		}
		if reply.Content != "好的" || reply.SessionID != "s1" {
			t.Fatalf("Chat() reply = %+v", reply)
		}
	})
}

func TestNormalizeSessionIDTruncatesRunes(t *testing.T) {
	if got := normalizeSessionID("  "); got != DefaultChatSessionID {
		t.Fatalf("normalizeSessionID(blank) = %q, want %q", got, DefaultChatSessionID)
	}
	long := strings.Repeat("健", maxSessionIDRunes+6)
	got := normalizeSessionID(long)
	if !utf8.ValidString(got) || utf8.RuneCountInString(got) != maxSessionIDRunes {
		t.Fatalf("normalizeSessionID(long) = %q (valid=%v, runes=%d)", got, utf8.ValidString(got), utf8.RuneCountInString(got))
	}
}

func TestListChatMessagesDefaults(t *testing.T) {
	ctx := context.Background()
	deps := newFakeDeps()
	uc := deps.usecases().chat
	for _, limit := range []int{0, 201} {
		if _, err := uc.ListChatMessages(ctx, "", limit); err != nil {
			t.Fatalf("ListChatMessages(%d) error = %v", limit, err)
		}
		if deps.chat.lastListLimit != defaultChatLimit {
			t.Fatalf("ListChatMessages(%d) limit = %d, want %d", limit, deps.chat.lastListLimit, defaultChatLimit)
		}
	}
}
