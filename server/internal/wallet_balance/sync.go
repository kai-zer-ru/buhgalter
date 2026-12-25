package wallet_balance

import (
	"context"
	"database/sql"
	"fmt"
	"strconv"
	"time"

	sqlcdb "github.com/kai-zer-ru/buhgalter/internal/db/sqlc"
	"github.com/kai-zer-ru/buhgalter/internal/time_util"
)

func sumInt64(v interface{}, err error) (int64, error) {
	if err != nil {
		return 0, err
	}
	switch n := v.(type) {
	case int64:
		return n, nil
	case int:
		return int64(n), nil
	case int32:
		return int64(n), nil
	case float64:
		return int64(n), nil
	case []byte:
		return strconv.ParseInt(string(n), 10, 64)
	case string:
		return strconv.ParseInt(n, 10, 64)
	default:
		return 0, fmt.Errorf("unexpected sum type %T", v)
	}
}

type Forecast struct {
	Balance                   int64
	HasFutureThisMonth        bool // any contribution (compat)
	HasPlannedThisMonth       bool // kind=future and/or recurring and/or unpaid credits
	HasSubscriptionsThisMonth bool
}

func queries(db sqlcdb.DBTX) *sqlcdb.Queries {
	return sqlcdb.New(db)
}

func computeDeltas(ctx context.Context, db sqlcdb.DBTX, userID, cutoff string) (income, expense, transferOut, transferIn map[string]int64, err error) {
	q := queries(db)
	income = make(map[string]int64)
	expense = make(map[string]int64)
	transferOut = make(map[string]int64)
	transferIn = make(map[string]int64)

	rows, err := q.SumIncomeManualByUser(ctx, sqlcdb.SumIncomeManualByUserParams{
		UserID: userID, TransactionDate: cutoff,
	})
	if err != nil {
		return nil, nil, nil, nil, err
	}
	for _, row := range rows {
		total, err := sumInt64(row.Total, nil)
		if err != nil {
			return nil, nil, nil, nil, err
		}
		income[row.WalletID] = total
	}

	rows2, err := q.SumExpenseManualByUser(ctx, sqlcdb.SumExpenseManualByUserParams{
		UserID: userID, TransactionDate: cutoff,
	})
	if err != nil {
		return nil, nil, nil, nil, err
	}
	for _, row := range rows2 {
		total, err := sumInt64(row.Total, nil)
		if err != nil {
			return nil, nil, nil, nil, err
		}
		expense[row.WalletID] = total
	}

	rows3, err := q.SumTransferOutManualByUser(ctx, sqlcdb.SumTransferOutManualByUserParams{
		OwnerIds: []string{userID}, TransactionDate: cutoff,
	})
	if err != nil {
		return nil, nil, nil, nil, err
	}
	for _, row := range rows3 {
		total, err := sumInt64(row.Total, nil)
		if err != nil {
			return nil, nil, nil, nil, err
		}
		transferOut[row.WalletID] = total
	}

	rows4, err := q.SumTransferInManualByUser(ctx, sqlcdb.SumTransferInManualByUserParams{
		OwnerIds: []string{userID}, TransactionDate: cutoff,
	})
	if err != nil {
		return nil, nil, nil, nil, err
	}
	for _, row := range rows4 {
		total, err := sumInt64(row.Total, nil)
		if err != nil {
			return nil, nil, nil, nil, err
		}
		transferIn[row.WalletID] = total
	}
	return income, expense, transferOut, transferIn, nil
}

func ComputeAll(ctx context.Context, db sqlcdb.DBTX, userID string) (map[string]int64, error) {
	now := time_util.NowUTC()
	out, err := ComputeAllAsOf(ctx, db, userID, time_util.FormatUTC(now))
	if err != nil {
		return nil, err
	}
	dayEnd, err := endOfUserLocalDayUTC(ctx, db, userID, now)
	if err != nil {
		return nil, err
	}
	rows, err := queries(db).SumAppliedCreditExpenseAfterCutoff(ctx, sqlcdb.SumAppliedCreditExpenseAfterCutoffParams{
		UserID: userID,
		Cutoff: time_util.FormatUTC(now),
		DayEnd: dayEnd,
	})
	if err != nil {
		return nil, err
	}
	for _, row := range rows {
		total, err := sumInt64(row.Total, nil)
		if err != nil {
			return nil, err
		}
		out[row.WalletID] -= total
	}
	return out, nil
}

func endOfUserLocalDayUTC(ctx context.Context, db sqlcdb.DBTX, userID string, now time.Time) (string, error) {
	tz, err := queries(db).GetUserTimezone(ctx, userID)
	if err != nil {
		return "", err
	}
	if tz == "" {
		tz = "Europe/Moscow"
	}
	loc, err := time.LoadLocation(tz)
	if err != nil {
		return "", fmt.Errorf("invalid timezone %q: %w", tz, err)
	}
	inTZ := now.In(loc)
	year, month, day := inTZ.Date()
	end := time.Date(year, month, day, 23, 59, 59, 0, loc)
	return time_util.FormatUTC(end), nil
}

