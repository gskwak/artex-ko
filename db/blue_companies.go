package db

import (
	"context"
	"database/sql"
	"errors"
	"net"
	"strings"
	"time"
)

// Blue companies group defensive identities. Their scope is inventory
// classification only; it never grants Red Team execution permission.
type BlueCompany struct {
	ID         int64              `json:"id"`
	Name       string             `json:"name"`
	Scope      []BlueCompanyScope `json:"scope"`
	AssetCount int64              `json:"asset_count"`
	CreatedAt  time.Time          `json:"created_at"`
	UpdatedAt  time.Time          `json:"updated_at"`
}

type BlueCompanyScope struct {
	ID    int64  `json:"id"`
	Kind  string `json:"kind"`
	Value string `json:"value"`
	Raw   string `json:"raw"`
}

var ErrBlueCompanyNotFound = errors.New("blue-team company not found")
var ErrBlueCompanyScopeInvalid = errors.New("invalid blue-team company scope")

func blueCompanyExistsTx(ctx context.Context, tx *sql.Tx, id int64) error {
	var exists bool
	if err := tx.QueryRowContext(ctx, `SELECT EXISTS(SELECT 1 FROM blue_companies WHERE id=$1)`, id).Scan(&exists); err != nil {
		return err
	}
	if !exists {
		return ErrBlueCompanyNotFound
	}
	return nil
}

func blueScopeValue(rule ParsedScope) string {
	switch rule.Kind {
	case "domain":
		return rule.Domain
	case "ip", "cidr":
		return rule.Net
	default:
		return rule.Value
	}
}

func parseBlueScopes(inputs []ScopeInput) ([]ParsedScope, error) {
	if err := ValidateCompanyScopeInputBounds(inputs); err != nil {
		return nil, err
	}
	rules := make([]ParsedScope, 0, len(inputs))
	for _, input := range inputs {
		rule, err := ParseScopeInput(input)
		if err != nil {
			return nil, ErrBlueCompanyScopeInvalid
		}
		if rule.Kind != "domain" && rule.Kind != "ip" && rule.Kind != "cidr" {
			return nil, ErrBlueCompanyScopeInvalid
		}
		rules = append(rules, rule)
	}
	return rules, nil
}

func insertBlueScopesTx(ctx context.Context, tx *sql.Tx, companyID int64, rules []ParsedScope) error {
	for _, rule := range rules {
		if _, err := tx.ExecContext(ctx, `INSERT INTO blue_company_scope(company_id,kind,value,raw)
			VALUES ($1,$2,$3,$4) ON CONFLICT(company_id,kind,value) DO NOTHING`,
			companyID, rule.Kind, blueScopeValue(rule), rule.Raw); err != nil {
			return err
		}
	}
	return nil
}

