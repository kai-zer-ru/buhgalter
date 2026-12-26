package import_export_test

import (
	"context"
	"database/sql"
	"strings"
	"sync"
	"testing"

	"github.com/kai-zer-ru/buhgalter/internal/auth"
	"github.com/kai-zer-ru/buhgalter/internal/bank"
	"github.com/kai-zer-ru/buhgalter/internal/import_export"
	"github.com/kai-zer-ru/buhgalter/internal/wallet"
)

func sampleCSVRows() []byte {
	return []byte(`Тип,Дата,Сумма списания,Валюта списания,Счет списания,Сумма пополнения,Валюта назначения,Счет пополнения,Категория,Subcategory,Описание,Проект,Пользователь
Расходы,01.01.2025,50.00_-₽,RUB,Наличные,,,,Транспорт,Автобус,,,User
Расходы,02.01.2025,100.00_-₽,RUB,Яндекс,,,,Связь,Подписки,,,User
Доходы,03.01.2025,,,,200.00_-₽,RUB,Яндекс,Прочие доходы,Авито,,,User
Перевод,04.01.2025,300.00_-₽,RUB,Яндекс,300.00_-₽,RUB,Кредитка,Перевод,,,,User
`)
}

func seedImportUser(t *testing.T) (context.Context, *sql.DB, string) {
	ctx, handle, userID := seedImportHandle(t)
	return ctx, handle.DB(), userID
}

func TestDedupBag(t *testing.T) {
	h := import_export.DedupKey{Date: "2025-01-01", Amount: 5000, Wallet: "Cash", Category: "Food", Type: "expense", Time: "12:00:00"}.Hash()
	b := import_export.NewDedupBag([]string{h, h})
	if !b.SkipExisting(h) {
		t.Fatal("first matching DB row should skip")
	}
	if !b.SkipExisting(h) {
		t.Fatal("second matching DB row should skip")
	}
	if b.SkipExisting(h) {
		t.Fatal("identical file row beyond DB count must import")
	}
	if b.SkipExisting("other") {
		t.Fatal("unknown hash must not skip")
	}
}

func TestFormatCubuxAmountRoundTrip(t *testing.T) {
	got := import_export.FormatCubuxAmount(12345)
	if got == "" {
		t.Fatal("expected formatted amount")
	}
	parsed, err := import_export.ParseCubuxAmount(got)
	if err != nil {
		t.Fatal(err)
	}
	if parsed != 12345 {
		t.Fatalf("round trip: %d", parsed)
	}
}

func TestPreviewAndImportCubux(t *testing.T) {
	ctx, sqlDB, userID := seedImportUser(t)
	data := sampleCSVRows()

	report, err := import_export.Preview(ctx, sqlDB, userID, "sample.csv", data, import_export.ImportOptions{
		Preset: "cubux", Deduplicate: true,
	})
	if err != nil {
		t.Fatal(err)
	}
	if report.TotalRows != 4 || report.ValidRows != 4 {
		t.Fatalf("preview: %+v", report)
	}
	if report.TransferRows != 1 || report.ListRows != 4 {
		t.Fatalf("preview journal: transfers=%d list=%d", report.TransferRows, report.ListRows)
	}
	if len(report.WalletsToCreate) < 3 {
		t.Fatalf("wallets to create: %v", report.WalletsToCreate)
	}

	committed, err := import_export.Import(ctx, sqlDB, userID, "sample.csv", data, import_export.ImportOptions{
		Preset: "cubux", Deduplicate: true, Confirm: true,
	})
	if err != nil {
		t.Fatal(err)
	}
	if committed.CreatedTransactions != 4 {
		t.Fatalf("created %d", committed.CreatedTransactions)
	}
	if committed.TransferRows != 1 || committed.ListRows != 4 {
		t.Fatalf("import journal: transfers=%d list=%d", committed.TransferRows, committed.ListRows)
	}

	again, err := import_export.Import(ctx, sqlDB, userID, "sample.csv", data, import_export.ImportOptions{
		Preset: "cubux", Deduplicate: true, Confirm: true,
	})
	if err != nil {
		t.Fatal(err)
	}
	if again.SkippedDuplicates != 4 {
		t.Fatalf("skipped %d", again.SkippedDuplicates)
	}
}

