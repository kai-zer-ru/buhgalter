package http_server_test

import (
	"bytes"
	"encoding/json"
	"io"
	"net/http"
	"testing"

	"github.com/kai-zer-ru/buhgalter/internal/time_util"
)

const (
	msgCurrencyInvalid = "Неподдерживаемая валюта. Допустимы: RUB, USD, EUR, CNY, KZT, BYN, TRY, GBP"
	msgCurrencyLocked  = "Валюту счёта нельзя сменить: по счёту уже есть операции или он используется в кредите, подписке, плановой операции, бюджете или другом счёте"
)

type currencyWallet struct {
	ID       string `json:"id"`
	Name     string `json:"name"`
	Currency string `json:"currency"`
}

func currencyDo(t *testing.T, env *testEnv, method, path string, body any) (int, []byte) {
	t.Helper()
	var r io.Reader
	if body != nil {
		raw, _ := json.Marshal(body)
		r = bytes.NewReader(raw)
	}
	resp, err := env.authedRequest(method, path, r)
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	out, _ := io.ReadAll(resp.Body)
	return resp.StatusCode, out
}

func currencyCreateWallet(t *testing.T, env *testEnv, body map[string]any) currencyWallet {
	t.Helper()
	status, raw := currencyDo(t, env, http.MethodPost, "/api/v2/wallets", body)
	if status != http.StatusCreated {
		t.Fatalf("create wallet status %d: %s", status, raw)
	}
	var acc currencyWallet
	if err := json.Unmarshal(raw, &acc); err != nil {
		t.Fatal(err)
	}
	return acc
}

func assertErrorMessage(t *testing.T, status int, raw []byte, wantStatus int, wantMsg string) {
	t.Helper()
	if status != wantStatus {
		t.Fatalf("status %d, want %d: %s", status, wantStatus, raw)
	}
	var errBody struct {
		Error struct {
			Code    string `json:"code"`
			Message string `json:"message"`
		} `json:"error"`
	}
	_ = json.Unmarshal(raw, &errBody)
	if errBody.Error.Code != "VALIDATION_ERROR" {
		t.Fatalf("error code %q", errBody.Error.Code)
	}
	if errBody.Error.Message != wantMsg {
		t.Fatalf("error message %q, want %q", errBody.Error.Message, wantMsg)
	}
}

func TestCurrenciesEndpoint(t *testing.T) {
	env := setupConfigured(t)

	resp, err := http.Get(env.server.URL + "/api/v2/currencies")
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("currencies status %d", resp.StatusCode)
	}
	var got []struct {
		Code   string `json:"code"`
		Symbol string `json:"symbol"`
	}
	if err := json.NewDecoder(resp.Body).Decode(&got); err != nil {
		t.Fatal(err)
	}
	want := [][2]string{
		{"RUB", "₽"}, {"USD", "$"}, {"EUR", "€"}, {"CNY", "¥"},
		{"KZT", "₸"}, {"BYN", "Br"}, {"TRY", "₺"}, {"GBP", "£"},
	}
	if len(got) != len(want) {
		t.Fatalf("currencies len %d, want %d", len(got), len(want))
	}
	for i, w := range want {
		if got[i].Code != w[0] || got[i].Symbol != w[1] {
			t.Fatalf("[%d] = %+v, want %v", i, got[i], w)
		}
	}
}

func TestProfileCurrencyAllowlist(t *testing.T) {
	env := setupConfigured(t)
	env.login(t, "admin", "secret123")

	status, raw := currencyDo(t, env, http.MethodPut, "/api/v2/user/settings", map[string]string{"currency": "KZT"})
	if status != http.StatusOK {
		t.Fatalf("put KZT status %d: %s", status, raw)
	}
	status, raw = currencyDo(t, env, http.MethodPut, "/api/v2/user/settings", map[string]string{"currency": "XYZ"})
	assertErrorMessage(t, status, raw, http.StatusBadRequest, msgCurrencyInvalid)
}

