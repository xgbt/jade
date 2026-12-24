package data

import (
	"context"
	"encoding/json"
	"encoding/json/jsontext"
	"fmt"
	"time"

	"github.com/xgbt/jade/internal/biz"
	"github.com/xgbt/jade/internal/data/ent"
	"github.com/xgbt/jade/internal/data/ent/chatmessage"
	"github.com/xgbt/jade/internal/data/ent/trainingplan"
	"github.com/xgbt/jade/internal/data/ent/userprofile"
	"github.com/xgbt/jade/internal/data/ent/workoutlog"

	"entgo.io/ent/dialect/sql"
	"github.com/google/uuid"
)

// --- User profile ---

type userProfileRepo struct {
	data *Data
}

// NewUserProfileRepo creates a UserProfileRepo.
func NewUserProfileRepo(data *Data) biz.UserProfileRepo {
	return &userProfileRepo{data: data}
}

func toBizUserProfile(po *ent.UserProfile) *biz.UserProfile {
	if po == nil {
		return nil
	}
	return &biz.UserProfile{
		ID:          po.ID,
		HeightCM:    po.HeightCm,
		WeightKg:    po.WeightKg,
		Goal:        po.Goal,
		Equipment:   po.Equipment,
		DaysPerWeek: po.DaysPerWeek,
	}
}

func (r *userProfileRepo) FindProfile(ctx context.Context) (*biz.UserProfile, error) {
	po, err := r.data.db.UserProfile.Query().
		Order(userprofile.ByID()).
		First(ctx)
	if err != nil {
		if ent.IsNotFound(err) {
			return nil, biz.ErrProfileNotFound
		}
		return nil, err
	}
	return toBizUserProfile(po), nil
}

func (r *userProfileRepo) SaveProfile(ctx context.Context, profile *biz.UserProfile) (*biz.UserProfile, error) {
	if profile == nil {
		return nil, biz.ErrProfileInvalid
	}
	existing, err := r.data.db.UserProfile.Query().
		Order(userprofile.ByID()).
		First(ctx)
	if err == nil {
		po, err := existing.Update().
			SetHeightCm(profile.HeightCM).
			SetWeightKg(profile.WeightKg).
			SetGoal(profile.Goal).
			SetEquipment(profile.Equipment).
			SetDaysPerWeek(profile.DaysPerWeek).
			Save(ctx)
		if err != nil {
			return nil, err
		}
		return toBizUserProfile(po), nil
	}
	if !ent.IsNotFound(err) {
		return nil, err
	}

	po, err := r.data.db.UserProfile.Create().
		SetHeightCm(profile.HeightCM).
		SetWeightKg(profile.WeightKg).
		SetGoal(profile.Goal).
		SetEquipment(profile.Equipment).
		SetDaysPerWeek(profile.DaysPerWeek).
		Save(ctx)
	if err != nil {
		return nil, err
	}
	return toBizUserProfile(po), nil
}

// --- Training plans ---

type trainingPlanRepo struct {
	data *Data
}

// NewTrainingPlanRepo creates a TrainingPlanRepo.
func NewTrainingPlanRepo(data *Data) biz.TrainingPlanRepo {
	return &trainingPlanRepo{data: data}
}

type planJSON struct {
	Summary string        `json:"summary"`
	Days    []planDayJSON `json:"days"`
}

type planDayJSON struct {
	Day       string             `json:"day"`
	Focus     string             `json:"focus"`
	Exercises []planExerciseJSON `json:"exercises"`
}

type planExerciseJSON struct {
	Name     string  `json:"name"`
	Sets     int     `json:"sets"`
	Reps     int     `json:"reps"`
	WeightKg float64 `json:"weight_kg"`
	Notes    string  `json:"notes"`
}

func newPlanJSON(content biz.TrainingPlanContent) (jsontext.Value, error) {
	payload := planJSON{
		Summary: content.Summary,
		Days:    make([]planDayJSON, 0, len(content.Days)),
	}
	for _, day := range content.Days {
		convertedDay := planDayJSON{
			Day:       day.Day,
			Focus:     day.Focus,
			Exercises: make([]planExerciseJSON, 0, len(day.Exercises)),
		}
		for _, exercise := range day.Exercises {
			convertedDay.Exercises = append(convertedDay.Exercises, planExerciseJSON{
				Name:     exercise.Name,
				Sets:     exercise.Sets,
				Reps:     exercise.Reps,
				WeightKg: exercise.WeightKg,
				Notes:    exercise.Notes,
			})
		}
		payload.Days = append(payload.Days, convertedDay)
	}
	raw, err := json.Marshal(payload)
	if err != nil {
		return nil, err
	}
	return jsontext.Value(raw), nil
}

