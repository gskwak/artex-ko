package db

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"time"
)

var ErrBlueValidationUnavailable = errors.New("blue validation input is unavailable")

type BlueValidationRun struct {
	ID               int64     `json:"id"`
	AssetID          int64     `json:"asset_id"`
	RedTaskID        int64     `json:"red_task_id"`
	BaselineRunID    *int64    `json:"baseline_run_id,omitempty"`
	StartAt          time.Time `json:"start_at"`
	EndAt            time.Time `json:"end_at"`
	TotalSteps       int       `json:"total_steps"`
	DetectedSteps    int       `json:"detected_steps"`
	CreatedAt        time.Time `json:"created_at"`
	BaselineTotal    *int      `json:"baseline_total_steps,omitempty"`
	BaselineDetected *int      `json:"baseline_detected_steps,omitempty"`
}

type BlueValidationStep struct {
	ID          int64           `json:"id"`
	RunID       int64           `json:"run_id"`
	RedIntentID int64           `json:"red_intent_id"`
	Title       string          `json:"title"`
	StartAt     time.Time       `json:"start_at"`
	EndAt       time.Time       `json:"end_at"`
	Detected    bool            `json:"detected"`
	AlertIDs    json.RawMessage `json:"alert_ids"`
	EventIDs    json.RawMessage `json:"event_ids"`
}

type BlueValidationDetail struct {
	Run   BlueValidationRun    `json:"run"`
	Steps []BlueValidationStep `json:"steps"`
}

const blueValidationRunColumns = `r.id,r.asset_id,r.red_task_id,r.baseline_run_id,r.start_at,r.end_at,r.total_steps,r.detected_steps,r.created_at,
	b.total_steps,b.detected_steps`

func scanBlueValidationRun(row blueRow) (*BlueValidationRun, error) {
	item := &BlueValidationRun{}
	var baselineID sql.NullInt64
	var baselineTotal, baselineDetected sql.NullInt64
	if err := row.Scan(&item.ID, &item.AssetID, &item.RedTaskID, &baselineID, &item.StartAt, &item.EndAt,
		&item.TotalSteps, &item.DetectedSteps, &item.CreatedAt, &baselineTotal, &baselineDetected); err != nil {
		return nil, err
	}
	if baselineID.Valid {
		item.BaselineRunID = &baselineID.Int64
	}
	if baselineTotal.Valid {
		value := int(baselineTotal.Int64)
		item.BaselineTotal = &value
	}
	if baselineDetected.Valid {
		value := int(baselineDetected.Int64)
		item.BaselineDetected = &value
	}
	return item, nil
}

func scanBlueValidationStep(row blueRow) (*BlueValidationStep, error) {
	item := &BlueValidationStep{}
	if err := row.Scan(&item.ID, &item.RunID, &item.RedIntentID, &item.Title, &item.StartAt, &item.EndAt,
		&item.Detected, &item.AlertIDs, &item.EventIDs); err != nil {
		return nil, err
	}
	return item, nil
}

func clipValidationTitle(value string, intentID int64) string {
	if value == "" {
		value = fmt.Sprintf("Intent #%d", intentID)
	}
	runes := []rune(value)
	if len(runes) > 1000 {
		value = string(runes[:1000])
	}
	return value
}

