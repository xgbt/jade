package biz

import (
	"context"
	"fmt"
	"math"
	"strings"
	"unicode/utf8"

	"github.com/cloudwego/eino/components/model"
	"github.com/cloudwego/eino/schema"
)

type mockChatModel struct{}

func (m *mockChatModel) Generate(
	_ context.Context,
	input []*schema.Message,
	_ ...model.Option,
) (*schema.Message, error) {
	return schema.AssistantMessage(buildMockCoachReply(input), nil), nil
}

func (m *mockChatModel) Stream(
	_ context.Context,
	input []*schema.Message,
	_ ...model.Option,
) (*schema.StreamReader[*schema.Message], error) {
	reply := buildMockCoachReply(input)
	runes := []rune(reply)
	chunks := make([]*schema.Message, 0, (len(runes)+15)/16)
	for len(runes) > 0 {
		size := 16
		if len(runes) < size {
			size = len(runes)
		}
		chunks = append(chunks, schema.AssistantMessage(string(runes[:size]), nil))
		runes = runes[size:]
	}
	return schema.StreamReaderFromArray(chunks), nil
}

func buildMockCoachReply(input []*schema.Message) string {
	var system, user string
	for _, message := range input {
		if message == nil {
			continue
		}
		switch message.Role {
		case schema.System:
			system = message.Content
		case schema.User:
			user = message.Content
		}
	}

	if strings.Contains(system, "暂无训练记录") {
		return fmt.Sprintf("我已经结合你的档案和当前计划完成检查。你还没有可复盘的训练记录，所以这次先不急着加重量。\n\n"+
			"针对你刚才说的「%s」，建议先完成 1-2 周基础训练：每次记录动作、重量、次数和 RPE，RPE 控制在 6-8。等有了至少 3 条记录，我就能按渐进超负荷为你调整下一版计划。", truncateText(user, 60))
	}

	logCount := strings.Count(system, "\n- 20")
	if logCount == 0 {
		logCount = 1
	}
	loadAdvice := "下周优先保持动作质量；如果所有工作组 RPE 都不超过 7，再选择一个复合动作增加 2.5%-5% 重量或每组多做 1 次。"
	if strings.Contains(system, "RPE 9") || strings.Contains(system, "RPE 10") {
		loadAdvice = "近期记录里有 RPE 9-10 的高强度组，下周不要继续叠加重量；先降 5%-10% 负荷或减少一组，把动作质量拉回来。"
	}
	if strings.Contains(system, "RPE 7") || strings.Contains(system, "RPE 8") {
		loadAdvice = "近期 RPE 大多在可控区间，下周可以对主要复合动作增加 2.5kg，或保持重量并每组多做 1 次。"
	}

	return fmt.Sprintf("已完成复盘：我读取到你的身体档案、当前计划和最近 %d 条训练记录。\n\n"+
		"对你提到的「%s」，建议如下：\n"+
		"1. %s\n"+
		"2. 下一次训练继续把动作、重量、次数和 RPE 记完整，重点观察同类动作是否连续两次达到目标次数。\n"+
		"3. 若想整套调整，请到「计划」页点击「重新生成计划」，我会按最新档案与记录生成并保存下一版。",
		logCount, truncateText(user, 60), loadAdvice)
}

func truncateText(s string, maxRunes int) string {
	s = strings.TrimSpace(s)
	if utf8.RuneCountInString(s) <= maxRunes {
		return s
	}
	runes := []rune(s)
	return string(runes[:maxRunes]) + "…"
}

