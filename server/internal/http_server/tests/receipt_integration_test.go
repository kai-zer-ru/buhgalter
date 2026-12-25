package http_server_test

import (
	"bytes"
	"encoding/json"
	"net/http"
	"testing"
	"time"

	"github.com/kai-zer-ru/buhgalter/internal/features"
	"github.com/kai-zer-ru/buhgalter/internal/receipt/fiscal"
)

const testNotificationSecret = "12345678901234567890123456789012"

func enableReceiptScanner(t *testing.T, env *testEnv) {
	t.Helper()
	features.Invalidate()
	if _, err := env.db.Exec(
		`UPDATE system_settings SET notification_secret_key = $1 WHERE id = 1`,
		testNotificationSecret,
	); err != nil {
		t.Fatal(err)
	}
	secretBody, _ := json.Marshal(map[string]string{"receipt_api_token": "integration-test-token"})
	secretResp, err := env.authedRequest(http.MethodPut, "/api/v2/admin/settings/receipt-api-token", bytes.NewReader(secretBody))
	if err != nil {
		t.Fatal(err)
	}
	secretResp.Body.Close()
	if secretResp.StatusCode != http.StatusOK {
		t.Fatalf("receipt-api-token status %d", secretResp.StatusCode)
	}
	flagsBody, _ := json.Marshal(map[string]bool{features.ReceiptScanner: true})
	flagsResp, err := env.authedRequest(http.MethodPut, "/api/v2/admin/features", bytes.NewReader(flagsBody))
	if err != nil {
		t.Fatal(err)
	}
	flagsResp.Body.Close()
	if flagsResp.StatusCode != http.StatusOK {
		t.Fatalf("features status %d", flagsResp.StatusCode)
	}
}

func sampleAPIReceipt() fiscal.ParsedReceipt {
	dt := time.Date(2026, 1, 15, 10, 30, 0, 0, time.UTC)
	return fiscal.ParsedReceipt{
		FiscalDriveNumber:    "7288940700123456",
		FiscalDocumentNumber: "99999",
		FiscalSign:           "111222333",
		DateTime:             dt,
		TotalSum:             10000,
		StoreName:            "Пятёрочка",
		Items: []fiscal.Item{
			{Name: "Сыр", Quantity: 1, Price: 10000, Sum: 10000},
		},
		CheckURL: "https://proverkacheka.nalog.ru/?fn=7288940700123456",
	}
}

func TestReceiptImportAndGet(t *testing.T) {
	env := setupConfigured(t)
	env.login(t, "admin", "secret123")
	enableReceiptScanner(t, env)
	accID := createTestWallet(t, env, "Чеки")
	catID := getExpenseCategory(t, env)
	receipt := sampleAPIReceipt()

	importBody, _ := json.Marshal(map[string]any{
		"wallet_id":              accID,
		"fiscal_drive_number":    receipt.FiscalDriveNumber,
		"fiscal_document_number": receipt.FiscalDocumentNumber,
		"fiscal_sign":            receipt.FiscalSign,
		"receipt":                receipt,
		"items": []map[string]any{
			{"index": 0, "category_id": catID, "include": true},
		},
	})
	resp, err := env.authedRequest(http.MethodPost, "/api/v2/receipts/import", bytes.NewReader(importBody))
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("import status %d", resp.StatusCode)
	}
	var imported struct {
		ReceiptImportID string `json:"receipt_import_id"`
		Transactions    []struct {
			ID              string  `json:"id"`
			ReceiptImportID *string `json:"receipt_import_id"`
			StoreName       *string `json:"store_name"`
			Description     *string `json:"description"`
		} `json:"transactions"`
	}
	_ = json.NewDecoder(resp.Body).Decode(&imported)
	if imported.ReceiptImportID == "" || len(imported.Transactions) != 1 {
		t.Fatalf("unexpected import response: %+v", imported)
	}
	if imported.Transactions[0].StoreName == nil || *imported.Transactions[0].StoreName != "Пятёрочка" {
		t.Fatalf("expected store name, got %+v", imported.Transactions[0])
	}

	dupResp, _ := env.authedRequest(http.MethodPost, "/api/v2/receipts/import", bytes.NewReader(importBody))
	defer dupResp.Body.Close()
	if dupResp.StatusCode != http.StatusConflict {
		t.Fatalf("duplicate import status %d", dupResp.StatusCode)
	}

	getResp, err := env.authedRequest(http.MethodGet,
		"/api/v2/receipts/"+imported.ReceiptImportID+"?transaction_id="+imported.Transactions[0].ID, nil)
	if err != nil {
		t.Fatal(err)
	}
	defer getResp.Body.Close()
	if getResp.StatusCode != http.StatusOK {
		t.Fatalf("get receipt status %d", getResp.StatusCode)
	}
	var detail struct {
		Items              []fiscal.Item `json:"items"`
		CheckURL           string        `json:"check_url"`
		HighlightItemIndex *int          `json:"highlight_item_index"`
		StoreName          string        `json:"store_name"`
	}
	_ = json.NewDecoder(getResp.Body).Decode(&detail)
	if len(detail.Items) != 1 || detail.CheckURL == "" || detail.StoreName != "Пятёрочка" {
		t.Fatalf("unexpected detail: %+v", detail)
	}
	if detail.HighlightItemIndex != nil {
		t.Fatalf("expected no highlight on a whole-receipt expense, got %v", *detail.HighlightItemIndex)
	}

	storesResp, err := env.authedRequest(http.MethodGet, "/api/v2/stores", nil)
	if err != nil {
		t.Fatal(err)
	}
	defer storesResp.Body.Close()
	var stores []struct {
		Name string `json:"name"`
	}
	_ = json.NewDecoder(storesResp.Body).Decode(&stores)
	if len(stores) != 1 || stores[0].Name != "Пятёрочка" {
		t.Fatalf("unexpected stores: %+v", stores)
	}
}