// CreateBlueValidation snapshots terminal intent nodes and alert correlations in
// one transaction. Later Red Team graph edits cannot rewrite historical scores.
func (d *DB) CreateBlueValidation(ctx context.Context, assetID, redTaskID int64, baselineRunID *int64, startAt, endAt time.Time) (*BlueValidationDetail, error) {
	tx, err := d.BeginTx(ctx, nil)
	if err != nil {
		return nil, err
	}
	defer tx.Rollback()
	var explorationID int64
	if err = tx.QueryRowContext(ctx, `SELECT t.exploration_id FROM tasks t
		JOIN blue_assets a ON a.id=$1 AND a.status='active'
		WHERE t.id=$2 AND t.deleted_at IS NULL AND t.archived_at IS NULL
		  AND t.status IN ('done','failed','timeout')`, assetID, redTaskID).Scan(&explorationID); errors.Is(err, sql.ErrNoRows) {
		return nil, ErrBlueValidationUnavailable
	}
	if err != nil {
		return nil, err
	}
	if baselineRunID != nil {
		var exists int64
		if err = tx.QueryRowContext(ctx, `SELECT id FROM blue_validation_runs WHERE id=$1 AND asset_id=$2`, *baselineRunID, assetID).Scan(&exists); errors.Is(err, sql.ErrNoRows) {
			return nil, ErrBlueValidationUnavailable
		}
		if err != nil {
			return nil, err
		}
	}
	type attackStep struct {
		intentID int64
		title    string
		start    time.Time
		end      time.Time
	}
	rows, err := tx.QueryContext(ctx, `SELECT n.id,
		COALESCE(NULLIF(btrim(n.payload->>'summary'),''),NULLIF(btrim(n.payload->>'title'),''),
		         NULLIF(btrim(n.payload->>'description'),''),NULLIF(btrim(n.payload->>'intent'),''),''),
		COALESCE(MIN(a.created_at),n.created_at),COALESCE(MAX(a.created_at),n.completed_at,n.updated_at)
		FROM exploration_nodes n LEFT JOIN activity a
		  ON a.exploration_id=n.exploration_id AND a.node_id=n.id AND a.kind NOT IN ('thinking','usage')
		WHERE n.exploration_id=$1 AND n.kind='intent' AND n.state IN ('done','blocked','exhausted','stopped')
		GROUP BY n.id ORDER BY n.id LIMIT 500`, explorationID)
	if err != nil {
		return nil, err
	}
	steps := []attackStep{}
	for rows.Next() {
		var step attackStep
		if err := rows.Scan(&step.intentID, &step.title, &step.start, &step.end); err != nil {
			rows.Close()
			return nil, err
		}
		if step.start.Before(startAt) {
			step.start = startAt
		}
		if step.end.After(endAt) {
			step.end = endAt
		}
		if step.end.Before(step.start) {
			continue
		}
		step.title = clipValidationTitle(step.title, step.intentID)
		steps = append(steps, step)
	}
	if err := rows.Close(); err != nil {
		return nil, err
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	if len(steps) == 0 {
		return nil, ErrBlueValidationUnavailable
	}
	var runID int64
	if err = tx.QueryRowContext(ctx, `INSERT INTO blue_validation_runs
		(asset_id,red_task_id,baseline_run_id,start_at,end_at) VALUES ($1,$2,$3,$4,$5) RETURNING id`,
		assetID, redTaskID, baselineRunID, startAt, endAt).Scan(&runID); err != nil {
		return nil, err
	}
	detected := 0
	storedSteps := make([]BlueValidationStep, 0, len(steps))
	for _, step := range steps {
		var alertIDs, eventIDs json.RawMessage
		if err = tx.QueryRowContext(ctx, `SELECT
			COALESCE(jsonb_agg(DISTINCT a.id ORDER BY a.id) FILTER (WHERE a.id IS NOT NULL),'[]'::jsonb),
			COALESCE(jsonb_agg(DISTINCT e.id ORDER BY e.id) FILTER (WHERE e.id IS NOT NULL),'[]'::jsonb)
			FROM blue_alerts a JOIN blue_events e ON e.id=a.event_id
			WHERE e.asset_id=$1 AND e.occurred_at BETWEEN $2::timestamptz-interval '30 seconds' AND $3::timestamptz+interval '30 seconds'`,
			assetID, step.start, step.end).Scan(&alertIDs, &eventIDs); err != nil {
			return nil, err
		}
		var ids []int64
		_ = json.Unmarshal(alertIDs, &ids)
		matched := len(ids) != 0
		if matched {
			detected++
		}
		stored, err := scanBlueValidationStep(tx.QueryRowContext(ctx, `INSERT INTO blue_validation_steps
			(run_id,red_intent_id,title,start_at,end_at,detected,alert_ids,event_ids)
			VALUES ($1,$2,$3,$4,$5,$6,$7::jsonb,$8::jsonb)
			RETURNING id,run_id,red_intent_id,title,start_at,end_at,detected,alert_ids,event_ids`,
			runID, step.intentID, step.title, step.start, step.end, matched, string(alertIDs), string(eventIDs)))
		if err != nil {
			return nil, err
		}
		storedSteps = append(storedSteps, *stored)
	}
	if _, err = tx.ExecContext(ctx, `UPDATE blue_validation_runs SET total_steps=$2,detected_steps=$3 WHERE id=$1`, runID, len(steps), detected); err != nil {
		return nil, err
	}
	run, err := scanBlueValidationRun(tx.QueryRowContext(ctx, `SELECT `+blueValidationRunColumns+`
		FROM blue_validation_runs r LEFT JOIN blue_validation_runs b ON b.id=r.baseline_run_id WHERE r.id=$1`, runID))
	if err != nil {
		return nil, err
	}
	if err = tx.Commit(); err != nil {
		return nil, err
	}
	return &BlueValidationDetail{Run: *run, Steps: storedSteps}, nil
}

func (d *DB) ListBlueValidations(ctx context.Context, assetID int64) ([]BlueValidationRun, error) {
	rows, err := d.QueryContext(ctx, `SELECT `+blueValidationRunColumns+` FROM blue_validation_runs r
		LEFT JOIN blue_validation_runs b ON b.id=r.baseline_run_id WHERE r.asset_id=$1
		ORDER BY r.created_at DESC,r.id DESC LIMIT 100`, assetID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []BlueValidationRun{}
	for rows.Next() {
		item, err := scanBlueValidationRun(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, *item)
	}
	return out, rows.Err()
}

func (d *DB) BlueValidationTaskWindow(ctx context.Context, taskID int64) (time.Time, time.Time, error) {
	var startAt, endAt time.Time
	err := d.QueryRowContext(ctx, `SELECT COALESCE(first_run_at,created_at),COALESCE(completed_at,updated_at)
		FROM tasks WHERE id=$1 AND deleted_at IS NULL AND archived_at IS NULL
		AND status IN ('done','failed','timeout')`, taskID).Scan(&startAt, &endAt)
	if errors.Is(err, sql.ErrNoRows) {
		return time.Time{}, time.Time{}, ErrBlueValidationUnavailable
	}
	if err != nil {
		return time.Time{}, time.Time{}, err
	}
	if !endAt.After(startAt) {
		endAt = startAt.Add(time.Second)
	}
	return startAt.UTC(), endAt.UTC(), nil
}

func (d *DB) GetBlueValidation(ctx context.Context, id int64) (*BlueValidationDetail, error) {
	run, err := scanBlueValidationRun(d.QueryRowContext(ctx, `SELECT `+blueValidationRunColumns+` FROM blue_validation_runs r
		LEFT JOIN blue_validation_runs b ON b.id=r.baseline_run_id WHERE r.id=$1`, id))
	if errors.Is(err, sql.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	rows, err := d.QueryContext(ctx, `SELECT id,run_id,red_intent_id,title,start_at,end_at,detected,alert_ids,event_ids
		FROM blue_validation_steps WHERE run_id=$1 ORDER BY red_intent_id`, id)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	steps := []BlueValidationStep{}
	for rows.Next() {
		step, err := scanBlueValidationStep(rows)
		if err != nil {
			return nil, err
		}
		steps = append(steps, *step)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	return &BlueValidationDetail{Run: *run, Steps: steps}, nil
}
