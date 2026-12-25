package import_export

import (
	"bytes"
	"context"
	"database/sql"
	"encoding/csv"
	"fmt"
	"strings"
	"time"

	"github.com/kai-zer-ru/buhgalter/internal/transaction"
)

func exportFormat(f ExportFilters) string {
	switch strings.ToLower(strings.TrimSpace(f.Format)) {
	case "", "buhgalter":
		return "buhgalter"
	case "cubux":
		return "cubux"
	default:
		return "cubux"
	}
}

func ExportCSV(ctx context.Context, db *sql.DB, userID, displayName string, f ExportFilters) ([]byte, string, error) {
	format := exportFormat(f)
	if format == "buhgalter" {
		// Full ledger: date/wallet/category filters are Cubux-only.
		return exportNative(ctx, db, userID, displayName, ExportFilters{Format: "buhgalter"})
	}

	from := NormalizeExportDate(f.From, false)
	to := NormalizeExportDate(f.To, true)

	var all []transaction.Transaction
	page := 1
	for {
		res, err := transaction.List(ctx, db, userID, transaction.ListFilters{
			WalletID:   f.WalletID,
			CategoryID: f.CategoryID,
			From:       from,
			To:         to,
			Sort:       "date_asc",
			Page:       page,
			Limit:      200,
		})
		if err != nil {
			return nil, "", err
		}
		all = append(all, res.Data...)
		if int64(page*200) >= res.Meta.Total {
			break
		}
		page++
	}

	headers := CubuxHeaders

	var buf bytes.Buffer
	buf.Write([]byte{0xEF, 0xBB, 0xBF}) // UTF-8 BOM
	w := csv.NewWriter(&buf)
	_ = w.Write(headers)

	seenTransfers := make(map[string]bool)
	for _, tx := range all {
		if tx.Type == "transfer" {
			if tx.TransferGroupID == nil || !tx.TransferIsOut {
				continue
			}
			if seenTransfers[*tx.TransferGroupID] {
				continue
			}
			seenTransfers[*tx.TransferGroupID] = true
		}
		line := txToExportLine(tx, displayName, format, nil)
		if line == nil {
			continue
		}
		if err := w.Write(line); err != nil {
			return nil, "", err
		}
	}
	w.Flush()
	if err := w.Error(); err != nil {
		return nil, "", err
	}

	filename := fmt.Sprintf("buhgalter_export_%s.csv", time.Now().Format("2006"))
	return buf.Bytes(), filename, nil
}

func txToExportLine(tx transaction.Transaction, displayName, format string, subNameByID map[string]string) []string {
	line := txToCubuxLine(tx, displayName)
	if line == nil || format != "buhgalter" {
		return line
	}
	shop := ""
	if tx.ShopName != nil {
		shop = *tx.ShopName
	}
	commission := ""
	if tx.Type == "transfer" && tx.Commission > 0 {
		commission = FormatCubuxAmount(tx.Commission)
	}
	subName := ""
	if tx.SubscriptionID != nil && subNameByID != nil {
		subName = subNameByID[*tx.SubscriptionID]
	}
	from, to := "", ""
	if tx.InterestAccrual {
		from, to = tx.InterestPeriodFrom, tx.InterestPeriodTo
	}
	return append(line, formatExportTime(tx.TransactionDate), shop, joinExportTags(tx), commission, tx.ID, subName, from, to)
}

func txToCubuxLine(tx transaction.Transaction, displayName string) []string {
	date := FormatExportDate(tx.TransactionDate)
	desc := ""
	if tx.Description != nil {
		desc = *tx.Description
	}
	cat := ""
	if tx.CategoryName != nil {
		cat = *tx.CategoryName
	}
	sub := ""
	if tx.SubcategoryName != nil {
		sub = *tx.SubcategoryName
	}

	switch tx.Type {
	case "expense":
		return []string{
			"Расходы", date, FormatCubuxAmount(tx.Amount), "RUB", tx.WalletName,
			"", "", "", cat, sub, desc, "", displayName,
		}
	case "income":
		return []string{
			"Доходы", date, "", "", "",
			FormatCubuxAmount(tx.Amount), "RUB", tx.WalletName, cat, sub, desc, "", displayName,
		}
	case "transfer":
		toAcct := ""
		if tx.TransferWalletName != "" {
			toAcct = tx.TransferWalletName
		}
		return []string{
			"Перевод", date, FormatCubuxAmount(tx.Amount), "RUB", tx.WalletName,
			FormatCubuxAmount(tx.Amount), "RUB", toAcct, "Перевод", "", desc, "", displayName,
		}
	default:
		return nil
	}
}

func FormatExportDate(txDate string) string {
	txDate = strings.TrimSpace(txDate)
	if len(txDate) >= 10 {
		parts := strings.Split(txDate[:10], "-")
		if len(parts) == 3 {
			return parts[2] + "." + parts[1] + "." + parts[0]
		}
	}
	return txDate
}

func formatExportTime(txDate string) string {
	txDate = strings.TrimSpace(txDate)
	if len(txDate) >= 19 && txDate[10] == ' ' {
		return txDate[11:19]
	}
	if len(txDate) >= 16 && txDate[10] == ' ' {
		return txDate[11:16] + ":00"
	}
	return ""
}

func joinExportTags(tx transaction.Transaction) string {
	if len(tx.Tags) == 0 {
		return ""
	}
	names := make([]string, 0, len(tx.Tags))
	for _, tag := range tx.Tags {
		name := strings.TrimSpace(tag.Name)
		if name == "" {
			continue
		}
		names = append(names, name)
	}
	return strings.Join(names, ", ")
}

func NormalizeExportDate(s string, endOfDay bool) string {
	s = strings.TrimSpace(s)
	if s == "" {
		return ""
	}
	if len(s) == 10 && strings.Count(s, "-") == 2 {
		if endOfDay {
			return s + " 23:59:59"
		}
		return s + " 00:00:00"
	}
	return s
}
