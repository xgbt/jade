package agent

import (
	"context"
	"fmt"
	"strings"

	"github.com/xgbt/jade/internal/biz"
)

const mockChunkRunes = 12

// mockAgent 提供确定性的本地演示实现，让没有外部 API Key 时完整闭环仍可运行。
type mockAgent struct{}

func newMockAgent() biz.Agent {
	return &mockAgent{}
}

func (a *mockAgent) Chat(ctx context.Context, input biz.AgentChatInput, emit func(string) error) (string, error) {
	reply := mockChatReply(input)
	runes := []rune(reply)
	for start := 0; start < len(runes); start += mockChunkRunes {
		if err := ctx.Err(); err != nil {
			return "", err
		}
		end := min(start+mockChunkRunes, len(runes))
		if err := emit(string(runes[start:end])); err != nil {
			return "", err
		}
	}
	return reply, nil
}

func (a *mockAgent) GeneratePlan(_ context.Context, input biz.AgentContext) (*biz.PlanSpec, error) {
	days := 3
	if input.Profile != nil && input.Profile.DaysPerWeek >= 1 && input.Profile.DaysPerWeek <= 7 {
		days = input.Profile.DaysPerWeek
	}
	focuses := []string{"全身激活", "下肢力量", "上肢力量", "核心与有氧", "全身力量", "背部与后链", "恢复与拉伸"}
	planDays := make([]biz.PlanDay, 0, days)
	for i := 0; i < days; i++ {
		planDays = append(planDays, biz.PlanDay{
			Day:   fmt.Sprintf("第%d天", i+1),
			Focus: focuses[i],
			Exercises: []biz.PlanExercise{
				{Name: "深蹲", Sets: 3, Reps: 10, Notes: "保持核心收紧，动作放慢"},
				{Name: "俯卧撑", Sets: 3, Reps: 8, Notes: "可按能力改为跪姿"},
			},
		})
	}
	name := "本地演示计划"
	if input.Profile != nil && strings.TrimSpace(input.Profile.Goal) != "" {
		name = "面向「" + strings.TrimSpace(input.Profile.Goal) + "」的演示计划"
	}
	return &biz.PlanSpec{
		Name:    name,
		Summary: fmt.Sprintf("本地演示模型生成的 %d 天基础计划，实际训练请按体感调整。", days),
		Days:    planDays,
	}, nil
}

func mockChatReply(input biz.AgentChatInput) string {
	var b strings.Builder
	b.WriteString("本地演示模型：")
	if input.Profile != nil {
		fmt.Fprintf(&b, "已读取你的档案（目标：%s，每周训练 %d 天）。", input.Profile.Goal, input.Profile.DaysPerWeek)
	}
	if input.ActivePlan != nil {
		fmt.Fprintf(&b, "当前计划「%s」共 %d 个训练日。", input.ActivePlan.Name, len(input.ActivePlan.Days))
	} else {
		b.WriteString("当前还没有训练计划，可以先在计划页生成一版。")
	}
	if len(input.RecentLogs) > 0 {
		fmt.Fprintf(&b, "最近有 %d 条训练记录，建议保持动作质量并逐步增加负荷。", len(input.RecentLogs))
	} else {
		b.WriteString("还没有训练记录，建议从轻重量建立动作模式开始。")
	}
	fmt.Fprintf(&b, "针对「%s」：按计划循序渐进执行，出现关节刺痛等信号时立即停止并咨询医生。", strings.TrimSpace(input.UserContent))
	return b.String()
}