func ComputeAllAsOf(ctx context.Context, db sqlcdb.DBTX, userID, cutoff string) (map[string]int64, error) {
	wallets, err := queries(db).ListAllWalletIDsByUser(ctx, userID)
	if err != nil {
		return nil, err
	}
	income, expense, transferOut, transferIn, err := computeDeltas(ctx, db, userID, cutoff)
	if err != nil {
		return nil, err
	}
	out := make(map[string]int64, len(wallets))
	for _, acc := range wallets {
		out[acc.ID] = acc.InitialBalance +
			income[acc.ID] - expense[acc.ID] +
			transferIn[acc.ID] - transferOut[acc.ID]
	}
	return out, nil
}

func Refresh(ctx context.Context, db sqlcdb.DBTX, userID string, walletIDs ...string) error {
	computed, err := ComputeAll(ctx, db, userID)
	if err != nil {
		return err
	}
	target := walletIDs
	if len(target) == 0 {
		target = make([]string, 0, len(computed))
		for id := range computed {
			target = append(target, id)
		}
	}
	now := time.Now().UTC().Format(time.RFC3339)
	q := queries(db)
	for _, id := range target {
		bal, ok := computed[id]
		if !ok {
			continue
		}
		if err := q.UpdateWalletCurrentBalance(ctx, sqlcdb.UpdateWalletCurrentBalanceParams{
			CurrentBalance: bal,
			UpdatedAt:      now,
			ID:             id,
			UserID:         userID,
		}); err != nil {
			return err
		}
	}
	return nil
}

func BackfillAll(ctx context.Context, db *sql.DB) error {
	userIDs, err := sqlcdb.New(db).ListDistinctWalletUserIDs(ctx)
	if err != nil {
		return err
	}
	for _, userID := range userIDs {
		if err := Refresh(ctx, db, userID); err != nil {
			return err
		}
	}
	return nil
}

func ForecastsByUser(ctx context.Context, db *sql.DB, userID, tz string, balances map[string]int64) (map[string]Forecast, error) {
	monthStart, monthEnd, err := time_util.MonthBoundsUTC(tz, time_util.NowUTC())
	if err != nil {
		return nil, err
	}
	q := queries(db)
	out := make(map[string]Forecast, len(balances))
	for id, bal := range balances {
		out[id] = Forecast{Balance: bal}
	}

	futureWallets, err := q.WalletsWithFutureInMonth(ctx, sqlcdb.WalletsWithFutureInMonthParams{
		UserID: userID, TransactionDate: monthStart, TransactionDate_2: monthEnd,
	})
	if err != nil {
		return nil, err
	}
	futureSet := make(map[string]struct{}, len(futureWallets))
	for _, id := range futureWallets {
		futureSet[id] = struct{}{}
	}

	fi, fe, ftOut, ftIn := make(map[string]int64), make(map[string]int64), make(map[string]int64), make(map[string]int64)

	rows, err := q.SumFutureIncomeByUser(ctx, sqlcdb.SumFutureIncomeByUserParams{
		UserID: userID, TransactionDate: monthStart, TransactionDate_2: monthEnd,
	})
	if err != nil {
		return nil, err
	}
	for _, row := range rows {
		total, err := sumInt64(row.Total, nil)
		if err != nil {
			return nil, err
		}
		fi[row.WalletID] = total
	}

	rows2, err := q.SumFutureExpenseByUser(ctx, sqlcdb.SumFutureExpenseByUserParams{
		UserID: userID, TransactionDate: monthStart, TransactionDate_2: monthEnd,
	})
	if err != nil {
		return nil, err
	}
	for _, row := range rows2 {
		total, err := sumInt64(row.Total, nil)
		if err != nil {
			return nil, err
		}
		fe[row.WalletID] = total
	}

	rows3, err := q.SumFutureTransferOutByUser(ctx, sqlcdb.SumFutureTransferOutByUserParams{
		OwnerIds: []string{userID}, TransactionDate: monthStart, TransactionDate_2: monthEnd,
	})
	if err != nil {
		return nil, err
	}
	for _, row := range rows3 {
		total, err := sumInt64(row.Total, nil)
		if err != nil {
			return nil, err
		}
		ftOut[row.WalletID] = total
	}

	rows4, err := q.SumFutureTransferInByUser(ctx, sqlcdb.SumFutureTransferInByUserParams{
		OwnerIds: []string{userID}, TransactionDate: monthStart, TransactionDate_2: monthEnd,
	})
	if err != nil {
		return nil, err
	}
	for _, row := range rows4 {
		total, err := sumInt64(row.Total, nil)
		if err != nil {
			return nil, err
		}
		ftIn[row.WalletID] = total
	}

	scheduled, err := ScheduledEffectsByUser(ctx, db, userID, tz, time_util.NowUTC())
	if err != nil {
		return nil, err
	}

	for id, base := range balances {
		forecast := base + fi[id] - fe[id] + ftIn[id] - ftOut[id] + scheduled.Deltas[id]
		_, hasFutureTx := futureSet[id]
		_, hasRecurring := scheduled.HasRecurring[id]
		_, hasSubs := scheduled.HasSubscription[id]
		_, hasCredit := scheduled.HasCredit[id]
		hasPlanned := hasFutureTx || hasRecurring || hasCredit
		out[id] = Forecast{
			Balance:                   forecast,
			HasFutureThisMonth:        hasPlanned || hasSubs,
			HasPlannedThisMonth:       hasPlanned,
			HasSubscriptionsThisMonth: hasSubs,
		}
	}
	return out, nil
}
