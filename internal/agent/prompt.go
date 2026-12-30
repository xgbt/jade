package agent

import (
	"fmt"
	"strings"

	"github.com/xgbt/spotter/internal/biz"

	"github.com/cloudwego/eino/schema"
)

// coachInstruction 中的 {Profile} / {Plan} / {Logs} 占位符由 adk.WithSessionValues 注入。
const coachInstruction = `你是 Spotter 的 AI 健身教练，负责基于用户档案、当前训练计划和近期训练记录给出安全、可执行的建议。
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

// planJSONSchema 与 biz.PlanSpec.Validate 约束保持一致（字段、天数 1-7、组数 1-10、次数 1-100、重量 0-500）。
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

const planSystemInstruction = planInstruction + "\n\n必须严格符合以下 JSON Schema：\n" + planJSONSchema

func formatProfileForPrompt(profile *biz.UserProfile) string {
	if profile == nil {
		return "未创建"
	}
	return fmt.Sprintf("身高 %.1fcm，体重 %.1fkg，目标：%s，可用器械：%s，每周训练 %d 天",
		profile.HeightCM, profile.WeightKg, profile.Goal, profile.Equipment, profile.DaysPerWeek)
}

func formatPlanForPrompt(plan *biz.TrainingPlan) string {
	if plan == nil {
		return "暂无训练计划"
	}
	var b strings.Builder
	fmt.Fprintf(&b, "%s（状态：%s）\n", plan.Name, plan.Status)
	if plan.Summary != "" {
		fmt.Fprintf(&b, "摘要：%s\n", plan.Summary)
	}
	for _, day := range plan.Days {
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

func formatLogsForPrompt(logs []*biz.WorkoutLog) string {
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

func formatPlanRequest(input biz.AgentContext) string {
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

// buildChatMessages 将历史消息转换为模型消息；历史末尾没有当前用户输入时补上，避免调用方只传历史时丢问题。
func buildChatMessages(input biz.AgentChatInput) []*schema.Message {
	messages := make([]*schema.Message, 0, len(input.History)+1)
	for _, message := range input.History {
		if message == nil {
			continue
		}
		switch message.Role {
		case biz.ChatRoleUser:
			messages = append(messages, schema.UserMessage(message.Content))
		case biz.ChatRoleAssistant:
			messages = append(messages, schema.AssistantMessage(message.Content, nil))
		}
	}
	last := len(messages) - 1
	if last < 0 || messages[last].Role != schema.User || messages[last].Content != input.UserContent {
		messages = append(messages, schema.UserMessage(input.UserContent))
	}
	return messages
}
