package http_server_test

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"sync"
	"testing"

	"github.com/kai-zer-ru/buhgalter/internal/bank"
	"github.com/kai-zer-ru/buhgalter/internal/category_seed"
)

func seedBanks(t *testing.T, env *testEnv) {
	t.Helper()
	if err := bank.SeedIfEmpty(context.Background(), env.db); err != nil {
		t.Fatalf("seed banks: %v", err)
	}
}

func TestBanksEndpoint(t *testing.T) {
	env := setupConfigured(t)
	seedBanks(t, env)

	resp, err := http.Get(env.server.URL + "/api/v2/banks")
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("banks status %d", resp.StatusCode)
	}
	var banks []struct {
		ID   string `json:"id"`
		Name string `json:"name"`
	}
	_ = json.NewDecoder(resp.Body).Decode(&banks)
	if len(banks) < 10 {
		t.Fatalf("expected seeded banks, got %d", len(banks))
	}
}

func TestCreateCashWallet(t *testing.T) {
	env := setupConfigured(t)
	env.login(t, "admin", "secret123")

	body, _ := json.Marshal(map[string]string{
		"name": "Наличные", "type": "cash", "initial_balance": "1500.00",
	})
	resp, err := env.authedRequest(http.MethodPost, "/api/v2/wallets", bytes.NewReader(body))
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusCreated {
		t.Fatalf("create cash status %d", resp.StatusCode)
	}
	var acc struct {
		InitialBalance int64  `json:"initial_balance"`
		Balance        int64  `json:"balance"`
		BalanceDisplay string `json:"balance_display"`
		IsPrimary      bool   `json:"is_primary"`
	}
	_ = json.NewDecoder(resp.Body).Decode(&acc)
	if acc.InitialBalance != 150000 || acc.Balance != 150000 {
		t.Fatalf("expected 150000 kopecks, got %d/%d", acc.InitialBalance, acc.Balance)
	}
	if acc.BalanceDisplay != "1500.00" {
		t.Fatalf("balance display %q", acc.BalanceDisplay)
	}
	if !acc.IsPrimary {
		t.Fatal("first wallet should be primary")
	}
}

func TestCreateBankWalletRequiresBankID(t *testing.T) {
	env := setupConfigured(t)
	seedBanks(t, env)
	env.login(t, "admin", "secret123")

	body, _ := json.Marshal(map[string]string{
		"name": "Тинькофф", "type": "bank", "initial_balance": "0",
	})
	resp, err := env.authedRequest(http.MethodPost, "/api/v2/wallets", bytes.NewReader(body))
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusBadRequest {
		t.Fatalf("expected 400, got %d", resp.StatusCode)
	}

	body2, _ := json.Marshal(map[string]string{
		"name": "Тинькофф", "type": "bank", "bank_id": "tinkoff", "initial_balance": "0",
	})
	resp2, err := env.authedRequest(http.MethodPost, "/api/v2/wallets", bytes.NewReader(body2))
	if err != nil {
		t.Fatal(err)
	}
	defer resp2.Body.Close()
	if resp2.StatusCode != http.StatusCreated {
		t.Fatalf("create bank status %d", resp2.StatusCode)
	}
}

func TestWalletPrimary(t *testing.T) {
	env := setupConfigured(t)
	env.login(t, "admin", "secret123")

	create := func(name string) string {
		t.Helper()
		body, _ := json.Marshal(map[string]string{
			"name": name, "type": "cash", "initial_balance": "0",
		})
		resp, err := env.authedRequest(http.MethodPost, "/api/v2/wallets", bytes.NewReader(body))
		if err != nil {
			t.Fatal(err)
		}
		defer resp.Body.Close()
		var acc struct {
			ID string `json:"id"`
		}
		_ = json.NewDecoder(resp.Body).Decode(&acc)
		return acc.ID
	}

	first := create("Первый")
	second := create("Второй")

	primResp, err := env.authedRequest(http.MethodPost, "/api/v2/wallets/"+second+"/primary", nil)
	if err != nil {
		t.Fatal(err)
	}
	defer primResp.Body.Close()
	if primResp.StatusCode != http.StatusOK {
		t.Fatalf("set primary status %d", primResp.StatusCode)
	}

	listResp, err := env.authedRequest(http.MethodGet, "/api/v2/wallets", nil)
	if err != nil {
		t.Fatal(err)
	}
	defer listResp.Body.Close()
	var wallets []struct {
		ID        string `json:"id"`
		IsPrimary bool   `json:"is_primary"`
	}
	_ = json.NewDecoder(listResp.Body).Decode(&wallets)
	var primaryCount int
	for _, a := range wallets {
		if a.IsPrimary {
			primaryCount++
			if a.ID != second {
				t.Fatalf("expected second wallet primary, got %s", a.ID)
			}
		}
	}
	if primaryCount != 1 {
		t.Fatalf("expected exactly one primary, got %d", primaryCount)
	}

	archResp, err := env.authedRequest(http.MethodPost, "/api/v2/wallets/"+second+"/archive", nil)
	if err != nil {
		t.Fatal(err)
	}
	archResp.Body.Close()

	listResp2, err := env.authedRequest(http.MethodGet, "/api/v2/wallets", nil)
	if err != nil {
		t.Fatal(err)
	}
	defer listResp2.Body.Close()
	wallets = nil
	_ = json.NewDecoder(listResp2.Body).Decode(&wallets)
	primaryCount = 0
	for _, a := range wallets {
		if a.IsPrimary {
			primaryCount++
			if a.ID != first {
				t.Fatalf("after archive expected first promoted, got %s", a.ID)
			}
		}
	}
	if primaryCount != 1 {
		t.Fatalf("expected one primary after archive, got %d", primaryCount)
	}
}