func TestImportIdempotencyKey(t *testing.T) {
	ctx, sqlDB, userID := seedImportUser(t)
	data := sampleCSVRows()
	key := "idem-key-1"

	first, err := import_export.Import(ctx, sqlDB, userID, "sample.csv", data, import_export.ImportOptions{
		Preset: "cubux", Deduplicate: true, Confirm: true, IdempotencyKey: key,
	})
	if err != nil {
		t.Fatal(err)
	}
	if first.CreatedTransactions != 4 {
		t.Fatalf("created %d", first.CreatedTransactions)
	}

	second, err := import_export.Import(ctx, sqlDB, userID, "sample.csv", data, import_export.ImportOptions{
		Preset: "cubux", Deduplicate: true, Confirm: true, IdempotencyKey: key,
	})
	if err != nil {
		t.Fatal(err)
	}
	if second.CreatedTransactions != first.CreatedTransactions {
		t.Fatalf("cached %d vs first %d", second.CreatedTransactions, first.CreatedTransactions)
	}
}

func TestImportIdempotencyKeyConcurrent(t *testing.T) {
	ctx, sqlDB, userID := seedImportUser(t)
	data := sampleCSVRows()
	opts := import_export.ImportOptions{Preset: "cubux", Deduplicate: true, Confirm: true}

	solo, err := import_export.Import(ctx, sqlDB, userID, "sample.csv", data, opts)
	if err != nil {
		t.Fatal(err)
	}
	var want int
	if err := sqlDB.QueryRowContext(ctx, `SELECT COUNT(*) FROM transactions WHERE user_id = $1`, userID).Scan(&want); err != nil {
		t.Fatal(err)
	}
	if solo.CreatedTransactions != 4 || want == 0 {
		t.Fatalf("baseline created %d txs %d", solo.CreatedTransactions, want)
	}

	ctx2, sqlDB2, userID2 := seedImportUser(t)
	key := "idem-key-concurrent"
	concOpts := opts
	concOpts.IdempotencyKey = key
	var err1, err2 error
	var wg sync.WaitGroup
	wg.Add(2)
	go func() {
		defer wg.Done()
		_, err1 = import_export.Import(ctx2, sqlDB2, userID2, "sample.csv", data, concOpts)
	}()
	go func() {
		defer wg.Done()
		_, err2 = import_export.Import(ctx2, sqlDB2, userID2, "sample.csv", data, concOpts)
	}()
	wg.Wait()
	if err1 != nil {
		t.Fatal(err1)
	}
	if err2 != nil {
		t.Fatal(err2)
	}
	var got int
	if err := sqlDB2.QueryRowContext(ctx2, `SELECT COUNT(*) FROM transactions WHERE user_id = $1`, userID2).Scan(&got); err != nil {
		t.Fatal(err)
	}
	if got != want {
		t.Fatalf("concurrent txs %d want %d (one import)", got, want)
	}
}

func TestExportCSV(t *testing.T) {
	ctx, sqlDB, userID := seedImportUser(t)
	data := sampleCSVRows()

	_, err := import_export.Import(ctx, sqlDB, userID, "sample.csv", data, import_export.ImportOptions{
		Preset: "cubux", Deduplicate: true, Confirm: true,
	})
	if err != nil {
		t.Fatal(err)
	}

	out, filename, err := import_export.ExportCSV(ctx, sqlDB, userID, "User", import_export.ExportFilters{})
	if err != nil {
		t.Fatal(err)
	}
	if len(out) == 0 {
		t.Fatal("expected csv bytes")
	}
	if filename == "" {
		t.Fatal("expected filename")
	}
	if string(out[:3]) != "\xef\xbb\xbf" {
		t.Fatal("expected UTF-8 BOM")
	}
	text := string(out)
	if !strings.Contains(text, "#BUHGALTER") || !strings.Contains(text, "#SECTION") {
		t.Fatal("empty format must be native buhgalter CSV with sections")
	}
}

