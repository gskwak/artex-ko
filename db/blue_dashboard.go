package db

import (
	"context"
	"time"
)

// BlueDashboardStats aggregates only defensive assets and observations.
type BlueDashboardStats struct {
	TaskCount          int64 `json:"task_count"`
	ActiveTasks        int64 `json:"active_task_count"`
	BlockedTasks       int64 `json:"blocked_task_count"`
	CompletedTasks     int64 `json:"completed_task_count"`
	AssetCount         int64 `json:"asset_count"`
	TrafficCount       int64 `json:"traffic_count"`
	OnlinePacketAgents int64 `json:"online_packet_agents"`
	ConfirmedCases     int64 `json:"confirmed_case_count"`
	CriticalCases      int64 `json:"critical_case_count"`
	HighCases          int64 `json:"high_case_count"`
	MediumCases        int64 `json:"medium_case_count"`
	LowCases           int64 `json:"low_case_count"`
	InfoCases          int64 `json:"info_case_count"`
}

func (d *DB) BlueDashboardStats(ctx context.Context) (*BlueDashboardStats, error) {
	stats := &BlueDashboardStats{}
	err := d.QueryRowContext(ctx, `SELECT count(*),
		count(*) FILTER (WHERE status='in_progress'),
		count(*) FILTER (WHERE status='blocked'),
		count(*) FILTER (WHERE status='completed') FROM blue_tasks`).Scan(
		&stats.TaskCount, &stats.ActiveTasks, &stats.BlockedTasks, &stats.CompletedTasks)
	if err != nil {
		return nil, err
	}
	// A case is confirmed only when a triaged alert linked to it is confirmed.
	caseScope := ` FROM blue_cases c WHERE EXISTS (
		SELECT 1 FROM blue_alerts a WHERE a.case_id=c.id AND a.status='confirmed')`
	err = d.QueryRowContext(ctx, `SELECT count(*),
		count(*) FILTER (WHERE c.severity='critical'),
		count(*) FILTER (WHERE c.severity='high'),
		count(*) FILTER (WHERE c.severity='medium'),
		count(*) FILTER (WHERE c.severity='low'),
		count(*) FILTER (WHERE c.severity='info')`+caseScope).Scan(
		&stats.ConfirmedCases, &stats.CriticalCases, &stats.HighCases,
		&stats.MediumCases, &stats.LowCases, &stats.InfoCases)
	if err != nil {
		return nil, err
	}
	err = d.QueryRowContext(ctx, `SELECT
		(SELECT count(*) FROM blue_assets),
		(SELECT count(*)`+blueTrafficFrom+` WHERE `+blueTrafficPredicate+`),
		(SELECT count(*) FROM blue_asset_agents aa WHERE aa.status='active'
			AND aa.last_seen_at >= now() - interval '2 minutes'
			AND EXISTS (SELECT 1 FROM blue_collection_configs c WHERE c.asset_id=aa.asset_id
				AND c.kind='packet' AND c.approved_at IS NOT NULL))`).Scan(
		&stats.AssetCount, &stats.TrafficCount, &stats.OnlinePacketAgents)
	return stats, err
}

type BlueTokenBucket struct {
	ProfileName string `json:"profile_name"`
	Calls       int64  `json:"calls"`
	Input       int64  `json:"input"`
	Output      int64  `json:"output"`
	CacheRead   int64  `json:"cache_read"`
	CacheWrite  int64  `json:"cache_write"`
}

type BlueTokenDay struct {
	BlueTokenBucket
	Date string `json:"date"`
}

type BlueTokenUsage struct {
	ByProfile []BlueTokenBucket `json:"by_profile"`
	Daily     []BlueTokenDay    `json:"daily"`
}

// BlueDashboardTokens uses the same session boundary as Blue LLM records.
// The usage ledger gained session_id in this release; older rows without it
// cannot be attributed safely and are intentionally excluded.
func (d *DB) BlueDashboardTokens(ctx context.Context, source string) (*BlueTokenUsage, error) {
	table := "llm_usage"
	if source == "records" {
		table = "llm_records"
	}
	base := ` FROM ` + table + ` WHERE ` + blueLLMRecordScope
	result := &BlueTokenUsage{ByProfile: []BlueTokenBucket{}, Daily: []BlueTokenDay{}}
	rows, err := d.QueryContext(ctx, `SELECT COALESCE(profile_name,''), count(*),
		COALESCE(sum(input_tokens),0), COALESCE(sum(output_tokens),0),
		COALESCE(sum(cache_read),0), COALESCE(sum(cache_write),0)`+base+
		` GROUP BY COALESCE(profile_name,'') ORDER BY COALESCE(profile_name,'')`)
	if err != nil {
		return nil, err
	}
	for rows.Next() {
		var bucket BlueTokenBucket
		if err = rows.Scan(&bucket.ProfileName, &bucket.Calls, &bucket.Input,
			&bucket.Output, &bucket.CacheRead, &bucket.CacheWrite); err != nil {
			rows.Close()
			return nil, err
		}
		result.ByProfile = append(result.ByProfile, bucket)
	}
	err = rows.Err()
	rows.Close()
	if err != nil {
		return nil, err
	}
	rows, err = d.QueryContext(ctx, `SELECT date(ts AT TIME ZONE 'UTC'), COALESCE(profile_name,''), count(*),
		COALESCE(sum(input_tokens),0), COALESCE(sum(output_tokens),0),
		COALESCE(sum(cache_read),0), COALESCE(sum(cache_write),0)`+base+
		` AND ts >= now() - interval '365 days' GROUP BY date(ts AT TIME ZONE 'UTC'), COALESCE(profile_name,'')
		ORDER BY date(ts AT TIME ZONE 'UTC'), COALESCE(profile_name,'')`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	for rows.Next() {
		var day BlueTokenDay
		var date time.Time
		if err = rows.Scan(&date, &day.ProfileName, &day.Calls, &day.Input,
			&day.Output, &day.CacheRead, &day.CacheWrite); err != nil {
			return nil, err
		}
		day.Date = date.Format("2006-01-02")
		result.Daily = append(result.Daily, day)
	}
	return result, rows.Err()
}