func TestWalletPrimaryRejectsCreditCard(t *testing.T) {
	env := setupConfigured(t)
	seedBanks(t, env)
	env.login(t, "admin", "secret123")

	cashBody, _ := json.Marshal(map[string]string{
		"name": "Наличные", "type": "cash", "initial_balance": "0",
	})
	cashResp, err := env.authedRequest(http.MethodPost, "/api/v2/wallets", bytes.NewReader(cashBody))
	if err != nil {
		t.Fatal(err)
	}
	defer cashResp.Body.Close()
	if cashResp.StatusCode != http.StatusCreated {
		t.Fatalf("create cash status %d", cashResp.StatusCode)
	}

	ccBody, _ := json.Marshal(map[string]string{
		"name":            "Карта",
		"type":            "credit_card",
		"bank_id":         "tinkoff",
		"credit_limit":    "100000.00",
		"initial_balance": "0",
	})
	ccResp, err := env.authedRequest(http.MethodPost, "/api/v2/wallets", bytes.NewReader(ccBody))
	if err != nil {
		t.Fatal(err)
	}
	defer ccResp.Body.Close()
	var cc struct {
		ID        string `json:"id"`
		IsPrimary bool   `json:"is_primary"`
	}
	_ = json.NewDecoder(ccResp.Body).Decode(&cc)
	if ccResp.StatusCode != http.StatusCreated {
		t.Fatalf("create credit card status %d", ccResp.StatusCode)
	}
	if cc.IsPrimary {
		t.Fatal("credit card must not become primary on create")
	}

	primResp, err := env.authedRequest(http.MethodPost, "/api/v2/wallets/"+cc.ID+"/primary", nil)
	if err != nil {
		t.Fatal(err)
	}
	defer primResp.Body.Close()
	if primResp.StatusCode != http.StatusBadRequest {
		t.Fatalf("set primary on credit card status %d, want 400", primResp.StatusCode)
	}
}

func TestArchiveWalletHiddenFromActiveList(t *testing.T) {
	env := setupConfigured(t)
	env.login(t, "admin", "secret123")

	body, _ := json.Marshal(map[string]string{
		"name": "Кошелёк", "type": "cash", "initial_balance": "100",
	})
	createResp, err := env.authedRequest(http.MethodPost, "/api/v2/wallets", bytes.NewReader(body))
	if err != nil {
		t.Fatal(err)
	}
	var acc struct {
		ID string `json:"id"`
	}
	_ = json.NewDecoder(createResp.Body).Decode(&acc)
	createResp.Body.Close()

	targetID := createTestWallet(t, env, "Приёмник")

	archResp, err := env.authedRequest(
		http.MethodPost,
		"/api/v2/wallets/"+acc.ID+"/archive?transfer_to_wallet_id="+targetID,
		nil,
	)
	if err != nil {
		t.Fatal(err)
	}
	archResp.Body.Close()
	if archResp.StatusCode != http.StatusOK {
		t.Fatalf("archive status %d", archResp.StatusCode)
	}

	listResp, err := env.authedRequest(http.MethodGet, "/api/v2/wallets", nil)
	if err != nil {
		t.Fatal(err)
	}
	defer listResp.Body.Close()
	var active []struct {
		ID string `json:"id"`
	}
	_ = json.NewDecoder(listResp.Body).Decode(&active)
	for _, a := range active {
		if a.ID == acc.ID {
			t.Fatal("archived wallet should not appear in active list")
		}
	}

	archListResp, err := env.authedRequest(http.MethodGet, "/api/v2/wallets?status=archived", nil)
	if err != nil {
		t.Fatal(err)
	}
	defer archListResp.Body.Close()
	var archived []struct {
		ID string `json:"id"`
	}
	_ = json.NewDecoder(archListResp.Body).Decode(&archived)
	found := false
	for _, a := range archived {
		if a.ID == acc.ID {
			found = true
		}
	}
	if !found {
		t.Fatal("archived wallet should appear in archived list")
	}
}

func TestCategoriesIsolatedPerUser(t *testing.T) {
	env := setupConfigured(t)
	env.login(t, "admin", "secret123")

	catBody, _ := json.Marshal(map[string]string{
		"name": "Моя категория", "type": "expense", "icon": "default",
	})
	catResp, err := env.authedRequest(http.MethodPost, "/api/v2/categories", bytes.NewReader(catBody))
	if err != nil {
		t.Fatal(err)
	}
	var cat struct {
		ID string `json:"id"`
	}
	_ = json.NewDecoder(catResp.Body).Decode(&cat)
	catResp.Body.Close()

	userBody, _ := json.Marshal(map[string]any{
		"login": "user2", "password": "password1", "password_confirm": "password1",
		"display_name": "User2", "is_admin": false,
	})
	userResp, err := env.authedRequest(http.MethodPost, "/api/v2/admin/users", bytes.NewReader(userBody))
	if err != nil {
		t.Fatal(err)
	}
	userResp.Body.Close()

	env.login(t, "user2", "password1")
	listResp, err := env.authedRequest(http.MethodGet, "/api/v2/categories?type=expense", nil)
	if err != nil {
		t.Fatal(err)
	}
	defer listResp.Body.Close()
	var cats []struct {
		Name string `json:"name"`
	}
	_ = json.NewDecoder(listResp.Body).Decode(&cats)
	for _, c := range cats {
		if c.Name == "Моя категория" {
			t.Fatal("other user should not see admin's custom category")
		}
	}
}