func TestExportFormatEdges(t *testing.T) {
	ctx, sqlDB, userID := seedImportUser(t)
	if _, err := import_export.Import(ctx, sqlDB, userID, "sample.csv", sampleCSVRows(), import_export.ImportOptions{
		Preset: "cubux", Deduplicate: true, Confirm: true,
	}); err != nil {
		t.Fatal(err)
	}

	cases := []struct {
		format string
		native bool
	}{
		{format: "", native: true},
		{format: "   ", native: true},
		{format: "buhgalter", native: true},
		{format: "BUHGALTER", native: true},
		{format: " BUHGALTER ", native: true},
		{format: "cubux", native: false},
		{format: "CUBUX", native: false},
		{format: " cubux ", native: false},
		{format: "foo", native: false},
	}
	for _, tc := range cases {
		out, _, err := import_export.ExportCSV(ctx, sqlDB, userID, "User", import_export.ExportFilters{Format: tc.format})
		if err != nil {
			t.Fatalf("format %q: %v", tc.format, err)
		}
		if len(out) < 3 || string(out[:3]) != "\xef\xbb\xbf" {
			t.Fatalf("format %q: expected UTF-8 BOM", tc.format)
		}
		hasNative := strings.Contains(string(out), "#BUHGALTER")
		if hasNative != tc.native {
			t.Fatalf("format %q: native=%v want %v", tc.format, hasNative, tc.native)
		}
	}
}

func TestExportCSVBuhgalterFormat(t *testing.T) {
	ctx, sqlDB, userID := seedImportUser(t)
	data := sampleCSVRows()
	if _, err := import_export.Import(ctx, sqlDB, userID, "sample.csv", data, import_export.ImportOptions{
		Preset: "cubux", Deduplicate: true, Confirm: true,
	}); err != nil {
		t.Fatal(err)
	}
	out, _, err := import_export.ExportCSV(ctx, sqlDB, userID, "User", import_export.ExportFilters{Format: "buhgalter"})
	if err != nil {
		t.Fatal(err)
	}
	text := string(out)
	if !strings.Contains(text, "#BUHGALTER") || !strings.Contains(text, "#SECTION") {
		t.Fatalf("expected native sections, got %s", text[:import_export.Min(200, len(text))])
	}
	if !strings.Contains(text, "Время") || !strings.Contains(text, "Магазин") || !strings.Contains(text, "Теги") {
		t.Fatalf("expected buhgalter headers, got %s", text[:import_export.Min(200, len(text))])
	}
}

func TestImportSystemCategoryWithUnknownSubcategory(t *testing.T) {
	ctx, sqlDB, userID := seedImportUser(t)
	data := []byte("Тип,Дата,Сумма списания,Валюта списания,Счет списания,Сумма пополнения,Валюта назначения,Счет пополнения,Категория,Subcategory,Описание,Проект,Пользователь\n" +
		"Расходы,12.01.2025,1500.00,RUB,Наличные,,,,Кредиты,Ипотека,,,User\n" +
		"Расходы,13.01.2025,50.00,RUB,Наличные,,,,Комиссия,,,,User\n")
	rep, err := import_export.Import(ctx, sqlDB, userID, "sys.csv", data, import_export.ImportOptions{
		Preset: "cubux", Deduplicate: true, Confirm: true,
	})
	if err != nil {
		t.Fatal(err)
	}
	if len(rep.Errors) != 0 {
		t.Fatalf("errors: %+v", rep.Errors)
	}
	if rep.CreatedTransactions != 2 {
		t.Fatalf("created %d", rep.CreatedTransactions)
	}
	var subCount int
	if err := sqlDB.QueryRowContext(ctx, `
		SELECT COUNT(*) FROM transactions t
		JOIN categories c ON c.id = t.category_id
		WHERE t.user_id = $1 AND c.is_system = TRUE AND t.subcategory_id IS NOT NULL`,
		userID).Scan(&subCount); err != nil {
		t.Fatal(err)
	}
	if subCount != 0 {
		t.Fatalf("system rows should have no new subcategory, got %d", subCount)
	}
}

