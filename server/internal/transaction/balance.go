package transaction

import (
	"context"
	"database/sql"
	"errors"

	sqlcdb "github.com/kai-zer-ru/buhgalter/internal/db/sqlc"
	"github.com/kai-zer-ru/buhgalter/internal/debt"
	"github.com/kai-zer-ru/buhgalter/internal/deposit"
	"github.com/kai-zer-ru/buhgalter/internal/features"
	"github.com/kai-zer-ru/buhgalter/internal/money"
	"github.com/kai-zer-ru/buhgalter/internal/scope"
	"github.com/kai-zer-ru/buhgalter/internal/wallet"
	"github.com/kai-zer-ru/buhgalter/internal/wallet_balance"
)

type WalletBalance struct {
	ID                        string           `json:"id"`
	Name                      string           `json:"name"`
	Type                      string           `json:"type"`
	Scope                     string           `json:"scope,omitempty"`
	Currency                  string           `json:"currency"`
	BankIcon                  *string          `json:"bank_icon,omitempty"`
	Balance                   int64            `json:"balance"`
	BalanceDisplay            string           `json:"balance_display"`
	ForecastBalance           int64            `json:"forecast_balance"`
	ForecastDisplay           string           `json:"forecast_display"`
	HasFutureThisMonth        bool             `json:"has_future_this_month"`
	HasPlannedThisMonth       bool             `json:"has_planned_this_month"`
	HasSubscriptionsThisMonth bool             `json:"has_subscriptions_this_month"`
	IsPrimary                 bool             `json:"is_primary"`
	CreditLimit               *int64           `json:"credit_limit,omitempty"`
	CreditLimitDisplay        *string          `json:"credit_limit_display,omitempty"`
	AutoTopupEnabled          bool             `json:"auto_topup_enabled"`
	AutoTopupThreshold        *int64           `json:"auto_topup_threshold,omitempty"`
	AutoTopupThresholdDisplay *string          `json:"auto_topup_threshold_display,omitempty"`
	AutoTopupTarget           *int64           `json:"auto_topup_target,omitempty"`
	AutoTopupTargetDisplay    *string          `json:"auto_topup_target_display,omitempty"`
	AutoTopupSourceWalletID   *string          `json:"auto_topup_source_wallet_id,omitempty"`
	Deposit                   *deposit.Profile `json:"deposit,omitempty"`
}

type CreditCardsSummary struct {
	TotalBalance         int64  `json:"total_balance"`
	TotalForecast        int64  `json:"total_forecast"`
	TotalLimit           int64  `json:"total_limit"`
	Count                int    `json:"count"`
	TotalBalanceDisplay  string `json:"total_balance_display"`
	TotalForecastDisplay string `json:"total_forecast_display"`
	TotalLimitDisplay    string `json:"total_limit_display"`
}

type CreditCardsByCurrency struct {
	CreditCardsSummary
	Currency string `json:"currency"`
}

type TotalsByCurrency struct {
	Currency             string `json:"currency"`
	TotalBalance         int64  `json:"total_balance"`
	TotalForecast        int64  `json:"total_forecast"`
	TotalBalanceDisplay  string `json:"total_balance_display"`
	TotalForecastDisplay string `json:"total_forecast_display"`
}

type WalletsSummary struct {
	Wallets               []WalletBalance         `json:"wallets"`
	TotalBalance          int64                   `json:"total_balance"`
	TotalForecast         int64                   `json:"total_forecast"`
	TotalsByCurrency      []TotalsByCurrency      `json:"totals_by_currency"`
	CreditCardsSummary    *CreditCardsSummary     `json:"credit_cards_summary,omitempty"`
	CreditCardsByCurrency []CreditCardsByCurrency `json:"credit_cards_by_currency"`
	DepositsSummary       *DepositsSummary        `json:"deposits_summary,omitempty"`
	DepositsByCurrency    []DepositsByCurrency    `json:"deposits_by_currency"`
}

type DepositsSummary struct {
	TotalBalance         int64  `json:"total_balance"`
	TotalForecast        int64  `json:"total_forecast"`
	Count                int    `json:"count"`
	TotalBalanceDisplay  string `json:"total_balance_display"`
	TotalForecastDisplay string `json:"total_forecast_display"`
}

type DepositsByCurrency struct {
	DepositsSummary
	Currency string `json:"currency"`
}

type Dashboard struct {
	TotalBalance          int64                   `json:"total_balance"`
	TotalForecast         int64                   `json:"total_forecast"`
	TotalsByCurrency      []TotalsByCurrency      `json:"totals_by_currency"`
	InboxCount            int64                   `json:"inbox_count"`
	CreditCardsSummary    *CreditCardsSummary     `json:"credit_cards_summary,omitempty"`
	CreditCardsByCurrency []CreditCardsByCurrency `json:"credit_cards_by_currency"`
	DepositsSummary       *DepositsSummary        `json:"deposits_summary,omitempty"`
	DepositsByCurrency    []DepositsByCurrency    `json:"deposits_by_currency"`
	Wallets               []WalletBalance         `json:"wallets"`
	RecentTransactions    []Transaction           `json:"recent_transactions"`
	DebtsSummary          debt.Summary            `json:"debts_summary"`
}

