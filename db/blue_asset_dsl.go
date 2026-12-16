package db

import (
	"context"
	"fmt"
	"strconv"
	"strings"
)

func blueAssetDSLField(field string) bool {
	switch field {
	case "kind", "identifier", "label", "notes", "status", "company", "company_id":
		return true
	}
	return false
}

// Blue asset search shares Red's AND/OR/parenthesis syntax but has its own
// defensive field allowlist and never references Red task or scope columns.
func blueAssetDSLWhere(node *astNode, args *[]any) (string, error) {
	if node == nil {
		return "TRUE", nil
	}
	if node.kind == "and" || node.kind == "or" {
		parts := make([]string, 0, len(node.children))
		for _, child := range node.children {
			part, err := blueAssetDSLWhere(child, args)
			if err != nil {
				return "", err
			}
			parts = append(parts, "("+part+")")
		}
		join := " AND "
		if node.kind == "or" {
			join = " OR "
		}
		return strings.Join(parts, join), nil
	}
	if node.kind != "leaf" || node.expr == nil {
		return "", fmt.Errorf("invalid Blue asset search")
	}
	e := node.expr
	if e.Field == "" {
		*args = append(*args, e.Value)
		p := fmt.Sprintf("$%d", len(*args))
		return "(a.identifier ILIKE '%'||" + p + "||'%' OR a.label ILIKE '%'||" + p + "||'%' OR a.notes ILIKE '%'||" + p + "||'%' OR a.kind ILIKE '%'||" + p + "||'%' OR c.name ILIKE '%'||" + p + "||'%')", nil
	}
	if e.Field == "company_id" {
		if e.Op != "==" && e.Op != "!=" {
			return "", fmt.Errorf("company_id supports == or !=")
		}
		id, err := strconv.ParseInt(e.Value, 10, 64)
		if err != nil || id <= 0 {
			return "", fmt.Errorf("invalid company_id")
		}
		*args = append(*args, id)
		p := fmt.Sprintf("$%d", len(*args))
		if e.Op == "==" {
			return "a.company_id=" + p, nil
		}
		return "a.company_id IS DISTINCT FROM " + p, nil
	}
	cols := map[string]string{"kind": "a.kind", "identifier": "a.identifier", "label": "a.label", "notes": "a.notes", "status": "a.status", "company": "COALESCE(c.name,'')"}
	col, ok := cols[e.Field]
	if !ok {
		return "", fmt.Errorf("unsupported Blue asset field: %s", e.Field)
	}
	if e.Op != "=" && e.Op != "==" && e.Op != "!=" {
		return "", fmt.Errorf("unsupported Blue asset operator: %s", e.Op)
	}
	*args = append(*args, e.Value)
	p := fmt.Sprintf("$%d", len(*args))
	if e.Op == "==" {
		return "lower(" + col + ")=lower(" + p + ")", nil
	}
	if e.Op == "!=" {
		return "" + col + " NOT ILIKE '%'||" + p + "||'%'", nil
	}
	return col + " ILIKE '%'||" + p + "||'%'", nil
}

func ValidateBlueAssetDSL(dsl string) error {
	parsed, err := parseDSLWithFields(dsl, blueAssetDSLField, true)
	if err != nil {
		return err
	}
	_, err = blueAssetDSLWhere(parsed, &[]any{})
	return err
}

func blueAssetDSLQuery(dsl, status, kind string, companyID *int64) (string, []any, error) {
	parsed, err := parseDSLWithFields(dsl, blueAssetDSLField, true)
	if err != nil {
		return "", nil, err
	}
	args := []any{}
	where, err := blueAssetDSLWhere(parsed, &args)
	if err != nil {
		return "", nil, err
	}
	args = append(args, status, kind, companyID)
	n := len(args)
	where += fmt.Sprintf(" AND ($%d='' OR a.status=$%d) AND ($%d='' OR a.kind=$%d) AND ($%d::bigint IS NULL OR a.company_id=$%d)", n-2, n-2, n-1, n-1, n, n)
	return where, args, nil
}

const blueAssetJoinedColumns = `a.id,a.kind,a.identifier,a.label,a.status,a.notes,a.company_id,a.company_source,a.created_at,a.updated_at`

func (d *DB) ListBlueAssetsDSL(ctx context.Context, dsl, status, kind string, companyID *int64, limit, offset int) ([]BlueAsset, error) {
	where, args, err := blueAssetDSLQuery(dsl, status, kind, companyID)
	if err != nil {
		return nil, err
	}
	args = append(args, blueLimit(limit), blueOffset(offset))
	sqlText := fmt.Sprintf(`SELECT %s FROM blue_assets a LEFT JOIN blue_companies c ON c.id=a.company_id
		WHERE %s ORDER BY a.updated_at DESC,a.id DESC LIMIT $%d OFFSET $%d`, blueAssetJoinedColumns, where, len(args)-1, len(args))
	rows, err := d.QueryContext(ctx, sqlText, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []BlueAsset{}
	for rows.Next() {
		a, err := scanBlueAsset(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, *a)
	}
	return out, rows.Err()
}

func (d *DB) BlueAssetCountsDSL(ctx context.Context, dsl, status string, companyID *int64) (map[string]int64, int64, error) {
	where, args, err := blueAssetDSLQuery(dsl, status, "", companyID)
	if err != nil {
		return nil, 0, err
	}
	rows, err := d.QueryContext(ctx, `SELECT a.kind,count(*) FROM blue_assets a LEFT JOIN blue_companies c ON c.id=a.company_id WHERE `+where+` GROUP BY a.kind`, args...)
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