func TestImportSystemCategoryReusesExistingSubcategory(t *testing.T) {
	ctx, sqlDB, userID := seedImportUser(t)
	var catID string
	if err := sqlDB.QueryRowContext(ctx, `
		SELECT id FROM categories WHERE user_id = $1 AND name = 'Кредиты' AND type = 'expense' AND is_system = TRUE`,
		userID).Scan(&catID); err != nil {
		t.Fatal(err)
	}
	if _, err := sqlDB.ExecContext(ctx, `
		INSERT INTO subcategories (id, category_id, name, icon, sort_order, created_at)
		VALUES ('sub-credit-1', $1, 'Ипотека', 'loan', 1, utc_now_text())`, catID); err != nil {
		t.Fatal(err)
	}
	data := []byte("Тип,Дата,Сумма списания,Валюта списания,Счет списания,Сумма пополнения,Валюта назначения,Счет пополнения,Категория,Subcategory,Описание,Проект,Пользователь\n" +
		"Расходы,12.01.2025,1500.00,RUB,Наличные,,,,Кредиты,Ипотека,,,User\n")
	rep, err := import_export.Import(ctx, sqlDB, userID, "sys.csv", data, import_export.ImportOptions{
		Preset: "buhgalter", Deduplicate: true, Confirm: true,
	})
	if err != nil {
		t.Fatal(err)
	}
	if len(rep.Errors) != 0 {
		t.Fatalf("errors: %+v", rep.Errors)
	}
	var subID string
	if err := sqlDB.QueryRowContext(ctx, `
		SELECT subcategory_id FROM transactions WHERE user_id = $1`, userID).Scan(&subID); err != nil {
		t.Fatal(err)
	}
	if subID != "sub-credit-1" {
		t.Fatalf("subcategory %q", subID)
	}
}

func TestImportReusesExistingUserSubcategory(t *testing.T) {
	ctx, sqlDB, userID := seedImportUser(t)
	first := []byte("Тип,Дата,Сумма списания,Валюта списания,Счет списания,Сумма пополнения,Валюта назначения,Счет пополнения,Категория,Subcategory,Описание,Проект,Пользователь\n" +
		"Расходы,01.01.2025,50.00,RUB,Наличные,,,,Транспорт,Автобус,,,User\n")
	if _, err := import_export.Import(ctx, sqlDB, userID, "a.csv", first, import_export.ImportOptions{
		Preset: "cubux", Deduplicate: false, Confirm: true,
	}); err != nil {
		t.Fatal(err)
	}
	second := []byte("Тип,Дата,Сумма списания,Валюта списания,Счет списания,Сумма пополнения,Валюта назначения,Счет пополнения,Категория,Subcategory,Описание,Проект,Пользователь\n" +
		"Расходы,02.01.2025,70.00,RUB,Наличные,,,,Транспорт,Автобус,,,User\n")
	rep, err := import_export.Import(ctx, sqlDB, userID, "b.csv", second, import_export.ImportOptions{
		Preset: "cubux", Deduplicate: false, Confirm: true,
	})
	if err != nil {
		t.Fatal(err)
	}
	if len(rep.Errors) != 0 {
		t.Fatalf("second import errors: %+v", rep.Errors)
	}
	if rep.CreatedTransactions != 1 {
		t.Fatalf("created %d", rep.CreatedTransactions)
	}
}

