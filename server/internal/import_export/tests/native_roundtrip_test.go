package import_export_test

import (
	"context"
	"database/sql"
	"strings"
	"testing"
	"time"

	"github.com/kai-zer-ru/buhgalter/internal/auth"
	"github.com/kai-zer-ru/buhgalter/internal/bank"
	"github.com/kai-zer-ru/buhgalter/internal/budget"
	"github.com/kai-zer-ru/buhgalter/internal/debt"
	"github.com/kai-zer-ru/buhgalter/internal/import_export"
	"github.com/kai-zer-ru/buhgalter/internal/shop"
	"github.com/kai-zer-ru/buhgalter/internal/tag"
	"github.com/kai-zer-ru/buhgalter/internal/transaction"
	"github.com/kai-zer-ru/buhgalter/internal/wallet"
)

func TestNativeImportStartedMonthDoesNotCopyForward(t *testing.T) {
	ctx, sqlDB, userID := seedImportUser(t)
	month, err := budget.CurrentMonthQuery(ctx, sqlDB, userID)
	if err != nil {
		t.Fatal(err)
	}
	next, err := budget.AddMonths(month, 1)
	if err != nil {
		t.Fatal(err)
	}
	data, err := import_export.WriteNativeCSV([]import_export.NativeSection{
		{Name: import_export.SectionTx, Headers: import_export.BuhgalterHeaders, Rows: nil},
		{Name: import_export.SectionBudgets, Headers: import_export.NativeBudgetHeaders, Rows: [][]string{
			{"src", "Текущий", "all_expense", "", "", "100.00", "", month, "1", "0", "90", "1"},
			{"nxt", "Следующий из файла", "all_expense", "", "", "50.00", "", next, "0", "0", "80", "1"},
		}},
	})
	if err != nil {
		t.Fatal(err)
	}
	rep, err := import_export.Import(ctx, sqlDB, userID, "budgets.csv", data, import_export.ImportOptions{Preset: "buhgalter", Confirm: true})
	if err != nil {
		t.Fatal(err)
	}
	if len(rep.Errors) != 0 {
		t.Fatalf("import errors: %+v", rep.Errors)
	}
	items, err := budget.List(ctx, sqlDB, userID, next)
	if err != nil {
		t.Fatal(err)
	}
	if len(items) != 1 || items[0].Name != "Следующий из файла" || items[0].Amount != 5_000 || items[0].CopyForward {
		t.Fatalf("next month is not the file row: %+v", items)
	}
	current, err := budget.List(ctx, sqlDB, userID, month)
	if err != nil {
		t.Fatal(err)
	}
	if len(current) != 1 || !current[0].CopyForward || current[0].Amount != 10_000 {
		t.Fatalf("started month: %+v", current)
	}
}

func TestNativeCSVParseSections(t *testing.T) {
	data, err := import_export.WriteNativeCSV([]import_export.NativeSection{
		{Name: import_export.SectionWallets, Headers: import_export.NativeWalletHeaders, Rows: [][]string{{
			"id-1", "Кошелёк", "cash", "", "100.00", "", "1", "active", "", "0", "", "", "",
		}}},
		{Name: import_export.SectionTags, Headers: import_export.NativeTagHeaders, Rows: [][]string{{"дом"}}},
		{Name: import_export.SectionTx, Headers: import_export.BuhgalterHeaders, Rows: [][]string{{
			"Расходы", "01.01.2025", "10.00", "RUB", "Кошелёк", "", "", "", "Транспорт", "Автобус", "", "", "User",
			"09:15:00", "Пятёрочка", "дом", "", "tx-1", "",
		}}},
	})
	if err != nil {
		t.Fatal(err)
	}
	if !import_export.IsNativeCSV(data) {
		t.Fatal("expected native magic")
	}
	nf, err := import_export.ParseNativeCSV(data)
	if err != nil {
		t.Fatal(err)
	}
	if _, ok := nf.Sections[import_export.SectionWallets]; !ok {
		t.Fatal("missing wallets")
	}
	if _, ok := nf.Sections[import_export.SectionTags]; !ok {
		t.Fatal("missing tags")
	}
	tx := nf.Sections[import_export.SectionTx]
	if len(tx.Rows) != 1 {
		t.Fatalf("tx rows %d", len(tx.Rows))
	}
}

