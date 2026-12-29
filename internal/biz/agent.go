package biz

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"strings"
	"time"

	"github.com/xgbt/jade/internal/conf"

	"github.com/cloudwego/eino-ext/components/model/deepseek"
	"github.com/cloudwego/eino/components/model"
	"github.com/cloudwego/eino/compose"
	"github.com/cloudwego/eino/schema"
)

// Agent 封装 Eino 对话与计划生成的调用边界。
type Agent interface {
	Chat(context.Context, AgentChatInput, func(string) error) (string, error)
	GeneratePlan(context.Context, AgentContext) (*GeneratedPlan, error)
}

// AgentContext 是注入 Eino 提示词的领域上下文。
type AgentContext struct {
	Profile    *UserProfile
	ActivePlan *TrainingPlan
	RecentLogs []*WorkoutLog
}

type AgentChatInput struct {
	AgentContext
	History     []*ChatMessage
	UserContent string
}

const (
	aiProviderAuto     = "auto"
	aiProviderDeepSeek = "deepseek"
	aiProviderMock     = "mock"

	defaultDeepSeekBaseURL = "https://api.deepseek.com"
	defaultDeepSeekModel   = "deepseek-flash"
)

type einoFitnessAgent struct {
	chatGraph compose.Runnable[AgentChatInput, string]
	planModel model.BaseChatModel
	mock      bool
}

type generatedPlanJSON struct {
	Name    string `json:"name"`
	Summary string `json:"summary"`
	Days    []struct {
		Day       string `json:"day"`
		Focus     string `json:"focus"`
		Exercises []struct {
			Name     string  `json:"name"`
			Sets     int     `json:"sets"`
			Reps     int     `json:"reps"`
			WeightKg float64 `json:"weight_kg"`
			Notes    string  `json:"notes"`
		} `json:"exercises"`
	} `json:"days"`
}

// NewFitnessAgent 创建教练 Agent：Provider=auto 时，配置了 API Key 使用 DeepSeek，
// 否则运行确定性本地模型，保证没有外部凭证也能走通完整闭环。
func NewFitnessAgent(c *conf.AI) (Agent, error) {
	if c == nil {
		c = &conf.AI{}
	}

	provider := strings.ToLower(strings.TrimSpace(c.GetProvider()))
	if provider == "" || provider == aiProviderAuto {
		if strings.TrimSpace(c.GetApiKey()) == "" {
			provider = aiProviderMock
		} else {
			provider = aiProviderDeepSeek
		}
	}

	switch provider {

	case aiProviderDeepSeek:
		chatModel, err := newDeepSeekModel(c, false)
		if err != nil {
			return nil, fmt.Errorf("create Eino chat model: %w", err)
		}
		planModel, err := newDeepSeekModel(c, true)
		if err != nil {
			return nil, fmt.Errorf("create Eino plan model: %w", err)
		}
		chatGraph, err := newCoachGraph(chatModel)
		if err != nil {
			return nil, err
		}
		return &einoFitnessAgent{chatGraph: chatGraph, planModel: planModel}, nil

	default:
		return nil, fmt.Errorf("unsupported AI provider %q", provider)
	}
}

func newDeepSeekModel(c *conf.AI, structuredPlan bool) (model.BaseChatModel, error) {
	timeout := 60 * time.Second
	if c.GetTimeout() != nil {
		timeout = c.GetTimeout().AsDuration()
	}
	temperature := c.GetTemperature()
	if temperature == 0 {
		temperature = 0.35
	}

	baseURL := strings.TrimSpace(c.GetBaseUrl())
	if baseURL == "" {
		baseURL = defaultDeepSeekBaseURL
	}
	chatModelName := strings.TrimSpace(c.GetChatModel())
	if chatModelName == "" {
		chatModelName = defaultDeepSeekModel
	}
	modelName := chatModelName
	if structuredPlan {
		if configured := strings.TrimSpace(c.GetPlanModel()); configured != "" {
			modelName = configured
		}
	}

	cfg := &deepseek.ChatModelConfig{
		APIKey:      c.GetApiKey(),
		BaseURL:     baseURL,
		Model:       modelName,
		Timeout:     timeout,
		Temperature: temperature,
	}
	if structuredPlan {
		cfg.ResponseFormatType = deepseek.ResponseFormatTypeJSONObject
	}
	return deepseek.NewChatModel(context.Background(), cfg)
}

func (a *einoFitnessAgent) Chat(
	ctx context.Context,
	input AgentChatInput,
	emit func(string) error,
) (string, error) {
	runCtx, cancel := context.WithCancel(ctx)
	defer cancel()

	stream, err := a.chatGraph.Stream(runCtx, input)
	if err != nil {
		return "", err
	}
	defer stream.Close()

	var full strings.Builder
	for {
		chunk, err := stream.Recv()
		if err == io.EOF {
			break
		}
		if err != nil {
			return "", err
		}
		if chunk == "" {
			continue
		}
		if err := emit(chunk); err != nil {
			return "", err
		}
		full.WriteString(chunk)
	}
	return strings.TrimSpace(full.String()), nil
}

// GeneratePlan 使用 Eino 结构化输出生成计划；mock 模式返回确定性计划以便本地开发。
func (a *einoFitnessAgent) GeneratePlan(ctx context.Context, input AgentContext) (*GeneratedPlan, error) {
	response, err := a.planModel.Generate(ctx, []*schema.Message{
		schema.SystemMessage(planSystemInstruction),
		schema.UserMessage(formatPlanRequest(input)),
	})
	if err != nil {
		return nil, err
	}
	raw := stripJSONFence(response.Content)
	var parsed generatedPlanJSON
	if err := json.Unmarshal([]byte(raw), &parsed); err != nil {
		return nil, fmt.Errorf("decode structured plan JSON: %w", err)
	}

	result := &GeneratedPlan{
		Name: parsed.Name,
		Content: TrainingPlanContent{
			Summary: parsed.Summary,
			Days:    make([]TrainingPlanDay, 0, len(parsed.Days)),
		},
	}
	for _, day := range parsed.Days {
		convertedDay := TrainingPlanDay{
			Day:       day.Day,
			Focus:     day.Focus,
			Exercises: make([]TrainingPlanExercise, 0, len(day.Exercises)),
		}
		for _, exercise := range day.Exercises {
			convertedDay.Exercises = append(convertedDay.Exercises, TrainingPlanExercise{
				Name:     exercise.Name,
				Sets:     exercise.Sets,
				Reps:     exercise.Reps,
				WeightKg: exercise.WeightKg,
				Notes:    exercise.Notes,
			})
		}
		result.Content.Days = append(result.Content.Days, convertedDay)
	}
	return result, nil
}

func stripJSONFence(raw string) string {
	raw = strings.TrimSpace(raw)
	if strings.HasPrefix(raw, "```") {
		raw = strings.TrimPrefix(raw, "```json")
		raw = strings.TrimPrefix(raw, "```JSON")
		raw = strings.TrimPrefix(raw, "```")
		raw = strings.TrimSuffix(strings.TrimSpace(raw), "```")
	}
	return strings.TrimSpace(raw)
}
