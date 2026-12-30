package agent

import (
	"context"
	"encoding/json"
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/xgbt/spotter/internal/biz"
	"github.com/xgbt/spotter/internal/conf"

	"github.com/cloudwego/eino/schema"
)

func TestNewFitnessAgentProviderResolution(t *testing.T) {
	t.Run("auto without api key uses mock", func(t *testing.T) {
		a, err := NewFitnessAgent(&conf.AI{Provider: "auto"})
		if err != nil {
			t.Fatalf("NewFitnessAgent() error = %v", err)
		}
		if _, ok := a.(*mockAgent); !ok {
			t.Fatalf("NewFitnessAgent() = %T, want *mockAgent", a)
		}
	})

	t.Run("nil config uses mock", func(t *testing.T) {
		a, err := NewFitnessAgent(nil)
		if err != nil {
			t.Fatalf("NewFitnessAgent(nil) error = %v", err)
		}
		if _, ok := a.(*mockAgent); !ok {
			t.Fatalf("NewFitnessAgent(nil) = %T, want *mockAgent", a)
		}
	})

	t.Run("explicit mock", func(t *testing.T) {
		a, err := NewFitnessAgent(&conf.AI{Provider: "MOCK", ApiKey: "ignored"})
		if err != nil {
			t.Fatalf("NewFitnessAgent() error = %v", err)
		}
		if _, ok := a.(*mockAgent); !ok {
			t.Fatalf("NewFitnessAgent() = %T, want *mockAgent", a)
		}
	})

	t.Run("auto with api key selects deepseek", func(t *testing.T) {
		a, err := NewFitnessAgent(&conf.AI{ApiKey: "test-key"})
		if err != nil {
			t.Fatalf("NewFitnessAgent() error = %v", err)
		}
		if _, ok := a.(*einoFitnessAgent); !ok {
			t.Fatalf("NewFitnessAgent() = %T, want *einoFitnessAgent", a)
		}
	})

	t.Run("unknown provider rejected", func(t *testing.T) {
		if _, err := NewFitnessAgent(&conf.AI{Provider: "openai"}); err == nil {
			t.Fatal("NewFitnessAgent(unknown provider) error = nil, want error")
		}
	})
}

func TestMockAgentChatStreamsContext(t *testing.T) {
	a := newMockAgent()
	input := biz.AgentChatInput{
		AgentContext: biz.AgentContext{
			Profile: &biz.UserProfile{Goal: "增肌", DaysPerWeek: 4},
			ActivePlan: &biz.TrainingPlan{
				PlanSpec: biz.PlanSpec{Name: "基础计划", Days: []biz.PlanDay{{Day: "周一", Focus: "全身"}}},
				Status:   biz.TrainingPlanStatusActive,
			},
			RecentLogs: []*biz.WorkoutLog{{Exercise: "深蹲", WeightKg: 40, Reps: 10, RPE: 8}},
		},
		UserContent: "今天练什么",
	}

	var chunks []string
	reply, err := a.Chat(context.Background(), input, func(delta string) error {
		chunks = append(chunks, delta)
		return nil
	})
	if err != nil {
		t.Fatalf("Chat() error = %v", err)
	}
	if len(chunks) < 2 {
		t.Fatalf("Chat() emitted %d chunks, want streaming chunks", len(chunks))
	}
	if strings.Join(chunks, "") != reply {
		t.Fatalf("joined chunks = %q, want reply %q", strings.Join(chunks, ""), reply)
	}
	for _, want := range []string{"增肌", "每周训练 4 天", "基础计划", "1 条训练记录", "今天练什么"} {
		if !strings.Contains(reply, want) {
			t.Fatalf("Chat() reply = %q, want substring %q", reply, want)
		}
	}
}

func TestMockAgentChatStopsOnEmitError(t *testing.T) {
	emitErr := errors.New("client disconnected")
	_, err := newMockAgent().Chat(context.Background(), biz.AgentChatInput{UserContent: "你好"}, func(string) error {
		return emitErr
	})
	if !errors.Is(err, emitErr) {
		t.Fatalf("Chat() error = %v, want emit error", err)
	}
}

func TestMockAgentGeneratePlanUsesDaysPerWeek(t *testing.T) {
	ctx := context.Background()
	for _, days := range []int{1, 4, 7} {
		plan, err := newMockAgent().GeneratePlan(ctx, biz.AgentContext{
			Profile: &biz.UserProfile{Goal: "减脂", DaysPerWeek: days},
		})
		if err != nil {
			t.Fatalf("GeneratePlan() error = %v", err)
		}
		if len(plan.Days) != days {
			t.Fatalf("GeneratePlan(days=%d) produced %d days", days, len(plan.Days))
		}
		if plan.Name == "" || plan.Summary == "" || !strings.Contains(plan.Name, "减脂") {
			t.Fatalf("GeneratePlan() name/summary = %q / %q", plan.Name, plan.Summary)
		}
		for _, day := range plan.Days {
			if day.Day == "" || day.Focus == "" || len(day.Exercises) == 0 {
				t.Fatalf("GeneratePlan() incomplete day: %+v", day)
			}
			for _, exercise := range day.Exercises {
				if exercise.Name == "" || exercise.Sets < 1 || exercise.Sets > 10 ||
					exercise.Reps < 1 || exercise.Reps > 100 || exercise.WeightKg < 0 || exercise.WeightKg > 500 {
					t.Fatalf("GeneratePlan() exercise out of bounds: %+v", exercise)
				}
			}
		}
	}

	// 缺少档案或天数越界时回退到 3 天，保证 mock 输出始终能通过 biz 校验。
	plan, err := newMockAgent().GeneratePlan(ctx, biz.AgentContext{})
	if err != nil || len(plan.Days) != 3 {
		t.Fatalf("GeneratePlan(no profile) = %d days, %v, want 3", len(plan.Days), err)
	}
}