func TestImportWithProgressOmitsLogs(t *testing.T) {
	ctx, sqlDB, userID := seedImportUser(t)
	data := sampleCSVRows()
	var snapshots []import_export.Report
	_, err := import_export.ImportWithProgress(ctx, sqlDB, userID, "sample.csv", data, import_export.ImportOptions{
		Preset: "cubux", Deduplicate: true, Confirm: true,
	}, func(progress import_export.Report) {
		snapshots = append(snapshots, progress)
	})
	if err != nil {
		t.Fatal(err)
	}
	if len(snapshots) == 0 {
		t.Fatal("expected progress snapshots")
	}
	for i, snap := range snapshots {
		if len(snap.Logs) != 0 {
			t.Fatalf("progress snapshot %d should omit logs, got %d", i, len(snap.Logs))
		}
	}
}

func TestImportBuhgalterMerchantTagsAndTime(t *testing.T) {
	ctx, sqlDB, userID := seedImportUser(t)
	var b strings.Builder
	b.WriteString(strings.Join(import_export.BuhgalterHeaders, ",") + "\n")
	b.WriteString("Расходы,18.09.2026,123.00,RUB,Наличные,,,,Транспорт,Автобус,поездка,,User,09:15:00,Пятёрочка,\"дом, еда\"\n")
	rep, err := import_export.Import(ctx, sqlDB, userID, "native.csv", []byte(b.String()), import_export.ImportOptions{
		Preset: "buhgalter", Deduplicate: true, Confirm: true,
	})
	if err != nil {
		t.Fatal(err)
	}
	if len(rep.Errors) != 0 {
		t.Fatalf("errors: %+v", rep.Errors)
	}
	if rep.CreatedTransactions != 1 {
		t.Fatalf("created %d", rep.CreatedTransactions)
	}
	var txDate, shop string
	var tagCount int
	if err := sqlDB.QueryRowContext(ctx, `
		SELECT t.transaction_date, m.name,
			(SELECT COUNT(*) FROM transaction_tags tt WHERE tt.transaction_id = t.id)
		FROM transactions t
		LEFT JOIN shops m ON m.id = t.shop_id
		WHERE t.user_id = $1`, userID).Scan(&txDate, &shop, &tagCount); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(txDate, "09:15:00") {
		t.Fatalf("tx date %q", txDate)
	}
	if shop != "Пятёрочка" {
		t.Fatalf("shop %q", shop)
	}
	if tagCount != 2 {
		t.Fatalf("tags %d", tagCount)
	}
}

func TestNormalizeExportDate(t *testing.T) {
	if got := import_export.NormalizeExportDate("2025-01-15", false); got != "2025-01-15 00:00:00" {
		t.Fatalf("from: %q", got)
	}
	if got := import_export.NormalizeExportDate("2025-01-15", true); got != "2025-01-15 23:59:59" {
		t.Fatalf("to: %q", got)
	}
}

func TestFormatExportDate(t *testing.T) {
	if got := import_export.FormatExportDate("2025-06-24 12:00:00"); got != "24.06.2025" {
		t.Fatalf("got %q", got)
	}
}

func TestImportWithExplicitWalletMap(t *testing.T) {
	ctx, sqlDB, userID := seedImportUser(t)
	data := sampleCSVRows()

	walletMap := map[string]import_export.WalletMapEntry{
		"Наличные": {Mode: "create", WalletType: "cash"},
		"Яндекс":   {Mode: "create", WalletType: "cash"},
		"Кредитка": {Mode: "create", WalletType: "cash"},
	}
	report, err := import_export.Preview(ctx, sqlDB, userID, "sample.csv", data, import_export.ImportOptions{
		Preset: "cubux", Deduplicate: true, WalletMap: walletMap,
	})
	if err != nil {
		t.Fatal(err)
	}
	if report.ValidRows != 4 {
		t.Fatalf("valid %d", report.ValidRows)
	}

	committed, err := import_export.Import(ctx, sqlDB, userID, "sample.csv", data, import_export.ImportOptions{
		Preset: "cubux", Deduplicate: true, Confirm: true, WalletMap: walletMap,
	})
	if err != nil {
		t.Fatal(err)
	}
	if committed.CreatedTransactions != 4 {
		t.Fatalf("created %d", committed.CreatedTransactions)
	}
}