func Balance(ctx context.Context, db *sql.DB, userID, walletID string, initialBalance int64) (int64, error) {
	row, err := queries(db).GetWalletByID(ctx, sqlcdb.GetWalletByIDParams{ID: walletID, OwnerIds: []string{userID}})
	if err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return initialBalance, nil
		}
		return 0, err
	}
	_ = initialBalance
	return row.CurrentBalance, nil
}

func walletBalanceFromRow(
	id, name, accType, currency string,
	bankIcon *string,
	balance int64,
	isPrimary bool,
	creditLimit *int64,
	autoTopupEnabled bool,
	autoTopupThreshold, autoTopupTarget *int64,
	autoTopupSourceWalletID *string,
) WalletBalance {
	ab := WalletBalance{
		ID:                      id,
		Name:                    name,
		Type:                    accType,
		Currency:                money.ProfileOrDefault(currency),
		BankIcon:                bankIcon,
		Balance:                 balance,
		BalanceDisplay:          money.FormatRubles(balance),
		IsPrimary:               isPrimary,
		CreditLimit:             creditLimit,
		AutoTopupEnabled:        autoTopupEnabled,
		AutoTopupThreshold:      autoTopupThreshold,
		AutoTopupTarget:         autoTopupTarget,
		AutoTopupSourceWalletID: autoTopupSourceWalletID,
	}
	if creditLimit != nil {
		s := money.FormatRubles(*creditLimit)
		ab.CreditLimitDisplay = &s
	}
	if autoTopupThreshold != nil {
		s := money.FormatRubles(*autoTopupThreshold)
		ab.AutoTopupThresholdDisplay = &s
	}
	if autoTopupTarget != nil {
		s := money.FormatRubles(*autoTopupTarget)
		ab.AutoTopupTargetDisplay = &s
	}
	return ab
}

func EnrichWalletBalance(ctx context.Context, db *sql.DB, userID, walletID, walletName, walletType string, bankIcon *string, initialBalance int64, creditLimit *int64) (WalletBalance, error) {
	bal, err := Balance(ctx, db, userID, walletID, initialBalance)
	if err != nil {
		return WalletBalance{}, err
	}
	tz, err := UserTimezone(ctx, db, userID)
	if err != nil {
		return WalletBalance{}, err
	}
	forecasts, err := wallet_balance.ForecastsByUser(ctx, db, userID, tz, map[string]int64{walletID: bal})
	if err != nil {
		return WalletBalance{}, err
	}
	fc := forecasts[walletID]
	accRow, err := queries(db).GetWalletByID(ctx, sqlcdb.GetWalletByIDParams{ID: walletID, OwnerIds: []string{userID}})
	if err != nil {
		return WalletBalance{}, err
	}
	ab := walletBalanceFromRow(
		walletID, walletName, walletType, accRow.Currency, bankIcon, bal, accRow.IsPrimary, creditLimit,
		accRow.AutoTopupEnabled, accRow.AutoTopupThreshold, accRow.AutoTopupTarget, accRow.AutoTopupSourceWalletID,
	)
	if accRow.UserID != userID {
		ab.Scope = scope.Family
	} else {
		ab.Scope = scope.Personal
	}
	ab.ForecastBalance = fc.Balance
	ab.ForecastDisplay = money.FormatRubles(fc.Balance)
	ab.HasFutureThisMonth = fc.HasFutureThisMonth
	ab.HasPlannedThisMonth = fc.HasPlannedThisMonth
	ab.HasSubscriptionsThisMonth = fc.HasSubscriptionsThisMonth
	if ab.Type == "deposit" {
		p, err := deposit.LoadOne(ctx, db, walletID, bal)
		if err != nil {
			return WalletBalance{}, err
		}
		ab.Deposit = p
	}
	return ab, nil
}

