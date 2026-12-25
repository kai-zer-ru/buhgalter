package family

import (
	"context"
	"database/sql"
	"fmt"
	"strings"
)

func principalLeftoverTable(ctx context.Context, db *sql.Tx, principalID string) (string, error) {
	rows, err := db.QueryContext(ctx, `
		SELECT table_name FROM information_schema.tables
		WHERE table_schema = current_schema() AND table_type = 'BASE TABLE'`)
	if err != nil {
		return "", err
	}
	defer func() { _ = rows.Close() }()
	var tables []string
	for rows.Next() {
		var name string
		if err := rows.Scan(&name); err != nil {
			return "", err
		}
		tables = append(tables, name)
	}
	if err := rows.Err(); err != nil {
		return "", err
	}
	for _, table := range tables {
		var n int
		if err := db.QueryRowContext(ctx, `
			SELECT COUNT(*) FROM information_schema.columns
			WHERE table_schema = current_schema() AND table_name = $1 AND column_name = 'user_id'`, table).Scan(&n); err != nil {
			return "", err
		}
		if n == 0 {
			continue
		}
		if table == "family_members" {
			continue
		}
		q := fmt.Sprintf("SELECT COUNT(*) FROM %s WHERE user_id = $1", quoteIdent(table))
		var c int
		if err := db.QueryRowContext(ctx, q, principalID).Scan(&c); err != nil {
			return "", err
		}
		if c > 0 {
			return table, nil
		}
	}
	return "", nil
}

func quoteIdent(name string) string {
	return `"` + strings.ReplaceAll(name, `"`, `""`) + `"`
}
