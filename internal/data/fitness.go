package data

import (
	"context"
	"encoding/json"
	"encoding/json/jsontext"
	"fmt"
	"slices"

	"github.com/xgbt/spotter/internal/biz"
	"github.com/xgbt/spotter/internal/data/ent"
	"github.com/xgbt/spotter/internal/data/ent/chatmessage"
	"github.com/xgbt/spotter/internal/data/ent/trainingplan"
	"github.com/xgbt/spotter/internal/data/ent/userprofile"
	"github.com/xgbt/spotter/internal/data/ent/workoutlog"

	"entgo.io/ent/dialect/sql"
	"github.com/google/uuid"
	"github.com/samber/lo"
)

// --- 身体档案 ---

type userProfileRepo struct {
	data *Data
}

func NewUserProfileRepo(data *Data) biz.UserProfileRepo {
	return &userProfileRepo{data: data}
}

func toUserProfileDO(po *ent.UserProfile) *biz.UserProfile {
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
	return toUserProfileDO(po), nil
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
		return toUserProfileDO(po), nil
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
	return toUserProfileDO(po), nil
}

// --- 训练计划 ---

type trainingPlanRepo struct {
	data *Data
}

func NewTrainingPlanRepo(data *Data) biz.TrainingPlanRepo {
	return &trainingPlanRepo{data: data}
}

type planContentJSON struct {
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

func toPlanContentJSON(spec biz.PlanSpec) (jsontext.Value, error) {
	payload := planContentJSON{
		Summary: spec.Summary,
		Days:    toPlanDaysJSON(spec.Days),
	}
	raw, err := json.Marshal(payload)
	if err != nil {
		return nil, err
	}
	return jsontext.Value(raw), nil
}

func toPlanDaysJSON(days []biz.PlanDay) []planDayJSON {
	return lo.Map(days, func(day biz.PlanDay, _ int) planDayJSON {
		return planDayJSON{
			Day:       day.Day,
			Focus:     day.Focus,
			Exercises: toPlanExercisesJSON(day.Exercises),
		}
	})
}

func toPlanExercisesJSON(exercises []biz.PlanExercise) []planExerciseJSON {
	return lo.Map(exercises, func(exercise biz.PlanExercise, _ int) planExerciseJSON {
		return planExerciseJSON{
			Name:     exercise.Name,
			Sets:     exercise.Sets,
			Reps:     exercise.Reps,
			WeightKg: exercise.WeightKg,
			Notes:    exercise.Notes,
		}
	})
}

func toPlanSpecDO(name string, payload planContentJSON) biz.PlanSpec {
	return biz.PlanSpec{
		Name:    name,
		Summary: payload.Summary,
		Days:    toPlanDaysDO(payload.Days),
	}
}

func toPlanDaysDO(days []planDayJSON) []biz.PlanDay {
	return lo.Map(days, func(day planDayJSON, _ int) biz.PlanDay {
		return biz.PlanDay{
			Day:       day.Day,
			Focus:     day.Focus,
			Exercises: toPlanExercisesDO(day.Exercises),
		}
	})
}

func toPlanExercisesDO(exercises []planExerciseJSON) []biz.PlanExercise {
	return lo.Map(exercises, func(exercise planExerciseJSON, _ int) biz.PlanExercise {
		return biz.PlanExercise{
			Name:     exercise.Name,
			Sets:     exercise.Sets,
			Reps:     exercise.Reps,
			WeightKg: exercise.WeightKg,
			Notes:    exercise.Notes,
		}
	})
}

func toTrainingPlanDO(po *ent.TrainingPlan) (*biz.TrainingPlan, error) {
	if po == nil {
		return nil, nil
	}
	var payload planContentJSON
	if err := json.Unmarshal(po.PlanJSON, &payload); err != nil {
		return nil, fmt.Errorf("decode plan_json for %s: %w", po.ID, err)
	}
	return &biz.TrainingPlan{
		PlanSpec:  toPlanSpecDO(po.Name, payload),
		ID:        po.ID,
		Status:    po.Status,
		CreatedAt: po.CreatedAt,
	}, nil
}

func (r *trainingPlanRepo) CreateActivePlan(ctx context.Context, plan *biz.TrainingPlan) (*biz.TrainingPlan, error) {
	if plan == nil {
		return nil, biz.ErrPlanInvalid
	}
	payload, err := toPlanContentJSON(plan.PlanSpec)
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
		// 数据库层的 active 唯一索引是最后一道防线：并发写入撞索引时映射为领域冲突。
		if ent.IsConstraintError(err) {
			return nil, biz.ErrPlanConflict
		}
		return nil, err
	}
	if err := tx.Commit(); err != nil {
		return nil, err
	}
	committed = true
	return toTrainingPlanDO(po)
}

