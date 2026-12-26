package import_export_test

import (
	"errors"
	"strings"
	"testing"

	"github.com/kai-zer-ru/buhgalter/internal/auth"
	"github.com/kai-zer-ru/buhgalter/internal/deposit"
	"github.com/kai-zer-ru/buhgalter/internal/import_export"
	"github.com/kai-zer-ru/buhgalter/internal/transaction"
	"github.com/kai-zer-ru/buhgalter/internal/wallet"
)

func TestNativeImportRestoresDepositInterestPeriod(t *testing.T) {
	ctx, sqlDB, userID := seedImportUser(t)
	data, err := import_export.WriteNativeCSV([]import_export.NativeSection{
		{Name: import_export.SectionWallets, Headers: import_export.NativeWalletHeaders, Rows: [][]string{{
			"dep-1", "Вклад", "deposit", "", "100.00", "", "0", "active", "", "0", "", "", "",
			"RUB", "2026-01-15", "", "", "12", "day", "opened_on", "08:00", "90",
		}}},
		{Name: import_export.SectionTx, Headers: import_export.BuhgalterHeaders, Rows: [][]string{{
			"Доходы", "15.01.2026", "", "", "", "0.10", "RUB", "Вклад", "Проценты", "", "", "", "User",
			"08:00:00", "", "", "", "tx-int", "", "2026-01-15", "2026-01-15",
		}}},
	})
	if err != nil {
		t.Fatal(err)
	}
	rep, err := import_export.Import(ctx, sqlDB, userID, "dep.csv", data, import_export.ImportOptions{Preset: "buhgalter", Confirm: true})
	if err != nil {
		t.Fatal(err)
	}
	if len(rep.Errors) != 0 {
		t.Fatalf("import errors: %+v", rep.Errors)
	}
	accs, err := wallet.ListByScope(ctx, sqlDB, auth.Scope{UserID: userID}, "active")
	if err != nil {
		t.Fatal(err)
	}
	var depID string
	for _, a := range accs {
		if a.Type == "deposit" {
			depID = a.ID
			if a.Deposit == nil || a.Deposit.OpenedOn != "2026-01-15" {
				t.Fatalf("deposit %+v", a.Deposit)
			}
		}
	}
	if depID == "" {
		t.Fatal("deposit not created")
	}
	listed, err := transaction.List(ctx, sqlDB, userID, transaction.ListFilters{WalletID: depID, Limit: 20, Page: 1})
	if err != nil {
		t.Fatal(err)
	}
	if len(listed.Data) != 1 || !listed.Data[0].InterestAccrual {
		t.Fatalf("interest tx %+v", listed.Data)
	}
	if listed.Data[0].InterestPeriodFrom != "2026-01-15" || listed.Data[0].InterestPeriodTo != "2026-01-15" {
		t.Fatalf("period %s %s", listed.Data[0].InterestPeriodFrom, listed.Data[0].InterestPeriodTo)
	}
	if _, err := deposit.PostManual(ctx, sqlDB, userID, depID, "2026-01-15", "2026-01-15", nil, deposit.NewCalendar("")); !errors.Is(err, deposit.ErrOverlap) {
		t.Fatalf("overlap after restore: %v", err)
	}

	out, _, err := import_export.ExportCSV(ctx, sqlDB, userID, "User", import_export.ExportFilters{Format: "buhgalter"})
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(out), "interest_period_from") || !strings.Contains(string(out), "2026-01-15") {
		t.Fatalf("export missing interest period: %s", out)
	}
}