func buildMockPlan(input AgentContext) *GeneratedPlan {
	profile := input.Profile
	if profile == nil {
		profile = &UserProfile{Goal: "提升体能", Equipment: "自重", DaysPerWeek: 3}
	}
	days := profile.DaysPerWeek
	if days < 1 {
		days = 1
	}
	if days > 7 {
		days = 7
	}

	goal := profile.Goal
	sets, reps, weightFactor, intensityNote := planPrescription(goal, input.RecentLogs)
	exercisePool := mockExercisePool(profile.Equipment)
	split := mockDaySplits(days)

	content := TrainingPlanContent{
		Summary: fmt.Sprintf("围绕「%s」安排的 %d 日计划，器械：%s。%s", goal, days, profile.Equipment, intensityNote),
		Days:    make([]TrainingPlanDay, 0, days),
	}
	labels := []string{"周一", "周二", "周三", "周四", "周五", "周六", "周日"}
	for i := 0; i < days; i++ {
		dayLabel := labels[i]
		if days > 4 {
			dayLabel = fmt.Sprintf("训练日 %d", i+1)
		}
		splitInfo := split[i%len(split)]
		day := TrainingPlanDay{
			Day:       dayLabel,
			Focus:     splitInfo.focus,
			Exercises: make([]TrainingPlanExercise, 0, 4),
		}
		for j, name := range exercisePool {
			if j >= 4 {
				break
			}
			weight := 0.0
			if isLoadedExercise(name) && weightFactor > 0 {
				weight = roundToHalf(profile.WeightKg * weightFactor * (1 - float64(j)*0.08))
			}
			day.Exercises = append(day.Exercises, TrainingPlanExercise{
				Name:     name,
				Sets:     sets,
				Reps:     reps,
				WeightKg: weight,
				Notes:    mockExerciseNote(name, goal),
			})
		}
		content.Days = append(content.Days, day)
	}

	return &GeneratedPlan{
		Name:    fmt.Sprintf("%s · %d日训练计划", goal, days),
		Content: content,
	}
}

type mockSplit struct {
	focus string
}

func mockDaySplits(days int) []mockSplit {
	all := []mockSplit{
		{focus: "下肢基础"},
		{focus: "上肢推拉"},
		{focus: "全身综合"},
		{focus: "核心与稳定性"},
		{focus: "下肢力量"},
		{focus: "上肢力量"},
		{focus: "低强度恢复"},
	}
	if days == 3 {
		return []mockSplit{
			{focus: "下肢与核心"},
			{focus: "上肢推拉"},
			{focus: "全身综合"},
		}
	}
	return all[:days]
}

func planPrescription(goal string, logs []*WorkoutLog) (sets, reps int, weightFactor float64, note string) {
	highEffort := false
	for _, log := range logs {
		if log.RPE >= 9 {
			highEffort = true
			break
		}
	}
	if highEffort {
		note = "近期有高 RPE 记录，本周先稳住动作质量，不继续加量。"
	} else if len(logs) == 0 {
		note = "当前记录较少，以建立动作模式和训练习惯为主。"
	} else {
		note = "近期恢复情况可，按双渐进原则逐步增加次数或重量。"
	}

	switch {
	case strings.Contains(goal, "增肌") || strings.Contains(goal, "增重"):
		return 3, 10, 0.28, note
	case strings.Contains(goal, "力量") || strings.Contains(goal, "最大"):
		return 5, 5, 0.45, note
	case strings.Contains(goal, "减脂") || strings.Contains(goal, "塑形"):
		return 3, 14, 0.18, note
	default:
		return 3, 12, 0.20, note
	}
}

func mockExercisePool(equipment string) []string {
	eq := strings.ToLower(equipment)
	switch {
	case strings.Contains(eq, "杠铃"):
		return []string{"杠铃深蹲", "杠铃卧推", "杠铃划船", "罗马尼亚硬拉"}
	case strings.Contains(eq, "哑铃"):
		return []string{"哑铃高脚杯深蹲", "哑铃卧推", "单臂哑铃划船", "哑铃罗马尼亚硬拉"}
	case strings.Contains(eq, "器械") || strings.Contains(eq, "健身房"):
		return []string{"腿举", "坐姿推胸", "高位下拉", "坐姿划船"}
	case strings.Contains(eq, "弹力带"):
		return []string{"弹力带深蹲", "弹力带划船", "弹力带推举", "弹力带硬拉"}
	default:
		return []string{"自重深蹲", "俯卧撑", "臀桥", "平板支撑"}
	}
}

func isLoadedExercise(name string) bool {
	return name != "俯卧撑" && name != "臀桥" && name != "平板支撑" && name != "自重深蹲"
}

func mockExerciseNote(name, goal string) string {
	if name == "平板支撑" {
		return "每组保持 30-45 秒，腰背中立"
	}
	if strings.Contains(goal, "减脂") {
		return "组间休息 45-60 秒，保持动作稳定"
	}
	return "组间休息 90-120 秒，保留 2 次余力"
}

func roundToHalf(v float64) float64 {
	return math.Round(v*2) / 2
}
