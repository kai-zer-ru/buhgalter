package import_export

import (
	"context"
	"database/sql"
	"encoding/json"
	"fmt"
	"strconv"
	"strings"
	"time"

	"github.com/kai-zer-ru/buhgalter/internal/auth"
	"github.com/kai-zer-ru/buhgalter/internal/category"
	"github.com/kai-zer-ru/buhgalter/internal/credit"
	sqlcdb "github.com/kai-zer-ru/buhgalter/internal/db/sqlc"
	"github.com/kai-zer-ru/buhgalter/internal/debt"
	"github.com/kai-zer-ru/buhgalter/internal/deposit"
	"github.com/kai-zer-ru/buhgalter/internal/recurring"
	"github.com/kai-zer-ru/buhgalter/internal/shop"
	"github.com/kai-zer-ru/buhgalter/internal/subscription"
	"github.com/kai-zer-ru/buhgalter/internal/tag"
	"github.com/kai-zer-ru/buhgalter/internal/transaction"
	"github.com/kai-zer-ru/buhgalter/internal/transaction_template"
)

func exportNative(ctx context.Context, db *sql.DB, userID, displayName string, f ExportFilters) ([]byte, string, error) {
	q := sqlcdb.New(db)
	srcUser, err := auth.LoadUser(ctx, db, userID)
	if err != nil {
		return nil, "", err
	}
	profileRows := [][]string{{srcUser.Timezone, srcUser.Currency, srcUser.Language}}

	wallets, err := q.ListWalletsForExport(ctx, userID)
	if err != nil {
		return nil, "", err
	}
	acctRows := make([][]string, 0, len(wallets))
	for _, a := range wallets {
		opened, targetAmt, targetDate, rate, period, anchor, clock, alert := "", "", "", "", "", "", "", ""
		if a.Type == "deposit" {
			if p, err := deposit.LoadOne(ctx, db, a.ID, a.InitialBalance); err == nil && p != nil {
				opened = p.OpenedOn
				if p.TargetAmount != nil {
					targetAmt = FormatCubuxAmount(*p.TargetAmount)
				}
				if p.TargetDate != nil {
					targetDate = *p.TargetDate
				}
				if p.InterestRate != nil {
					rate = strconv.FormatFloat(*p.InterestRate, 'f', -1, 64)
				}
				if p.InterestPeriod != nil {
					period = *p.InterestPeriod
				}
				if p.InterestAnchor != nil {
					anchor = *p.InterestAnchor
				}
				if p.InterestTimeLocal != nil {
					clock = *p.InterestTimeLocal
				}
				if p.AlertAtPercent != nil {
					alert = strconv.FormatInt(*p.AlertAtPercent, 10)
				}
			}
		}
		acctRows = append(acctRows, []string{
			a.ID, a.Name, a.Type, csvStringPtr(a.BankName), FormatCubuxAmount(a.InitialBalance),
			csvAmountPtr(a.CreditLimit), csvBool(a.IsPrimary), a.Status, csvStringPtr(a.PaymentWalletName),
			csvBool(a.AutoTopupEnabled), csvAmountPtr(a.AutoTopupThreshold), csvAmountPtr(a.AutoTopupTarget),
			csvStringPtr(a.AutoTopupSourceName), a.Currency,
			opened, targetAmt, targetDate, rate, period, anchor, clock, alert,
		})
	}

	cats, err := category.ListByUser(ctx, db, userID, "")
	if err != nil {
		return nil, "", err
	}
	catByID := make(map[string]category.Category, len(cats))
	catRows := make([][]string, 0, len(cats))
	for _, c := range cats {
		catByID[c.ID] = c
		catRows = append(catRows, []string{c.Name, c.Type, c.Icon, strconv.Itoa(c.SortOrder), csvBool(c.IsPrimary), csvBool(c.IsSystem)})
	}
	subs, err := category.ListSubcategoriesByUser(ctx, db, userID)
	if err != nil {
		return nil, "", err
	}
	subRows := make([][]string, 0, len(subs))
	for _, s := range subs {
		parent := catByID[s.CategoryID]
		subRows = append(subRows, []string{parent.Name, parent.Type, s.Name, s.Icon, strconv.Itoa(s.SortOrder)})
	}

	shops, err := shop.List(ctx, db, userID)
	if err != nil {
		return nil, "", err
	}
	merchRows := make([][]string, 0, len(shops))
	for _, m := range shops {
		aliases := m.Aliases
		if aliases == nil {
			aliases = []string{}
		}
		raw, err := json.Marshal(aliases)
		if err != nil {
			return nil, "", err
		}
		merchRows = append(merchRows, []string{m.Name, m.Icon, string(raw)})
	}
	tags, err := tag.List(ctx, db, userID, "")
	if err != nil {
		return nil, "", err
	}
	tagRows := make([][]string, 0, len(tags))
	for _, tg := range tags {
		tagRows = append(tagRows, []string{tg.Name})
	}

	subscrip, err := subscription.List(ctx, db, userID)
	if err != nil {
		return nil, "", err
	}
	subNameByID := make(map[string]string, len(subscrip))
	for _, s := range subscrip {
		subNameByID[s.ID] = s.Name
	}

	txRows, err := collectExportTransactionRows(ctx, db, userID, displayName, f, subNameByID)
	if err != nil {
		return nil, "", err
	}

	credits, err := credit.List(ctx, db, userID, "")
	if err != nil {
		return nil, "", err
	}
	creditRows := make([][]string, 0, len(credits))
	payRows := make([][]string, 0)
	for _, c := range credits {
		creditRows = append(creditRows, []string{
			c.ID, csvStringPtr(c.Name), c.CreditKind, FormatCubuxAmount(c.PrincipalAmount), csvAmountPtr(c.PropertyPrice),
			FormatCubuxAmount(c.DownPayment), csvBool(c.DownPaymentAffectsBalance), csvStringPtr(c.DownPaymentTransactionID),
			csvBool(c.PrincipalAffectsBalance), csvStringPtr(c.PrincipalTransactionID), c.IssueDate, strconv.Itoa(c.TermMonths),
			strconv.FormatFloat(c.InterestRate, 'f', -1, 64), c.PaymentInterval, FormatCubuxAmount(c.PaidAmount),
			FormatCubuxAmount(c.MonthlyPayment), c.DebitWalletName, csvStringPtr(c.DebitTimeLocal), csvStringPtr(c.BankName),
			csvBool(c.BankIDLocked), csvBool(c.AddedRetroactively), c.RecordedAt, c.Status, csvStringPtr(c.ClosedAt),
		})
		payments, err := q.ListCreditPayments(ctx, c.ID)
		if err != nil {
			return nil, "", err
		}
		for _, p := range payments {
			payRows = append(payRows, []string{
				p.ID, p.CreditID, csvStringPtr(p.TransactionID), FormatCubuxAmount(p.Amount), p.PaymentDate,
				p.Kind, csvBool(p.IsApplied), csvBool(p.ExcludeFromStats),
			})
		}
	}

	debtors, err := debt.ListDebtors(ctx, db, userID)
	if err != nil {
		return nil, "", err
	}
	debtorRows := make([][]string, 0, len(debtors))
	for _, d := range debtors {
		debtorRows = append(debtorRows, []string{d.ID, d.Name})
	}
	debts, err := debt.List(ctx, db, userID, "")
	if err != nil {
		return nil, "", err
	}
	debtRows := make([][]string, 0, len(debts))
	for _, d := range debts {
		debtRows = append(debtRows, []string{
			d.ID, d.DebtorID, d.DebtorName, d.Direction, FormatCubuxAmount(d.Amount), csvBool(d.AffectsBalance),
			d.DebtDate, d.DueDate, csvStringPtr(d.Description), csvStringPtr(d.TransactionID),
			csvBool(d.IsSettled), csvStringPtr(d.SettledAt), d.Currency,
		})
	}
	links, err := q.ListDebtLinksByUser(ctx, userID)
	if err != nil {
		return nil, "", err
	}
	linkRows := make([][]string, 0, len(links))
	for _, l := range links {
		linkRows = append(linkRows, []string{l.DebtID, l.TransactionID, l.Role})
	}

	subscrRows := make([][]string, 0, len(subscrip))
	for _, s := range subscrip {
		upcoming, _ := json.Marshal(s.UpcomingRunAts)
		subscrRows = append(subscrRows, []string{
			s.ID, s.Name, csvStringPtr(s.Description), csvStringPtr(s.Icon), csvStringPtr(s.WebsiteURL),
			FormatCubuxAmount(s.Amount), s.WalletName, csvStringPtr(s.SubcategoryName), s.Period,
			csvIntPtr(s.Weekday), csvIntPtr(s.DayOfMonth), s.StartDate, s.TimeLocal, s.NextRunAt,
			string(upcoming), csvStringPtr(s.LastRunAt), csvBool(s.Active),
		})
	}

	recurringOps, err := recurring.List(ctx, db, userID)
	if err != nil {
		return nil, "", err
	}
	recRows := make([][]string, 0, len(recurringOps))
	for _, r := range recurringOps {
		recRows = append(recRows, []string{
			r.ID, r.Type, FormatCubuxAmount(r.Amount), csvStringPtr(r.Description), r.WalletName, r.CategoryName,
			csvStringPtr(r.SubcategoryName), r.Period, csvIntPtr(r.Weekday), csvIntPtr(r.DayOfMonth),
			r.StartDate, r.TimeLocal, r.NextRunAt, csvStringPtr(r.LastRunAt), csvBool(r.Active),
		})
	}

	budgets, err := q.ListBudgetsByUser(ctx, sqlcdb.ListBudgetsByUserParams{OwnerIds: []string{userID}, Column1: "", Month: ""})
	if err != nil {
		return nil, "", err
	}
	budgetRows := make([][]string, 0, len(budgets))
	for _, b := range budgets {
		budgetRows = append(budgetRows, []string{
			b.ID, b.Name, b.Scope, csvStringPtr(b.CategoryName), csvStringPtr(b.SubcategoryName),
			FormatCubuxAmount(b.Amount), csvStringPtr(b.WalletName), b.Month,
			csvBool(b.CopyForward), csvBool(b.Rollover), csvInt(b.AlertAtPercent), csvBool(b.IsActive), b.Currency,
		})
	}

	templates, err := transaction_template.List(ctx, db, userID)
	if err != nil {
		return nil, "", err
	}
	tmplRows := make([][]string, 0, len(templates))
	acctName := func(id *string) string {
		if id == nil {
			return ""
		}
		for _, a := range wallets {
			if a.ID == *id {
				return a.Name
			}
		}
		return ""
	}
	catName := func(id *string) string {
		if id == nil {
			return ""
		}
		if c, ok := catByID[*id]; ok {
			return c.Name
		}
		return ""
	}
	subName := func(id *string) string {
		if id == nil {
			return ""
		}
		for _, s := range subs {
			if s.ID == *id {
				return s.Name
			}
		}
		return ""
	}
	merchName := func(id *string) string {
		if id == nil {
			return ""
		}
		for _, m := range shops {
			if m.ID == *id {
				return m.Name
			}
		}
		return ""
	}
	for _, tmpl := range templates {
		tagNames := make([]string, 0, len(tmpl.Tags))
		for _, tg := range tmpl.Tags {
			tagNames = append(tagNames, tg.Name)
		}
		tmplRows = append(tmplRows, []string{
			tmpl.Name, tmpl.Type, acctName(tmpl.WalletID), acctName(tmpl.ToWalletID),
			catName(tmpl.CategoryID), subName(tmpl.SubcategoryID), csvAmountPtr(tmpl.Amount),
			csvStringPtr(tmpl.Description), merchName(tmpl.ShopID), csvStringPtr(tmpl.Icon),
			strings.Join(tagNames, ", "),
		})
	}

	data, err := WriteNativeCSV([]NativeSection{
		{sectionProfile, nativeProfileHeaders, profileRows},
		{SectionWallets, NativeWalletHeaders, acctRows},
		{SectionCategories, NativeCategoryHeaders, catRows},
		{sectionSubcats, nativeSubcatHeaders, subRows},
		{SectionMerchants, nativeMerchantHeaders, merchRows},
		{SectionTags, NativeTagHeaders, tagRows},
		{SectionTx, BuhgalterHeaders, txRows},
		{sectionCredits, nativeCreditHeaders, creditRows},
		{sectionCreditPays, nativeCreditPayHeaders, payRows},
		{sectionDebtors, nativeDebtorHeaders, debtorRows},
		{sectionDebts, nativeDebtHeaders, debtRows},
		{sectionDebtLinks, nativeDebtLinkHeaders, linkRows},
		{sectionSubs, nativeSubHeaders, subscrRows},
		{sectionRecurring, nativeRecurringHeaders, recRows},
		{SectionBudgets, NativeBudgetHeaders, budgetRows},
		{sectionTemplates, nativeTemplateHeaders, tmplRows},
	})
	if err != nil {
		return nil, "", err
	}
	filename := fmt.Sprintf("buhgalter_export_%s.csv", time.Now().Format("2006"))
	return data, filename, nil
}

func csvIntPtr(v *int64) string {
	if v == nil {
		return ""
	}
	return csvInt(*v)
}

func collectExportTransactionRows(ctx context.Context, db *sql.DB, userID, displayName string, f ExportFilters, subNameByID map[string]string) ([][]string, error) {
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
			return nil, err
		}
		all = append(all, res.Data...)
		if int64(page*200) >= res.Meta.Total {
			break
		}
		page++
	}
	seenTransfers := make(map[string]bool)
	rows := make([][]string, 0, len(all))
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
		line := txToExportLine(tx, displayName, "buhgalter", subNameByID)
		if line == nil {
			continue
		}
		rows = append(rows, line)
	}
	return rows, nil
}
