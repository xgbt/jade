package service

import (
	"context"

	v1 "github.com/xgbt/jade/api/fitness/v1"
	"github.com/xgbt/jade/internal/biz"

	"github.com/samber/lo"
	"google.golang.org/protobuf/types/known/timestamppb"
)

// AIService 负责训练计划生成与 AI 教练对话的 DTO 与域用例之间的适配，并把 Agent 增量通过 SSE 发出。
type AIService struct {
	v1.UnimplementedAIServiceServer

	plans *biz.TrainingPlanUsecase
	chat  *biz.ChatUsecase
}

func NewAIService(plans *biz.TrainingPlanUsecase, chat *biz.ChatUsecase) *AIService {
	return &AIService{plans: plans, chat: chat}
}

func (s *AIService) GenerateTrainingPlan(ctx context.Context, _ *v1.GenerateTrainingPlanRequest) (*v1.GenerateTrainingPlanResponse, error) {
	plan, err := s.plans.GeneratePlan(ctx)
	if err != nil {
		return nil, err
	}
	return &v1.GenerateTrainingPlanResponse{Plan: toTrainingPlanDTO(plan)}, nil
}

func (s *AIService) ListChatMessages(ctx context.Context, req *v1.ListChatMessagesRequest) (*v1.ListChatMessagesResponse, error) {
	messages, err := s.chat.ListChatMessages(ctx, req.GetSessionId(), int(req.GetPageSize()))
	if err != nil {
		return nil, err
	}
	return &v1.ListChatMessagesResponse{
		Messages: lo.Map(messages, func(message *biz.ChatMessage, _ int) *v1.ChatMessage {
			return toChatMessageDTO(message)
		}),
	}, nil
}

func (s *AIService) SendChatMessage(
	req *v1.SendChatMessageRequest,
	stream v1.AIService_SendChatMessageServer,
) error {
	assistant, err := s.chat.Chat(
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
		Message: toChatMessageDTO(assistant),
		Done:    true,
	})
}

func toChatMessageDTO(in *biz.ChatMessage) *v1.ChatMessage {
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