func TestImportCreateCreditCardWallet(t *testing.T) {
	ctx, sqlDB, userID := seedImportUser(t)
	if err := bank.SeedIfEmpty(ctx, sqlDB); err != nil {
		t.Fatal(err)
	}
	banks, err := bank.ListAll(ctx, sqlDB)
	if err != nil || len(banks) == 0 {
		t.Fatalf("banks: %v", err)
	}
	bankID := banks[0].ID

	walletMap := map[string]import_export.WalletMapEntry{
		"Наличные": {Mode: "create", WalletType: "cash"},
		"Яндекс":   {Mode: "create", WalletType: "cash"},
		"Кредитка": {Mode: "create", WalletType: "credit_card", BankID: bankID, CreditLimit: "65000.00"},
	}
	data := sampleCSVRows()
	committed, err := import_export.Import(ctx, sqlDB, userID, "sample.csv", data, import_export.ImportOptions{
		Preset: "cubux", Deduplicate: true, Confirm: true, WalletMap: walletMap,
	})
	if err != nil {
		t.Fatal(err)
	}
	if committed.CreatedTransactions != 4 {
		t.Fatalf("created %d", committed.CreatedTransactions)
	}
	var accType string
	var creditLimit sql.NullInt64
	err = sqlDB.QueryRowContext(ctx, `
		SELECT type, credit_limit FROM wallets WHERE user_id = $1 AND name = 'Кредитка'`,
		userID).Scan(&accType, &creditLimit)
	if err != nil {
		t.Fatal(err)
	}
	if accType != "credit_card" || !creditLimit.Valid || creditLimit.Int64 != 6_500_000 {
		t.Fatalf("credit card wallet: type=%s limit=%v", accType, creditLimit)
	}
}

func TestCubuxSameDayDifferentDescriptionsNotDuplicates(t *testing.T) {
	ctx, sqlDB, userID := seedImportUser(t)
	data := []byte("Тип,Дата,Сумма списания,Валюта списания,Счет списания,Сумма пополнения,Валюта назначения,Счет пополнения,Категория,Subcategory,Описание,Проект,Пользователь\n" +
		"Расходы,01.01.2025,50.00,RUB,Наличные,,,,Транспорт,Автобус,утро,,User\n" +
		"Расходы,01.01.2025,50.00,RUB,Наличные,,,,Транспорт,Автобус,вечер,,User\n")
	rep, err := import_export.Import(ctx, sqlDB, userID, "same-day.csv", data, import_export.ImportOptions{
		Preset: "cubux", Deduplicate: true, Confirm: true,
	})
	if err != nil {
		t.Fatal(err)
	}
	if len(rep.Errors) != 0 {
		t.Fatalf("errors: %+v", rep.Errors)
	}
	if rep.CreatedTransactions != 2 || rep.SkippedDuplicates != 0 {
		t.Fatalf("created=%d skipped=%d", rep.CreatedTransactions, rep.SkippedDuplicates)
	}
}

