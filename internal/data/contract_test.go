package data

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/xgbt/jade/internal/biz"

	"github.com/google/uuid"
)

// runFitnessRepoContract is the driver-agnostic contract every data repo
// implementation must satisfy. It runs against SQLite today and must keep
// passing unchanged after internal/data switches to PostgreSQL.
func runFitnessRepoContract(t *testing.T, newData func(t *testing.T) *Data) {
	t.Helper()
	ctx := context.Background()
	data := newData(t)

	profiles := NewUserProfileRepo(data)
	plans := NewTrainingPlanRepo(data)
	logs := NewWorkoutLogRepo(data)
	chat := NewChatMessageRepo(data)

	// --- User profile: not found, create, update keeps the id ---
	if _, err := profiles.FindProfile(ctx); !errors.Is(err, biz.ErrProfileNotFound) {
		t.Fatalf("FindProfile(empty) error = %v, want ErrProfileNotFound", err)
	}
	createdProfile, err := profiles.SaveProfile(ctx, &biz.UserProfile{
		HeightCM: 175, WeightKg: 70, Goal: "增肌增重", Equipment: "哑铃、自重", DaysPerWeek: 3,
	})
	if err != nil {
		t.Fatalf("SaveProfile(create) error = %v", err)
	}
	if createdProfile.ID == uuid.Nil {
		t.Fatal("SaveProfile(create) did not assign an id")
	}
	updatedProfile, err := profiles.SaveProfile(ctx, &biz.UserProfile{
		HeightCM: 175, WeightKg: 71.5, Goal: "提升力量", Equipment: "杠铃", DaysPerWeek: 4,
	})
	if err != nil {
		t.Fatalf("SaveProfile(update) error = %v", err)
	}
	if updatedProfile.ID != createdProfile.ID || updatedProfile.WeightKg != 71.5 || updatedProfile.DaysPerWeek != 4 {
		t.Fatalf("SaveProfile(update) = %+v, want same id and updated values", updatedProfile)
	}
	foundProfile, err := profiles.FindProfile(ctx)
	if err != nil || foundProfile.ID != createdProfile.ID || foundProfile.Goal != "提升力量" {
		t.Fatalf("FindProfile() = %+v, %v", foundProfile, err)
	}

	// --- Training plans: missing lookups map to ErrPlanNotFound ---
	if _, err := plans.FindPlanByID(ctx, uuid.New()); !errors.Is(err, biz.ErrPlanNotFound) {
		t.Fatalf("FindPlanByID(missing) error = %v, want ErrPlanNotFound", err)
	}
	if _, err := plans.FindActivePlan(ctx); !errors.Is(err, biz.ErrPlanNotFound) {
		t.Fatalf("FindActivePlan(empty) error = %v, want ErrPlanNotFound", err)
	}

	planOneContent := biz.TrainingPlanContent{
		Summary: "第一版",
		Days: []biz.TrainingPlanDay{{
			Day: "周一", Focus: "下肢",
			Exercises: []biz.TrainingPlanExercise{{Name: "哑铃深蹲", Sets: 3, Reps: 10, WeightKg: 12.5, Notes: "慢下"}},
		}},
	}
	firstPlan, err := plans.CreateActivePlan(ctx, &biz.TrainingPlan{
		Name: "第一版", Status: biz.TrainingPlanStatusActive, Content: planOneContent,
	})
	if err != nil {
		t.Fatalf("CreateActivePlan(first) error = %v", err)
	}
	if firstPlan.ID == uuid.Nil {
		t.Fatal("CreateActivePlan(first) did not assign an id")
	}
	if got := firstPlan.Content.Days[0].Exercises[0]; got.Name != "哑铃深蹲" || got.WeightKg != 12.5 || got.Notes != "慢下" {
		t.Fatalf("CreateActivePlan(first) exercise = %+v, want JSON content round-tripped", got)
	}

	secondPlan, err := plans.CreateActivePlan(ctx, &biz.TrainingPlan{
		Name: "第二版", Status: biz.TrainingPlanStatusActive, Content: planOneContent,
	})
	if err != nil {
		t.Fatalf("CreateActivePlan(second) error = %v", err)
	}
	allPlans, err := plans.ListPlans(ctx, 10)
	if err != nil {
		t.Fatalf("ListPlans() error = %v", err)
	}
	if len(allPlans) != 2 || allPlans[0].ID != secondPlan.ID || allPlans[0].Status != biz.TrainingPlanStatusActive ||
		allPlans[1].ID != firstPlan.ID || allPlans[1].Status != biz.TrainingPlanStatusArchived {
		t.Fatalf("ListPlans() = %+v, want new active then archived old", allPlans)
	}
	limitedPlans, err := plans.ListPlans(ctx, 1)
	if err != nil || len(limitedPlans) != 1 || limitedPlans[0].ID != secondPlan.ID {
		t.Fatalf("ListPlans(limit 1) = %+v, %v", limitedPlans, err)
	}
	active, err := plans.FindActivePlan(ctx)
	if err != nil || active.ID != secondPlan.ID {
		t.Fatalf("FindActivePlan() = %+v, %v; want %s", active, err, secondPlan.ID)
	}
	byID, err := plans.FindPlanByID(ctx, secondPlan.ID)
	if err != nil || byID.Name != "第二版" || len(byID.Content.Days) != 1 {
		t.Fatalf("FindPlanByID() = %+v, %v", byID, err)
	}

	// --- Workout logs: newest first, filter by plan, limit, delete mapping ---
	base := time.Date(2026, 12, 20, 10, 0, 0, 0, time.UTC)
	olderLog, err := logs.CreateWorkoutLog(ctx, &biz.WorkoutLog{
		PlanID: secondPlan.ID, Exercise: "哑铃深蹲", WeightKg: 15, Reps: 10, RPE: 8.5, LoggedAt: base,
	})
	if err != nil {
		t.Fatalf("CreateWorkoutLog(older) error = %v", err)
	}
	newerLog, err := logs.CreateWorkoutLog(ctx, &biz.WorkoutLog{
		PlanID: secondPlan.ID, Exercise: "卧推", WeightKg: 40, Reps: 8, RPE: 7.5, LoggedAt: base.Add(time.Hour),
	})
	if err != nil {
		t.Fatalf("CreateWorkoutLog(newer) error = %v", err)
	}
	otherPlanLog, err := logs.CreateWorkoutLog(ctx, &biz.WorkoutLog{
		PlanID: firstPlan.ID, Exercise: "划船", WeightKg: 30, Reps: 12, RPE: 7, LoggedAt: base.Add(2 * time.Hour),
	})
	if err != nil {
		t.Fatalf("CreateWorkoutLog(other plan) error = %v", err)
	}

	allLogs, err := logs.ListWorkoutLogs(ctx, nil, 10)
	if err != nil {
		t.Fatalf("ListWorkoutLogs() error = %v", err)
	}
	if len(allLogs) != 3 || allLogs[0].ID != otherPlanLog.ID || allLogs[1].ID != newerLog.ID || allLogs[2].ID != olderLog.ID {
		t.Fatalf("ListWorkoutLogs() = %+v, want newest first", allLogs)
	}
	if allLogs[1].LoggedAt.IsZero() || !allLogs[1].LoggedAt.Equal(newerLog.LoggedAt) {
		t.Fatalf("ListWorkoutLogs() LoggedAt = %v, want %v", allLogs[1].LoggedAt, newerLog.LoggedAt)
	}
	planLogs, err := logs.ListWorkoutLogs(ctx, &secondPlan.ID, 10)
	if err != nil || len(planLogs) != 2 {
		t.Fatalf("ListWorkoutLogs(plan filter) = %+v, %v", planLogs, err)
	}
	for _, log := range planLogs {
		if log.PlanID != secondPlan.ID {
			t.Fatalf("ListWorkoutLogs(plan filter) leaked plan %s", log.PlanID)
		}
	}
	limitedLogs, err := logs.ListWorkoutLogs(ctx, nil, 1)
	if err != nil || len(limitedLogs) != 1 || limitedLogs[0].ID != otherPlanLog.ID {
		t.Fatalf("ListWorkoutLogs(limit 1) = %+v, %v", limitedLogs, err)
	}

	if err := logs.DeleteWorkoutLog(ctx, newerLog.ID); err != nil {
		t.Fatalf("DeleteWorkoutLog() error = %v", err)
	}
	if err := logs.DeleteWorkoutLog(ctx, newerLog.ID); !errors.Is(err, biz.ErrWorkoutNotFound) {
		t.Fatalf("DeleteWorkoutLog(twice) error = %v, want ErrWorkoutNotFound", err)
	}
	remaining, err := logs.ListWorkoutLogs(ctx, nil, 10)
	if err != nil || len(remaining) != 2 {
		t.Fatalf("ListWorkoutLogs(after delete) = %+v, %v", remaining, err)
	}

	// --- Chat: chronological within a session, isolated across sessions, limit keeps latest ---
	var defaultMessages []*biz.ChatMessage
	for _, content := range []string{"第一条", "第二条", "第三条"} {
		message, err := chat.AppendChatMessage(ctx, &biz.ChatMessage{
			SessionID: "default", Role: biz.ChatRoleUser, Content: content,
		})
		if err != nil {
			t.Fatalf("AppendChatMessage(%q) error = %v", content, err)
		}
		defaultMessages = append(defaultMessages, message)
	}
	otherMessage, err := chat.AppendChatMessage(ctx, &biz.ChatMessage{
		SessionID: "other", Role: biz.ChatRoleUser, Content: "别的会话",
	})
	if err != nil {
		t.Fatalf("AppendChatMessage(other) error = %v", err)
	}
	messages, err := chat.ListChatMessages(ctx, "default", 10)
	if err != nil {
		t.Fatalf("ListChatMessages() error = %v", err)
	}
	if len(messages) != 3 {
		t.Fatalf("ListChatMessages() len = %d, want 3: %+v", len(messages), messages)
	}
	for i, want := range defaultMessages {
		if messages[i].ID != want.ID || messages[i].Content != want.Content {
			t.Fatalf("ListChatMessages()[%d] = %+v, want %+v", i, messages[i], *want)
		}
	}
	limitedMessages, err := chat.ListChatMessages(ctx, "default", 2)
	if err != nil || len(limitedMessages) != 2 ||
		limitedMessages[0].Content != "第二条" || limitedMessages[1].Content != "第三条" {
		t.Fatalf("ListChatMessages(limit 2) = %+v, %v, want the latest two in chronological order", limitedMessages, err)
	}
	otherMessages, err := chat.ListChatMessages(ctx, "other", 10)
	if err != nil || len(otherMessages) != 1 || otherMessages[0].ID != otherMessage.ID {
		t.Fatalf("ListChatMessages(other) = %+v, %v", otherMessages, err)
	}
}