func TestCreateWalletCurrency(t *testing.T) {
	env := setupConfigured(t)
	env.login(t, "admin", "secret123")

	status, raw := currencyDo(t, env, http.MethodPut, "/api/v2/user/settings", map[string]string{"currency": "EUR"})
	if status != http.StatusOK {
		t.Fatalf("put EUR status %d: %s", status, raw)
	}

	def := currencyCreateWallet(t, env, map[string]any{"name": "Профиль", "type": "cash", "initial_balance": "0"})
	if def.Currency != "EUR" {
		t.Fatalf("default currency %q, want EUR", def.Currency)
	}
	usd := currencyCreateWallet(t, env, map[string]any{"name": "Доллары", "type": "cash", "initial_balance": "0", "currency": "USD"})
	if usd.Currency != "USD" {
		t.Fatalf("currency %q, want USD", usd.Currency)
	}

	status, raw = currencyDo(t, env, http.MethodGet, "/api/v2/wallets/"+usd.ID, nil)
	if status != http.StatusOK {
		t.Fatalf("get status %d", status)
	}
	var got currencyWallet
	_ = json.Unmarshal(raw, &got)
	if got.Currency != "USD" {
		t.Fatalf("get currency %q", got.Currency)
	}

	status, raw = currencyDo(t, env, http.MethodPost, "/api/v2/wallets",
		map[string]any{"name": "Неизвестная", "type": "cash", "initial_balance": "0", "currency": "XYZ"})
	assertErrorMessage(t, status, raw, http.StatusBadRequest, msgCurrencyInvalid)

	lower := currencyCreateWallet(t, env, map[string]any{"name": "Нижний регистр", "type": "cash", "initial_balance": "0", "currency": " usd "})
	if lower.Currency != "USD" {
		t.Fatalf("normalized currency %q, want USD", lower.Currency)
	}
}

func TestUpdateWalletCurrencyLock(t *testing.T) {
	env := setupConfigured(t)
	seedBanks(t, env)
	env.login(t, "admin", "secret123")

	empty := currencyCreateWallet(t, env, map[string]any{"name": "Пустой", "type": "cash", "initial_balance": "100.00"})
	status, raw := currencyDo(t, env, http.MethodPut, "/api/v2/wallets/"+empty.ID,
		map[string]any{"name": empty.Name, "currency": "USD"})
	if status != http.StatusOK {
		t.Fatalf("update empty status %d: %s", status, raw)
	}
	var upd currencyWallet
	_ = json.Unmarshal(raw, &upd)
	if upd.Currency != "USD" {
		t.Fatalf("currency %q, want USD", upd.Currency)
	}

	status, raw = currencyDo(t, env, http.MethodPut, "/api/v2/wallets/"+empty.ID,
		map[string]any{"name": "Пустой 2"})
	if status != http.StatusOK {
		t.Fatalf("update without currency status %d: %s", status, raw)
	}
	_ = json.Unmarshal(raw, &upd)
	if upd.Currency != "USD" {
		t.Fatalf("currency changed without field: %q", upd.Currency)
	}

	status, raw = currencyDo(t, env, http.MethodPut, "/api/v2/wallets/"+empty.ID,
		map[string]any{"name": "Пустой 2", "currency": "XYZ"})
	assertErrorMessage(t, status, raw, http.StatusBadRequest, msgCurrencyInvalid)

	withTx := currencyCreateWallet(t, env, map[string]any{"name": "С операцией", "type": "cash", "initial_balance": "0"})
	createTx(t, env, map[string]any{
		"wallet_id": withTx.ID, "type": "income", "amount": "10.00",
		"category_id": getCategoryByType(t, env, "income"), "transaction_date": "2026-01-10 11:00:00",
	})
	status, raw = currencyDo(t, env, http.MethodPut, "/api/v2/wallets/"+withTx.ID,
		map[string]any{"name": withTx.Name, "currency": "USD"})
	assertErrorMessage(t, status, raw, http.StatusBadRequest, msgCurrencyLocked)
	status, raw = currencyDo(t, env, http.MethodPut, "/api/v2/wallets/"+withTx.ID,
		map[string]any{"name": withTx.Name, "currency": withTx.Currency})
	if status != http.StatusOK {
		t.Fatalf("same currency status %d: %s", status, raw)
	}

	payer := currencyCreateWallet(t, env, map[string]any{"name": "Плательщик", "type": "bank", "bank_id": "tinkoff", "initial_balance": "0"})
	currencyCreateWallet(t, env, map[string]any{
		"name": "Кредитка", "type": "credit_card", "bank_id": "tinkoff",
		"credit_limit": "1000.00", "initial_balance": "1000.00", "payment_wallet_id": payer.ID,
	})
	status, raw = currencyDo(t, env, http.MethodPut, "/api/v2/wallets/"+payer.ID,
		map[string]any{"name": payer.Name, "bank_id": "tinkoff", "currency": "USD"})
	assertErrorMessage(t, status, raw, http.StatusBadRequest, msgCurrencyLocked)
}

