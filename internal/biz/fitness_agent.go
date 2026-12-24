package biz

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"strings"
	"time"

	"github.com/xgbt/jade/internal/conf"

	openai "github.com/cloudwego/eino-ext/components/model/openai"
	"github.com/cloudwego/eino/adk"
	"github.com/cloudwego/eino/components/model"
	"github.com/cloudwego/eino/schema"
	"github.com/eino-contrib/jsonschema"
)

const coachInstruction = `你是 Jade 的 AI 健身教练，负责基于用户档案、当前训练计划和近期训练记录给出安全、可执行的建议。
【用户档案】
{Profile}
【当前计划】
{Plan}
【近期训练记录】
{Logs}

工作要求：
1. 回答必须结合上面的档案和训练记录，不要重复询问已经提供的信息。
2. 训练建议要具体到动作、组数、次数、重量或 RPE，并说明渐进超负荷思路。
3. 当用户要求生成或大幅调整整套计划时，提示他点击「计划」页的「重新生成计划」，该操作会用结构化输出生成并保存新计划。
4. 出现胸痛、眩晕、明显关节刺痛等信号时，优先建议停止训练并咨询医生。
5. 使用简洁中文，先给结论，再给 2-4 条可执行建议。`

const planInstruction = `你是专业体能教练。请根据用户档案、当前计划和近期训练记录，生成一份安全、循序渐进、可执行的每周训练计划。
只输出符合 JSON Schema 的 JSON，不要输出 Markdown 代码块或额外说明。
计划必须覆盖用户要求的每周训练天数，动作必须符合其可用器械；体重或力量不足时把 weight_kg 设为 0 或保守重量。
若近期记录显示 RPE 较高，应控制负荷增量；若记录很少，则以建立动作模式和训练习惯为主。`

const planJSONSchema = `{
  "type": "object",
  "additionalProperties": false,
  "properties": {
    "name": {"type": "string"},
    "summary": {"type": "string"},
    "days": {
      "type": "array",
      "minItems": 1,
      "maxItems": 7,
      "items": {
        "type": "object",
        "additionalProperties": false,
        "properties": {
          "day": {"type": "string"},
          "focus": {"type": "string"},
          "exercises": {
            "type": "array",
            "minItems": 1,
            "items": {
              "type": "object",
              "additionalProperties": false,
              "properties": {
                "name": {"type": "string"},
                "sets": {"type": "integer"},
                "reps": {"type": "integer"},
                "weight_kg": {"type": "number"},
                "notes": {"type": "string"}
              },
              "required": ["name", "sets", "reps", "weight_kg", "notes"]
            }
          }
        },
        "required": ["day", "focus", "exercises"]
      }
    }
  },
  "required": ["name", "summary", "days"]
}`

