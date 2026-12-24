package biz

import (
	"context"
	"strings"
	"testing"
	"time"

	"github.com/xgbt/jade/internal/conf"

	"github.com/google/uuid"
)

func TestMockEinoAgentGeneratesPlanAndChats(t *testing.T) {
	agent, err := NewFitnessAgent(&conf.AI{Provider: "mock"})
	if err != nil {
		t.Fatalf("NewFitnessAgent() error = %v", err)
	}
	profile := &UserProfile{
		ID: uuid.New(), HeightCM: 175, WeightKg: 72,
		Goal: "增肌增重", Equipment: "哑铃、自重", DaysPerWeek: 3,
	}
	plan, err := agent.GeneratePlan(context.Background(), AgentContext{Profile: profile})
	if err != nil {
		t.Fatalf("GeneratePlan() error = %v", err)
	}
	if plan == nil || len(plan.Content.Days) != 3 || len(plan.Content.Days[0].Exercises) == 0 {
		t.Fatalf("GeneratePlan() = %+v, want 3 populated days", plan)
	}
	if !strings.Contains(plan.Name, "增肌") {
		t.Fatalf("GeneratePlan().Name = %q, want goal reflected", plan.Name)
	}

	history := []*ChatMessage{
		{ID: uuid.New(), SessionID: DefaultChatSessionID, Role: ChatRoleUser, Content: "今天深蹲有点累", CreatedAt: time.Now()},
	}
	var streamed strings.Builder
	reply, err := agent.Chat(context.Background(), AgentChatInput{
		AgentContext: AgentContext{
			Profile: profile,
			RecentLogs: []*WorkoutLog{{
				ID: uuid.New(), PlanID: uuid.New(), Exercise: "哑铃深蹲",
				WeightKg: 20, Reps: 10, RPE: 9, LoggedAt: time.Now(),
			}},
		},
		History:     history,
		UserContent: "今天深蹲有点累",
	}, func(delta string) error {
		streamed.WriteString(delta)
		return nil
	})
	if err != nil {
		t.Fatalf("Chat() error = %v", err)
	}
	if reply == "" || streamed.String() != reply {
		t.Fatalf("Chat() reply=%q streamed=%q, want equal non-empty", reply, streamed.String())
	}
	if !strings.Contains(reply, "RPE 9") && !strings.Contains(reply, "高强度") {
		t.Fatalf("Chat() reply = %q, want high-effort log reflected", reply)
	}
}

func TestOpenAIAgentConstruction(t *testing.T) {
	_, err := NewFitnessAgent(&conf.AI{
		Provider:    "openai",
		ApiKey:      "test-key",
		BaseUrl:     "http://127.0.0.1:9999/v1",
		ChatModel:   "test-chat-model",
		PlanModel:   "test-plan-model",
		Temperature: 0.2,
	})
	if err != nil {
		t.Fatalf("NewFitnessAgent(openai) error = %v", err)
	}
}