func TestTransactionsCarryWalletCurrency(t *testing.T) {
	env := setupConfigured(t)
	env.login(t, "admin", "secret123")

	rub := currencyCreateWallet(t, env, map[string]any{"name": "Рубли", "type": "cash", "initial_balance": "0", "currency": "RUB"})
	usd := currencyCreateWallet(t, env, map[string]any{"name": "Доллары", "type": "cash", "initial_balance": "0", "currency": "USD"})
	incomeCat := getCategoryByType(t, env, "income")
	createTx(t, env, map[string]any{
		"wallet_id": rub.ID, "type": "income", "amount": "10.00",
		"category_id": incomeCat, "transaction_date": "2026-01-10 11:00:00",
	})
	createTx(t, env, map[string]any{
		"wallet_id": usd.ID, "type": "income", "amount": "20.00",
		"category_id": incomeCat, "transaction_date": "2026-01-11 11:00:00",
	})

	status, raw := currencyDo(t, env, http.MethodGet, "/api/v2/transactions", nil)
	if status != http.StatusOK {
		t.Fatalf("list status %d", status)
	}
	var list struct {
		Data []struct {
			ID       string `json:"id"`
			WalletID string `json:"wallet_id"`
			Currency string `json:"currency"`
		} `json:"data"`
	}
	if err := json.Unmarshal(raw, &list); err != nil {
		t.Fatal(err)
	}
	want := map[string]string{rub.ID: "RUB", usd.ID: "USD"}
	seen := 0
	for _, tx := range list.Data {
		w, ok := want[tx.WalletID]
		if !ok {
			continue
		}
		seen++
		if tx.Currency != w {
			t.Fatalf("tx on %s currency %q, want %q", tx.WalletID, tx.Currency, w)
		}
		status, raw := currencyDo(t, env, http.MethodGet, "/api/v2/transactions/"+tx.ID, nil)
		if status != http.StatusOK {
			t.Fatalf("get tx status %d", status)
		}
		var one struct {
			Currency string `json:"currency"`
		}
		_ = json.Unmarshal(raw, &one)
		if one.Currency != w {
			t.Fatalf("get tx currency %q, want %q", one.Currency, w)
		}
	}
	if seen != 2 {
		t.Fatalf("saw %d transactions, want 2", seen)
	}
}

// assertNoWalletTransactions guards reference cases: the lock must come from the
// reference itself, not from a transaction the API created on the wallet.
func assertNoWalletTransactions(t *testing.T, env *testEnv, walletID string) {
	t.Helper()
	var n int
	if err := env.db.QueryRow(
		`SELECT COUNT(*) FROM transactions WHERE wallet_id = $1 OR transfer_wallet_id = $2`,
		walletID, walletID).Scan(&n); err != nil {
		t.Fatal(err)
	}
	if n != 0 {
		t.Fatalf("wallet %s has %d transactions; reference case must not create any", walletID, n)
	}
}

func assertCurrencyLocked(t *testing.T, env *testEnv, acc currencyWallet, extra map[string]any) {
	t.Helper()
	body := map[string]any{"name": acc.Name, "currency": "USD"}
	for k, v := range extra {
		body[k] = v
	}
	status, raw := currencyDo(t, env, http.MethodPut, "/api/v2/wallets/"+acc.ID, body)
	assertErrorMessage(t, status, raw, http.StatusBadRequest, msgCurrencyLocked)
}

