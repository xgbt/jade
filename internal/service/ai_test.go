package service

import (
	"context"
	"errors"
	"testing"
	"time"

	v1 "github.com/xgbt/jade/api/fitness/v1"
	"github.com/xgbt/jade/internal/biz"

	"github.com/google/uuid"
)

// 测试替身见 fitness_test.go。

func TestGenerateTrainingPlan(t *testing.T) {
	planID := uuid.New()
	svc := newTestAIService(func(d *testDeps) {
		d.profiles.find = func(context.Context) (*biz.UserProfile, error) {
			return validProfile(uuid.New()), nil
		}
		d.workouts.list = func(context.Context, *uuid.UUID, int) ([]*biz.WorkoutLog, error) {
			return nil, nil
		}
		d.agent.plan = func(_ context.Context, input biz.AgentContext) (*biz.GeneratedPlan, error) {
			if input.Profile == nil {
				t.Fatal("GeneratePlan agent context has no profile")
			}
			return &biz.GeneratedPlan{
				Name: "三练计划",
				Content: biz.TrainingPlanContent{
					Summary: "全身基础",
					Days: []biz.TrainingPlanDay{{
						Day: "周一", Focus: "全身",
						Exercises: []biz.TrainingPlanExercise{{Name: "深蹲", Sets: 3, Reps: 10}},
					}},
				},
			}, nil
		}
		d.plans.createActive = func(_ context.Context, plan *biz.TrainingPlan) (*biz.TrainingPlan, error) {
			copy := *plan
			copy.ID = planID
			return &copy, nil
		}
	})

	got, err := svc.GenerateTrainingPlan(context.Background(), &v1.GenerateTrainingPlanRequest{})
	if err != nil {
		t.Fatalf("GenerateTrainingPlan() error = %v", err)
	}
	if got.GetPlan().GetId() != planID.String() || got.GetPlan().GetName() != "三练计划" {
		t.Fatalf("GenerateTrainingPlan() = %+v", got)
	}
}

func TestGenerateTrainingPlanWrapsAgentError(t *testing.T) {
	svc := newTestAIService(func(d *testDeps) {
		d.profiles.find = func(context.Context) (*biz.UserProfile, error) {
			return validProfile(uuid.New()), nil
		}
		d.agent.plan = func(context.Context, biz.AgentContext) (*biz.GeneratedPlan, error) {
			return nil, errors.New("provider down")
		}
	})
	_, err := svc.GenerateTrainingPlan(context.Background(), &v1.GenerateTrainingPlanRequest{})
	if !errors.Is(err, biz.ErrPlanGeneration) {
		t.Fatalf("GenerateTrainingPlan(agent error) error = %v, want ErrPlanGeneration", err)
	}
}

// newTestAIService 在 fake 仓储 / Agent 之上构建真实的 biz.AIUsecase。
func newTestAIService(configure func(*testDeps)) *AIService {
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
	uc := biz.NewAIUsecase(&biz.RepoOptions{
		UserProfileRepo:  deps.profiles,
		TrainingPlanRepo: deps.plans,
		WorkoutLogRepo:   deps.workouts,
		ChatMessageRepo:  deps.chat,
	}, deps.agent)
	return NewAIService(uc)
}

func TestListChatMessages(t *testing.T) {
	svc := newTestAIService(func(d *testDeps) {
		d.chat.listFn = func(_ context.Context, sessionID string, limit int) ([]*biz.ChatMessage, error) {
			if sessionID != "abc" || limit != 30 {
				t.Fatalf("ListChatMessages() session=%q limit=%d", sessionID, limit)
			}
			return []*biz.ChatMessage{{Role: biz.ChatRoleUser, Content: "你好"}}, nil
		}
	})
	messages, err := svc.ListChatMessages(context.Background(), &v1.ListChatMessagesRequest{SessionId: "abc", PageSize: 30})
	if err != nil || len(messages.GetMessages()) != 1 || messages.GetMessages()[0].GetContent() != "你好" {
		t.Fatalf("ListChatMessages() = %+v, %v", messages, err)
	}
}

func TestConvertChatMessage(t *testing.T) {
	if toChatMessageDTO(nil) != nil {
		t.Fatal("nil message must convert to nil")
	}
	id := uuid.New()
	createdAt := time.Date(2026, 12, 25, 12, 0, 0, 0, time.UTC)
	dto := toChatMessageDTO(&biz.ChatMessage{
		ID: id, SessionID: "default", Role: biz.ChatRoleAssistant, Content: "你好", CreatedAt: createdAt,
	})
	if dto.GetId() != id.String() || dto.GetSessionId() != "default" || dto.GetRole() != biz.ChatRoleAssistant ||
		dto.GetContent() != "你好" || !dto.GetCreatedAt().AsTime().Equal(createdAt) {
		t.Fatalf("toChatMessageDTO() = %+v", dto)
	}
}

func TestSendChatMessageStreamsDeltasThenFinal(t *testing.T) {
	createdAt := time.Date(2026, 12, 25, 12, 0, 0, 0, time.UTC)
	var appended []*biz.ChatMessage
	var gotInput biz.AgentChatInput

	svc := newTestAIService(func(d *testDeps) {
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

	// 用户消息在 Agent 运行前持久化；助手消息在回复后持久化。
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
	// 缺少身体档案时在 Agent 运行前就失败，且不发送任何帧。
	svc := newTestAIService(nil)
	stream := newFakeChatStream()
	err := svc.SendChatMessage(&v1.SendChatMessageRequest{Content: "你好"}, stream)
	if !errors.Is(err, biz.ErrProfileNotFound) {
		t.Fatalf("SendChatMessage(no profile) error = %v, want ErrProfileNotFound", err)
	}
	if len(stream.events) != 0 {
		t.Fatalf("SendChatMessage() emitted %+v, want no events on failure", stream.events)
	}

	// Agent 失败会被包装为 ErrChatFailed，同样不发送任何帧。
	svc = newTestAIService(func(d *testDeps) {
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
	svc := newTestAIService(func(d *testDeps) {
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