func TestCubuxIdenticalRowsNotCollapsedInFile(t *testing.T) {
	ctx, sqlDB, userID := seedImportUser(t)
	data := []byte("Тип,Дата,Сумма списания,Валюта списания,Счет списания,Сумма пополнения,Валюта назначения,Счет пополнения,Категория,Subcategory,Описание,Проект,Пользователь\n" +
		"Расходы,01.01.2025,50.00,RUB,Наличные,,,,Транспорт,Автобус,,,User\n" +
		"Расходы,01.01.2025,50.00,RUB,Наличные,,,,Транспорт,Автобус,,,User\n")
	rep, err := import_export.Import(ctx, sqlDB, userID, "ident.csv", data, import_export.ImportOptions{
		Preset: "cubux", Deduplicate: true, Confirm: true,
	})
	if err != nil {
		t.Fatal(err)
	}
	if len(rep.Errors) != 0 {
		t.Fatalf("errors: %+v", rep.Errors)
	}
	if rep.CreatedTransactions != 2 {
		t.Fatalf("created %d, want both identical file rows", rep.CreatedTransactions)
	}
	again, err := import_export.Import(ctx, sqlDB, userID, "ident.csv", data, import_export.ImportOptions{
		Preset: "cubux", Deduplicate: true, Confirm: true,
	})
	if err != nil {
		t.Fatal(err)
	}
	if again.SkippedDuplicates != 2 || again.CreatedTransactions != 0 {
		t.Fatalf("second import skipped=%d created=%d", again.SkippedDuplicates, again.CreatedTransactions)
	}
}

func TestCubuxSkipCurrencyMismatch(t *testing.T) {
	ctx, sqlDB, userID := seedImportUser(t)
	acc, err := wallet.Create(ctx, sqlDB, userID, wallet.CreateInput{Name: "Наличные", Type: "cash", Currency: "RUB"})
	if err != nil {
		t.Fatal(err)
	}
	data := []byte("Тип,Дата,Сумма списания,Валюта списания,Счет списания,Сумма пополнения,Валюта назначения,Счет пополнения,Категория,Subcategory,Описание,Проект,Пользователь\n" +
		"Расходы,01.01.2025,10.00,USD,Наличные,,,,Транспорт,Автобус,,,User\n")
	rep, err := import_export.Import(ctx, sqlDB, userID, "usd.csv", data, import_export.ImportOptions{
		Preset: "cubux", Confirm: true,
		WalletMap: map[string]import_export.WalletMapEntry{"Наличные": {Mode: "existing", WalletID: acc.ID}},
	})
	if err != nil {
		t.Fatal(err)
	}
	if rep.ValidRows != 0 {
		t.Fatalf("valid %d, want skipped", rep.ValidRows)
	}
	found := false
	for _, log := range rep.Logs {
		if strings.Contains(log, "currency mismatch") {
			found = true
		}
	}
	if !found {
		t.Fatalf("logs: %v", rep.Logs)
	}
}

func TestCubuxCreateWalletUsesRowCurrency(t *testing.T) {
	ctx, sqlDB, userID := seedImportUser(t)
	data := []byte("Тип,Дата,Сумма списания,Валюта списания,Счет списания,Сумма пополнения,Валюта назначения,Счет пополнения,Категория,Subcategory,Описание,Проект,Пользователь\n" +
		"Расходы,01.01.2025,10.00,EUR,EuroCash,,,,Транспорт,Автобус,,,User\n")
	rep, err := import_export.Import(ctx, sqlDB, userID, "eur.csv", data, import_export.ImportOptions{Preset: "cubux", Confirm: true})
	if err != nil {
		t.Fatal(err)
	}
	if rep.ValidRows != 1 {
		t.Fatalf("valid %d logs %v errors %+v", rep.ValidRows, rep.Logs, rep.Errors)
	}
	list, err := wallet.ListByScope(ctx, sqlDB, auth.Scope{UserID: userID}, "active")
	if err != nil {
		t.Fatal(err)
	}
	found := false
	for _, a := range list {
		if a.Name == "EuroCash" {
			found = true
			if a.Currency != "EUR" {
				t.Fatalf("currency %s", a.Currency)
			}
		}
	}
	if !found {
		t.Fatal("EuroCash not created")
	}
}