func TestParseImportFileIgnoresCatalogSections(t *testing.T) {
	data, err := import_export.WriteNativeCSV([]import_export.NativeSection{
		{Name: import_export.SectionWallets, Headers: import_export.NativeWalletHeaders, Rows: [][]string{{
			"id-1", "Кошелёк", "cash", "", "100.00", "", "1", "active", "", "0", "", "", "",
		}}},
		{Name: import_export.SectionCategories, Headers: import_export.NativeCategoryHeaders, Rows: [][]string{{
			"Транспорт", "expense", "transport", "1", "0", "0",
		}}},
		{Name: import_export.SectionTx, Headers: import_export.BuhgalterHeaders, Rows: [][]string{{
			"Расходы", "01.01.2025", "10.00", "RUB", "Кошелёк", "", "", "", "Транспорт", "Автобус", "", "", "User",
			"09:15:00", "", "", "", "tx-1", "",
		}}},
	})
	if err != nil {
		t.Fatal(err)
	}
	prefixed := append([]byte("sep=,\n"), import_export.StripUTF8BOM(data)...)
	for i, blob := range [][]byte{data, prefixed} {
		table, nf, err := import_export.ParseImportFile("export.csv", blob)
		if err != nil {
			t.Fatalf("case %d: %v", i, err)
		}
		if nf == nil || len(table.Rows) != 1 {
			t.Fatalf("case %d: native=%v tx rows=%d", i, nf != nil, len(table.Rows))
		}
		mapped, errs := import_export.MapTable(table, import_export.ImportOptions{Preset: "cubux"})
		if len(errs) != 0 {
			t.Fatalf("case %d map errors: %+v", i, errs)
		}
		if len(mapped) != 1 {
			t.Fatalf("case %d mapped %d", i, len(mapped))
		}
	}
}

func TestNativeFallbackWhenMagicParsedAsHeader(t *testing.T) {
	data, err := import_export.WriteNativeCSV([]import_export.NativeSection{
		{Name: import_export.SectionWallets, Headers: import_export.NativeWalletHeaders, Rows: [][]string{{
			"id-1", "Кошелёк", "cash", "", "100.00", "", "1", "active", "", "0", "", "", "",
		}}},
		{Name: import_export.SectionTx, Headers: import_export.BuhgalterHeaders, Rows: [][]string{{
			"Расходы", "18.09.2026", "10.00", "RUB", "Кошелёк", "", "", "", "Транспорт", "Автобус", "", "", "User",
			"", "", "", "", "", "",
		}}},
	})
	if err != nil {
		t.Fatal(err)
	}
	flat, err := import_export.ParseCSV(data)
	if err != nil {
		t.Fatal(err)
	}
	if !import_export.LooksLikeNativeTable(flat) {
		t.Fatalf("headers %q should look native", flat.Headers)
	}
	nf, err := import_export.NativeFileFromFlatTable(flat)
	if err != nil {
		t.Fatal(err)
	}
	tx := nf.Sections[import_export.SectionTx]
	if len(tx.Rows) != 1 {
		t.Fatalf("tx rows %d, headers=%q", len(tx.Rows), tx.Headers)
	}
	mapped, errs := import_export.MapTable(tx, import_export.ImportOptions{Preset: "buhgalter"})
	if len(errs) != 0 || len(mapped) != 1 {
		t.Fatalf("mapped %d errs %+v", len(mapped), errs)
	}
}

func TestPreviewNativeFileDoesNotReportMissingDates(t *testing.T) {
	ctx, sqlDB, userID := seedImportUser(t)
	data, err := import_export.WriteNativeCSV([]import_export.NativeSection{
		{Name: import_export.SectionWallets, Headers: import_export.NativeWalletHeaders, Rows: [][]string{{
			"id-1", "Наличные", "cash", "", "288.00", "", "0", "active", "", "0", "", "", "",
		}}},
		{Name: import_export.SectionTx, Headers: import_export.BuhgalterHeaders, Rows: [][]string{{
			"Расходы", "01.01.2025", "50.00", "RUB", "Наличные", "", "", "", "Транспорт", "Автобус", "", "", "User",
			"09:15:00", "", "", "", "tx-1", "",
		}}},
	})
	if err != nil {
		t.Fatal(err)
	}
	report, err := import_export.Preview(ctx, sqlDB, userID, "buhgalter_export_2026.csv", data, import_export.ImportOptions{
		Preset: "cubux", Deduplicate: true,
	})
	if err != nil {
		t.Fatal(err)
	}
	if report.TotalRows != 1 {
		t.Fatalf("total_rows %d, want transactions only", report.TotalRows)
	}
	if len(report.Errors) != 0 {
		t.Fatalf("errors: %+v", report.Errors)
	}
	if report.ValidRows != 1 {
		t.Fatalf("valid %d", report.ValidRows)
	}
}