func TestDefaultCategoriesOnUserCreate(t *testing.T) {
	env := setupConfigured(t)
	env.login(t, "admin", "secret123")

	body, _ := json.Marshal(map[string]any{
		"login": "catuser", "password": "password1", "password_confirm": "password1",
		"display_name": "Cat", "is_admin": false,
	})
	resp, err := env.authedRequest(http.MethodPost, "/api/v2/admin/users", bytes.NewReader(body))
	if err != nil {
		t.Fatal(err)
	}
	resp.Body.Close()

	env.login(t, "catuser", "password1")
	listResp, err := env.authedRequest(http.MethodGet, "/api/v2/categories", nil)
	if err != nil {
		t.Fatal(err)
	}
	defer listResp.Body.Close()
	var cats []struct {
		Name     string `json:"name"`
		Type     string `json:"type"`
		IsSystem bool   `json:"is_system"`
	}
	_ = json.NewDecoder(listResp.Body).Decode(&cats)
	if len(cats) != category_seed.DefaultCount {
		t.Fatalf("expected %d default categories, got %d", category_seed.DefaultCount, len(cats))
	}
	var debtCount, creditCount, commissionCount int
	for _, c := range cats {
		if c.Name == "Долги" && c.IsSystem {
			debtCount++
		}
		if c.Name == "Кредиты" && c.IsSystem && c.Type == "expense" {
			creditCount++
		}
		if c.Name == category_seed.CommissionCategoryName && c.IsSystem && c.Type == "expense" {
			commissionCount++
		}
	}
	if debtCount != 2 {
		t.Fatalf("expected 2 system Долги categories, got %d", debtCount)
	}
	if creditCount != 1 {
		t.Fatalf("expected 1 system Кредиты category, got %d", creditCount)
	}
	if commissionCount != 1 {
		t.Fatalf("expected 1 system %s category, got %d", category_seed.CommissionCategoryName, commissionCount)
	}
}

func TestCreateCreditCardWallet(t *testing.T) {
	env := setupConfigured(t)
	seedBanks(t, env)
	env.login(t, "admin", "secret123")

	body, _ := json.Marshal(map[string]string{
		"name": "Тинькофф Black", "type": "cash", "initial_balance": "0",
	})
	resp, err := env.authedRequest(http.MethodPost, "/api/v2/wallets", bytes.NewReader(body))
	if err != nil {
		t.Fatal(err)
	}
	resp.Body.Close()
	if resp.StatusCode != http.StatusCreated {
		t.Fatalf("create debit status %d", resp.StatusCode)
	}

	bodyCC, _ := json.Marshal(map[string]string{
		"name":            "Кредитка",
		"type":            "credit_card",
		"bank_id":         "tinkoff",
		"credit_limit":    "65000.00",
		"initial_balance": "0",
	})
	respCC, err := env.authedRequest(http.MethodPost, "/api/v2/wallets", bytes.NewReader(bodyCC))
	if err != nil {
		t.Fatal(err)
	}
	defer respCC.Body.Close()
	if respCC.StatusCode != http.StatusCreated {
		t.Fatalf("create credit card status %d", respCC.StatusCode)
	}
	var acc struct {
		Type               string `json:"type"`
		CreditLimit        int64  `json:"credit_limit"`
		CreditLimitDisplay string `json:"credit_limit_display"`
	}
	_ = json.NewDecoder(respCC.Body).Decode(&acc)
	if acc.Type != "credit_card" || acc.CreditLimit != 6500000 {
		t.Fatalf("unexpected credit card: %+v", acc)
	}
	if acc.CreditLimitDisplay != "65000.00" {
		t.Fatalf("credit limit display %q", acc.CreditLimitDisplay)
	}
}

func TestArchiveCreditCardRequiresFullBalance(t *testing.T) {
	env := setupConfigured(t)
	seedBanks(t, env)
	env.login(t, "admin", "secret123")

	bodyCC, _ := json.Marshal(map[string]string{
		"name":            "Кредитка архив",
		"type":            "credit_card",
		"bank_id":         "tinkoff",
		"credit_limit":    "1000.00",
		"initial_balance": "0",
	})
	respCC, err := env.authedRequest(http.MethodPost, "/api/v2/wallets", bytes.NewReader(bodyCC))
	if err != nil {
		t.Fatal(err)
	}
	defer respCC.Body.Close()
	if respCC.StatusCode != http.StatusCreated {
		t.Fatalf("create credit card status %d", respCC.StatusCode)
	}
	var created struct {
		ID string `json:"id"`
	}
	_ = json.NewDecoder(respCC.Body).Decode(&created)

	archResp, err := env.authedRequest(http.MethodPost, "/api/v2/wallets/"+created.ID+"/archive", nil)
	if err != nil {
		t.Fatal(err)
	}
	defer archResp.Body.Close()
	if archResp.StatusCode != http.StatusBadRequest {
		t.Fatalf("archive unpaid card status %d, want 400", archResp.StatusCode)
	}

	bodyPaid, _ := json.Marshal(map[string]string{
		"name":            "Кредитка оплачена",
		"type":            "credit_card",
		"bank_id":         "tinkoff",
		"credit_limit":    "1000.00",
		"initial_balance": "1000.00",
	})
	respPaid, err := env.authedRequest(http.MethodPost, "/api/v2/wallets", bytes.NewReader(bodyPaid))
	if err != nil {
		t.Fatal(err)
	}
	defer respPaid.Body.Close()
	if respPaid.StatusCode != http.StatusCreated {
		t.Fatalf("create paid credit card status %d", respPaid.StatusCode)
	}
	var paid struct {
		ID string `json:"id"`
	}
	_ = json.NewDecoder(respPaid.Body).Decode(&paid)

	archResp2, err := env.authedRequest(http.MethodPost, "/api/v2/wallets/"+paid.ID+"/archive", nil)
	if err != nil {
		t.Fatal(err)
	}
	defer archResp2.Body.Close()
	if archResp2.StatusCode != http.StatusOK {
		t.Fatalf("archive paid card status %d", archResp2.StatusCode)
	}
}