func (r *trainingPlanRepo) FindPlanByID(ctx context.Context, id uuid.UUID) (*biz.TrainingPlan, error) {
	po, err := r.data.db.TrainingPlan.Get(ctx, id)
	if err != nil {
		if ent.IsNotFound(err) {
			return nil, biz.ErrPlanNotFound
		}
		return nil, err
	}
	return toTrainingPlanDO(po)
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
	return toTrainingPlanDO(po)
}

func (r *trainingPlanRepo) ListPlans(ctx context.Context, limit int) ([]*biz.TrainingPlan, error) {
	pos, err := r.data.db.TrainingPlan.Query().
		Order(trainingplan.ByCreatedAt(sql.OrderDesc()), trainingplan.ByID(sql.OrderDesc())).
		Limit(limit).
		All(ctx)
	if err != nil {
		return nil, err
	}
	return lo.MapErr(pos, func(po *ent.TrainingPlan, _ int) (*biz.TrainingPlan, error) {
		return toTrainingPlanDO(po)
	})
}

// --- 训练记录 ---

type workoutLogRepo struct {
	data *Data
}

func NewWorkoutLogRepo(data *Data) biz.WorkoutLogRepo {
	return &workoutLogRepo{data: data}
}

func toWorkoutLogDO(po *ent.WorkoutLog) *biz.WorkoutLog {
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

// CreateWorkoutLog 只负责持久化；logged_at 的默认值由 biz 用例统一填充。
func (r *workoutLogRepo) CreateWorkoutLog(ctx context.Context, log *biz.WorkoutLog) (*biz.WorkoutLog, error) {
	if log == nil {
		return nil, biz.ErrWorkoutInvalid
	}
	po, err := r.data.db.WorkoutLog.Create().
		SetPlanID(log.PlanID).
		SetExercise(log.Exercise).
		SetWeightKg(log.WeightKg).
		SetReps(log.Reps).
		SetRpe(log.RPE).
		SetLoggedAt(log.LoggedAt).
		Save(ctx)
	if err != nil {
		return nil, err
	}
	return toWorkoutLogDO(po), nil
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
	return lo.Map(pos, func(po *ent.WorkoutLog, _ int) *biz.WorkoutLog {
		return toWorkoutLogDO(po)
	}), nil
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

// --- 对话消息 ---

type chatMessageRepo struct {
	data *Data
}

func NewChatMessageRepo(data *Data) biz.ChatMessageRepo {
	return &chatMessageRepo{data: data}
}

func toChatMessageDO(po *ent.ChatMessage) *biz.ChatMessage {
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
	return toChatMessageDO(po), nil
}

func (r *chatMessageRepo) DeleteChatMessage(ctx context.Context, id uuid.UUID) error {
	if err := r.data.db.ChatMessage.DeleteOneID(id).Exec(ctx); err != nil && !ent.IsNotFound(err) {
		return err
	}
	return nil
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
	// 先按从新到旧查询以截取最近 N 条，再恢复时间正序，
	// 供提示词注入与前端展示使用。
	slices.Reverse(pos)
	return lo.Map(pos, func(po *ent.ChatMessage, _ int) *biz.ChatMessage {
		return toChatMessageDO(po)
	}), nil
}
