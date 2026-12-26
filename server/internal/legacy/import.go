package legacy

import (
	"context"
	"database/sql"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"slices"
	"strings"

	"github.com/kai-zer-ru/buhgalter/internal/db"
	"github.com/pressly/goose/v3"
	_ "modernc.org/sqlite"
)

var skipTables = map[string]struct{}{
	"sessions":          {},
	"goose_db_version":  {},
	"receipt_scan_jobs": {},
	"sqlite_sequence":   {},
	"sqlite_stat1":      {},
}

var skipSourceColumns = map[string]map[string]struct{}{
	"system_settings": {
		"db_path":      {},
		"internal_url": {},
	},
}

var deferredWalletCols = []string{"payment_wallet_id", "auto_topup_source_wallet_id"}

var copyOrder = []string{
	"system_settings",
	"features",
	"users",
	"family",
	"family_members",
	"family_invites",
	"api_tokens",
	"banks",
	"wallets",
	"categories",
	"subcategories",
	"stores",
	"receipt_imports",
	"receipt_import_item_categories",
	"receipt_fiscal_previews",
	"subscriptions",
	"shops",
	"shop_aliases",
	"tags",
	"transactions",
	"user_change_events",
	"transaction_tags",
	"transaction_templates",
	"transaction_template_tags",
	"category_rules",
	"recurring_operations",
	"debtors",
	"debts",
	"debt_transactions",
	"credits",
	"credit_payments",
	"import_keys",
	"password_reset_requests",
	"import_jobs",
	"notification_settings",
	"notification_log",
	"notification_templates",
	"notification_intercept_bank_bindings",
	"notification_intercept_card_bindings",
	"budgets",
	"budget_periods",
	"budget_alerts",
}

func ImportSQLiteFile(ctx context.Context, pg *sql.DB, srcPath string) error {
	if !looksLikeSQLite(srcPath) {
		return fmt.Errorf("not a sqlite database")
	}
	tmpDir, err := os.MkdirTemp("", "buhgalter-v1-*")
	if err != nil {
		return err
	}
	defer func() { _ = os.RemoveAll(tmpDir) }()

	copyPath := filepath.Join(tmpDir, "v1.db")
	if err := copyFile(srcPath, copyPath); err != nil {
		return err
	}
	if err := migrateV1Copy(copyPath); err != nil {
		return err
	}

	sqliteDB, err := sql.Open("sqlite", copyPath)
	if err != nil {
		return err
	}
	defer func() { _ = sqliteDB.Close() }()
	if err := sqliteDB.Ping(); err != nil {
		return fmt.Errorf("open sqlite copy: %w", err)
	}

	return copyAll(ctx, sqliteDB, pg)
}

func migrateV1Copy(path string) error {
	sqliteDB, err := sql.Open("sqlite", path)
	if err != nil {
		return err
	}
	defer func() { _ = sqliteDB.Close() }()

	goose.SetBaseFS(V1MigrationsFS)
	if err := goose.SetDialect("sqlite3"); err != nil {
		return err
	}
	upErr := goose.Up(sqliteDB, "v1_migrations")
	goose.SetBaseFS(db.MigrationsFS)
	if err := goose.SetDialect("postgres"); err != nil && upErr == nil {
		return err
	}
	if upErr != nil {
		return fmt.Errorf("migrate v1 copy: %w", upErr)
	}
	return nil
}

func copyAll(ctx context.Context, src, dst *sql.DB) error {
	srcTables, err := sqliteTables(src)
	if err != nil {
		return err
	}
	dstCols, err := postgresColumns(ctx, dst)
	if err != nil {
		return err
	}

	tx, err := dst.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback() }()

	if _, err := tx.ExecContext(ctx, `SET CONSTRAINTS ALL DEFERRED`); err != nil {
		// PostgreSQL only defers constraints declared DEFERRABLE; ignore otherwise.
		_ = err
	}

	copied := map[string]struct{}{}
	for _, destTable := range copyOrder {
		srcTable := sourceTable(destTable, srcTables)
		if srcTable == "" {
			continue
		}
		if err := copyTable(ctx, src, tx, srcTable, destTable, dstCols[destTable]); err != nil {
			return fmt.Errorf("copy %s -> %s: %w", srcTable, destTable, err)
		}
		copied[destTable] = struct{}{}
	}

	if _, ok := copied["wallets"]; ok {
		if err := fillDeferredWalletFKs(ctx, src, tx); err != nil {
			return err
		}
	}

	if err := resetIdentity(ctx, tx); err != nil {
		return err
	}
	if err := verifyImport(ctx, tx); err != nil {
		return err
	}
	return tx.Commit()
}