func TestDeleteCreditCardRequiresFullBalance(t *testing.T) {
	env := setupConfigured(t)
	seedBanks(t, env)
	env.login(t, "admin", "secret123")

	bodyCC, _ := json.Marshal(map[string]string{
		"name":            "Кредитка удаление",
		"type":            "credit_card",
		"bank_id":         "tinkoff",
		"credit_limit":    "1000.00",
		"initial_balance": "0",
	})
	respCC, err := env.authedRequest(http.MethodPost, "/api/v2/wallets", bytes.NewReader(bodyCC))
	if err != nil {
		t.Fatal(err)
	}
	defer respCC.Body.Close()
	var created struct {
		ID string `json:"id"`
	}
	_ = json.NewDecoder(respCC.Body).Decode(&created)

	delResp, err := env.authedRequest(http.MethodDelete, "/api/v2/wallets/"+created.ID, nil)
	if err != nil {
		t.Fatal(err)
	}
	defer delResp.Body.Close()
	if delResp.StatusCode != http.StatusBadRequest {
		t.Fatalf("delete unpaid card status %d, want 400", delResp.StatusCode)
	}

	bodyPaid, _ := json.Marshal(map[string]string{
		"name":            "Кредитка удалена",
		"type":            "credit_card",
		"bank_id":         "tinkoff",
		"credit_limit":    "1000.00",
		"initial_balance": "1000.00",
	})
	respPaid, err := env.authedRequest(http.MethodPost, "/api/v2/wallets", bytes.NewReader(bodyPaid))
	if err != nil {
		t.Fatal(err)
	}
	defer respPaid.Body.Close()
	var paid struct {
		ID string `json:"id"`
	}
	_ = json.NewDecoder(respPaid.Body).Decode(&paid)

	delResp2, err := env.authedRequest(http.MethodDelete, "/api/v2/wallets/"+paid.ID, nil)
	if err != nil {
		t.Fatal(err)
	}
	defer delResp2.Body.Close()
	if delResp2.StatusCode != http.StatusNoContent {
		t.Fatalf("delete paid card status %d, want 204", delResp2.StatusCode)
	}
}

