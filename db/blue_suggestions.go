package db

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"time"
)

type BlueSuggestion struct {
	ID                 int64           `json:"id"`
	AssetID            int64           `json:"asset_id"`
	ValidationRunID    *int64          `json:"validation_run_id,omitempty"`
	Kind               string          `json:"kind"`
	Status             string          `json:"status"`
	Draft              json.RawMessage `json:"draft"`
	TestResult         json.RawMessage `json:"test_result"`
	RuleID             *int64          `json:"rule_id,omitempty"`
	CollectionConfigID *int64          `json:"collection_config_id,omitempty"`
	DecisionNote       string          `json:"decision_note"`
	CreatedAt          time.Time       `json:"created_at"`
	DecidedAt          *time.Time      `json:"decided_at,omitempty"`
}

const blueSuggestionColumns = `id,asset_id,validation_run_id,kind,status,draft,test_result,rule_id,collection_config_id,decision_note,created_at,decided_at`

func scanBlueSuggestion(row blueRow) (*BlueSuggestion, error) {
	suggestion := &BlueSuggestion{}
	var validationRunID, ruleID, configID sql.NullInt64
	var decidedAt sql.NullTime
	if err := row.Scan(&suggestion.ID, &suggestion.AssetID, &validationRunID, &suggestion.Kind, &suggestion.Status,
		&suggestion.Draft, &suggestion.TestResult, &ruleID, &configID, &suggestion.DecisionNote,
		&suggestion.CreatedAt, &decidedAt); err != nil {
		return nil, err
	}
	if validationRunID.Valid {
		suggestion.ValidationRunID = &validationRunID.Int64
	}
	if ruleID.Valid {
		suggestion.RuleID = &ruleID.Int64
	}
	if configID.Valid {
		suggestion.CollectionConfigID = &configID.Int64
	}
	if decidedAt.Valid {
		suggestion.DecidedAt = &decidedAt.Time
	}
	return suggestion, nil
}

func (d *DB) CreateBlueSuggestion(ctx context.Context, suggestion BlueSuggestion) (*BlueSuggestion, error) {
	draft, err := blueJSON(suggestion.Draft, "{}")
	if err != nil {
		return nil, err
	}
	testResult, err := blueJSON(suggestion.TestResult, "{}")
	if err != nil {
		return nil, err
	}
	return scanBlueSuggestion(d.QueryRowContext(ctx, `INSERT INTO blue_suggestions
		(asset_id,validation_run_id,kind,status,draft,test_result,rule_id)
		VALUES ($1,$2,$3,'pending',$4::jsonb,$5::jsonb,$6) RETURNING `+blueSuggestionColumns,
		suggestion.AssetID, suggestion.ValidationRunID, suggestion.Kind, draft, testResult, suggestion.RuleID))
}

func (d *DB) GetBlueSuggestion(ctx context.Context, id int64) (*BlueSuggestion, error) {
	suggestion, err := scanBlueSuggestion(d.QueryRowContext(ctx,
		`SELECT `+blueSuggestionColumns+` FROM blue_suggestions WHERE id=$1`, id))
	if errors.Is(err, sql.ErrNoRows) {
		return nil, nil
	}
	return suggestion, err
}

func (d *DB) ListBlueSuggestions(ctx context.Context, assetID int64, limit, offset int) ([]BlueSuggestion, error) {
	rows, err := d.QueryContext(ctx, `SELECT `+blueSuggestionColumns+` FROM blue_suggestions
		WHERE asset_id=$1 ORDER BY created_at DESC,id DESC LIMIT $2 OFFSET $3`,
		assetID, blueLimit(limit), blueOffset(offset))
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []BlueSuggestion{}
	for rows.Next() {
		suggestion, err := scanBlueSuggestion(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, *suggestion)
	}
	return out, rows.Err()
}

func (d *DB) DecideBlueSuggestion(ctx context.Context, id int64, decision, note string) (*BlueSuggestion, error) {
	tx, err := d.BeginTx(ctx, nil)
	if err != nil {
		return nil, err
	}
	defer tx.Rollback()
	suggestion, err := scanBlueSuggestion(tx.QueryRowContext(ctx,
		`SELECT `+blueSuggestionColumns+` FROM blue_suggestions WHERE id=$1 FOR UPDATE`, id))
	if errors.Is(err, sql.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	if suggestion.Status != "pending" {
		return nil, ErrBlueConflict
	}
	if decision != "approved" && decision != "rejected" {
		return nil, errors.New("invalid suggestion decision")
	}
	if suggestion.Kind == "rule" {
		if suggestion.RuleID == nil {
			return nil, errors.New("rule suggestion has no draft rule")
		}
		ruleStatus, enabled := "rejected", false
		if decision == "approved" {
			ruleStatus, enabled = "active", true
		}
		if _, err := tx.ExecContext(ctx, `UPDATE blue_rules SET status=$2,enabled=$3 WHERE id=$1`,
			*suggestion.RuleID, ruleStatus, enabled); err != nil {
			return nil, err
		}
	} else if suggestion.Kind == "filter" && decision == "approved" {
		var draft struct {
			Kind string          `json:"kind"`
			Spec json.RawMessage `json:"spec"`
		}
		if err := json.Unmarshal(suggestion.Draft, &draft); err != nil {
			return nil, err
		}
		var activeID int64
		if err := tx.QueryRowContext(ctx, `SELECT id FROM blue_assets WHERE id=$1 AND status='active' FOR UPDATE`,
			suggestion.AssetID).Scan(&activeID); errors.Is(err, sql.ErrNoRows) {
			return nil, ErrBlueAssetUnavailable
		} else if err != nil {
			return nil, err
		}
		config, err := scanBlueCollectionConfig(tx.QueryRowContext(ctx, `INSERT INTO blue_collection_configs
			(asset_id,kind,version,spec,created_by,approved_at)
			SELECT $1,$2,COALESCE(MAX(version),0)+1,$3::jsonb,'agent-draft',now()
			FROM blue_collection_configs WHERE asset_id=$1 AND kind=$2 RETURNING `+blueCollectionConfigColumns,
			suggestion.AssetID, draft.Kind, string(draft.Spec)))
		if err != nil {
			return nil, err
		}
		suggestion.CollectionConfigID = &config.ID
	}
	suggestion, err = scanBlueSuggestion(tx.QueryRowContext(ctx, `UPDATE blue_suggestions SET
		status=$2,decision_note=$3,collection_config_id=$4,decided_at=now()
		WHERE id=$1 RETURNING `+blueSuggestionColumns,
		id, decision, note, suggestion.CollectionConfigID))
	if err != nil {
		return nil, err
	}
	if err := tx.Commit(); err != nil {
		return nil, err
	}
	return suggestion, nil
}
