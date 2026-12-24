package data

import (
	"context"
	stdsql "database/sql"
	"fmt"
	"testing"
	"time"

	"github.com/xgbt/jade/internal/biz"
	"github.com/xgbt/jade/internal/data/ent"

	"entgo.io/ent/dialect"
	entsql "entgo.io/ent/dialect/sql"
	"github.com/google/uuid"
	_ "modernc.org/sqlite"
)

func newFitnessTestData(t *testing.T) (*Data, *stdsql.DB) {
	t.Helper()
	dsn := fmt.Sprintf("file:jade-data-test-%d?mode=memory&cache=shared&_pragma=foreign_keys(1)", time.Now().UnixNano())
	sqlDB, err := stdsql.Open("sqlite", dsn)
	if err != nil {
		t.Fatalf("open sqlite: %v", err)
	}
	client := ent.NewClient(ent.Driver(entsql.OpenDB(dialect.SQLite, sqlDB)))
	t.Cleanup(func() {
		_ = client.Close()
	})
	if err := client.Schema.Create(context.Background()); err != nil {
		t.Fatalf("create schema: %v", err)
	}
	return &Data{db: client}, sqlDB
}

func TestSchemaHasOnlyFourCoreTables(t *testing.T) {
	_, sqlDB := newFitnessTestData(t)

	rows, err := sqlDB.Query(`SELECT name FROM sqlite_master WHERE type = 'table' AND name NOT LIKE 'sqlite_%' ORDER BY name`)
	if err != nil {
		t.Fatalf("query sqlite_master: %v", err)
	}
	defer rows.Close()

	var tables []string
	for rows.Next() {
		var name string
		if err := rows.Scan(&name); err != nil {
			t.Fatalf("scan table: %v", err)
		}
		tables = append(tables, name)
	}
	want := []string{"chat_messages", "training_plans", "user_profile", "workout_logs"}
	if len(tables) != len(want) {
		t.Fatalf("tables = %v, want %v", tables, want)
	}
	for i := range want {
		if tables[i] != want[i] {
			t.Fatalf("tables = %v, want %v", tables, want)
		}
	}
}

func TestFitnessReposCoreLoop(t *testing.T) {
	ctx := context.Background()
	data, _ := newFitnessTestData(t)
	profiles := NewUserProfileRepo(data)
	plans := NewTrainingPlanRepo(data)
	logs := NewWorkoutLogRepo(data)
	chat := NewChatMessageRepo(data)

	if _, err := profiles.FindProfile(ctx); err != biz.ErrProfileNotFound {
		t.Fatalf("FindProfile(empty) error = %v, want ErrProfileNotFound", err)
	}
	createdProfile, err := profiles.SaveProfile(ctx, &biz.UserProfile{
		HeightCM:    175,
		WeightKg:    70,
		Goal:        "增肌增重",
		Equipment:   "哑铃、自重",
		DaysPerWeek: 3,
	})
	if err != nil {
		t.Fatalf("SaveProfile(create) error = %v", err)
	}
	if createdProfile.ID == uuid.Nil {
		t.Fatal("SaveProfile(create) did not assign an id")
	}
	updatedProfile, err := profiles.SaveProfile(ctx, &biz.UserProfile{
		HeightCM:    175,
		WeightKg:    71.5,
		Goal:        "提升力量",
		Equipment:   "杠铃",
		DaysPerWeek: 4,
	})
	if err != nil {
		t.Fatalf("SaveProfile(update) error = %v", err)
	}
	if updatedProfile.ID != createdProfile.ID || updatedProfile.WeightKg != 71.5 {
		t.Fatalf("SaveProfile(update) = %+v, want same id and updated weight", updatedProfile)
	}

	planContent := biz.TrainingPlanContent{
		Summary: "测试计划",
		Days: []biz.TrainingPlanDay{{
			Day:   "周一",
			Focus: "下肢",
			Exercises: []biz.TrainingPlanExercise{{
				Name: "哑铃深蹲", Sets: 3, Reps: 10, WeightKg: 12.5, Notes: "慢下",
			}},
		}},
	}
	firstPlan, err := plans.CreateActivePlan(ctx, &biz.TrainingPlan{
		Name: "第一版", Status: biz.TrainingPlanStatusActive, Content: planContent,
	})
	if err != nil {
		t.Fatalf("CreateActivePlan(first) error = %v", err)
	}
	if firstPlan.ID == uuid.Nil || firstPlan.Content.Days[0].Exercises[0].WeightKg != 12.5 {
		t.Fatalf("CreateActivePlan(first) = %+v", firstPlan)
	}
	secondPlan, err := plans.CreateActivePlan(ctx, &biz.TrainingPlan{
		Name: "第二版", Status: biz.TrainingPlanStatusActive, Content: planContent,
	})
	if err != nil {
		t.Fatalf("CreateActivePlan(second) error = %v", err)
	}
	allPlans, err := plans.ListPlans(ctx, 10)
	if err != nil {
		t.Fatalf("ListPlans() error = %v", err)
	}
	if len(allPlans) != 2 || allPlans[0].ID != secondPlan.ID || allPlans[1].Status != biz.TrainingPlanStatusArchived {
		t.Fatalf("ListPlans() = %+v, want new active then archived old", allPlans)
	}
	active, err := plans.FindActivePlan(ctx)
	if err != nil || active.ID != secondPlan.ID {
		t.Fatalf("FindActivePlan() = %+v, %v; want %s", active, err, secondPlan.ID)
	}

	workout, err := logs.CreateWorkoutLog(ctx, &biz.WorkoutLog{
		PlanID: secondPlan.ID, Exercise: "哑铃深蹲", WeightKg: 15, Reps: 10, RPE: 8.5,
	})
	if err != nil {
		t.Fatalf("CreateWorkoutLog() error = %v", err)
	}
	listedLogs, err := logs.ListWorkoutLogs(ctx, &secondPlan.ID, 10)
	if err != nil || len(listedLogs) != 1 || listedLogs[0].ID != workout.ID {
		t.Fatalf("ListWorkoutLogs() = %+v, %v", listedLogs, err)
	}
	if err := logs.DeleteWorkoutLog(ctx, workout.ID); err != nil {
		t.Fatalf("DeleteWorkoutLog() error = %v", err)
	}
	if err := logs.DeleteWorkoutLog(ctx, workout.ID); err != biz.ErrWorkoutNotFound {
		t.Fatalf("DeleteWorkoutLog(twice) error = %v, want ErrWorkoutNotFound", err)
	}

	firstMessage, err := chat.AppendChatMessage(ctx, &biz.ChatMessage{
		SessionID: "default", Role: biz.ChatRoleUser, Content: "你好",
	})
	if err != nil {
		t.Fatalf("AppendChatMessage(user) error = %v", err)
	}
	secondMessage, err := chat.AppendChatMessage(ctx, &biz.ChatMessage{
		SessionID: "default", Role: biz.ChatRoleAssistant, Content: "你好，我是教练",
	})
	if err != nil {
		t.Fatalf("AppendChatMessage(assistant) error = %v", err)
	}
	messages, err := chat.ListChatMessages(ctx, "default", 10)
	if err != nil {
		t.Fatalf("ListChatMessages() error = %v", err)
	}
	if len(messages) != 2 || messages[0].ID != firstMessage.ID || messages[1].ID != secondMessage.ID {
		t.Fatalf("ListChatMessages() = %+v, want chronological order", messages)
	}
}