func TestDeleteWalletSoftDelete(t *testing.T) {
	env := setupConfigured(t)
	env.login(t, "admin", "secret123")

	targetID := createTestWallet(t, env, "Целевой")
	accID := createTestWallet(t, env, "На удаление")
	catID := getExpenseCategory(t, env)

	txBody, _ := json.Marshal(map[string]any{
		"wallet_id": accID, "type": "expense", "amount": "50.00",
		"category_id": catID, "transaction_date": "2020-01-15 12:00:00",
	})
	txResp, err := env.authedRequest(http.MethodPost, "/api/v2/transactions", bytes.NewReader(txBody))
	if err != nil {
		t.Fatal(err)
	}
	txResp.Body.Close()
	if txResp.StatusCode != http.StatusCreated {
		t.Fatalf("create transaction status %d", txResp.StatusCode)
	}

	delResp, err := env.authedRequest(http.MethodDelete, "/api/v2/wallets/"+accID+"?transfer_to_wallet_id="+targetID, nil)
	if err != nil {
		t.Fatal(err)
	}
	defer delResp.Body.Close()
	if delResp.StatusCode != http.StatusNoContent {
		t.Fatalf("delete wallet status %d", delResp.StatusCode)
	}

	getResp, err := env.authedRequest(http.MethodGet, "/api/v2/wallets/"+accID, nil)
	if err != nil {
		t.Fatal(err)
	}
	defer getResp.Body.Close()
	if getResp.StatusCode != http.StatusOK {
		t.Fatalf("get deleted wallet status %d", getResp.StatusCode)
	}
	var got struct {
		ID     string `json:"id"`
		Status string `json:"status"`
	}
	_ = json.NewDecoder(getResp.Body).Decode(&got)
	if got.ID != accID || got.Status != "deleted" {
		t.Fatalf("expected deleted wallet, got %+v", got)
	}

	activeResp, err := env.authedRequest(http.MethodGet, "/api/v2/wallets", nil)
	if err != nil {
		t.Fatal(err)
	}
	defer activeResp.Body.Close()
	var active []struct {
		ID string `json:"id"`
	}
	_ = json.NewDecoder(activeResp.Body).Decode(&active)
	for _, a := range active {
		if a.ID == accID {
			t.Fatal("deleted wallet should not appear in active list")
		}
	}

	deletedListResp, err := env.authedRequest(http.MethodGet, "/api/v2/wallets?status=deleted", nil)
	if err != nil {
		t.Fatal(err)
	}
	defer deletedListResp.Body.Close()
	var deleted []struct {
		ID string `json:"id"`
	}
	_ = json.NewDecoder(deletedListResp.Body).Decode(&deleted)
	found := false
	for _, a := range deleted {
		if a.ID == accID {
			found = true
		}
	}
	if !found {
		t.Fatal("deleted wallet should appear in deleted list")
	}

	updBody, _ := json.Marshal(map[string]string{"name": "Новое имя"})
	updResp, err := env.authedRequest(http.MethodPut, "/api/v2/wallets/"+accID, bytes.NewReader(updBody))
	if err != nil {
		t.Fatal(err)
	}
	updResp.Body.Close()
	if updResp.StatusCode != http.StatusBadRequest {
		t.Fatalf("update deleted wallet status %d, want 400", updResp.StatusCode)
	}

	listTxResp, err := env.authedRequest(http.MethodGet, "/api/v2/transactions?wallet_id="+accID, nil)
	if err != nil {
		t.Fatal(err)
	}
	defer listTxResp.Body.Close()
	var txList struct {
		Data []struct {
			WalletStatus string `json:"wallet_status"`
		} `json:"data"`
	}
	_ = json.NewDecoder(listTxResp.Body).Decode(&txList)
	if len(txList.Data) == 0 {
		t.Fatal("expected transaction on deleted wallet")
	}
	if txList.Data[0].WalletStatus != "deleted" {
		t.Fatalf("expected wallet_status deleted, got %q", txList.Data[0].WalletStatus)
	}

	transferResp, err := env.authedRequest(http.MethodGet, "/api/v2/transactions?wallet_id="+targetID+"&type=transfer", nil)
	if err != nil {
		t.Fatal(err)
	}
	defer transferResp.Body.Close()
	var transferList struct {
		Data []struct {
			Description string `json:"description"`
			Amount      int64  `json:"amount"`
		} `json:"data"`
	}
	_ = json.NewDecoder(transferResp.Body).Decode(&transferList)
	if len(transferList.Data) == 0 {
		t.Fatal("expected transfer to target wallet on delete")
	}
	if transferList.Data[0].Description != "Удаление счёта \"На удаление\"" {
		t.Fatalf("unexpected transfer description %q", transferList.Data[0].Description)
	}
}

func TestDeleteWalletRequiresTransferTarget(t *testing.T) {
	env := setupConfigured(t)
	env.login(t, "admin", "secret123")

	accID := createTestWallet(t, env, "С балансом")

	delResp, err := env.authedRequest(http.MethodDelete, "/api/v2/wallets/"+accID, nil)
	if err != nil {
		t.Fatal(err)
	}
	defer delResp.Body.Close()
	if delResp.StatusCode != http.StatusBadRequest {
		t.Fatalf("delete without transfer target status %d, want 400", delResp.StatusCode)
	}
}

func TestArchiveWalletWithBalanceTransfer(t *testing.T) {
	env := setupConfigured(t)
	env.login(t, "admin", "secret123")

	targetID := createTestWallet(t, env, "Целевой")
	accID := createTestWallet(t, env, "На архив")

	archResp, err := env.authedRequest(
		http.MethodPost,
		"/api/v2/wallets/"+accID+"/archive?transfer_to_wallet_id="+targetID,
		nil,
	)
	if err != nil {
		t.Fatal(err)
	}
	defer archResp.Body.Close()
	if archResp.StatusCode != http.StatusOK {
		t.Fatalf("archive wallet status %d", archResp.StatusCode)
	}
	var archived struct {
		ID     string `json:"id"`
		Status string `json:"status"`
	}
	_ = json.NewDecoder(archResp.Body).Decode(&archived)
	if archived.ID != accID || archived.Status != "archived" {
		t.Fatalf("expected archived wallet, got %+v", archived)
	}

	transferResp, err := env.authedRequest(http.MethodGet, "/api/v2/transactions?wallet_id="+targetID+"&type=transfer", nil)
	if err != nil {
		t.Fatal(err)
	}
	defer transferResp.Body.Close()
	var transferList struct {
		Data []struct {
			Description string `json:"description"`
		} `json:"data"`
	}
	_ = json.NewDecoder(transferResp.Body).Decode(&transferList)
	if len(transferList.Data) == 0 {
		t.Fatal("expected transfer to target wallet on archive")
	}
	if transferList.Data[0].Description != "Архивация счёта \"На архив\"" {
		t.Fatalf("unexpected transfer description %q", transferList.Data[0].Description)
	}
}

func TestArchiveWalletRequiresTransferTarget(t *testing.T) {
	env := setupConfigured(t)
	env.login(t, "admin", "secret123")

	accID := createTestWallet(t, env, "С балансом")

	archResp, err := env.authedRequest(http.MethodPost, "/api/v2/wallets/"+accID+"/archive", nil)
	if err != nil {
		t.Fatal(err)
	}
	defer archResp.Body.Close()
	if archResp.StatusCode != http.StatusBadRequest {
		t.Fatalf("archive without transfer target status %d, want 400", archResp.StatusCode)
	}
}