func TestNativeExportImportPreservesLedger(t *testing.T) {
	ctx, sqlDB, srcUser := seedImportUser(t)
	if err := bank.SeedIfEmpty(ctx, sqlDB); err != nil {
		t.Fatal(err)
	}
	banks, err := bank.ListAll(ctx, sqlDB)
	if err != nil || len(banks) == 0 {
		t.Fatalf("banks: %v", err)
	}
	bankID := banks[0].ID
	limit := int64(13_000_000)

	cash, err := wallet.Create(ctx, sqlDB, srcUser, wallet.CreateInput{
		Name: "Кошелёк тест", Type: "cash", InitialBalance: 12_345,
	})
	if err != nil {
		t.Fatal(err)
	}
	card, err := wallet.Create(ctx, sqlDB, srcUser, wallet.CreateInput{
		Name: "Карта тест", Type: "credit_card", BankID: &bankID,
		InitialBalance: 6_500_000, CreditLimit: &limit,
	})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := shop.Create(ctx, sqlDB, srcUser, "Лишний магазин", "default"); err != nil {
		t.Fatal(err)
	}
	if _, err := tag.Create(ctx, sqlDB, srcUser, "архив"); err != nil {
		t.Fatal(err)
	}
	srcProfile, err := auth.LoadUser(ctx, sqlDB, srcUser)
	if err != nil {
		t.Fatal(err)
	}
	if err := auth.UpdateUserProfile(ctx, sqlDB, srcUser, srcProfile.DisplayName, srcProfile.Language, srcProfile.Currency, "Asia/Irkutsk", srcProfile.Theme); err != nil {
		t.Fatal(err)
	}
	txDate := time.Date(2025, 3, 1, 9, 15, 0, 0, time.UTC)
	if _, err := transaction.Create(ctx, sqlDB, srcUser, transaction.CreateInput{
		WalletID: cash.ID, Type: "expense", Amount: 1234,
		ShopName: import_export.StrPtr("Пятёрочка"), TagNames: []string{"дом", "еда"},
		TransactionDate: txDate,
	}); err != nil {
		t.Fatal(err)
	}
	if _, err := transaction.CreateTransfer(ctx, sqlDB, srcUser, transaction.TransferInput{
		FromWalletID: card.ID, ToWalletID: cash.ID, Amount: 50000,
		Commission: 1500, TransactionDate: txDate.Add(time.Hour),
	}); err != nil {
		t.Fatal(err)
	}

	srcCash, srcCard := mustWalletByName(t, ctx, sqlDB, srcUser, "Кошелёк тест"), mustWalletByName(t, ctx, sqlDB, srcUser, "Карта тест")
	srcMerchants, err := shop.List(ctx, sqlDB, srcUser)
	if err != nil {
		t.Fatal(err)
	}
	srcTags, err := tag.List(ctx, sqlDB, srcUser, "")
	if err != nil {
		t.Fatal(err)
	}

	out, _, err := import_export.ExportCSV(ctx, sqlDB, srcUser, "Import", import_export.ExportFilters{Format: "buhgalter"})
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(out), "#SECTION,wallets") || !strings.Contains(string(out), "#SECTION,tags") {
		t.Fatalf("export missing catalogs: %s", string(out)[:import_export.Min(400, len(out))])
	}

	hash, err := auth.HashPassword("secret123")
	if err != nil {
		t.Fatal(err)
	}
	dstUser, err := auth.CreateUser(ctx, sqlDB, "importuser2", hash, "Import2", false, auth.UserStatusActive)
	if err != nil {
		t.Fatal(err)
	}
	rep, err := import_export.Import(ctx, sqlDB, dstUser, "native.csv", out, import_export.ImportOptions{
		Preset: "buhgalter", Deduplicate: true, Confirm: true,
	})
	if err != nil {
		t.Fatal(err)
	}
	if len(rep.Errors) != 0 {
		t.Fatalf("import errors: %+v", rep.Errors)
	}
	if rep.ValidRows != 2 || rep.TransferRows != 1 || rep.ListRows != 2 {
		t.Fatalf("import counts valid=%d transfers=%d list=%d", rep.ValidRows, rep.TransferRows, rep.ListRows)
	}

	dstCash, dstCard := mustWalletByName(t, ctx, sqlDB, dstUser, "Кошелёк тест"), mustWalletByName(t, ctx, sqlDB, dstUser, "Карта тест")
	if dstCash.InitialBalance != srcCash.InitialBalance || dstCash.Balance != srcCash.Balance {
		t.Fatalf("cash initial/balance src=%d/%d dst=%d/%d", srcCash.InitialBalance, srcCash.Balance, dstCash.InitialBalance, dstCash.Balance)
	}
	if dstCard.Type != "credit_card" {
		t.Fatalf("card type %s", dstCard.Type)
	}
	if dstCard.InitialBalance != srcCard.InitialBalance || dstCard.Balance != srcCard.Balance {
		t.Fatalf("card initial/balance src=%d/%d dst=%d/%d", srcCard.InitialBalance, srcCard.Balance, dstCard.InitialBalance, dstCard.Balance)
	}
	if dstCard.CreditLimit == nil || srcCard.CreditLimit == nil || *dstCard.CreditLimit != *srcCard.CreditLimit {
		t.Fatalf("card limit src=%v dst=%v", srcCard.CreditLimit, dstCard.CreditLimit)
	}

	dstMerchants, err := shop.List(ctx, sqlDB, dstUser)
	if err != nil {
		t.Fatal(err)
	}
	if len(dstMerchants) != len(srcMerchants) {
		t.Fatalf("shops src=%d dst=%d", len(srcMerchants), len(dstMerchants))
	}
	dstTags, err := tag.List(ctx, sqlDB, dstUser, "")
	if err != nil {
		t.Fatal(err)
	}
	if len(dstTags) != len(srcTags) {
		t.Fatalf("tags src=%d dst=%d", len(srcTags), len(dstTags))
	}

	srcTx := countUserTransactions(t, ctx, sqlDB, srcUser)
	dstTx := countUserTransactions(t, ctx, sqlDB, dstUser)
	if dstTx != srcTx {
		t.Fatalf("transactions src=%d dst=%d", srcTx, dstTx)
	}
	dstProfile, err := auth.LoadUser(ctx, sqlDB, dstUser)
	if err != nil {
		t.Fatal(err)
	}
	if dstProfile.Timezone != "Asia/Irkutsk" {
		t.Fatalf("timezone %s, want Asia/Irkutsk", dstProfile.Timezone)
	}
}