type einoFitnessAgent struct {
	runner    *adk.Runner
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

// NewFitnessAgent creates the Eino-backed coaching Agent. Provider=auto uses
// OpenAI when an API key is configured and otherwise runs a deterministic local
// model so the complete product loop works without external credentials.
func NewFitnessAgent(c *conf.AI) (Agent, error) {
	if c == nil {
		c = &conf.AI{}
	}

	provider := strings.ToLower(strings.TrimSpace(c.GetProvider()))
	if provider == "" || provider == "auto" {
		if strings.TrimSpace(c.GetApiKey()) == "" {
			provider = "mock"
		} else {
			provider = "openai"
		}
	}

	switch provider {
	case "mock":
		chatModel := &mockChatModel{}
		runner, err := newCoachRunner(chatModel)
		if err != nil {
			return nil, err
		}
		return &einoFitnessAgent{runner: runner, mock: true}, nil

	case "openai":
		chatModel, err := newOpenAIModel(c, false)
		if err != nil {
			return nil, fmt.Errorf("create Eino chat model: %w", err)
		}
		planModel, err := newOpenAIModel(c, true)
		if err != nil {
			return nil, fmt.Errorf("create Eino plan model: %w", err)
		}
		runner, err := newCoachRunner(chatModel)
		if err != nil {
			return nil, err
		}
		return &einoFitnessAgent{runner: runner, planModel: planModel}, nil

	default:
		return nil, fmt.Errorf("unsupported AI provider %q", provider)
	}
}

func newCoachRunner(chatModel model.BaseChatModel) (*adk.Runner, error) {
	agent, err := adk.NewChatModelAgent(context.Background(), &adk.ChatModelAgentConfig{
		Name:          "jade_fitness_coach",
		Description:   "Profile-aware fitness coach that reviews plans and workout logs.",
		Instruction:   coachInstruction,
		Model:         chatModel,
		MaxIterations: 6,
	})
	if err != nil {
		return nil, fmt.Errorf("create Eino ChatModelAgent: %w", err)
	}
	return adk.NewRunner(context.Background(), adk.RunnerConfig{
		Agent:           agent,
		EnableStreaming: true,
	}), nil
}

func newOpenAIModel(c *conf.AI, structuredPlan bool) (model.BaseChatModel, error) {
	timeout := 60 * time.Second
	if c.GetTimeout() != nil {
		timeout = c.GetTimeout().AsDuration()
	}
	temperature := c.GetTemperature()
	if temperature == 0 {
		temperature = 0.35
	}

	chatModelName := strings.TrimSpace(c.GetChatModel())
	if chatModelName == "" {
		chatModelName = "gpt-4o-mini"
	}
	modelName := chatModelName
	if structuredPlan {
		if configured := strings.TrimSpace(c.GetPlanModel()); configured != "" {
			modelName = configured
		}
	}

	cfg := &openai.ChatModelConfig{
		APIKey:      c.GetApiKey(),
		BaseURL:     strings.TrimSpace(c.GetBaseUrl()),
		Model:       modelName,
		Timeout:     timeout,
		Temperature: &temperature,
	}
	if structuredPlan {
		var planSchema jsonschema.Schema
		if err := json.Unmarshal([]byte(planJSONSchema), &planSchema); err != nil {
			return nil, fmt.Errorf("parse plan JSON schema: %w", err)
		}
		cfg.ResponseFormat = &openai.ChatCompletionResponseFormat{
			Type: openai.ChatCompletionResponseFormatTypeJSONSchema,
			JSONSchema: &openai.ChatCompletionResponseFormatJSONSchema{
				Name:        "training_plan",
				Description: "A weekly training plan generated for the user.",
				Strict:      false,
				JSONSchema:  &planSchema,
			},
		}
	}
	return openai.NewChatModel(context.Background(), cfg)
}

// Chat streams an Eino ADK run and returns the complete assistant text.
func (a *einoFitnessAgent) Chat(
	ctx context.Context,
	input AgentChatInput,
	emit func(string) error,
) (string, error) {
	messages := make([]*schema.Message, 0, len(input.History))
	for _, message := range input.History {
		switch message.Role {
		case ChatRoleUser:
			messages = append(messages, schema.UserMessage(message.Content))
		case ChatRoleAssistant:
			messages = append(messages, schema.AssistantMessage(message.Content, nil))
		}
	}
	if len(messages) == 0 {
		messages = append(messages, schema.UserMessage(input.UserContent))
	}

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
			text, err := consumeMessageStream(output.MessageStream, emit)
			if err != nil {
				return "", err
			}
			full.WriteString(text)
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

func consumeMessageStream(
	stream *schema.StreamReader[*schema.Message],
	emit func(string) error,
) (string, error) {
	defer stream.Close()
	var text strings.Builder
	for {
		chunk, err := stream.Recv()
		if err == io.EOF {
			break
		}
		if err != nil {
			return "", err
		}
		if chunk == nil || chunk.Content == "" {
			continue
		}
		if err := emit(chunk.Content); err != nil {
			return "", err
		}
		text.WriteString(chunk.Content)
	}
	return text.String(), nil
}

// GeneratePlan uses Eino structured output when a real model is configured.
// Mock mode builds a deterministic plan so local development stays runnable.
func (a *einoFitnessAgent) GeneratePlan(ctx context.Context, input AgentContext) (*GeneratedPlan, error) {
	if a.mock {
		return buildMockPlan(input), nil
	}

	response, err := a.planModel.Generate(ctx, []*schema.Message{
		schema.SystemMessage(planInstruction),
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

func formatProfileForPrompt(profile *UserProfile) string {
	if profile == nil {
		return "未创建"
	}
	return fmt.Sprintf("身高 %.1fcm，体重 %.1fkg，目标：%s，可用器械：%s，每周训练 %d 天",
		profile.HeightCM, profile.WeightKg, profile.Goal, profile.Equipment, profile.DaysPerWeek)
}

func formatPlanForPrompt(plan *TrainingPlan) string {
	if plan == nil {
		return "暂无训练计划"
	}
	var b strings.Builder
	fmt.Fprintf(&b, "%s（状态：%s）\n", plan.Name, plan.Status)
	if plan.Content.Summary != "" {
		fmt.Fprintf(&b, "摘要：%s\n", plan.Content.Summary)
	}
	for _, day := range plan.Content.Days {
		fmt.Fprintf(&b, "- %s %s：", day.Day, day.Focus)
		for i, exercise := range day.Exercises {
			if i > 0 {
				b.WriteString("；")
			}
			fmt.Fprintf(&b, "%s %d组x%d次 %.1fkg", exercise.Name, exercise.Sets, exercise.Reps, exercise.WeightKg)
		}
		b.WriteByte('\n')
	}
	return strings.TrimSpace(b.String())
}

func formatLogsForPrompt(logs []*WorkoutLog) string {
	if len(logs) == 0 {
		return "暂无训练记录"
	}
	var b strings.Builder
	for _, log := range logs {
		fmt.Fprintf(&b, "- %s %s，%.1fkg，%d次，RPE %.1f\n",
			log.LoggedAt.Format("2006-01-02"), log.Exercise, log.WeightKg, log.Reps, log.RPE)
	}
	return strings.TrimSpace(b.String())
}

func formatPlanRequest(input AgentContext) string {
	var b strings.Builder
	b.WriteString("【用户档案】\n")
	b.WriteString(formatProfileForPrompt(input.Profile))
	b.WriteString("\n\n【当前计划】\n")
	b.WriteString(formatPlanForPrompt(input.ActivePlan))
	b.WriteString("\n\n【近期训练记录】\n")
	b.WriteString(formatLogsForPrompt(input.RecentLogs))
	b.WriteString("\n\n请生成下一版训练计划，并给出简短摘要。")
	return b.String()
}