func countWalletTransferLegs(t *testing.T, env *testEnv, walletID string) int {
	t.Helper()
	var n int
	if err := env.db.QueryRow(`SELECT COUNT(*) FROM transactions WHERE wallet_id = $1 AND type = 'transfer'`, walletID).Scan(&n); err != nil {
		t.Fatal(err)
	}
	return n
}

func TestArchiveWalletTransferRollsBackIfStatusFails(t *testing.T) {
	env := setupConfigured(t)
	env.login(t, "admin", "secret123")

	targetID := createTestWallet(t, env, "Целевой")
	accID := createTestWallet(t, env, "На архив")

	_, err := env.db.Exec(`
	CREATE OR REPLACE FUNCTION test_fail_archive_status()
	RETURNS trigger AS $$
	BEGIN
		RAISE EXCEPTION 'test-fail-status';
	END;
	$$ LANGUAGE plpgsql;
`)
	if err != nil {
		t.Fatal(err)
	}
	_, err = env.db.Exec(`
	CREATE TRIGGER test_fail_archive_status
	BEFORE UPDATE OF status ON wallets
	FOR EACH ROW
	WHEN (NEW.status = 'archived')
	EXECUTE FUNCTION test_fail_archive_status();
`)
	if err != nil {
		t.Fatal(err)
	}

	archResp, err := env.authedRequest(
		http.MethodPost,
		"/api/v2/wallets/"+accID+"/archive?transfer_to_wallet_id="+targetID,
		nil,
	)
	if err != nil {
		t.Fatal(err)
	}
	defer archResp.Body.Close()
	if archResp.StatusCode != http.StatusInternalServerError {
		t.Fatalf("archive status %d, want 500", archResp.StatusCode)
	}
	if n := countWalletTransferLegs(t, env, accID); n != 0 {
		t.Fatalf("transfer legs after rollback = %d, want 0", n)
	}

	getResp, err := env.authedRequest(http.MethodGet, "/api/v2/wallets/"+accID, nil)
	if err != nil {
		t.Fatal(err)
	}
	defer getResp.Body.Close()
	var acc struct {
		Status string `json:"status"`
	}
	_ = json.NewDecoder(getResp.Body).Decode(&acc)
	if acc.Status != "active" {
		t.Fatalf("status after failed archive %q, want active", acc.Status)
	}
}

func TestArchiveWalletConcurrentTransferOnce(t *testing.T) {
	env := setupConfigured(t)
	env.login(t, "admin", "secret123")

	targetID := createTestWallet(t, env, "Целевой")
	accID := createTestWallet(t, env, "На архив")

	var wg sync.WaitGroup
	codes := make([]int, 2)
	for i := range 2 {
		wg.Add(1)
		go func(i int) {
			defer wg.Done()
			resp, err := env.authedRequest(
				http.MethodPost,
				"/api/v2/wallets/"+accID+"/archive?transfer_to_wallet_id="+targetID,
				nil,
			)
			if err != nil {
				t.Errorf("archive request: %v", err)
				return
			}
			defer resp.Body.Close()
			codes[i] = resp.StatusCode
		}(i)
	}
	wg.Wait()

	ok := 0
	for _, c := range codes {
		if c == http.StatusOK {
			ok++
		}
	}
	if ok == 0 {
		t.Fatalf("expected at least one 200, got %v", codes)
	}
	if n := countWalletTransferLegs(t, env, accID); n != 1 {
		t.Fatalf("transfer legs = %d, want 1 (codes %v)", n, codes)
	}
}

func TestArchiveThenDeleteIgnoresStaleStoredBalance(t *testing.T) {
	env := setupConfigured(t)
	env.login(t, "admin", "secret123")

	targetID := createTestWallet(t, env, "Целевой")
	accID := createTestWallet(t, env, "На архив")

	archResp, err := env.authedRequest(
		http.MethodPost,
		"/api/v2/wallets/"+accID+"/archive?transfer_to_wallet_id="+targetID,
		nil,
	)
	if err != nil {
		t.Fatal(err)
	}
	archResp.Body.Close()
	if archResp.StatusCode != http.StatusOK {
		t.Fatalf("archive status %d", archResp.StatusCode)
	}
	if n := countWalletTransferLegs(t, env, accID); n != 1 {
		t.Fatalf("after archive transfer legs = %d, want 1", n)
	}

	if _, err := env.db.Exec(`UPDATE wallets SET current_balance = 100000 WHERE id = $1`, accID); err != nil {
		t.Fatal(err)
	}

	arch2, err := env.authedRequest(
		http.MethodPost,
		"/api/v2/wallets/"+accID+"/archive?transfer_to_wallet_id="+targetID,
		nil,
	)
	if err != nil {
		t.Fatal(err)
	}
	arch2.Body.Close()
	if arch2.StatusCode != http.StatusOK {
		t.Fatalf("second archive status %d", arch2.StatusCode)
	}

	delResp, err := env.authedRequest(
		http.MethodDelete,
		"/api/v2/wallets/"+accID+"?transfer_to_wallet_id="+targetID,
		nil,
	)
	if err != nil {
		t.Fatal(err)
	}
	delResp.Body.Close()
	if delResp.StatusCode != http.StatusNoContent {
		t.Fatalf("delete status %d, want 204", delResp.StatusCode)
	}
	if n := countWalletTransferLegs(t, env, accID); n != 1 {
		t.Fatalf("transfer legs after stale retry = %d, want 1", n)
	}
}