func sourceTable(dest string, srcTables map[string]struct{}) string {
	for src, mapped := range TableMap {
		if mapped == dest {
			if _, ok := srcTables[src]; ok {
				return src
			}
		}
	}
	if _, ok := srcTables[dest]; ok {
		return dest
	}
	return ""
}

func copyTable(ctx context.Context, src *sql.DB, tx *sql.Tx, srcTable, destTable string, destCols map[string]string) error {
	srcCols, err := sqliteColumns(src, srcTable)
	if err != nil {
		return err
	}
	if destTable != "system_settings" {
		if _, err := tx.ExecContext(ctx, `DELETE FROM `+quoteIdent(destTable)); err != nil {
			return err
		}
	}

	type pair struct{ src, dst string }
	var cols []pair
	for _, srcCol := range srcCols {
		if skip, ok := skipSourceColumns[srcTable]; ok {
			if _, drop := skip[srcCol]; drop {
				continue
			}
		}
		dstCol := DestColumn(destTable, srcCol)
		if _, ok := destCols[dstCol]; !ok {
			continue
		}
		if destTable == "wallets" {
			skipDeferred := slices.Contains(deferredWalletCols, dstCol)
			if skipDeferred {
				continue
			}
		}
		cols = append(cols, pair{src: srcCol, dst: dstCol})
	}
	if len(cols) == 0 {
		return nil
	}

	var selectSQL strings.Builder
	selectSQL.WriteString("SELECT ")
	var insertSQL strings.Builder
	insertSQL.WriteString("INSERT INTO " + quoteIdent(destTable) + " (")
	placeholders := make([]string, len(cols))
	var setParts []string
	idIndex := -1
	for i, c := range cols {
		if i > 0 {
			selectSQL.WriteString(", ")
			insertSQL.WriteString(", ")
		}
		selectSQL.WriteString(quoteIdent(c.src))
		insertSQL.WriteString(quoteIdent(c.dst))
		placeholders[i] = fmt.Sprintf("$%d", i+1)
		if destTable == "system_settings" {
			if c.dst == "id" {
				idIndex = i
			} else {
				setParts = append(setParts, fmt.Sprintf("%s = $%d", quoteIdent(c.dst), len(setParts)+1))
			}
		}
	}
	selectSQL.WriteString(" FROM " + quoteIdent(srcTable))
	insertSQL.WriteString(") VALUES (" + strings.Join(placeholders, ", ") + ")")
	updateSQL := ""
	if destTable == "system_settings" {
		if idIndex < 0 || len(setParts) == 0 {
			return fmt.Errorf("system_settings import is missing columns")
		}
		updateSQL = "UPDATE system_settings SET " + strings.Join(setParts, ", ") +
			fmt.Sprintf(" WHERE id = $%d", len(setParts)+1)
	}

	rows, err := src.Query(selectSQL.String())
	if err != nil {
		return err
	}
	defer func() { _ = rows.Close() }()

	for rows.Next() {
		raw := make([]any, len(cols))
		ptrs := make([]any, len(cols))
		for i := range raw {
			ptrs[i] = &raw[i]
		}
		if err := rows.Scan(ptrs...); err != nil {
			return err
		}
		args := make([]any, len(cols))
		for i, c := range cols {
			args[i] = convertValue(destTable, c.dst, destCols[c.dst], raw[i])
		}
		if destTable == "system_settings" {
			upd := make([]any, 0, len(args))
			var id any
			for i, c := range cols {
				if c.dst == "id" {
					id = args[i]
					continue
				}
				upd = append(upd, args[i])
			}
			upd = append(upd, id)
			if _, err := tx.ExecContext(ctx, updateSQL, upd...); err != nil {
				return err
			}
			continue
		}
		if _, err := tx.ExecContext(ctx, insertSQL.String(), args...); err != nil {
			return err
		}
	}
	return rows.Err()
}

func convertValue(destTable, destCol, destType string, v any) any {
	if v == nil {
		return nil
	}
	if b, ok := v.([]byte); ok {
		v = string(b)
	}
	if destTable == "users" && destCol == "kind" {
		if s, ok := v.(string); ok && s == "household" {
			return "family"
		}
	}
	if destTable == "users" && destCol == "login" {
		if s, ok := v.(string); ok && strings.HasPrefix(s, "household:") {
			return "family:" + strings.TrimPrefix(s, "household:")
		}
	}
	if destTable == "features" && destCol == "key" {
		if s, ok := v.(string); ok {
			switch s {
			case "household":
				return "family"
			case "merchants_tags":
				return "shops_tags"
			}
		}
	}
	if destTable == "category_rules" && destCol == "kind" {
		if s, ok := v.(string); ok && s == "category_account" {
			return "category_wallet"
		}
	}
	if destType == "boolean" {
		switch n := v.(type) {
		case bool:
			return n
		case int64:
			return n != 0
		case int32:
			return n != 0
		case int:
			return n != 0
		case string:
			return n == "1" || strings.EqualFold(n, "true")
		}
	}
	return v
}

