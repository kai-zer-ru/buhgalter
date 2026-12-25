package notify

import (
	"context"
	"strings"

	sqlcdb "github.com/kai-zer-ru/buhgalter/internal/db/sqlc"
)

type BalanceLookup struct {
	q      *sqlcdb.Queries
	userID string
	cache  map[string]int64
}

func NewBalanceLookup(q *sqlcdb.Queries, userID string) BalanceLookup {
	return BalanceLookup{
		q:      q,
		userID: userID,
		cache:  make(map[string]int64),
	}
}

func (b BalanceLookup) currentBalance(ctx context.Context, walletID string) (int64, bool) {
	walletID = strings.TrimSpace(walletID)
	if walletID == "" {
		return 0, false
	}
	if value, ok := b.cache[walletID]; ok {
		return value, true
	}
	acc, err := b.q.GetWalletByID(ctx, sqlcdb.GetWalletByIDParams{ID: walletID, OwnerIds: []string{b.userID}})
	if err != nil {
		return 0, false
	}
	b.cache[walletID] = acc.CurrentBalance
	return acc.CurrentBalance, true
}

func FormatWithBalanceShortfall(
	ctx context.Context,
	lookup BalanceLookup,
	enabled bool,
	localeCode, currencyCode string,
	customMap map[string]*string,
	mainText string,
	walletID string,
	expenseAmount int64,
	externalURL string,
) (text string, shortfallData FormatData, err error) {
	if !enabled || expenseAmount <= 0 {
		return mainText, nil, nil
	}
	balance, ok := lookup.currentBalance(ctx, walletID)
	if !ok || balance >= expenseAmount {
		return mainText, nil, nil
	}
	shortfall := expenseAmount - balance
	amountDisplay := FormatAmountDisplay(shortfall, currencyCode)
	walletURL := walletURLPlaceholderValue(externalURL, localeCode, walletID)
	data := FormatData{
		"amount":     amountDisplay,
		"wallet_url": walletURL,
	}
	suffix, err := Format(TriggerBalanceShortfall, localeCode, customMap[TriggerBalanceShortfall], data)
	if err != nil {
		return mainText, nil, err
	}
	return mainText + ". " + suffix, data, nil
}