func TestDeleteWalletTransferRollsBackIfStatusFails(t *testing.T) {
	env := setupConfigured(t)
	env.login(t, "admin", "secret123")

	targetID := createTestWallet(t, env, "Целевой")
	accID := createTestWallet(t, env, "На удаление")

	_, err := env.db.Exec(`
	CREATE OR REPLACE FUNCTION test_fail_delete_status()
	RETURNS trigger AS $$
	BEGIN
		RAISE EXCEPTION 'test-fail-status';
	END;
	$$ LANGUAGE plpgsql;
`)
	if err != nil {
		t.Fatal(err)
	}
	_, err = env.db.Exec(`
	CREATE TRIGGER test_fail_delete_status
	BEFORE UPDATE OF status ON wallets
	FOR EACH ROW
	WHEN (NEW.status = 'deleted')
	EXECUTE FUNCTION test_fail_delete_status();
`)
	if err != nil {
		t.Fatal(err)
	}

	delResp, err := env.authedRequest(
		http.MethodDelete,
		"/api/v2/wallets/"+accID+"?transfer_to_wallet_id="+targetID,
		nil,
	)
	if err != nil {
		t.Fatal(err)
	}
	defer delResp.Body.Close()
	if delResp.StatusCode != http.StatusInternalServerError {
		t.Fatalf("delete status %d, want 500", delResp.StatusCode)
	}
	if n := countWalletTransferLegs(t, env, accID); n != 0 {
		t.Fatalf("transfer legs after rollback = %d, want 0", n)
	}
}

func TestArchiveWalletTransfersStoredBalance(t *testing.T) {
	env := setupConfigured(t)
	env.login(t, "admin", "secret123")

	targetID := createTestWallet(t, env, "Целевой")

	body, _ := json.Marshal(map[string]string{
		"name": "Дрейф", "type": "cash", "initial_balance": "0",
	})
	createResp, err := env.authedRequest(http.MethodPost, "/api/v2/wallets", bytes.NewReader(body))
	if err != nil {
		t.Fatal(err)
	}
	var created struct {
		ID string `json:"id"`
	}
	_ = json.NewDecoder(createResp.Body).Decode(&created)
	createResp.Body.Close()
	if created.ID == "" {
		t.Fatal("expected wallet id")
	}

	const driftBalance int64 = 75_000
	if _, err := env.db.Exec(`UPDATE wallets SET current_balance = $1 WHERE id = $2`, driftBalance, created.ID); err != nil {
		t.Fatal(err)
	}

	archResp, err := env.authedRequest(
		http.MethodPost,
		"/api/v2/wallets/"+created.ID+"/archive?transfer_to_wallet_id="+targetID,
		nil,
	)
	if err != nil {
		t.Fatal(err)
	}
	defer archResp.Body.Close()
	if archResp.StatusCode != http.StatusOK {
		t.Fatalf("archive wallet status %d", archResp.StatusCode)
	}

	transferResp, err := env.authedRequest(http.MethodGet, "/api/v2/transactions?wallet_id="+targetID+"&type=transfer", nil)
	if err != nil {
		t.Fatal(err)
	}
	defer transferResp.Body.Close()
	var transferList struct {
		Data []struct {
			Amount int64 `json:"amount"`
		} `json:"data"`
	}
	_ = json.NewDecoder(transferResp.Body).Decode(&transferList)
	if len(transferList.Data) == 0 {
		t.Fatal("expected transfer to target wallet on archive")
	}
	if transferList.Data[0].Amount != driftBalance {
		t.Fatalf("transfer amount %d, want %d", transferList.Data[0].Amount, driftBalance)
	}
}

func TestChangeCreditLimitIncreaseAdjustsBalance(t *testing.T) {
	env := setupConfigured(t)
	seedBanks(t, env)
	env.login(t, "admin", "secret123")

	bodyCC, _ := json.Marshal(map[string]string{
		"name":            "Кредитка лимит up",
		"type":            "credit_card",
		"bank_id":         "tinkoff",
		"credit_limit":    "1000.00",
		"initial_balance": "700.00",
	})
	respCC, err := env.authedRequest(http.MethodPost, "/api/v2/wallets", bytes.NewReader(bodyCC))
	if err != nil {
		t.Fatal(err)
	}
	defer respCC.Body.Close()
	if respCC.StatusCode != http.StatusCreated {
		t.Fatalf("create credit card status %d", respCC.StatusCode)
	}
	var created struct {
		ID string `json:"id"`
	}
	_ = json.NewDecoder(respCC.Body).Decode(&created)

	limitBody, _ := json.Marshal(map[string]string{"credit_limit": "1500.00"})
	resp, err := env.authedRequest(http.MethodPut, "/api/v2/wallets/"+created.ID+"/credit-limit", bytes.NewReader(limitBody))
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("change limit status %d", resp.StatusCode)
	}
	var acc struct {
		CreditLimit    int64 `json:"credit_limit"`
		InitialBalance int64 `json:"initial_balance"`
		Balance        int64 `json:"balance"`
	}
	_ = json.NewDecoder(resp.Body).Decode(&acc)
	if acc.CreditLimit != 150_000 {
		t.Fatalf("credit_limit %d, want 150000", acc.CreditLimit)
	}
	if acc.InitialBalance != 120_000 || acc.Balance != 120_000 {
		t.Fatalf("initial/balance %d/%d, want 120000/120000", acc.InitialBalance, acc.Balance)
	}
	// Debt unchanged: limit − balance = 300.00 both before and after.
	if acc.CreditLimit-acc.Balance != 30_000 {
		t.Fatalf("debt %d, want 30000", acc.CreditLimit-acc.Balance)
	}
}