func fillDeferredWalletFKs(ctx context.Context, src *sql.DB, tx *sql.Tx) error {
	rows, err := src.Query(`SELECT id, payment_account_id, auto_topup_source_account_id FROM accounts`)
	if err != nil {
		return err
	}
	defer func() { _ = rows.Close() }()
	for rows.Next() {
		var id string
		var payment, topup sql.NullString
		if err := rows.Scan(&id, &payment, &topup); err != nil {
			return err
		}
		if _, err := tx.ExecContext(ctx, `
			UPDATE wallets SET payment_wallet_id = $1, auto_topup_source_wallet_id = $2 WHERE id = $3`,
			nullString(payment), nullString(topup), id); err != nil {
			return err
		}
	}
	return rows.Err()
}

func resetIdentity(ctx context.Context, tx *sql.Tx) error {
	_, err := tx.ExecContext(ctx, `
		SELECT setval(pg_get_serial_sequence('user_change_events', 'id'),
			COALESCE((SELECT MAX(id) FROM user_change_events), 1),
			true)`)
	return err
}

func verifyImport(ctx context.Context, tx *sql.Tx) error {
	var users, wallets int
	if err := tx.QueryRowContext(ctx, `SELECT COUNT(*) FROM users`).Scan(&users); err != nil {
		return err
	}
	if err := tx.QueryRowContext(ctx, `SELECT COUNT(*) FROM wallets`).Scan(&wallets); err != nil {
		return err
	}
	if users == 0 {
		return fmt.Errorf("import produced no users")
	}
	_ = wallets
	return nil
}

func sqliteTables(db *sql.DB) (map[string]struct{}, error) {
	rows, err := db.Query(`SELECT name FROM sqlite_master WHERE type = 'table'`)
	if err != nil {
		return nil, err
	}
	defer func() { _ = rows.Close() }()
	out := map[string]struct{}{}
	for rows.Next() {
		var name string
		if err := rows.Scan(&name); err != nil {
			return nil, err
		}
		if _, skip := skipTables[name]; skip {
			continue
		}
		out[name] = struct{}{}
	}
	return out, rows.Err()
}

func sqliteColumns(db *sql.DB, table string) ([]string, error) {
	rows, err := db.Query(`PRAGMA table_info(` + quoteIdent(table) + `)`)
	if err != nil {
		return nil, err
	}
	defer func() { _ = rows.Close() }()
	var cols []string
	for rows.Next() {
		var cid int
		var name, ctype string
		var notnull, pk int
		var dflt sql.NullString
		if err := rows.Scan(&cid, &name, &ctype, &notnull, &dflt, &pk); err != nil {
			return nil, err
		}
		cols = append(cols, name)
	}
	return cols, rows.Err()
}

func postgresColumns(ctx context.Context, db *sql.DB) (map[string]map[string]string, error) {
	rows, err := db.QueryContext(ctx, `
		SELECT table_name, column_name, data_type
		FROM information_schema.columns
		WHERE table_schema = current_schema()`)
	if err != nil {
		return nil, err
	}
	defer func() { _ = rows.Close() }()
	out := map[string]map[string]string{}
	for rows.Next() {
		var table, col, typ string
		if err := rows.Scan(&table, &col, &typ); err != nil {
			return nil, err
		}
		if out[table] == nil {
			out[table] = map[string]string{}
		}
		out[table][col] = typ
	}
	return out, rows.Err()
}

func quoteIdent(name string) string {
	return `"` + strings.ReplaceAll(name, `"`, `""`) + `"`
}

func nullString(v sql.NullString) any {
	if !v.Valid || v.String == "" {
		return nil
	}
	return v.String
}

func copyFile(src, dst string) error {
	in, err := os.Open(src)
	if err != nil {
		return err
	}
	defer func() { _ = in.Close() }()
	out, err := os.Create(dst)
	if err != nil {
		return err
	}
	defer func() { _ = out.Close() }()
	if _, err := io.Copy(out, in); err != nil {
		return err
	}
	return out.Close()
}
