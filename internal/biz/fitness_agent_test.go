package biz

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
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

func TestOpenAIProviderIsUnsupported(t *testing.T) {
	_, err := NewFitnessAgent(&conf.AI{
		Provider: "openai",
		ApiKey:   "test-key",
	})
	if err == nil || !strings.Contains(err.Error(), `unsupported AI provider "openai"`) {
		t.Fatalf("NewFitnessAgent(openai) error = %v, want unsupported provider", err)
	}
}

func TestDeepSeekGeneratePlanUsesJSONObjectMode(t *testing.T) {
	type capturedRequest struct {
		Path          string
		Authorization string
		Model         string
		ResponseType  string
		HasJSONSchema bool
		SystemPrompt  string
	}

	requests := make(chan capturedRequest, 1)
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var body struct {
			Model    string `json:"model"`
			Messages []struct {
				Role    string `json:"role"`
				Content string `json:"content"`
			} `json:"messages"`
			ResponseFormat struct {
				Type       string `json:"type"`
				JSONSchema any    `json:"json_schema"`
			} `json:"response_format"`
		}
		if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
			http.Error(w, err.Error(), http.StatusBadRequest)
			return
		}

		var systemPrompt string
		for _, message := range body.Messages {
			if message.Role == "system" {
				systemPrompt = message.Content
				break
			}
		}
		requests <- capturedRequest{
			Path:          r.URL.Path,
			Authorization: r.Header.Get("Authorization"),
			Model:         body.Model,
			ResponseType:  body.ResponseFormat.Type,
			HasJSONSchema: body.ResponseFormat.JSONSchema != nil,
			SystemPrompt:  systemPrompt,
		}

		content, err := json.Marshal(map[string]any{
			"name":    "DeepSeek 三日计划",
			"summary": "循序渐进",
			"days": []map[string]any{{
				"day":   "周一",
				"focus": "全身",
				"exercises": []map[string]any{{
					"name": "深蹲", "sets": 3, "reps": 8, "weight_kg": 20, "notes": "控制动作",
				}},
			}},
		})
		if err != nil {
			http.Error(w, err.Error(), http.StatusInternalServerError)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(map[string]any{
			"id":      "chatcmpl-deepseek-test",
			"object":  "chat.completion",
			"created": 1,
			"model":   defaultDeepSeekModel,
			"choices": []map[string]any{{
				"index": 0,
				"message": map[string]any{
					"role":    "assistant",
					"content": string(content),
				},
				"finish_reason": "stop",
			}},
			"usage": map[string]int{
				"prompt_tokens":     10,
				"completion_tokens": 20,
				"total_tokens":      30,
			},
		})
	}))
	defer server.Close()

	agent, err := NewFitnessAgent(&conf.AI{
		Provider: "deepseek",
		ApiKey:   "test-deepseek-key",
		BaseUrl:  server.URL,
	})
	if err != nil {
		t.Fatalf("NewFitnessAgent(deepseek) error = %v", err)
	}

	plan, err := agent.GeneratePlan(context.Background(), AgentContext{
		Profile: &UserProfile{
			ID: uuid.New(), HeightCM: 175, WeightKg: 72,
			Goal: "增肌增重", Equipment: "哑铃", DaysPerWeek: 3,
		},
	})
	if err != nil {
		t.Fatalf("GeneratePlan() error = %v", err)
	}
	if plan.Name != "DeepSeek 三日计划" || len(plan.Content.Days) != 1 {
		t.Fatalf("GeneratePlan() = %+v, want DeepSeek response parsed", plan)
	}

	got := <-requests
	if got.Path != "/chat/completions" {
		t.Errorf("request path = %q, want /chat/completions", got.Path)
	}
	if got.Authorization != "Bearer test-deepseek-key" {
		t.Errorf("Authorization = %q, want bearer API key", got.Authorization)
	}
	if got.Model != defaultDeepSeekModel {
		t.Errorf("request model = %q, want %q", got.Model, defaultDeepSeekModel)
	}
	if got.ResponseType != "json_object" {
		t.Errorf("response_format.type = %q, want json_object", got.ResponseType)
	}
	if got.HasJSONSchema {
		t.Errorf("response_format.json_schema is set, want JSON object mode without JSON schema")
	}
	if !strings.Contains(got.SystemPrompt, "additionalProperties") || !strings.Contains(got.SystemPrompt, "weight_kg") {
		t.Errorf("system prompt does not include the plan JSON Schema: %q", got.SystemPrompt)
	}
}
