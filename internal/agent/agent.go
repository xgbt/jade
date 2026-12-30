package agent

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"strings"
	"time"

	"github.com/xgbt/spotter/internal/biz"
	"github.com/xgbt/spotter/internal/conf"

	"github.com/cloudwego/eino-ext/components/model/deepseek"
	"github.com/cloudwego/eino/adk"
	"github.com/cloudwego/eino/components/model"
	"github.com/cloudwego/eino/schema"
	"github.com/google/wire"
)

var ProviderSet = wire.NewSet(
	NewFitnessAgent,
	wire.Bind(new(biz.PlanGenerator), new(Agent)),
	wire.Bind(new(biz.Coach), new(Agent)),
)

// Agent 同时实现计划生成与对话两个端口，供 wire 分别绑定到 biz.PlanGenerator 与 biz.Coach。
type Agent interface {
	biz.PlanGenerator
	biz.Coach
}

const (
	aiProviderAuto     = "auto"
	aiProviderDeepSeek = "deepseek"
	aiProviderMock     = "mock"

	defaultDeepSeekBaseURL = "https://api.deepseek.com"
	defaultDeepSeekModel   = "deepseek-flash"
)

type einoFitnessAgent struct {
	runner    *adk.Runner
	chatModel model.BaseChatModel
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
	case aiProviderMock:
		return newMockAgent(), nil
	case aiProviderDeepSeek:
		chatModel, err := newDeepSeekModel(c, false)
		if err != nil {
			return nil, fmt.Errorf("create Eino chat model: %w", err)
		}
		planModel, err := newDeepSeekModel(c, true)
		if err != nil {
			return nil, fmt.Errorf("create Eino plan model: %w", err)
		}
		runner, err := newCoachRunner(chatModel)
		if err != nil {
			return nil, err
		}
		return &einoFitnessAgent{runner: runner, chatModel: planModel}, nil
	default:
		return nil, fmt.Errorf("unsupported AI provider %q", provider)
	}
}

// newCoachRunner 创建一个基于给定 chatModel 的 ADK Runner，用于处理教练对话逻辑。
func newCoachRunner(chatModel model.BaseChatModel) (*adk.Runner, error) {
	coach, err := adk.NewChatModelAgent(context.Background(), &adk.ChatModelAgentConfig{
		Name:          "spotter_fitness_coach",
		Description:   "Profile-aware fitness coach that reviews plans and workout logs.",
		Instruction:   coachInstruction,
		Model:         chatModel,
		MaxIterations: 6,
	})
	if err != nil {
		return nil, fmt.Errorf("create Eino ChatModelAgent: %w", err)
	}
	return adk.NewRunner(context.Background(), adk.RunnerConfig{
		Agent:           coach,
		EnableStreaming: true,
	}), nil
}

// newDeepSeekModel 根据配置创建 DeepSeek ChatModel，structuredPlan 决定是否用于结构化计划生成。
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
		Temperature: temperature,
	}
	if structuredPlan {
		// 非流式计划生成按配置超时；流式对话不设总时长上限（SDK 默认 5 分钟），
		// 避免长回复被总超时截断。
		cfg.Timeout = timeout
	}
	if structuredPlan {
		cfg.ResponseFormatType = deepseek.ResponseFormatTypeJSONObject
	}
	return deepseek.NewChatModel(context.Background(), cfg)
}

// Chat 直接驱动 ADK Runner 并转发流式增量；三路路由与工具编排留到 P2 接入 RAG 时再引入。
func (a *einoFitnessAgent) Chat(
	ctx context.Context,
	input biz.AgentChatInput,
	emit func(string) error,
) (string, error) {
	messages := buildChatMessages(input)
	iterator := a.runner.Run(ctx, messages, adk.WithSessionValues(map[string]any{
		"Profile": formatProfileForPrompt(input.Profile),
		"Plan":    formatPlanForPrompt(input.ActivePlan),
		"Logs":    formatLogsForPrompt(input.RecentLogs),
	}))

	var full strings.Builder
	for {
		event, ok := iterator.Next()
		if !ok {
			break
		}
		if event.Err != nil {
			return "", event.Err
		}
		if event.Output == nil || event.Output.MessageOutput == nil {
			continue
		}
		output := event.Output.MessageOutput
		if output.IsStreaming && output.MessageStream != nil {
			if err := forwardMessageStream(output.MessageStream, emit, &full); err != nil {
				return "", err
			}
			continue
		}
		if output.Message != nil && output.Message.Content != "" {
			if err := emit(output.Message.Content); err != nil {
				return "", err
			}
			full.WriteString(output.Message.Content)
		}
	}
	return strings.TrimSpace(full.String()), nil
}

// forwardMessageStream 转发一条流式消息；emit 失败时关闭流并返回错误。
func forwardMessageStream(
	stream *schema.StreamReader[*schema.Message],
	emit func(string) error,
	full *strings.Builder,
) error {
	defer stream.Close()
	for {
		chunk, err := stream.Recv()
		if err == io.EOF {
			return nil
		}
		if err != nil {
			return err
		}
		if chunk == nil || chunk.Content == "" {
			continue
		}
		if err := emit(chunk.Content); err != nil {
			return err
		}
		full.WriteString(chunk.Content)
	}
}

// GeneratePlan 使用 Eino 结构化输出生成计划；mock 实现见 mock.go。
func (a *einoFitnessAgent) GeneratePlan(ctx context.Context, input biz.AgentContext) (*biz.PlanSpec, error) {
	response, err := a.chatModel.Generate(ctx, []*schema.Message{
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
	return parsed.toPlanSpec(), nil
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

func (p generatedPlanJSON) toPlanSpec() *biz.PlanSpec {
	days := make([]biz.PlanDay, 0, len(p.Days))
	for _, day := range p.Days {
		exercises := make([]biz.PlanExercise, 0, len(day.Exercises))
		for _, exercise := range day.Exercises {
			exercises = append(exercises, biz.PlanExercise{
				Name:     exercise.Name,
				Sets:     exercise.Sets,
				Reps:     exercise.Reps,
				WeightKg: exercise.WeightKg,
				Notes:    exercise.Notes,
			})
		}
		days = append(days, biz.PlanDay{Day: day.Day, Focus: day.Focus, Exercises: exercises})
	}
	return &biz.PlanSpec{Name: p.Name, Summary: p.Summary, Days: days}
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
