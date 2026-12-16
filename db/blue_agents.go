package db

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"time"
)

var ErrBlueEnrollmentInvalid = errors.New("blue enrollment token is invalid, expired, or used")
var ErrBlueAgentUnauthorized = errors.New("blue asset agent credential is invalid or revoked")

type BlueEnrollmentToken struct {
	ID        int64     `json:"id"`
	AssetID   int64     `json:"asset_id"`
	ExpiresAt time.Time `json:"expires_at"`
	CreatedAt time.Time `json:"created_at"`
}

type BlueAssetAgent struct {
	ID         int64           `json:"id"`
	AssetID    int64           `json:"asset_id"`
	Status     string          `json:"status"`
	Hostname   string          `json:"hostname"`
	OS         string          `json:"os"`
	Version    string          `json:"version"`
	Interfaces json.RawMessage `json:"interfaces"`
	LastSeenAt *time.Time      `json:"last_seen_at,omitempty"`
	RevokedAt  *time.Time      `json:"revoked_at,omitempty"`
	CreatedAt  time.Time       `json:"created_at"`
	UpdatedAt  time.Time       `json:"updated_at"`
}

type BlueCollectionConfig struct {
	ID         int64           `json:"id"`
	AssetID    int64           `json:"asset_id"`
	Kind       string          `json:"kind"`
	Version    int64           `json:"version"`
	Spec       json.RawMessage `json:"spec"`
	CreatedBy  string          `json:"created_by"`
	ApprovedAt *time.Time      `json:"approved_at,omitempty"`
	CreatedAt  time.Time       `json:"created_at"`
}

const blueAgentColumns = `id,asset_id,status,hostname,os,version,interfaces,last_seen_at,revoked_at,created_at,updated_at`
const blueAgentColumnsQualified = `aa.id,aa.asset_id,aa.status,aa.hostname,aa.os,aa.version,aa.interfaces,aa.last_seen_at,aa.revoked_at,aa.created_at,aa.updated_at`

func scanBlueAgent(row blueRow) (*BlueAssetAgent, error) {
	a := &BlueAssetAgent{}
	var seen, revoked sql.NullTime
	if err := row.Scan(&a.ID, &a.AssetID, &a.Status, &a.Hostname, &a.OS, &a.Version,
		&a.Interfaces, &seen, &revoked, &a.CreatedAt, &a.UpdatedAt); err != nil {
		return nil, err
	}
	if seen.Valid {
		a.LastSeenAt = &seen.Time
	}
	if revoked.Valid {
		a.RevokedAt = &revoked.Time
	}
	return a, nil
}

func (d *DB) CreateBlueEnrollmentToken(ctx context.Context, assetID int64, tokenHash string, expiresAt time.Time) (*BlueEnrollmentToken, error) {
	var out BlueEnrollmentToken
	err := d.QueryRowContext(ctx, `INSERT INTO blue_enrollment_tokens(asset_id,token_hash,expires_at)
		SELECT id,$2,$3 FROM blue_assets WHERE id=$1 AND status='active'
		RETURNING id,asset_id,expires_at,created_at`, assetID, tokenHash, expiresAt).
		Scan(&out.ID, &out.AssetID, &out.ExpiresAt, &out.CreatedAt)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, ErrBlueAssetUnavailable
	}
	return &out, err
}

// EnrollBlueAssetAgent consumes a token and installs/replaces the one agent
// credential for its asset in the same transaction.
func (d *DB) EnrollBlueAssetAgent(ctx context.Context, tokenHash, credentialHash, hostname, osName, version string, interfaces json.RawMessage) (*BlueAssetAgent, error) {
	tx, err := d.BeginTx(ctx, nil)
	if err != nil {
		return nil, err
	}
	defer tx.Rollback()
	var tokenID, assetID int64
	err = tx.QueryRowContext(ctx, `SELECT t.id,t.asset_id FROM blue_enrollment_tokens t
		JOIN blue_assets a ON a.id=t.asset_id AND a.status='active'
		WHERE t.token_hash=$1 AND t.used_at IS NULL AND t.expires_at>now() FOR UPDATE`, tokenHash).Scan(&tokenID, &assetID)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, ErrBlueEnrollmentInvalid
	}
	if err != nil {
		return nil, err
	}
	if _, err = tx.ExecContext(ctx, `UPDATE blue_enrollment_tokens SET used_at=now() WHERE id=$1`, tokenID); err != nil {
		return nil, err
	}
	a, err := scanBlueAgent(tx.QueryRowContext(ctx, `INSERT INTO blue_asset_agents
		(asset_id,credential_hash,status,hostname,os,version,interfaces,last_seen_at,revoked_at)
		VALUES ($1,$2,'active',$3,$4,$5,$6::jsonb,now(),NULL)
		ON CONFLICT (asset_id) DO UPDATE SET credential_hash=EXCLUDED.credential_hash,status='active',
			hostname=EXCLUDED.hostname,os=EXCLUDED.os,version=EXCLUDED.version,
			interfaces=EXCLUDED.interfaces,last_seen_at=now(),revoked_at=NULL
		RETURNING `+blueAgentColumns, assetID, credentialHash, hostname, osName, version, string(interfaces)))
	if err != nil {
		return nil, err
	}
	if err = tx.Commit(); err != nil {
		return nil, err
	}
	return a, nil
}