func WalletsSummaryForOwners(ctx context.Context, db *sql.DB, tzUserID string, ownerIDs []string) (WalletsSummary, error) {
	if len(ownerIDs) == 0 {
		return WalletsSummary{Wallets: []WalletBalance{}}, nil
	}
	rows, err := queries(db).ListWalletsByUserActive(ctx, ownerIDs)
	if err != nil {
		return WalletsSummary{}, err
	}
	savingsOn, _ := features.IsEnabled(ctx, db, features.SavingsGoals)
	balances := make(map[string]int64, len(rows))
	out := make([]WalletBalance, 0, len(rows))
	for _, row := range rows {
		if row.Type == "deposit" && !savingsOn {
			continue
		}
		balances[row.ID] = row.CurrentBalance
		ab := walletBalanceFromRow(
			row.ID, row.Name, row.Type, row.Currency, row.BankIcon, row.CurrentBalance, row.IsPrimary, row.CreditLimit,
			row.AutoTopupEnabled, row.AutoTopupThreshold, row.AutoTopupTarget, row.AutoTopupSourceWalletID,
		)
		if row.UserID != tzUserID {
			ab.Scope = scope.Family
		} else {
			ab.Scope = scope.Personal
		}
		ab.ForecastBalance = row.CurrentBalance
		ab.ForecastDisplay = money.FormatRubles(row.CurrentBalance)
		out = append(out, ab)
	}
	tz, err := UserTimezone(ctx, db, tzUserID)
	if err != nil {
		return WalletsSummary{}, err
	}
	forecasts := map[string]wallet_balance.Forecast{}
	for _, oid := range ownerIDs {
		part, err := wallet_balance.ForecastsByUser(ctx, db, oid, tz, balances)
		if err != nil {
			return WalletsSummary{}, err
		}
		for id, fc := range part {
			forecasts[id] = fc
		}
	}
	for i := range out {
		if fc, ok := forecasts[out[i].ID]; ok {
			out[i].ForecastBalance = fc.Balance
			out[i].ForecastDisplay = money.FormatRubles(fc.Balance)
			out[i].HasFutureThisMonth = fc.HasFutureThisMonth
			out[i].HasPlannedThisMonth = fc.HasPlannedThisMonth
			out[i].HasSubscriptionsThisMonth = fc.HasSubscriptionsThisMonth
		}
	}
	if err := attachDepositProfiles(ctx, db, out); err != nil {
		return WalletsSummary{}, err
	}
	profile, err := wallet.ProfileCurrency(ctx, db, tzUserID)
	if err != nil {
		return WalletsSummary{}, err
	}
	totals, totalBal, totalForecast := totalsByCurrency(out, profile)
	cardsByCur, cardsProfile := creditCardsByCurrency(out, profile)
	if cardsByCur == nil {
		cardsByCur = []CreditCardsByCurrency{}
	}
	depsByCur, depsProfile := depositsByCurrency(out, profile)
	if depsByCur == nil {
		depsByCur = []DepositsByCurrency{}
	}
	return WalletsSummary{
		Wallets:               out,
		TotalBalance:          totalBal,
		TotalForecast:         totalForecast,
		TotalsByCurrency:      totals,
		CreditCardsSummary:    cardsProfile,
		CreditCardsByCurrency: cardsByCur,
		DepositsSummary:       depsProfile,
		DepositsByCurrency:    depsByCur,
	}, nil
}

func attachDepositProfiles(ctx context.Context, db *sql.DB, wallets []WalletBalance) error {
	ids := make([]string, 0)
	balances := map[string]int64{}
	for _, w := range wallets {
		if w.Type == "deposit" {
			ids = append(ids, w.ID)
			balances[w.ID] = w.Balance
		}
	}
	profiles, err := deposit.LoadProfiles(ctx, db, ids, balances)
	if err != nil {
		return err
	}
	for i := range wallets {
		if p, ok := profiles[wallets[i].ID]; ok {
			cp := p
			wallets[i].Deposit = &cp
		}
	}
	return nil
}

func totalsByCurrency(wallets []WalletBalance, profile string) ([]TotalsByCurrency, int64, int64) {
	type acc struct{ bal, forecast int64 }
	by := map[string]acc{}
	for _, a := range wallets {
		if wallet.IsCreditCard(a.Type) || wallet.IsDeposit(a.Type) {
			continue
		}
		cur := money.ProfileOrDefault(a.Currency)
		v := by[cur]
		v.bal += a.Balance
		v.forecast += a.ForecastBalance
		by[cur] = v
	}
	codes := make([]string, 0, len(by))
	for c := range by {
		codes = append(codes, c)
	}
	order := money.OrderPresentWithProfileFirst(profile, codes)
	out := make([]TotalsByCurrency, 0, len(order))
	for _, c := range order {
		v := by[c]
		out = append(out, TotalsByCurrency{
			Currency:             c,
			TotalBalance:         v.bal,
			TotalForecast:        v.forecast,
			TotalBalanceDisplay:  money.FormatRubles(v.bal),
			TotalForecastDisplay: money.FormatRubles(v.forecast),
		})
	}
	prof := by[profile]
	return out, prof.bal, prof.forecast
}

