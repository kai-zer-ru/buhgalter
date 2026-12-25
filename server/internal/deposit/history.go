package deposit

import (
	"context"
	"database/sql"

	sqlcdb "github.com/kai-zer-ru/buhgalter/internal/db/sqlc"
)

type RateHistoryItem struct {
	ID             string  `json:"id"`
	InterestRate   float64 `json:"interest_rate"`
	InterestPeriod string  `json:"interest_period"`
	InterestAnchor *string `json:"interest_anchor,omitempty"`
	EffectiveFrom  string  `json:"effective_from"`
	CreatedAt      string  `json:"created_at"`
}

func ListHistory(ctx context.Context, db *sql.DB, walletID string) ([]RateHistoryItem, error) {
	rows, err := sqlcdb.New(db).ListDepositRateHistory(ctx, walletID)
	if err != nil {
		return nil, err
	}
	out := make([]RateHistoryItem, 0, len(rows))
	for _, row := range rows {
		out = append(out, RateHistoryItem{
			ID: row.ID, InterestRate: row.InterestRate, InterestPeriod: row.InterestPeriod,
			InterestAnchor: row.InterestAnchor, EffectiveFrom: row.EffectiveFrom, CreatedAt: row.CreatedAt,
		})
	}
	return out, nil
}
