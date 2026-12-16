package db

import (
	"context"
	"database/sql"
	"errors"
	"time"
)

var ErrBluePcapRequestUnavailable = errors.New("blue pcap request is unavailable")

type BluePcapRequest struct {
	ID          int64      `json:"id"`
	AssetID     int64      `json:"asset_id"`
	CaseID      *int64     `json:"case_id,omitempty"`
	StartAt     time.Time  `json:"start_at"`
	EndAt       time.Time  `json:"end_at"`
	Status      string     `json:"status"`
	CreatedAt   time.Time  `json:"created_at"`
	FulfilledAt *time.Time `json:"fulfilled_at,omitempty"`
}

type BluePcapFile struct {
	ID        int64     `json:"id"`
	RequestID int64     `json:"request_id"`
	AssetID   int64     `json:"asset_id"`
	CaseID    *int64    `json:"case_id,omitempty"`
	StartAt   time.Time `json:"start_at"`
	EndAt     time.Time `json:"end_at"`
	Size      int64     `json:"size"`
	SHA256    string    `json:"sha256"`
	Path      string    `json:"-"`
	CreatedAt time.Time `json:"created_at"`
}

const bluePcapRequestColumns = `id,asset_id,case_id,start_at,end_at,status,created_at,fulfilled_at`
const bluePcapFileColumns = `id,request_id,asset_id,case_id,start_at,end_at,size,sha256,path,created_at`

func scanBluePcapRequest(row blueRow) (*BluePcapRequest, error) {
	item := &BluePcapRequest{}
	var caseID sql.NullInt64
	var fulfilled sql.NullTime
	if err := row.Scan(&item.ID, &item.AssetID, &caseID, &item.StartAt, &item.EndAt,
		&item.Status, &item.CreatedAt, &fulfilled); err != nil {
		return nil, err
	}
	if caseID.Valid {
		item.CaseID = &caseID.Int64
	}
	if fulfilled.Valid {
		item.FulfilledAt = &fulfilled.Time
	}
	return item, nil
}

func scanBluePcapFile(row blueRow) (*BluePcapFile, error) {
	item := &BluePcapFile{}
	var caseID sql.NullInt64
	if err := row.Scan(&item.ID, &item.RequestID, &item.AssetID, &caseID, &item.StartAt,
		&item.EndAt, &item.Size, &item.SHA256, &item.Path, &item.CreatedAt); err != nil {
		return nil, err
	}
	if caseID.Valid {
		item.CaseID = &caseID.Int64
	}
	return item, nil
}

func (d *DB) CreateBluePcapRequest(ctx context.Context, assetID int64, caseID *int64, startAt, endAt time.Time) (*BluePcapRequest, error) {
	item, err := scanBluePcapRequest(d.QueryRowContext(ctx, `INSERT INTO blue_pcap_requests(asset_id,case_id,start_at,end_at)
		SELECT a.id,$2,$3,$4 FROM blue_assets a
		WHERE a.id=$1 AND a.status='active'
		  AND ($2::bigint IS NULL OR EXISTS (SELECT 1 FROM blue_cases c WHERE c.id=$2))
		RETURNING `+bluePcapRequestColumns, assetID, caseID, startAt, endAt))
	if errors.Is(err, sql.ErrNoRows) {
		return nil, ErrBluePcapRequestUnavailable
	}
	return item, err
}

func (d *DB) ListPendingBluePcapRequests(ctx context.Context, assetID int64) ([]BluePcapRequest, error) {
	// Windows older than the configured ring cannot be fulfilled. Expiring them
	// keeps collectors from retrying an impossible extraction forever.
	if _, err := d.ExecContext(ctx, `UPDATE blue_pcap_requests SET status='expired'
		WHERE asset_id=$1 AND status='pending' AND end_at < now()-interval '24 hours'`, assetID); err != nil {
		return nil, err
	}
	rows, err := d.QueryContext(ctx, `SELECT `+bluePcapRequestColumns+` FROM blue_pcap_requests
		WHERE asset_id=$1 AND status='pending' ORDER BY created_at,id LIMIT 20`, assetID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []BluePcapRequest{}
	for rows.Next() {
		item, err := scanBluePcapRequest(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, *item)
	}
	return out, rows.Err()
}

func (d *DB) ListBluePcapFiles(ctx context.Context, assetID int64, caseID *int64) ([]BluePcapFile, error) {
	rows, err := d.QueryContext(ctx, `SELECT `+bluePcapFileColumns+` FROM blue_pcap_files
		WHERE ($1::bigint=0 OR asset_id=$1) AND ($2::bigint IS NULL OR case_id=$2)
		ORDER BY created_at DESC,id DESC LIMIT 200`, assetID, caseID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []BluePcapFile{}
	for rows.Next() {
		item, err := scanBluePcapFile(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, *item)
	}
	return out, rows.Err()
}

func (d *DB) GetBluePcapFile(ctx context.Context, id int64) (*BluePcapFile, error) {
	item, err := scanBluePcapFile(d.QueryRowContext(ctx, `SELECT `+bluePcapFileColumns+` FROM blue_pcap_files WHERE id=$1`, id))
	if errors.Is(err, sql.ErrNoRows) {
		return nil, nil
	}
	return item, err
}

// FulfillBluePcapRequest makes the one-upload rule and the request/file link
// atomic. The caller owns removing the already-written file if this fails.
func (d *DB) FulfillBluePcapRequest(ctx context.Context, requestID, assetID int64, startAt, endAt time.Time, size int64, sha256, path string) (*BluePcapFile, error) {
	tx, err := d.BeginTx(ctx, nil)
	if err != nil {
		return nil, err
	}
	defer tx.Rollback()
	var caseID sql.NullInt64
	var requestedStart, requestedEnd time.Time
	if err = tx.QueryRowContext(ctx, `SELECT case_id,start_at,end_at FROM blue_pcap_requests
		WHERE id=$1 AND asset_id=$2 AND status='pending' FOR UPDATE`, requestID, assetID).
		Scan(&caseID, &requestedStart, &requestedEnd); errors.Is(err, sql.ErrNoRows) {
		return nil, ErrBluePcapRequestUnavailable
	}
	if err != nil {
		return nil, err
	}
	if startAt.Before(requestedStart) || endAt.After(requestedEnd) || !endAt.After(startAt) {
		return nil, ErrBluePcapRequestUnavailable
	}
	item, err := scanBluePcapFile(tx.QueryRowContext(ctx, `INSERT INTO blue_pcap_files
		(request_id,asset_id,case_id,start_at,end_at,size,sha256,path)
		VALUES ($1,$2,$3,$4,$5,$6,$7,$8) RETURNING `+bluePcapFileColumns,
		requestID, assetID, caseID, startAt, endAt, size, sha256, path))
	if err != nil {
		return nil, err
	}
	if _, err = tx.ExecContext(ctx, `UPDATE blue_pcap_requests SET status='uploaded',fulfilled_at=now() WHERE id=$1`, requestID); err != nil {
		return nil, err
	}
	if err = tx.Commit(); err != nil {
		return nil, err
	}
	return item, nil
}