func TestChangeCreditLimitDecreaseRequiresFullPayment(t *testing.T) {
	env := setupConfigured(t)
	seedBanks(t, env)
	env.login(t, "admin", "secret123")

	bodyUnpaid, _ := json.Marshal(map[string]string{
		"name":            "Кредитка лимит down unpaid",
		"type":            "credit_card",
		"bank_id":         "tinkoff",
		"credit_limit":    "1000.00",
		"initial_balance": "700.00",
	})
	respUnpaid, err := env.authedRequest(http.MethodPost, "/api/v2/wallets", bytes.NewReader(bodyUnpaid))
	if err != nil {
		t.Fatal(err)
	}
	defer respUnpaid.Body.Close()
	var unpaid struct {
		ID string `json:"id"`
	}
	_ = json.NewDecoder(respUnpaid.Body).Decode(&unpaid)

	limitBody, _ := json.Marshal(map[string]string{"credit_limit": "800.00"})
	respDeny, err := env.authedRequest(http.MethodPut, "/api/v2/wallets/"+unpaid.ID+"/credit-limit", bytes.NewReader(limitBody))
	if err != nil {
		t.Fatal(err)
	}
	defer respDeny.Body.Close()
	if respDeny.StatusCode != http.StatusBadRequest {
		t.Fatalf("decrease unpaid status %d, want 400", respDeny.StatusCode)
	}
	var errBody struct {
		Error struct {
			Code    string `json:"code"`
			Message string `json:"message"`
		} `json:"error"`
	}
	_ = json.NewDecoder(respDeny.Body).Decode(&errBody)
	if errBody.Error.Code != "VALIDATION_ERROR" {
		t.Fatalf("error code %q", errBody.Error.Code)
	}
	if errBody.Error.Message != "Уменьшить лимит можно только при полном погашении карты" {
		t.Fatalf("error message %q", errBody.Error.Message)
	}

	bodyPaid, _ := json.Marshal(map[string]string{
		"name":            "Кредитка лимит down paid",
		"type":            "credit_card",
		"bank_id":         "tinkoff",
		"credit_limit":    "1000.00",
		"initial_balance": "1000.00",
	})
	respPaid, err := env.authedRequest(http.MethodPost, "/api/v2/wallets", bytes.NewReader(bodyPaid))
	if err != nil {
		t.Fatal(err)
	}
	defer respPaid.Body.Close()
	var paid struct {
		ID string `json:"id"`
	}
	_ = json.NewDecoder(respPaid.Body).Decode(&paid)

	respOK, err := env.authedRequest(http.MethodPut, "/api/v2/wallets/"+paid.ID+"/credit-limit", bytes.NewReader(limitBody))
	if err != nil {
		t.Fatal(err)
	}
	defer respOK.Body.Close()
	if respOK.StatusCode != http.StatusOK {
		t.Fatalf("decrease paid status %d", respOK.StatusCode)
	}
	var acc struct {
		CreditLimit    int64 `json:"credit_limit"`
		InitialBalance int64 `json:"initial_balance"`
		Balance        int64 `json:"balance"`
	}
	_ = json.NewDecoder(respOK.Body).Decode(&acc)
	if acc.CreditLimit != 80_000 || acc.Balance != 80_000 || acc.InitialBalance != 80_000 {
		t.Fatalf("after decrease: %+v", acc)
	}
}

func TestUpdateWalletRejectsCreditLimitChange(t *testing.T) {
	env := setupConfigured(t)
	seedBanks(t, env)
	env.login(t, "admin", "secret123")

	bodyCC, _ := json.Marshal(map[string]string{
		"name":            "Кредитка immutable limit",
		"type":            "credit_card",
		"bank_id":         "tinkoff",
		"credit_limit":    "1000.00",
		"initial_balance": "1000.00",
	})
	respCC, err := env.authedRequest(http.MethodPost, "/api/v2/wallets", bytes.NewReader(bodyCC))
	if err != nil {
		t.Fatal(err)
	}
	defer respCC.Body.Close()
	var created struct {
		ID   string `json:"id"`
		Name string `json:"name"`
	}
	_ = json.NewDecoder(respCC.Body).Decode(&created)

	updateBody, _ := json.Marshal(map[string]string{
		"name":            created.Name,
		"bank_id":         "tinkoff",
		"credit_limit":    "2000.00",
		"initial_balance": "1000.00",
	})
	resp, err := env.authedRequest(http.MethodPut, "/api/v2/wallets/"+created.ID, bytes.NewReader(updateBody))
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusBadRequest {
		t.Fatalf("update with new limit status %d, want 400", resp.StatusCode)
	}
	var errBody struct {
		Error struct {
			Code    string `json:"code"`
			Message string `json:"message"`
		} `json:"error"`
	}
	_ = json.NewDecoder(resp.Body).Decode(&errBody)
	if errBody.Error.Code != "VALIDATION_ERROR" {
		t.Fatalf("error code %q", errBody.Error.Code)
	}
	if errBody.Error.Message != "Лимит меняется через «Изменить лимит», не в редактировании счёта" {
		t.Fatalf("error message %q", errBody.Error.Message)
	}
}
