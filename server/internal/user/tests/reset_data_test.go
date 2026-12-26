package user_test

import (
	"context"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/kai-zer-ru/buhgalter/internal/auth"
	"github.com/kai-zer-ru/buhgalter/internal/category_seed"
	sqlcdb "github.com/kai-zer-ru/buhgalter/internal/db/sqlc"
	"github.com/kai-zer-ru/buhgalter/internal/user"
)

func TestResetUserDataWipesLedgerAndReseedsCategories(t *testing.T) {
	h, handle, authUser := testEnv(t)
	ctx := context.Background()
	db := handle.DB()

	_, err := db.ExecContext(ctx, `
		INSERT INTO wallets (id, user_id, name, type, initial_balance, current_balance, status, created_at, updated_at)
		VALUES ('acc-wipe', $1, 'Кошелёк', 'cash', 100000, 90000, 'active', utc_now_text(), utc_now_text())`,
		authUser.ID)
	if err != nil {
		t.Fatal(err)
	}
	cats, err := sqlcdb.New(db).ListCategoriesByUser(ctx, []string{authUser.ID})
	if err != nil || len(cats) == 0 {
		t.Fatalf("categories: %v n=%d", err, len(cats))
	}
	var expenseID string
	for _, c := range cats {
		if c.Type == "expense" && !c.IsSystem {
			expenseID = c.ID
			break
		}
	}
	if expenseID == "" {
		t.Fatal("no expense category")
	}
	_, err = db.ExecContext(ctx, `
		INSERT INTO transactions (id, user_id, wallet_id, type, kind, amount, category_id, transaction_date, created_at, updated_at)
		VALUES ('tx-wipe', $1, 'acc-wipe', 'expense', 'manual', 10000, $2, '2020-01-15 12:00:00', utc_now_text(), utc_now_text())`,
		authUser.ID, expenseID)
	if err != nil {
		t.Fatal(err)
	}
	_, err = db.ExecContext(ctx, `
		INSERT INTO shops (id, user_id, name, created_at) VALUES ('m-wipe', $1, 'Shop', utc_now_text())`,
		authUser.ID)
	if err != nil {
		t.Fatal(err)
	}
	_, err = db.ExecContext(ctx, `
		INSERT INTO categories (id, user_id, name, type, icon, sort_order, is_primary, is_system, created_at)
		VALUES ('cat-custom', $1, 'Кастом', 'expense', 'default', 50, FALSE, FALSE, utc_now_text())`,
		authUser.ID)
	if err != nil {
		t.Fatal(err)
	}

	rec := httptest.NewRecorder()
	h.DeleteData(rec, withUser(t, authUser, http.MethodDelete, "/user/data", nil))
	if rec.Code != http.StatusNoContent {
		t.Fatalf("status %d: %s", rec.Code, rec.Body.String())
	}

	q := sqlcdb.New(db)
	wallets, err := q.ListWalletsByUserActive(ctx, []string{authUser.ID})
	if err != nil {
		t.Fatal(err)
	}
	if len(wallets) != 0 {
		t.Fatalf("wallets left: %d", len(wallets))
	}
	var txCount int
	if err := db.QueryRowContext(ctx, `SELECT COUNT(*) FROM transactions WHERE user_id = $1`, authUser.ID).Scan(&txCount); err != nil {
		t.Fatal(err)
	}
	if txCount != 0 {
		t.Fatalf("transactions left: %d", txCount)
	}
	var merchantCount int
	if err := db.QueryRowContext(ctx, `SELECT COUNT(*) FROM shops WHERE user_id = $1`, authUser.ID).Scan(&merchantCount); err != nil {
		t.Fatal(err)
	}
	if merchantCount != 0 {
		t.Fatalf("shops left: %d", merchantCount)
	}
	after, err := q.ListCategoriesByUser(ctx, []string{authUser.ID})
	if err != nil {
		t.Fatal(err)
	}
	if len(after) != category_seed.DefaultCount {
		t.Fatalf("categories %d want %d", len(after), category_seed.DefaultCount)
	}
	for _, c := range after {
		if c.Name == "Кастом" {
			t.Fatal("custom category survived")
		}
	}
	loaded, err := q.GetUserByID(ctx, authUser.ID)
	if err != nil {
		t.Fatal(err)
	}
	if loaded.Login != authUser.Login {
		t.Fatalf("login %q", loaded.Login)
	}
}

func TestResetUserDataDoesNotTouchOtherUser(t *testing.T) {
	_, handle, authUser := testEnv(t)
	ctx := context.Background()
	db := handle.DB()

	otherID, err := auth.CreateUser(ctx, db, "otherwipe", "hash", "Other", false, auth.UserStatusActive)
	if err != nil {
		t.Fatal(err)
	}
	_, err = db.ExecContext(ctx, `
		INSERT INTO wallets (id, user_id, name, type, initial_balance, current_balance, status, created_at, updated_at)
		VALUES ('acc-other', $1, 'Чужой', 'cash', 1, 1, 'active', utc_now_text(), utc_now_text())`,
		otherID)
	if err != nil {
		t.Fatal(err)
	}
	_, err = db.ExecContext(ctx, `
		INSERT INTO wallets (id, user_id, name, type, initial_balance, current_balance, status, created_at, updated_at)
		VALUES ('acc-self', $1, 'Свой', 'cash', 1, 1, 'active', utc_now_text(), utc_now_text())`,
		authUser.ID)
	if err != nil {
		t.Fatal(err)
	}

	if err := user.ResetUserData(ctx, db, authUser.ID); err != nil {
		t.Fatal(err)
	}

	q := sqlcdb.New(db)
	self, err := q.ListWalletsByUserActive(ctx, []string{authUser.ID})
	if err != nil {
		t.Fatal(err)
	}
	if len(self) != 0 {
		t.Fatalf("self wallets %d", len(self))
	}
	other, err := q.ListWalletsByUserActive(ctx, []string{otherID})
	if err != nil {
		t.Fatal(err)
	}
	if len(other) != 1 || other[0].Name != "Чужой" {
		t.Fatalf("other wallets %+v", other)
	}
}