func TestCubuxPreviewSkipCurrencyMismatch(t *testing.T) {
	ctx, sqlDB, userID := seedImportUser(t)
	acc, err := wallet.Create(ctx, sqlDB, userID, wallet.CreateInput{Name: "Наличные", Type: "cash", Currency: "RUB"})
	if err != nil {
		t.Fatal(err)
	}
	data := []byte("Тип,Дата,Сумма списания,Валюта списания,Счет списания,Сумма пополнения,Валюта назначения,Счет пополнения,Категория,Subcategory,Описание,Проект,Пользователь\n" +
		"Расходы,01.01.2025,10.00,USD,Наличные,,,,Транспорт,Автобус,,,User\n")
	rep, err := import_export.Preview(ctx, sqlDB, userID, "usd.csv", data, import_export.ImportOptions{
		Preset:    "cubux",
		WalletMap: map[string]import_export.WalletMapEntry{"Наличные": {Mode: "existing", WalletID: acc.ID}},
	})
	if err != nil {
		t.Fatal(err)
	}
	if rep.ValidRows != 0 {
		t.Fatalf("preview valid %d, want skipped", rep.ValidRows)
	}
	found := false
	for _, log := range rep.Logs {
		if strings.Contains(log, "currency mismatch") {
			found = true
		}
	}
	if !found {
		t.Fatalf("preview logs: %v", rep.Logs)
	}
}

func TestCubuxTransferDifferentCurrenciesToAmount(t *testing.T) {
	ctx, sqlDB, userID := seedImportUser(t)
	rub, err := wallet.Create(ctx, sqlDB, userID, wallet.CreateInput{Name: "Рубли", Type: "cash", Currency: "RUB", InitialBalance: 100000})
	if err != nil {
		t.Fatal(err)
	}
	usd, err := wallet.Create(ctx, sqlDB, userID, wallet.CreateInput{Name: "Доллары", Type: "cash", Currency: "USD"})
	if err != nil {
		t.Fatal(err)
	}
	data := []byte("Тип,Дата,Сумма списания,Валюта списания,Счет списания,Сумма пополнения,Валюта назначения,Счет пополнения,Категория,Subcategory,Описание,Проект,Пользователь\n" +
		"Перевод,01.01.2025,90.00,RUB,Рубли,10.00,USD,Доллары,Перевод,,,,User\n")
	rep, err := import_export.Import(ctx, sqlDB, userID, "fx.csv", data, import_export.ImportOptions{
		Preset: "cubux", Confirm: true,
		WalletMap: map[string]import_export.WalletMapEntry{
			"Рубли":   {Mode: "existing", WalletID: rub.ID},
			"Доллары": {Mode: "existing", WalletID: usd.ID},
		},
	})
	if err != nil {
		t.Fatal(err)
	}
	if rep.ValidRows != 1 || len(rep.Errors) != 0 {
		t.Fatalf("valid %d errors %+v logs %v", rep.ValidRows, rep.Errors, rep.Logs)
	}
	rows, err := sqlDB.QueryContext(ctx, `SELECT wallet_id, amount FROM transactions WHERE user_id = $1 AND type = 'transfer' AND transfer_group_id IS NOT NULL`, userID)
	if err != nil {
		t.Fatal(err)
	}
	defer rows.Close()
	byAcc := map[string]int64{}
	for rows.Next() {
		var accID string
		var amt int64
		if err := rows.Scan(&accID, &amt); err != nil {
			t.Fatal(err)
		}
		byAcc[accID] = amt
	}
	if err := rows.Err(); err != nil {
		t.Fatal(err)
	}
	if byAcc[usd.ID] != 1000 {
		t.Fatalf("credit leg %+v, want wallet %s = 1000", byAcc, usd.ID)
	}
	if byAcc[rub.ID] != 9000 {
		t.Fatalf("debit leg %+v, want wallet %s = 9000", byAcc, rub.ID)
	}
}