func creditCardsSummaryForCurrency(wallets []WalletBalance, currency string) *CreditCardsSummary {
	var count int
	var totalBal, totalForecast, totalLimit int64
	for _, acc := range wallets {
		if !wallet.IsCreditCard(acc.Type) {
			continue
		}
		if currency != "" && money.ProfileOrDefault(acc.Currency) != currency {
			continue
		}
		count++
		totalBal += acc.Balance
		totalForecast += acc.ForecastBalance
		if acc.CreditLimit != nil {
			totalLimit += *acc.CreditLimit
		}
	}
	if count == 0 {
		return nil
	}
	return &CreditCardsSummary{
		TotalBalance:         totalBal,
		TotalForecast:        totalForecast,
		TotalLimit:           totalLimit,
		Count:                count,
		TotalBalanceDisplay:  money.FormatRubles(totalBal),
		TotalForecastDisplay: money.FormatRubles(totalForecast),
		TotalLimitDisplay:    money.FormatRubles(totalLimit),
	}
}

func creditCardsByCurrency(wallets []WalletBalance, profile string) ([]CreditCardsByCurrency, *CreditCardsSummary) {
	seen := map[string]struct{}{}
	codes := make([]string, 0)
	for _, acc := range wallets {
		if !wallet.IsCreditCard(acc.Type) {
			continue
		}
		c := money.ProfileOrDefault(acc.Currency)
		if _, ok := seen[c]; ok {
			continue
		}
		seen[c] = struct{}{}
		codes = append(codes, c)
	}
	order := money.OrderPresentWithProfileFirst(profile, codes)
	out := make([]CreditCardsByCurrency, 0, len(order))
	for _, c := range order {
		sum := creditCardsSummaryForCurrency(wallets, c)
		if sum == nil {
			continue
		}
		out = append(out, CreditCardsByCurrency{CreditCardsSummary: *sum, Currency: c})
	}
	return out, creditCardsSummaryForCurrency(wallets, profile)
}

func depositsSummaryForCurrency(wallets []WalletBalance, currency string) *DepositsSummary {
	var count int
	var totalBal, totalForecast int64
	for _, acc := range wallets {
		if !wallet.IsDeposit(acc.Type) {
			continue
		}
		if currency != "" && money.ProfileOrDefault(acc.Currency) != currency {
			continue
		}
		count++
		totalBal += acc.Balance
		totalForecast += acc.ForecastBalance
	}
	if count == 0 {
		return nil
	}
	return &DepositsSummary{
		TotalBalance: totalBal, TotalForecast: totalForecast, Count: count,
		TotalBalanceDisplay: money.FormatRubles(totalBal), TotalForecastDisplay: money.FormatRubles(totalForecast),
	}
}

func depositsByCurrency(wallets []WalletBalance, profile string) ([]DepositsByCurrency, *DepositsSummary) {
	seen := map[string]struct{}{}
	codes := make([]string, 0)
	for _, acc := range wallets {
		if !wallet.IsDeposit(acc.Type) {
			continue
		}
		c := money.ProfileOrDefault(acc.Currency)
		if _, ok := seen[c]; ok {
			continue
		}
		seen[c] = struct{}{}
		codes = append(codes, c)
	}
	order := money.OrderPresentWithProfileFirst(profile, codes)
	out := make([]DepositsByCurrency, 0, len(order))
	for _, c := range order {
		sum := depositsSummaryForCurrency(wallets, c)
		if sum == nil {
			continue
		}
		out = append(out, DepositsByCurrency{DepositsSummary: *sum, Currency: c})
	}
	return out, depositsSummaryForCurrency(wallets, profile)
}

func DashboardForOwners(ctx context.Context, db *sql.DB, tzUserID string, ownerIDs []string) (Dashboard, error) {
	summary, err := WalletsSummaryForOwners(ctx, db, tzUserID, ownerIDs)
	if err != nil {
		return Dashboard{}, err
	}
	recent, err := ListRecentOwned(ctx, db, ownerIDs, tzUserID, 10)
	if err != nil {
		return Dashboard{}, err
	}
	if recent == nil {
		recent = []Transaction{}
	}
	debtsSummary, err := debt.SummaryForOwners(ctx, db, tzUserID, ownerIDs)
	if err != nil {
		return Dashboard{}, err
	}
	inboxCount, err := CountInboxOwned(ctx, db, ownerIDs)
	if err != nil {
		return Dashboard{}, err
	}
	return Dashboard{
		TotalBalance:          summary.TotalBalance,
		TotalForecast:         summary.TotalForecast,
		TotalsByCurrency:      summary.TotalsByCurrency,
		InboxCount:            inboxCount,
		CreditCardsSummary:    summary.CreditCardsSummary,
		CreditCardsByCurrency: summary.CreditCardsByCurrency,
		DepositsSummary:       summary.DepositsSummary,
		DepositsByCurrency:    summary.DepositsByCurrency,
		Wallets:               summary.Wallets,
		RecentTransactions:    recent,
		DebtsSummary:          debtsSummary,
	}, nil
}