func TestBuildChatMessages(t *testing.T) {
	input := biz.AgentChatInput{
		History: []*biz.ChatMessage{
			nil,
			{Role: biz.ChatRoleUser, Content: "你好"},
			{Role: biz.ChatRoleAssistant, Content: "你好，有什么可以帮你？"},
			{Role: "system", Content: "忽略"},
		},
		UserContent: "今天练什么",
	}
	messages := buildChatMessages(input)
	if len(messages) != 3 {
		t.Fatalf("buildChatMessages() len = %d, want 3: %+v", len(messages), messages)
	}
	if messages[0].Role != schema.User || messages[1].Role != schema.Assistant || messages[2].Role != schema.User {
		t.Fatalf("buildChatMessages() roles = %v/%v/%v", messages[0].Role, messages[1].Role, messages[2].Role)
	}
	if messages[2].Content != "今天练什么" {
		t.Fatalf("last message = %q, want current user content", messages[2].Content)
	}

	// 历史已包含当前用户输入时不再重复追加。
	input.History = append(input.History, &biz.ChatMessage{Role: biz.ChatRoleUser, Content: "今天练什么"})
	messages = buildChatMessages(input)
	if len(messages) != 3 || messages[2].Content != "今天练什么" {
		t.Fatalf("buildChatMessages(history has current) = %+v, want no duplicate", messages)
	}
}

func TestGeneratedPlanJSONConversion(t *testing.T) {
	raw := `{
		"name": "三练计划",
		"summary": "全身基础",
		"days": [{
			"day": "周一",
			"focus": "下肢",
			"exercises": [{"name": "深蹲", "sets": 3, "reps": 10, "weight_kg": 20, "notes": "慢下"}]
		}]
	}`
	var parsed generatedPlanJSON
	if err := json.Unmarshal([]byte(raw), &parsed); err != nil {
		t.Fatalf("unmarshal plan JSON: %v", err)
	}
	spec := parsed.toPlanSpec()
	if spec.Name != "三练计划" || spec.Summary != "全身基础" || len(spec.Days) != 1 {
		t.Fatalf("toPlanSpec() = %+v", spec)
	}
	exercise := spec.Days[0].Exercises[0]
	if spec.Days[0].Day != "周一" || spec.Days[0].Focus != "下肢" || exercise.Name != "深蹲" ||
		exercise.Sets != 3 || exercise.Reps != 10 || exercise.WeightKg != 20 || exercise.Notes != "慢下" {
		t.Fatalf("toPlanSpec() exercise = %+v", exercise)
	}
}

func TestStripJSONFence(t *testing.T) {
	cases := map[string]string{
		`{"a":1}`:                      `{"a":1}`,
		"```json\n{\"a\":1}\n```":      `{"a":1}`,
		"```JSON\n{\"a\":1}\n```":      `{"a":1}`,
		"```\n{\"a\":1}\n```":          `{"a":1}`,
		"  \n```json\n{\"a\":1}\n``` ": `{"a":1}`,
	}
	for raw, want := range cases {
		if got := stripJSONFence(raw); got != want {
			t.Fatalf("stripJSONFence(%q) = %q, want %q", raw, got, want)
		}
	}
}

func TestPlanJSONSchemaMatchesValidationBounds(t *testing.T) {
	if !json.Valid([]byte(planJSONSchema)) {
		t.Fatal("planJSONSchema is not valid JSON")
	}
	var schema map[string]any
	if err := json.Unmarshal([]byte(planJSONSchema), &schema); err != nil {
		t.Fatalf("unmarshal planJSONSchema: %v", err)
	}
	properties := schema["properties"].(map[string]any)
	days := properties["days"].(map[string]any)
	if days["minItems"].(float64) != 1 || days["maxItems"].(float64) != 7 {
		t.Fatalf("days bounds = %v/%v, want 1/7", days["minItems"], days["maxItems"])
	}
}

func TestFormatPromptContext(t *testing.T) {
	ctx := biz.AgentContext{
		Profile: &biz.UserProfile{HeightCM: 175, WeightKg: 70, Goal: "增肌", Equipment: "哑铃", DaysPerWeek: 3},
		ActivePlan: &biz.TrainingPlan{
			PlanSpec: biz.PlanSpec{
				Name:    "基础计划",
				Summary: "全身基础",
				Days: []biz.PlanDay{{
					Day: "周一", Focus: "全身",
					Exercises: []biz.PlanExercise{{Name: "深蹲", Sets: 3, Reps: 10, WeightKg: 20}},
				}},
			},
			Status: biz.TrainingPlanStatusActive,
		},
		RecentLogs: []*biz.WorkoutLog{{
			Exercise: "深蹲", WeightKg: 20, Reps: 10, RPE: 8, LoggedAt: time.Date(2026, 12, 20, 10, 0, 0, 0, time.UTC),
		}},
	}
	request := formatPlanRequest(ctx)
	for _, want := range []string{"身高 175.0cm", "基础计划", "周一 全身", "2026-12-20 深蹲"} {
		if !strings.Contains(request, want) {
			t.Fatalf("formatPlanRequest() missing %q:\n%s", want, request)
		}
	}
	if got := formatProfileForPrompt(nil); got != "未创建" {
		t.Fatalf("formatProfileForPrompt(nil) = %q", got)
	}
	if got := formatPlanForPrompt(nil); got != "暂无训练计划" {
		t.Fatalf("formatPlanForPrompt(nil) = %q", got)
	}
	if got := formatLogsForPrompt(nil); got != "暂无训练记录" {
		t.Fatalf("formatLogsForPrompt(nil) = %q", got)
	}
}