func mustWalletByName(t *testing.T, ctx context.Context, db *sql.DB, userID, name string) wallet.Wallet {
	t.Helper()
	list, err := wallet.ListByScope(ctx, db, auth.Scope{UserID: userID}, "active")
	if err != nil {
		t.Fatal(err)
	}
	for _, a := range list {
		if a.Name == name {
			return a
		}
	}
	t.Fatalf("wallet %q not found", name)
	return wallet.Wallet{}
}

func TestExportNativeIgnoresDateFilters(t *testing.T) {
	ctx, sqlDB, userID := seedImportUser(t)
	cash, err := wallet.Create(ctx, sqlDB, userID, wallet.CreateInput{Name: "Касса фильтр", Type: "cash"})
	if err != nil {
		t.Fatal(err)
	}
	past := time.Date(2020, 6, 15, 12, 0, 0, 0, time.UTC)
	mid := time.Date(2025, 6, 15, 12, 0, 0, 0, time.UTC)
	future := time.Now().UTC().AddDate(0, 0, 40)
	for _, d := range []time.Time{past, mid, future} {
		if _, err := transaction.Create(ctx, sqlDB, userID, transaction.CreateInput{
			WalletID: cash.ID, Type: "expense", Amount: 1000, TransactionDate: d,
		}); err != nil {
			t.Fatal(err)
		}
	}
	today := time.Now().UTC().Format("2006-01-02")
	out, _, err := import_export.ExportCSV(ctx, sqlDB, userID, "User", import_export.ExportFilters{
		Format: "buhgalter", From: "2025-01-01", To: today,
	})
	if err != nil {
		t.Fatal(err)
	}
	nf, err := import_export.ParseNativeCSV(out)
	if err != nil {
		t.Fatal(err)
	}
	if got := len(nf.Sections[import_export.SectionTx].Rows); got != 3 {
		t.Fatalf("native export txs=%d want 3 (past, in-range, future)", got)
	}
	text := string(out)
	if !strings.Contains(text, "15.06.2020") || !strings.Contains(text, "15.06.2025") {
		t.Fatalf("native export missing out-of-range dates: %s", text[len(text)-import_export.Min(800, len(text)):])
	}

	omitted, _, err := import_export.ExportCSV(ctx, sqlDB, userID, "User", import_export.ExportFilters{From: "2025-01-01", To: today})
	if err != nil {
		t.Fatal(err)
	}
	omittedText := string(omitted)
	if !strings.Contains(omittedText, "#BUHGALTER") || !strings.Contains(omittedText, "15.06.2020") {
		t.Fatal("export without format must be a full buhgalter dump, including rows outside from/to")
	}

	for _, format := range []string{"cubux", "CUBUX", "foo"} {
		cubux, _, err := import_export.ExportCSV(ctx, sqlDB, userID, "User", import_export.ExportFilters{
			Format: format, From: "2025-01-01", To: today,
		})
		if err != nil {
			t.Fatalf("format %q: %v", format, err)
		}
		cubuxText := string(cubux)
		if strings.Contains(cubuxText, "#BUHGALTER") {
			t.Fatalf("format %q must stay flat cubux", format)
		}
		if strings.Contains(cubuxText, "15.06.2020") {
			t.Fatalf("format %q should honor from=2025-01-01", format)
		}
		if !strings.Contains(cubuxText, "15.06.2025") {
			t.Fatalf("format %q missing in-range row", format)
		}
	}
}