func toBizTrainingPlan(po *ent.TrainingPlan) (*biz.TrainingPlan, error) {
	if po == nil {
		return nil, nil
	}
	var payload planJSON
	if err := json.Unmarshal(po.PlanJSON, &payload); err != nil {
		return nil, fmt.Errorf("decode plan_json for %s: %w", po.ID, err)
	}
	content := biz.TrainingPlanContent{
		Summary: payload.Summary,
		Days:    make([]biz.TrainingPlanDay, 0, len(payload.Days)),
	}
	for _, day := range payload.Days {
		convertedDay := biz.TrainingPlanDay{
			Day:       day.Day,
			Focus:     day.Focus,
			Exercises: make([]biz.TrainingPlanExercise, 0, len(day.Exercises)),
		}
		for _, exercise := range day.Exercises {
			convertedDay.Exercises = append(convertedDay.Exercises, biz.TrainingPlanExercise{
				Name:     exercise.Name,
				Sets:     exercise.Sets,
				Reps:     exercise.Reps,
				WeightKg: exercise.WeightKg,
				Notes:    exercise.Notes,
			})
		}
		content.Days = append(content.Days, convertedDay)
	}
	return &biz.TrainingPlan{
		ID:        po.ID,
		Name:      po.Name,
		Status:    po.Status,
		Content:   content,
		CreatedAt: po.CreatedAt,
	}, nil
}

func (r *trainingPlanRepo) CreateActivePlan(ctx context.Context, plan *biz.TrainingPlan) (*biz.TrainingPlan, error) {
	if plan == nil {
		return nil, biz.ErrPlanInvalid
	}
	payload, err := newPlanJSON(plan.Content)
	if err != nil {
		return nil, err
	}

	tx, err := r.data.db.Tx(ctx)
	if err != nil {
		return nil, err
	}
	committed := false
	defer func() {
		if !committed {
			_ = tx.Rollback()
		}
	}()

	if _, err := tx.TrainingPlan.Update().
		Where(trainingplan.StatusEQ(biz.TrainingPlanStatusActive)).
		SetStatus(biz.TrainingPlanStatusArchived).
		Save(ctx); err != nil {
		return nil, err
	}
	po, err := tx.TrainingPlan.Create().
		SetName(plan.Name).
		SetStatus(biz.TrainingPlanStatusActive).
		SetPlanJSON(payload).
		Save(ctx)
	if err != nil {
		return nil, err
	}
	if err := tx.Commit(); err != nil {
		return nil, err
	}
	committed = true
	return toBizTrainingPlan(po)
}

func (r *trainingPlanRepo) FindPlanByID(ctx context.Context, id uuid.UUID) (*biz.TrainingPlan, error) {
	po, err := r.data.db.TrainingPlan.Get(ctx, id)
	if err != nil {
		if ent.IsNotFound(err) {
			return nil, biz.ErrPlanNotFound
		}
		return nil, err
	}
	return toBizTrainingPlan(po)
}

func (r *trainingPlanRepo) FindActivePlan(ctx context.Context) (*biz.TrainingPlan, error) {
	po, err := r.data.db.TrainingPlan.Query().
		Where(trainingplan.StatusEQ(biz.TrainingPlanStatusActive)).
		Order(trainingplan.ByCreatedAt(sql.OrderDesc()), trainingplan.ByID(sql.OrderDesc())).
		First(ctx)
	if err != nil {
		if ent.IsNotFound(err) {
			return nil, biz.ErrPlanNotFound
		}
		return nil, err
	}
	return toBizTrainingPlan(po)
}

func (r *trainingPlanRepo) ListPlans(ctx context.Context, limit int) ([]*biz.TrainingPlan, error) {
	pos, err := r.data.db.TrainingPlan.Query().
		Order(trainingplan.ByCreatedAt(sql.OrderDesc()), trainingplan.ByID(sql.OrderDesc())).
		Limit(limit).
		All(ctx)
	if err != nil {
		return nil, err
	}
	plans := make([]*biz.TrainingPlan, 0, len(pos))
	for _, po := range pos {
		plan, err := toBizTrainingPlan(po)
		if err != nil {
			return nil, err
		}
		plans = append(plans, plan)
	}
	return plans, nil
}

// --- Workout logs ---

type workoutLogRepo struct {
	data *Data
}

