package credit

import (
	"context"
	"database/sql"
	"time"

	"github.com/google/uuid"
	sqlcdb "github.com/kai-zer-ru/buhgalter/internal/db/sqlc"
	"github.com/kai-zer-ru/buhgalter/internal/time_util"
)

func repairMissingSchedule(ctx context.Context, db *sql.DB, userID string, f CreditFields) error {
	if f.Status != "active" {
		return nil
	}
	if PaymentInterval(f.Interval) == IntervalManual {
		return nil
	}
	count, err := Queries(db).CountCreditPayments(ctx, f.id)
	if err != nil {
		return err
	}
	if count > 0 {
		return nil
	}

	issueDate, err := time_util.ParseUTC(f.IssueDate)
	if err != nil {
		return err
	}
	entries, err := GenerateAutoSchedule(
		f.Principal, f.TermMonths, f.Monthly,
		PaymentInterval(f.Interval), issueDate, f.interestRate, f.creditKind,
	)
	if err != nil {
		return err
	}

	tz, err := userTimezone(ctx, db, userID)
	if err != nil {
		return err
	}
	todayStart, err := time_util.TodayStartUTC(tz, time_util.NowUTC())
	if err != nil {
		return err
	}
	addedRetro := f.addedRetro

	nowStr := time.Now().UTC().Format(time.RFC3339)
	dbTx, err := db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer func() { _ = dbTx.Rollback() }()

	q := Queries(dbTx)
	remainingPaid := CapPaidToPrincipal(f.Principal, f.PaidAmount)

	for _, e := range entries {
		payDate, err := time_util.ParseUTC(e.PaymentDate)
		if err != nil {
			return err
		}
		kind := "scheduled"
		applied := false
		excludeStats := false

		if addedRetro && payDate.Before(todayStart) {
			kind = "retroactive"
			applied = true
			excludeStats = true
			if remainingPaid >= e.Amount {
				remainingPaid -= e.Amount
			}
		} else if remainingPaid >= e.Amount {
			applied = true
			remainingPaid -= e.Amount
		}

		if err := q.InsertCreditPayment(ctx, sqlcdb.InsertCreditPaymentParams{
			ID: uuid.NewString(), CreditID: f.id, TransactionID: nil,
			Amount: e.Amount, PaymentDate: e.PaymentDate, Kind: kind,
			IsApplied: applied, ExcludeFromStats: excludeStats, CreatedAt: nowStr,
		}); err != nil {
			return err
		}
	}

	return dbTx.Commit()
}

func ComputeFallbackNextPayment(f CreditFields) (*string, *int64, error) {
	if f.Status != "active" {
		return nil, nil, nil
	}
	if RemainingAmount(f.Principal, f.PaidAmount) <= 0 {
		return nil, nil, nil
	}
	interval := PaymentInterval(f.Interval)
	if interval == IntervalManual || f.Monthly <= 0 {
		return nil, nil, nil
	}

	issueDate, err := time_util.ParseUTC(f.IssueDate)
	if err != nil {
		return nil, nil, err
	}

	appliedCount := 0
	if f.Monthly > 0 {
		appliedCount = int(f.PaidAmount / f.Monthly)
	}

	date := issueDate
	for i := 0; i <= appliedCount; i++ {
		date = NextPaymentDate(date, interval)
	}
	d := time_util.FormatUTC(date)
	a := f.Monthly
	return &d, &a, nil
}
