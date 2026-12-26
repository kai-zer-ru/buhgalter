package http_server_test

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"testing"

	"github.com/kai-zer-ru/buhgalter/internal/bank"
	"github.com/kai-zer-ru/buhgalter/internal/features"
)

func TestCreateDepositAndPostInterestHTTP(t *testing.T) {
	env := setupConfigured(t)
	env.login(t, "admin", "secret123")

	body, _ := json.Marshal(map[string]any{
		"name": "Вклад", "type": "deposit", "initial_balance": "100.00",
		"opened_on": "2026-01-15", "interest_rate": 36.5, "interest_period": "day",
	})
	resp, err := env.authedRequest(http.MethodPost, "/api/v2/wallets", bytes.NewReader(body))
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusCreated {
		t.Fatalf("create deposit status %d", resp.StatusCode)
	}
	var acc struct {
		ID      string `json:"id"`
		Type    string `json:"type"`
		Deposit *struct {
			OpenedOn string `json:"opened_on"`
		} `json:"deposit"`
	}
	if err := json.NewDecoder(resp.Body).Decode(&acc); err != nil {
		t.Fatal(err)
	}
	if acc.Type != "deposit" || acc.Deposit == nil || acc.Deposit.OpenedOn != "2026-01-15" {
		t.Fatalf("wallet %+v", acc)
	}

	previewBody, _ := json.Marshal(map[string]string{"from": "2026-01-15", "to": "2026-01-15"})
	resp, err = env.authedRequest(http.MethodPost, "/api/v2/wallets/"+acc.ID+"/interest/preview", bytes.NewReader(previewBody))
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("preview status %d", resp.StatusCode)
	}

	resp, err = env.authedRequest(http.MethodPost, "/api/v2/wallets/"+acc.ID+"/interest", bytes.NewReader(previewBody))
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("post interest status %d", resp.StatusCode)
	}

	resp, err = env.authedRequest(http.MethodGet, "/api/v2/dashboard", nil)
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("dashboard status %d", resp.StatusCode)
	}
	var dash struct {
		TotalBalance    int64 `json:"total_balance"`
		DepositsSummary *struct {
			Count int `json:"count"`
		} `json:"deposits_summary"`
		Wallets []struct {
			ID      string `json:"id"`
			Deposit *struct {
				OpenedOn string `json:"opened_on"`
			} `json:"deposit"`
		} `json:"wallets"`
	}
	if err := json.NewDecoder(resp.Body).Decode(&dash); err != nil {
		t.Fatal(err)
	}
	if dash.DepositsSummary == nil || dash.DepositsSummary.Count != 1 {
		t.Fatalf("deposits_summary %+v", dash.DepositsSummary)
	}
	found := false
	for _, w := range dash.Wallets {
		if w.ID == acc.ID {
			found = true
			if w.Deposit == nil || w.Deposit.OpenedOn != "2026-01-15" {
				t.Fatalf("dashboard wallet deposit %+v", w.Deposit)
			}
		}
	}
	if !found {
		t.Fatal("deposit missing from dashboard")
	}
}

func TestDepositRejectedWhenFeatureDisabled(t *testing.T) {
	features.Invalidate()
	env := setupConfigured(t)
	env.login(t, "admin", "secret123")

	body, _ := json.Marshal(map[string]bool{"savings_goals": false})
	resp, err := env.authedRequest(http.MethodPut, "/api/v2/admin/features", bytes.NewReader(body))
	if err != nil {
		t.Fatal(err)
	}
	resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("put features status %d", resp.StatusCode)
	}

	create, _ := json.Marshal(map[string]any{
		"name": "Вклад", "type": "deposit", "initial_balance": "0.00", "opened_on": "2026-01-15",
	})
	resp, err = env.authedRequest(http.MethodPost, "/api/v2/wallets", bytes.NewReader(create))
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusNotFound {
		t.Fatalf("disabled create status %d", resp.StatusCode)
	}
}