func (d *DB) GetBlueAssetAgent(ctx context.Context, assetID int64) (*BlueAssetAgent, error) {
	a, err := scanBlueAgent(d.QueryRowContext(ctx, `SELECT `+blueAgentColumns+` FROM blue_asset_agents WHERE asset_id=$1`, assetID))
	if errors.Is(err, sql.ErrNoRows) {
		return nil, nil
	}
	return a, err
}

func (d *DB) AuthenticateBlueAssetAgent(ctx context.Context, credentialHash string) (*BlueAssetAgent, error) {
	a, err := scanBlueAgent(d.QueryRowContext(ctx, `SELECT `+blueAgentColumnsQualified+` FROM blue_asset_agents aa
		JOIN blue_assets ba ON ba.id=aa.asset_id
		WHERE aa.credential_hash=$1 AND aa.status='active' AND aa.revoked_at IS NULL AND ba.status='active'`, credentialHash))
	if errors.Is(err, sql.ErrNoRows) {
		return nil, ErrBlueAgentUnauthorized
	}
	return a, err
}

func (d *DB) HeartbeatBlueAssetAgent(ctx context.Context, agentID int64, hostname, osName, version string, interfaces json.RawMessage) (*BlueAssetAgent, error) {
	a, err := scanBlueAgent(d.QueryRowContext(ctx, `UPDATE blue_asset_agents SET hostname=$2,os=$3,version=$4,
		interfaces=$5::jsonb,last_seen_at=now() WHERE id=$1 AND status='active' RETURNING `+blueAgentColumns,
		agentID, hostname, osName, version, string(interfaces)))
	if errors.Is(err, sql.ErrNoRows) {
		return nil, ErrBlueAgentUnauthorized
	}
	return a, err
}

func (d *DB) RotateBlueAssetAgent(ctx context.Context, assetID int64, credentialHash string) (*BlueAssetAgent, error) {
	a, err := scanBlueAgent(d.QueryRowContext(ctx, `UPDATE blue_asset_agents SET credential_hash=$2,status='active',
		revoked_at=NULL WHERE asset_id=$1 RETURNING `+blueAgentColumns, assetID, credentialHash))
	if errors.Is(err, sql.ErrNoRows) {
		return nil, sql.ErrNoRows
	}
	return a, err
}

func (d *DB) RevokeBlueAssetAgent(ctx context.Context, assetID int64) (bool, error) {
	res, err := d.ExecContext(ctx, `UPDATE blue_asset_agents SET status='revoked',revoked_at=now()
		WHERE asset_id=$1 AND status<>'revoked'`, assetID)
	if err != nil {
		return false, err
	}
	n, err := res.RowsAffected()
	return n > 0, err
}

const blueCollectionConfigColumns = `id,asset_id,kind,version,spec,created_by,approved_at,created_at`

func scanBlueCollectionConfig(row blueRow) (*BlueCollectionConfig, error) {
	c := &BlueCollectionConfig{}
	var approved sql.NullTime
	if err := row.Scan(&c.ID, &c.AssetID, &c.Kind, &c.Version, &c.Spec, &c.CreatedBy, &approved, &c.CreatedAt); err != nil {
		return nil, err
	}
	if approved.Valid {
		c.ApprovedAt = &approved.Time
	}
	return c, nil
}

func (d *DB) PutBlueCollectionConfig(ctx context.Context, assetID int64, kind string, spec json.RawMessage) (*BlueCollectionConfig, error) {
	tx, err := d.BeginTx(ctx, nil)
	if err != nil {
		return nil, err
	}
	defer tx.Rollback()
	var activeID int64
	if err = tx.QueryRowContext(ctx, `SELECT id FROM blue_assets WHERE id=$1 AND status='active' FOR UPDATE`, assetID).Scan(&activeID); errors.Is(err, sql.ErrNoRows) {
		return nil, ErrBlueAssetUnavailable
	}
	if err != nil {
		return nil, err
	}
	c, err := scanBlueCollectionConfig(tx.QueryRowContext(ctx, `INSERT INTO blue_collection_configs
		(asset_id,kind,version,spec,created_by,approved_at)
		SELECT $1,$2,COALESCE(MAX(version),0)+1,$3::jsonb,'human',now()
		FROM blue_collection_configs WHERE asset_id=$1 AND kind=$2 RETURNING `+blueCollectionConfigColumns,
		assetID, kind, string(spec)))
	if err != nil {
		return nil, err
	}
	if err = tx.Commit(); err != nil {
		return nil, err
	}
	return c, nil
}

func (d *DB) GetBlueCollectionConfig(ctx context.Context, assetID int64, kind string) (*BlueCollectionConfig, error) {
	c, err := scanBlueCollectionConfig(d.QueryRowContext(ctx, `SELECT `+blueCollectionConfigColumns+`
		FROM blue_collection_configs WHERE asset_id=$1 AND kind=$2 AND approved_at IS NOT NULL
		ORDER BY version DESC LIMIT 1`, assetID, kind))
	if errors.Is(err, sql.ErrNoRows) {
		return nil, nil
	}
	return c, err
}

func (d *DB) ListBlueCollectionConfigs(ctx context.Context, assetID int64) ([]BlueCollectionConfig, error) {
	rows, err := d.QueryContext(ctx, `SELECT DISTINCT ON (kind) `+blueCollectionConfigColumns+`
		FROM blue_collection_configs WHERE asset_id=$1 AND approved_at IS NOT NULL
		ORDER BY kind,version DESC`, assetID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []BlueCollectionConfig{}
	for rows.Next() {
		c, err := scanBlueCollectionConfig(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, *c)
	}
	return out, rows.Err()
}
