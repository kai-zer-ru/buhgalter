package import_export_test

import (
	"testing"
	"time"

	"github.com/kai-zer-ru/buhgalter/internal/import_export"
)

func TestApplyColumnMapCustom(t *testing.T) {
	headers := []string{"Type", "Date", "Amount", "Wallet", "Category"}
	row := import_export.RawRow{
		RowNum: 2,
		Values: []string{"expense", "2025-01-15", "100.50", "Cash", "Food"},
	}
	m := import_export.ColumnMap{
		import_export.ColType:        "Type",
		import_export.ColDate:        "Date",
		import_export.ColDebitAmount: "Amount",
		import_export.ColDebitWallet: "Wallet",
		import_export.ColCategory:    "Category",
	}
	mapped, err := import_export.ApplyColumnMap(headers, row, m)
	if err != nil {
		t.Fatal(err)
	}
	if mapped.DebitWallet != "Cash" || mapped.Category != "Food" {
		t.Fatalf("mapped: %+v", mapped)
	}
	if mapped.DebitAmount != 10050 {
		t.Fatalf("amount %d", mapped.DebitAmount)
	}

	legacy, err := import_export.ApplyColumnMap(headers, row, import_export.ColumnMap{
		import_export.ColType:        "Type",
		import_export.ColDate:        "Date",
		import_export.ColDebitAmount: "Amount",
		"debit_wallet":               "Wallet",
		import_export.ColCategory:    "Category",
	})
	if err != nil {
		t.Fatal(err)
	}
	if legacy.DebitWallet != "Cash" {
		t.Fatalf("legacy column_map: %+v", legacy)
	}
}

func TestMapTableCustomPreset(t *testing.T) {
	table := import_export.RawTable{
		Headers: []string{"Type", "Date", "Amount", "Wallet", "Category"},
		Rows: []import_export.RawRow{{
			RowNum: 2,
			Values: []string{"income", "2025-02-01", "200", "Bank", "Salary"},
		}},
	}
	mapped, errs := import_export.MapTable(table, import_export.ImportOptions{
		Preset: "custom",
		ColumnMap: import_export.ColumnMap{
			import_export.ColType:         "Type",
			import_export.ColDate:         "Date",
			import_export.ColCreditAmount: "Amount",
			import_export.ColCreditWallet: "Wallet",
			import_export.ColCategory:     "Category",
		},
	})
	if len(errs) > 0 {
		t.Fatalf("errs: %v", errs)
	}
	if len(mapped) != 1 || mapped[0].CreditAmount != 20000 {
		t.Fatalf("mapped: %+v", mapped)
	}
}

func TestCollectFileWalletsAndCategories(t *testing.T) {
	rows := []import_export.MappedRow{
		{DebitWallet: "Cash", Category: "Food", CubuxType: "Расходы"},
		{CreditWallet: "Bank", Category: "Salary", CubuxType: "Доходы"},
	}
	accts := import_export.CollectFileWallets(rows)
	if len(accts) < 2 {
		t.Fatalf("wallets: %v", accts)
	}
	cats := import_export.CollectFileCategories(rows)
	if len(cats) < 2 {
		t.Fatalf("categories: %v", cats)
	}
}

func TestMapBuhgalterRowExtraColumns(t *testing.T) {
	headers := import_export.BuhgalterHeaders
	row := import_export.RawRow{
		RowNum: 2,
		Values: []string{
			"Расходы", "18.09.2026", "150.00", "RUB", "Наличные",
			"", "", "", "Транспорт", "Автобус", "поездка", "", "User",
			"09:15:00", "Пятёрочка", "дом, еда",
		},
	}
	m, err := import_export.MapBuhgalterRow(headers, row)
	if err != nil {
		t.Fatal(err)
	}
	if !m.HasTime || m.Date.Hour() != 9 || m.Date.Minute() != 15 {
		t.Fatalf("time: %v hasTime=%v", m.Date, m.HasTime)
	}
	if m.Shop != "Пятёрочка" {
		t.Fatalf("shop %q", m.Shop)
	}
	if len(m.Tags) != 2 || m.Tags[0] != "дом" || m.Tags[1] != "еда" {
		t.Fatalf("tags %#v", m.Tags)
	}
}

func TestMapTableBuhgalterPreset(t *testing.T) {
	table := import_export.RawTable{
		Headers: import_export.BuhgalterHeaders,
		Rows: []import_export.RawRow{{
			RowNum: 2,
			Values: []string{
				"Доходы", "01.02.2025", "", "", "",
				"200.00", "RUB", "Яндекс", "Зарплата", "", "", "", "User",
				"08:00:00", "", "работа",
			},
		}},
	}
	mapped, errs := import_export.MapTable(table, import_export.ImportOptions{Preset: "buhgalter"})
	if len(errs) > 0 {
		t.Fatalf("errs: %v", errs)
	}
	if len(mapped) != 1 || !mapped[0].HasTime || mapped[0].CreditAmount != 20000 {
		t.Fatalf("mapped: %+v", mapped)
	}
	if len(mapped[0].Tags) != 1 || mapped[0].Tags[0] != "работа" {
		t.Fatalf("tags %#v", mapped[0].Tags)
	}
}

func TestPreviewFromMappedCountsJournalRows(t *testing.T) {
	report, _, _ := import_export.PreviewFromMapped([]import_export.MappedRow{
		{RowNum: 1, CubuxType: "Расходы", DebitWallet: "Cash", DebitAmount: 100, Date: parseISODateForTest(t, "2025-01-01")},
		{RowNum: 2, CubuxType: "Доходы", CreditWallet: "Bank", CreditAmount: 200, Date: parseISODateForTest(t, "2025-01-02")},
		{RowNum: 3, CubuxType: "Перевод", DebitWallet: "Cash", CreditWallet: "Bank", DebitAmount: 300, Date: parseISODateForTest(t, "2025-01-03")},
	})
	if report.ValidRows != 3 {
		t.Fatalf("valid %d", report.ValidRows)
	}
	if report.TransferRows != 1 {
		t.Fatalf("transfers %d", report.TransferRows)
	}
	if report.ListRows != 3 {
		t.Fatalf("list %d", report.ListRows)
	}
}

func parseISODateForTest(t *testing.T, iso string) time.Time {
	t.Helper()
	d, err := import_export.ParseISODate(iso)
	if err != nil {
		t.Fatal(err)
	}
	return d
}