func (d *DB) ListBlueCompanies(ctx context.Context) ([]BlueCompany, error) {
	rows, err := d.QueryContext(ctx, `SELECT c.id,c.name,c.created_at,c.updated_at,
		(SELECT count(*) FROM blue_assets a WHERE a.company_id=c.id)
		FROM blue_companies c ORDER BY lower(c.name),c.id`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []BlueCompany{}
	for rows.Next() {
		var c BlueCompany
		if err := rows.Scan(&c.ID, &c.Name, &c.CreatedAt, &c.UpdatedAt, &c.AssetCount); err != nil {
			return nil, err
		}
		c.Scope = []BlueCompanyScope{}
		out = append(out, c)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	for i := range out {
		scopeRows, err := d.QueryContext(ctx, `SELECT id,kind,value,raw FROM blue_company_scope WHERE company_id=$1 ORDER BY id`, out[i].ID)
		if err != nil {
			return nil, err
		}
		for scopeRows.Next() {
			var rule BlueCompanyScope
			if err := scopeRows.Scan(&rule.ID, &rule.Kind, &rule.Value, &rule.Raw); err != nil {
				scopeRows.Close()
				return nil, err
			}
			out[i].Scope = append(out[i].Scope, rule)
		}
		if err := scopeRows.Err(); err != nil {
			scopeRows.Close()
			return nil, err
		}
		scopeRows.Close()
	}
	return out, nil
}

func (d *DB) CreateBlueCompany(ctx context.Context, name string, inputs []ScopeInput) (*BlueCompany, error) {
	name = strings.TrimSpace(name)
	if name == "" || len(name) > 200 {
		return nil, ErrBlueCompanyScopeInvalid
	}
	rules, err := parseBlueScopes(inputs)
	if err != nil {
		return nil, err
	}
	tx, err := d.BeginTx(ctx, nil)
	if err != nil {
		return nil, err
	}
	defer tx.Rollback()
	if _, err = tx.ExecContext(ctx, `SELECT pg_advisory_xact_lock(7337741010)`); err != nil {
		return nil, err
	}
	c := &BlueCompany{Name: name, Scope: []BlueCompanyScope{}}
	nkey := strings.ToLower(strings.Join(strings.Fields(name), " "))
	if err = tx.QueryRowContext(ctx, `INSERT INTO blue_companies(name,nkey) VALUES ($1,$2)
		RETURNING id,created_at,updated_at`, name, nkey).Scan(&c.ID, &c.CreatedAt, &c.UpdatedAt); err != nil {
		return nil, err
	}
	if err = insertBlueScopesTx(ctx, tx, c.ID, rules); err != nil {
		return nil, err
	}
	if err = recomputeBlueCompaniesTx(ctx, tx); err != nil {
		return nil, err
	}
	if err = tx.Commit(); err != nil {
		return nil, err
	}
	companies, err := d.ListBlueCompanies(ctx)
	if err != nil {
		return nil, err
	}
	for i := range companies {
		if companies[i].ID == c.ID {
			return &companies[i], nil
		}
	}
	return c, nil
}

func (d *DB) ChangeBlueCompanyScope(ctx context.Context, companyID int64, inputs []ScopeInput, replace bool) error {
	rules, err := parseBlueScopes(inputs)
	if err != nil {
		return err
	}
	tx, err := d.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	if _, err = tx.ExecContext(ctx, `SELECT pg_advisory_xact_lock(7337741010)`); err != nil {
		return err
	}
	if err = blueCompanyExistsTx(ctx, tx, companyID); err != nil {
		return err
	}
	if replace {
		if _, err = tx.ExecContext(ctx, `DELETE FROM blue_company_scope WHERE company_id=$1`, companyID); err != nil {
			return err
		}
	}
	if err = insertBlueScopesTx(ctx, tx, companyID, rules); err != nil {
		return err
	}
	if err = recomputeBlueCompaniesTx(ctx, tx); err != nil {
		return err
	}
	return tx.Commit()
}

func (d *DB) DeleteBlueCompany(ctx context.Context, companyID int64) (bool, error) {
	tx, err := d.BeginTx(ctx, nil)
	if err != nil {
		return false, err
	}
	defer tx.Rollback()
	if _, err = tx.ExecContext(ctx, `SELECT pg_advisory_xact_lock(7337741010)`); err != nil {
		return false, err
	}
	res, err := tx.ExecContext(ctx, `DELETE FROM blue_companies WHERE id=$1`, companyID)
	if err != nil {
		return false, err
	}
	n, err := res.RowsAffected()
	if err != nil {
		return false, err
	}
	if err = recomputeBlueCompaniesTx(ctx, tx); err != nil {
		return false, err
	}
	return n > 0, tx.Commit()
}

func blueScopeMatches(kind, identifier string, rule BlueCompanyScope) bool {
	switch kind {
	case "domain":
		if rule.Kind != "domain" {
			return false
		}
		value := strings.ToLower(strings.TrimSuffix(strings.TrimSpace(identifier), "."))
		return value == rule.Value || strings.HasSuffix(value, "."+rule.Value)
	case "ip":
		if rule.Kind != "ip" && rule.Kind != "cidr" {
			return false
		}
		ip := net.ParseIP(strings.TrimSpace(identifier))
		if ip == nil {
			return false
		}
		_, network, err := net.ParseCIDR(rule.Value)
		return err == nil && network.Contains(ip)
	}
	return false
}

func resolveBlueCompanyFromScopes(kind, identifier string, scopes map[int64][]BlueCompanyScope) *int64 {
	var found *int64
	for companyID, rules := range scopes {
		for _, rule := range rules {
			if blueScopeMatches(kind, identifier, rule) {
				if found != nil && *found != companyID {
					return nil
				}
				id := companyID
				found = &id
				break
			}
		}
	}
	return found
}

func blueScopesTx(ctx context.Context, tx *sql.Tx) (map[int64][]BlueCompanyScope, error) {
	rows, err := tx.QueryContext(ctx, `SELECT company_id,id,kind,value,raw FROM blue_company_scope ORDER BY company_id,id`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := map[int64][]BlueCompanyScope{}
	for rows.Next() {
		var id int64
		var rule BlueCompanyScope
		if err := rows.Scan(&id, &rule.ID, &rule.Kind, &rule.Value, &rule.Raw); err != nil {
			return nil, err
		}
		out[id] = append(out[id], rule)
	}
	return out, rows.Err()
}

func resolveBlueCompanyTx(ctx context.Context, tx *sql.Tx, kind, identifier string) (*int64, error) {
	scopes, err := blueScopesTx(ctx, tx)
	if err != nil {
		return nil, err
	}
	return resolveBlueCompanyFromScopes(kind, identifier, scopes), nil
}

func recomputeBlueCompaniesTx(ctx context.Context, tx *sql.Tx) error {
	scopes, err := blueScopesTx(ctx, tx)
	if err != nil {
		return err
	}
	rows, err := tx.QueryContext(ctx, `SELECT id,kind,identifier FROM blue_assets WHERE company_source='scope'`)
	if err != nil {
		return err
	}
	type candidate struct {
		id        int64
		companyID *int64
	}
	items := []candidate{}
	for rows.Next() {
		var id int64
		var kind, identifier string
		if err := rows.Scan(&id, &kind, &identifier); err != nil {
			rows.Close()
			return err
		}
		items = append(items, candidate{id, resolveBlueCompanyFromScopes(kind, identifier, scopes)})
	}
	if err := rows.Err(); err != nil {
		rows.Close()
		return err
	}
	rows.Close()
	for _, item := range items {
		if _, err := tx.ExecContext(ctx, `UPDATE blue_assets SET company_id=$2 WHERE id=$1 AND company_id IS DISTINCT FROM $2`, item.id, item.companyID); err != nil {
			return err
		}
	}
	return nil
}

func (d *DB) RecomputeBlueAssetCompany(ctx context.Context, assetID int64) error {
	tx, err := d.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	if _, err = tx.ExecContext(ctx, `SELECT pg_advisory_xact_lock(7337741010)`); err != nil {
		return err
	}
	var kind, identifier, source string
	if err = tx.QueryRowContext(ctx, `SELECT kind,identifier,company_source FROM blue_assets WHERE id=$1 FOR UPDATE`, assetID).Scan(&kind, &identifier, &source); err != nil {
		return err
	}
	if source == "scope" {
		companyID, err := resolveBlueCompanyTx(ctx, tx, kind, identifier)
		if err != nil {
			return err
		}
		if _, err = tx.ExecContext(ctx, `UPDATE blue_assets SET company_id=$2 WHERE id=$1 AND company_id IS DISTINCT FROM $2`, assetID, companyID); err != nil {
			return err
		}
	}
	return tx.Commit()
}

func (d *DB) SetBlueAssetCompany(ctx context.Context, assetID int64, companyID *int64) (*BlueAsset, error) {
	tx, err := d.BeginTx(ctx, nil)
	if err != nil {
		return nil, err
	}
	defer tx.Rollback()
	if companyID != nil {
		if err = blueCompanyExistsTx(ctx, tx, *companyID); err != nil {
			return nil, err
		}
	}
	item, err := scanBlueAsset(tx.QueryRowContext(ctx, `UPDATE blue_assets SET company_id=$2,company_source='explicit' WHERE id=$1 RETURNING `+blueAssetColumns, assetID, companyID))
	if err != nil {
		return nil, err
	}
	return item, tx.Commit()
}

func (d *DB) BlueAssetCounts(ctx context.Context, query, status string, companyID *int64) (map[string]int64, int64, error) {
	rows, err := d.QueryContext(ctx, `SELECT kind,count(*) FROM blue_assets WHERE
		($1='' OR strpos(lower(identifier),lower($1))>0 OR strpos(lower(label),lower($1))>0 OR strpos(id::text,$1)>0)
		AND ($2='' OR status=$2) AND ($3::bigint IS NULL OR company_id=$3)
		GROUP BY kind`, strings.TrimSpace(query), status, companyID)
	if err != nil {
		return nil, 0, err
	}
	defer rows.Close()
	counts := map[string]int64{}
	var total int64
	for rows.Next() {
		var kind string
		var n int64
		if err := rows.Scan(&kind, &n); err != nil {
			return nil, 0, err
		}
		counts[kind] = n
		total += n
	}
	return counts, total, rows.Err()
}