func TestUpdateWalletCurrencyLockedByReferences(t *testing.T) {
	env := setupConfigured(t)
	seedBanks(t, env)
	env.login(t, "admin", "secret123")
	future := time_util.FormatUTC(time_util.NowUTC().AddDate(0, 1, 0))

	t.Run("transfer_wallet_id", func(t *testing.T) {
		// POST /transfers always writes a leg with wallet_id = destination, so the
		// transfer_wallet_id-only state is seeded directly.
		other := currencyCreateWallet(t, env, map[string]any{"name": "Перевод-источник", "type": "cash", "initial_balance": "0"})
		acc := currencyCreateWallet(t, env, map[string]any{"name": "Перевод-цель", "type": "cash", "initial_balance": "0"})
		if _, err := env.db.Exec(`
			INSERT INTO transactions (id, user_id, wallet_id, type, amount, transfer_group_id, transfer_wallet_id, transaction_date)
			SELECT 'tx-transfer-only', user_id, $1, 'transfer', 100, 'g-transfer-only', $2, '2026-01-01 00:00:00'
			FROM wallets WHERE id = $3`, other.ID, acc.ID, other.ID); err != nil {
			t.Fatal(err)
		}
		var n int
		if err := env.db.QueryRow(`SELECT COUNT(*) FROM transactions WHERE wallet_id = $1`, acc.ID).Scan(&n); err != nil || n != 0 {
			t.Fatalf("wallet_id rows %d err %v", n, err)
		}
		assertCurrencyLocked(t, env, acc, nil)
	})

	t.Run("credit debit_wallet_id", func(t *testing.T) {
		acc := currencyCreateWallet(t, env, map[string]any{"name": "Кредит-счёт", "type": "cash", "initial_balance": "0"})
		createCredit(t, env, map[string]any{
			"name":                "Кредит",
			"principal_amount":    "1000.00",
			"issue_date":          time_util.NowUTC().AddDate(0, 1, 0).Format("2006-01-02 00:00:00"),
			"term_months":         12,
			"interest_rate":       0,
			"payment_interval":    "month",
			"debit_wallet_id":     acc.ID,
			"added_retroactively": false,
		})
		assertNoWalletTransactions(t, env, acc.ID)
		assertCurrencyLocked(t, env, acc, nil)
	})

	t.Run("subscription", func(t *testing.T) {
		acc := currencyCreateWallet(t, env, map[string]any{"name": "Подписка-счёт", "type": "cash", "initial_balance": "0"})
		status, raw := currencyDo(t, env, http.MethodPost, "/api/v2/subscriptions", map[string]any{
			"name": "Музыка", "amount": "10.00", "wallet_id": acc.ID,
			"period": "month", "day_of_month": 1, "start_date": future, "time_local": "08:00",
		})
		if status != http.StatusCreated {
			t.Fatalf("create subscription status %d: %s", status, raw)
		}
		assertNoWalletTransactions(t, env, acc.ID)
		assertCurrencyLocked(t, env, acc, nil)
	})

	t.Run("recurring operation", func(t *testing.T) {
		acc := currencyCreateWallet(t, env, map[string]any{"name": "Плановая-счёт", "type": "cash", "initial_balance": "0"})
		status, raw := currencyDo(t, env, http.MethodPost, "/api/v2/recurring-operations", map[string]any{
			"type": "expense", "amount": "75.00", "wallet_id": acc.ID,
			"category_id": getExpenseCategory(t, env), "period": "month", "day_of_month": 1,
			"start_date": future, "time_local": "08:00",
		})
		if status != http.StatusCreated {
			t.Fatalf("create recurring status %d: %s", status, raw)
		}
		assertNoWalletTransactions(t, env, acc.ID)
		assertCurrencyLocked(t, env, acc, nil)
	})

	t.Run("budget wallet_id", func(t *testing.T) {
		acc := currencyCreateWallet(t, env, map[string]any{"name": "Бюджет-счёт", "type": "cash", "initial_balance": "0"})
		status, raw := currencyDo(t, env, http.MethodPost, "/api/v2/budgets?month=2026-01", map[string]any{
			"name": "Всё по счёту", "scope": "all_expense", "amount": "100.00", "wallet_id": acc.ID,
		})
		if status != http.StatusCreated {
			t.Fatalf("create budget status %d: %s", status, raw)
		}
		assertNoWalletTransactions(t, env, acc.ID)
		assertCurrencyLocked(t, env, acc, nil)
	})

	t.Run("auto topup source", func(t *testing.T) {
		src := currencyCreateWallet(t, env, map[string]any{"name": "Источник", "type": "bank", "bank_id": "tinkoff", "initial_balance": "0"})
		dst := currencyCreateWallet(t, env, map[string]any{"name": "Получатель", "type": "bank", "bank_id": "tinkoff", "initial_balance": "1000.00"})
		status, raw := currencyDo(t, env, http.MethodPut, "/api/v2/wallets/"+dst.ID, map[string]any{
			"name": dst.Name, "bank_id": "tinkoff",
			"auto_topup_enabled": true, "auto_topup_threshold": "10.00", "auto_topup_target": "100.00",
			"auto_topup_source_wallet_id": src.ID,
		})
		if status != http.StatusOK {
			t.Fatalf("enable auto topup status %d: %s", status, raw)
		}
		assertNoWalletTransactions(t, env, src.ID)
		assertCurrencyLocked(t, env, src, map[string]any{"bank_id": "tinkoff"})
	})
}

func TestCreateWalletUnsupportedProfileCurrencyFallsBack(t *testing.T) {
	env := setupConfigured(t)
	env.login(t, "admin", "secret123")
	if _, err := env.db.Exec(`UPDATE users SET currency = 'XYZ'`); err != nil {
		t.Fatal(err)
	}
	acc := currencyCreateWallet(t, env, map[string]any{"name": "Фолбэк", "type": "cash", "initial_balance": "0"})
	if acc.Currency != "RUB" {
		t.Fatalf("currency %q, want RUB", acc.Currency)
	}
}