func TestNativeShopAliasesRoundtrip(t *testing.T) {
	ctx, sqlDB, srcUser := seedImportUser(t)
	created, err := shop.CreateWithAliases(ctx, sqlDB, srcUser, "Пятёрочка", "shopping", []string{"Pyaterochka", "Пятёрочка у дома"})
	if err != nil {
		t.Fatal(err)
	}
	if len(created.Aliases) != 2 {
		t.Fatalf("aliases=%v", created.Aliases)
	}
	out, _, err := import_export.ExportCSV(ctx, sqlDB, srcUser, "Import", import_export.ExportFilters{Format: "buhgalter"})
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(out), "aliases") || !strings.Contains(string(out), "Pyaterochka") {
		t.Fatalf("export missing aliases: %s", out)
	}

	hash, err := auth.HashPassword("secret123")
	if err != nil {
		t.Fatal(err)
	}
	dstUser, err := auth.CreateUser(ctx, sqlDB, "alias-dst", hash, "Alias", false, auth.UserStatusActive)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := import_export.Import(ctx, sqlDB, dstUser, "native.csv", out, import_export.ImportOptions{
		Preset: "buhgalter", Confirm: true,
	}); err != nil {
		t.Fatal(err)
	}
	got, err := shop.List(ctx, sqlDB, dstUser)
	if err != nil {
		t.Fatal(err)
	}
	var found *shop.Shop
	for i := range got {
		if got[i].Name == "Пятёрочка" {
			found = &got[i]
			break
		}
	}
	if found == nil {
		t.Fatalf("shops=%+v", got)
	}
	if found.Icon != "shopping" || len(found.Aliases) != 2 || !import_export.AliasFold(found.Aliases, "Pyaterochka") || !import_export.AliasFold(found.Aliases, "Пятёрочка у дома") {
		t.Fatalf("imported=%+v", found)
	}
}