// NewWorkoutLogRepo creates a WorkoutLogRepo.
func NewWorkoutLogRepo(data *Data) biz.WorkoutLogRepo {
	return &workoutLogRepo{data: data}
}

func toBizWorkoutLog(po *ent.WorkoutLog) *biz.WorkoutLog {
	if po == nil {
		return nil
	}
	return &biz.WorkoutLog{
		ID:       po.ID,
		PlanID:   po.PlanID,
		Exercise: po.Exercise,
		WeightKg: po.WeightKg,
		Reps:     po.Reps,
		RPE:      po.Rpe,
		LoggedAt: po.LoggedAt,
	}
}

func (r *workoutLogRepo) CreateWorkoutLog(ctx context.Context, log *biz.WorkoutLog) (*biz.WorkoutLog, error) {
	if log == nil {
		return nil, biz.ErrWorkoutInvalid
	}
	loggedAt := log.LoggedAt
	if loggedAt.IsZero() {
		loggedAt = time.Now()
	}
	po, err := r.data.db.WorkoutLog.Create().
		SetPlanID(log.PlanID).
		SetExercise(log.Exercise).
		SetWeightKg(log.WeightKg).
		SetReps(log.Reps).
		SetRpe(log.RPE).
		SetLoggedAt(loggedAt).
		Save(ctx)
	if err != nil {
		return nil, err
	}
	return toBizWorkoutLog(po), nil
}

func (r *workoutLogRepo) ListWorkoutLogs(ctx context.Context, planID *uuid.UUID, limit int) ([]*biz.WorkoutLog, error) {
	query := r.data.db.WorkoutLog.Query()
	if planID != nil {
		query = query.Where(workoutlog.PlanIDEQ(*planID))
	}
	pos, err := query.
		Order(workoutlog.ByLoggedAt(sql.OrderDesc()), workoutlog.ByID(sql.OrderDesc())).
		Limit(limit).
		All(ctx)
	if err != nil {
		return nil, err
	}
	logs := make([]*biz.WorkoutLog, 0, len(pos))
	for _, po := range pos {
		logs = append(logs, toBizWorkoutLog(po))
	}
	return logs, nil
}

func (r *workoutLogRepo) DeleteWorkoutLog(ctx context.Context, id uuid.UUID) error {
	err := r.data.db.WorkoutLog.DeleteOneID(id).Exec(ctx)
	if err != nil {
		if ent.IsNotFound(err) {
			return biz.ErrWorkoutNotFound
		}
		return err
	}
	return nil
}

// --- Chat messages ---

type chatMessageRepo struct {
	data *Data
}

// NewChatMessageRepo creates a ChatMessageRepo.
func NewChatMessageRepo(data *Data) biz.ChatMessageRepo {
	return &chatMessageRepo{data: data}
}

func toBizChatMessage(po *ent.ChatMessage) *biz.ChatMessage {
	if po == nil {
		return nil
	}
	return &biz.ChatMessage{
		ID:        po.ID,
		SessionID: po.SessionID,
		Role:      po.Role,
		Content:   po.Content,
		CreatedAt: po.CreatedAt,
	}
}

func (r *chatMessageRepo) AppendChatMessage(ctx context.Context, message *biz.ChatMessage) (*biz.ChatMessage, error) {
	if message == nil {
		return nil, biz.ErrChatInvalid
	}
	po, err := r.data.db.ChatMessage.Create().
		SetSessionID(message.SessionID).
		SetRole(message.Role).
		SetContent(message.Content).
		Save(ctx)
	if err != nil {
		return nil, err
	}
	return toBizChatMessage(po), nil
}

func (r *chatMessageRepo) ListChatMessages(ctx context.Context, sessionID string, limit int) ([]*biz.ChatMessage, error) {
	pos, err := r.data.db.ChatMessage.Query().
		Where(chatmessage.SessionIDEQ(sessionID)).
		Order(chatmessage.ByCreatedAt(sql.OrderDesc()), chatmessage.ByID(sql.OrderDesc())).
		Limit(limit).
		All(ctx)
	if err != nil {
		return nil, err
	}
	// Query newest first for the limit, then restore chronological order for
	// prompt injection and display.
	for i, j := 0, len(pos)-1; i < j; i, j = i+1, j-1 {
		pos[i], pos[j] = pos[j], pos[i]
	}
	messages := make([]*biz.ChatMessage, 0, len(pos))
	for _, po := range pos {
		messages = append(messages, toBizChatMessage(po))
	}
	return messages, nil
}