func TestDepositCreateWithBankAndStableRateHistory(t *testing.T) {
	env := setupConfigured(t)
	env.login(t, "admin", "secret123")
	if err := bank.SeedIfEmpty(context.Background(), env.db); err != nil {
		t.Fatal(err)
	}

	body, _ := json.Marshal(map[string]any{
		"name": "Вклад банк", "type": "deposit", "bank_id": "sberbank",
		"initial_balance": "100.00", "opened_on": "2026-01-15",
		"interest_rate": 15.5, "interest_period": "day",
	})
	resp, err := env.authedRequest(http.MethodPost, "/api/v2/wallets", bytes.NewReader(body))
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusCreated {
		t.Fatalf("create deposit status %d", resp.StatusCode)
	}
	var acc struct {
		ID     string  `json:"id"`
		BankID *string `json:"bank_id"`
	}
	if err := json.NewDecoder(resp.Body).Decode(&acc); err != nil {
		t.Fatal(err)
	}
	if acc.BankID == nil || *acc.BankID != "sberbank" {
		t.Fatalf("bank_id %+v", acc.BankID)
	}

	update, _ := json.Marshal(map[string]any{
		"name": "Вклад банк", "bank_id": "sberbank",
		"opened_on": "2026-01-15", "interest_rate": 15.5,
		"interest_period": "day", "interest_anchor": "opened_on",
		"rate_effective_from": "2026-01-15",
	})
	resp, err = env.authedRequest(http.MethodPut, "/api/v2/wallets/"+acc.ID, bytes.NewReader(update))
	if err != nil {
		t.Fatal(err)
	}
	resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("update deposit status %d", resp.StatusCode)
	}

	resp, err = env.authedRequest(http.MethodGet, "/api/v2/wallets/"+acc.ID+"/rate-history", nil)
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("rate-history status %d", resp.StatusCode)
	}
	var history []struct {
		InterestRate float64 `json:"interest_rate"`
	}
	if err := json.NewDecoder(resp.Body).Decode(&history); err != nil {
		t.Fatal(err)
	}
	if len(history) != 1 || history[0].InterestRate != 15.5 {
		t.Fatalf("rate history %+v", history)
	}

	clearBank, _ := json.Marshal(map[string]any{
		"name": "Вклад банк", "bank_id": "",
		"opened_on": "2026-01-15", "interest_rate": 15.5,
		"interest_period": "day", "interest_anchor": "opened_on",
	})
	resp, err = env.authedRequest(http.MethodPut, "/api/v2/wallets/"+acc.ID, bytes.NewReader(clearBank))
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("clear deposit bank status %d", resp.StatusCode)
	}
	var cleared struct {
		BankID *string `json:"bank_id"`
	}
	if err := json.NewDecoder(resp.Body).Decode(&cleared); err != nil {
		t.Fatal(err)
	}
	if cleared.BankID != nil && *cleared.BankID != "" {
		t.Fatalf("bank still set %+v", cleared.BankID)
	}

	moved, _ := json.Marshal(map[string]any{
		"name": "Вклад банк", "bank_id": "",
		"opened_on": "2026-01-10", "interest_rate": 15.5,
		"interest_period": "day", "interest_anchor": "opened_on",
	})
	resp, err = env.authedRequest(http.MethodPut, "/api/v2/wallets/"+acc.ID, bytes.NewReader(moved))
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("move opened_on status %d", resp.StatusCode)
	}
	var updated struct {
		Deposit *struct {
			OpenedOn string `json:"opened_on"`
		} `json:"deposit"`
	}
	if err := json.NewDecoder(resp.Body).Decode(&updated); err != nil {
		t.Fatal(err)
	}
	if updated.Deposit == nil || updated.Deposit.OpenedOn != "2026-01-10" {
		t.Fatalf("opened_on %+v", updated.Deposit)
	}
	resp, err = env.authedRequest(http.MethodGet, "/api/v2/wallets/"+acc.ID+"/rate-history", nil)
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	var movedHistory []struct {
		EffectiveFrom string `json:"effective_from"`
	}
	if err := json.NewDecoder(resp.Body).Decode(&movedHistory); err != nil {
		t.Fatal(err)
	}
	if len(movedHistory) != 1 || movedHistory[0].EffectiveFrom != "2026-01-10" {
		t.Fatalf("rate history after opened_on %+v", movedHistory)
	}
}

func TestDepositOrdinaryIncomeAndExpenseHTTP(t *testing.T) {
	env := setupConfigured(t)
	env.login(t, "admin", "secret123")

	body, _ := json.Marshal(map[string]any{
		"name": "Вклад", "type": "deposit", "initial_balance": "100.00",
		"opened_on": "2026-01-15",
	})
	resp, err := env.authedRequest(http.MethodPost, "/api/v2/wallets", bytes.NewReader(body))
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusCreated {
		t.Fatalf("create deposit status %d", resp.StatusCode)
	}
	var acc struct {
		ID string `json:"id"`
	}
	if err := json.NewDecoder(resp.Body).Decode(&acc); err != nil {
		t.Fatal(err)
	}

	incomeCat := getCategoryByType(t, env, "income")
	expenseCat := getCategoryByType(t, env, "expense")
	for _, row := range []map[string]any{
		{
			"wallet_id": acc.ID, "type": "income", "amount": "10.00",
			"category_id": incomeCat, "transaction_date": "2026-02-01 12:00:00",
		},
		{
			"wallet_id": acc.ID, "type": "expense", "amount": "4.00",
			"category_id": expenseCat, "transaction_date": "2026-02-02 12:00:00",
		},
	} {
		raw, _ := json.Marshal(row)
		resp, err = env.authedRequest(http.MethodPost, "/api/v2/transactions", bytes.NewReader(raw))
		if err != nil {
			t.Fatal(err)
		}
		resp.Body.Close()
		if resp.StatusCode != http.StatusCreated {
			t.Fatalf("create %s status %d", row["type"], resp.StatusCode)
		}
	}

	early, _ := json.Marshal(map[string]any{
		"wallet_id": acc.ID, "type": "expense", "amount": "1.00",
		"category_id": expenseCat, "transaction_date": "2026-01-01 12:00:00",
	})
	resp, err = env.authedRequest(http.MethodPost, "/api/v2/transactions", bytes.NewReader(early))
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusBadRequest {
		t.Fatalf("before opened_on status %d", resp.StatusCode)
	}

	balResp, err := env.authedRequest(http.MethodGet, "/api/v2/wallets/"+acc.ID+"/balance", nil)
	if err != nil {
		t.Fatal(err)
	}
	defer balResp.Body.Close()
	var bal struct {
		Balance int64 `json:"balance"`
	}
	if err := json.NewDecoder(balResp.Body).Decode(&bal); err != nil {
		t.Fatal(err)
	}
	if bal.Balance != 106_00 {
		t.Fatalf("balance %d", bal.Balance)
	}
}
