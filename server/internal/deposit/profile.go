package deposit

import (
	"context"
	"database/sql"
	"errors"

	sqlcdb "github.com/kai-zer-ru/buhgalter/internal/db/sqlc"
	"github.com/kai-zer-ru/buhgalter/internal/money"
)

func ProfileFromRow(row sqlcdb.Deposit, balance int64) Profile {
	p := Profile{
		WalletID:          row.WalletID,
		OpenedOn:          row.OpenedOn,
		TargetAmount:      row.TargetAmount,
		TargetDate:        row.TargetDate,
		InterestPeriod:    row.InterestPeriod,
		InterestAnchor:    row.InterestAnchor,
		InterestTimeLocal: row.InterestTimeLocal,
		AlertAtPercent:    row.AlertAtPercent,
	}
	if row.InterestRate.Valid {
		v := row.InterestRate.Float64
		p.InterestRate = &v
	}
	AttachProgress(&p, balance)
	if p.Remaining != nil {
		s := money.FormatRubles(*p.Remaining)
		p.RemainingDisplay = &s
	}
	return p
}

func LoadProfiles(ctx context.Context, db sqlcdb.DBTX, walletIDs []string, balances map[string]int64) (map[string]Profile, error) {
	out := map[string]Profile{}
	if len(walletIDs) == 0 {
		return out, nil
	}
	rows, err := sqlcdb.New(db).ListDepositsByWalletIDs(ctx, walletIDs)
	if err != nil {
		return nil, err
	}
	for _, row := range rows {
		out[row.WalletID] = ProfileFromRow(row, balances[row.WalletID])
	}
	return out, nil
}

func LoadOne(ctx context.Context, db sqlcdb.DBTX, walletID string, balance int64) (*Profile, error) {
	row, err := sqlcdb.New(db).GetDeposit(ctx, walletID)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	p := ProfileFromRow(row, balance)
	if err := attachAccruedRanges(ctx, db, &p); err != nil {
		return nil, err
	}
	total, err := sqlcdb.New(db).SumDepositInterestReceived(ctx, walletID)
	if err != nil {
		return nil, err
	}
	p.InterestReceived = total
	return &p, nil
}

func attachAccruedRanges(ctx context.Context, db sqlcdb.DBTX, p *Profile) error {
	rows, err := sqlcdb.New(db).ListDepositAccruals(ctx, p.WalletID)
	if err != nil {
		return err
	}
	for _, row := range rows {
		if row.Skipped {
			continue
		}
		p.AccruedRanges = append(p.AccruedRanges, AccruedRange{From: row.PeriodFrom, To: row.PeriodTo})
	}
	return nil
}