func TestStatsByStore(t *testing.T) {
	env := setupConfigured(t)
	env.login(t, "admin", "secret123")
	enableReceiptScanner(t, env)
	accID := createTestWallet(t, env, "Магазины")
	catID := getExpenseCategory(t, env)
	receipt := sampleAPIReceipt()
	receipt.FiscalDocumentNumber = "88888"
	receipt.FiscalSign = "444555666"

	importBody, _ := json.Marshal(map[string]any{
		"wallet_id":              accID,
		"fiscal_drive_number":    receipt.FiscalDriveNumber,
		"fiscal_document_number": receipt.FiscalDocumentNumber,
		"fiscal_sign":            receipt.FiscalSign,
		"receipt":                receipt,
		"items": []map[string]any{
			{"index": 0, "category_id": catID, "include": true},
		},
	})
	resp, err := env.authedRequest(http.MethodPost, "/api/v2/receipts/import", bytes.NewReader(importBody))
	if err != nil {
		t.Fatal(err)
	}
	resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("import status %d", resp.StatusCode)
	}

	statsResp, err := env.authedRequest(http.MethodGet, "/api/v2/stats/by-store?type=expense", nil)
	if err != nil {
		t.Fatal(err)
	}
	defer statsResp.Body.Close()
	if statsResp.StatusCode != http.StatusOK {
		t.Fatalf("by-store status %d", statsResp.StatusCode)
	}
	var stats struct {
		Items []struct {
			StoreName string `json:"store_name"`
			Total     int64  `json:"total"`
			Count     int64  `json:"count"`
		} `json:"items"`
	}
	_ = json.NewDecoder(statsResp.Body).Decode(&stats)
	if len(stats.Items) == 0 || stats.Items[0].StoreName != "Пятёрочка" || stats.Items[0].Total != 10000 {
		t.Fatalf("unexpected by-store: %+v", stats)
	}
}

func TestReceiptScanJobsRouteGone(t *testing.T) {
	env := setupConfigured(t)
	env.login(t, "admin", "secret123")
	enableReceiptScanner(t, env)

	postResp, err := env.authedRequest(http.MethodPost, "/api/v2/receipts/scan-jobs", bytes.NewReader([]byte("{}")))
	if err != nil {
		t.Fatal(err)
	}
	defer postResp.Body.Close()
	if postResp.StatusCode != http.StatusNotFound && postResp.StatusCode != http.StatusMethodNotAllowed {
		t.Fatalf("POST scan-jobs status %d, want 404 or 405", postResp.StatusCode)
	}

	getResp, err := env.authedRequest(http.MethodGet, "/api/v2/receipts/scan-jobs/missing", nil)
	if err != nil {
		t.Fatal(err)
	}
	defer getResp.Body.Close()
	if getResp.StatusCode != http.StatusNotFound {
		t.Fatalf("GET scan-jobs status %d, want 404", getResp.StatusCode)
	}
}

func TestReceiptParseUsesFiscalPreviewCache(t *testing.T) {
	env := setupConfigured(t)
	env.login(t, "admin", "secret123")
	enableReceiptScanner(t, env)

	var userID string
	if err := env.db.QueryRow(`SELECT id FROM users WHERE login = 'admin'`).Scan(&userID); err != nil {
		t.Fatal(err)
	}
	receipt := sampleAPIReceipt()
	raw, err := json.Marshal(receipt)
	if err != nil {
		t.Fatal(err)
	}
	now := time.Now().UTC().Format(time.RFC3339)
	if _, err := env.db.Exec(
		`INSERT INTO receipt_fiscal_previews (user_id, fiscal_drive_number, fiscal_document_number, fiscal_sign, result_json, fetched_at)
		 VALUES ($1, $2, $3, $4, $5, $6)`,
		userID, receipt.FiscalDriveNumber, receipt.FiscalDocumentNumber, receipt.FiscalSign, string(raw), now,
	); err != nil {
		t.Fatal(err)
	}

	qr := "t=20260115T1030&s=100.00&fn=" + receipt.FiscalDriveNumber +
		"&i=" + receipt.FiscalDocumentNumber + "&fp=" + receipt.FiscalSign + "&n=1"
	body, _ := json.Marshal(map[string]string{"qr": qr})
	resp, err := env.authedRequest(http.MethodPost, "/api/v2/receipts/parse", bytes.NewReader(body))
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("parse status %d", resp.StatusCode)
	}
	var out fiscal.ParsedReceipt
	if err := json.NewDecoder(resp.Body).Decode(&out); err != nil {
		t.Fatal(err)
	}
	if out.StoreName != receipt.StoreName || out.TotalSum != receipt.TotalSum {
		t.Fatalf("unexpected preview: %+v", out)
	}
}