func TestNativeMerchantImportWithoutAliasColumn(t *testing.T) {
	ctx, sqlDB, userID := seedImportUser(t)
	data, err := import_export.WriteNativeCSV([]import_export.NativeSection{
		{Name: import_export.SectionMerchants, Headers: []string{"name", "icon"}, Rows: [][]string{{"Магнит", "default"}}},
		{Name: import_export.SectionTx, Headers: import_export.BuhgalterHeaders, Rows: nil},
	})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := import_export.Import(ctx, sqlDB, userID, "old.csv", data, import_export.ImportOptions{
		Preset: "buhgalter", Confirm: true,
	}); err != nil {
		t.Fatal(err)
	}
	got, err := shop.List(ctx, sqlDB, userID)
	if err != nil {
		t.Fatal(err)
	}
	if len(got) != 1 || got[0].Name != "Магнит" || len(got[0].Aliases) != 0 {
		t.Fatalf("imported=%+v", got)
	}
}

func TestNativeCurrencyRoundTrip(t *testing.T) {
	ctx, sqlDB, srcUser := seedImportUser(t)
	usdAcc, err := wallet.Create(ctx, sqlDB, srcUser, wallet.CreateInput{
		Name: "USD кошелёк", Type: "cash", Currency: "USD", InitialBalance: 5000,
	})
	if err != nil {
		t.Fatal(err)
	}
	name := "Иван"
	d, err := debt.Create(ctx, sqlDB, srcUser, debt.CreateInput{
		DebtorName: &name, Direction: "lent", Amount: 2000,
		DebtDate:       time.Date(2025, 1, 1, 12, 0, 0, 0, time.UTC),
		DueDate:        time.Date(2026, 1, 1, 12, 0, 0, 0, time.UTC),
		AffectsBalance: true, WalletID: usdAcc.ID,
	})
	if err != nil {
		t.Fatal(err)
	}
	if d.Currency != "USD" {
		t.Fatalf("src debt currency %s", d.Currency)
	}
	b, err := budget.Create(ctx, sqlDB, srcUser, budget.Input{
		Name: "USD бюджет", Scope: budget.ScopeAllExpense, Amount: 10000,
		Month: "2026-01", Currency: "USD", IsActive: true, SkipCopyForward: true,
	})
	if err != nil {
		t.Fatal(err)
	}
	if b.Currency != "USD" {
		t.Fatalf("src budget currency %s", b.Currency)
	}

	out, _, err := import_export.ExportCSV(ctx, sqlDB, srcUser, "Import", import_export.ExportFilters{Format: "buhgalter"})
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(out), "USD") {
		t.Fatalf("export missing USD: %s", string(out)[:import_export.Min(500, len(out))])
	}

	hash, err := auth.HashPassword("secret123")
	if err != nil {
		t.Fatal(err)
	}
	dstUser, err := auth.CreateUser(ctx, sqlDB, "importusd", hash, "ImportUSD", false, auth.UserStatusActive)
	if err != nil {
		t.Fatal(err)
	}
	rep, err := import_export.Import(ctx, sqlDB, dstUser, "native.csv", out, import_export.ImportOptions{Preset: "buhgalter", Confirm: true})
	if err != nil {
		t.Fatal(err)
	}
	if len(rep.Errors) != 0 {
		t.Fatalf("import errors: %+v", rep.Errors)
	}
	dstAcc := mustWalletByName(t, ctx, sqlDB, dstUser, "USD кошелёк")
	if dstAcc.Currency != "USD" {
		t.Fatalf("dst wallet currency %s", dstAcc.Currency)
	}
	debts, err := debt.List(ctx, sqlDB, dstUser, "false")
	if err != nil {
		t.Fatal(err)
	}
	if len(debts) != 1 || debts[0].Currency != "USD" {
		t.Fatalf("dst debts %+v", debts)
	}
	budgets, err := budget.List(ctx, sqlDB, dstUser, "2026-01")
	if err != nil {
		t.Fatal(err)
	}
	if len(budgets) != 1 || budgets[0].Currency != "USD" {
		t.Fatalf("dst budgets %+v", budgets)
	}
}

func countUserTransactions(t *testing.T, ctx context.Context, db *sql.DB, userID string) int {
	t.Helper()
	var n int
	if err := db.QueryRowContext(ctx, `SELECT COUNT(*) FROM transactions WHERE user_id = $1`, userID).Scan(&n); err != nil {
		t.Fatal(err)
	}
	return n
}
