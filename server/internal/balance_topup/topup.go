package balance_topup

import (
	"context"
	"database/sql"
	"errors"
	"time"

	sqlcdb "github.com/kai-zer-ru/buhgalter/internal/db/sqlc"
	"github.com/kai-zer-ru/buhgalter/internal/features"
	"github.com/kai-zer-ru/buhgalter/internal/notify"
	"github.com/kai-zer-ru/buhgalter/internal/time_util"
	"github.com/kai-zer-ru/buhgalter/internal/transaction"
)

const Description = "Автопополнение"

type walletSnap struct {
	id       string
	name     string
	accType  string
	status   string
	balance  int64
	currency string
	enabled  bool
	threshold,
	target *int64
	sourceID *string
}

// asOf is the trigger operation's transaction_date; zero means "now".
func CheckAfterRefresh(ctx context.Context, db *sql.DB, userID string, asOf time.Time, walletIDs ...string) {
	for _, id := range walletIDs {
		if id == "" {
			continue
		}
		_, _ = ApplyIfNeeded(ctx, db, userID, id, asOf)
	}
}

func CheckAllForUser(ctx context.Context, db *sql.DB, userID string, asOf time.Time) {
	q := sqlcdb.New(db)
	ids, err := q.ListAutoTopupBeneficiaryWalletIDs(ctx, userID)
	if err != nil {
		return
	}
	CheckAfterRefresh(ctx, db, userID, asOf, ids...)
}

func ApplyIfNeeded(ctx context.Context, db *sql.DB, userID, beneficiaryID string, asOf time.Time) (bool, error) {
	if enabled, err := features.IsEnabled(ctx, db, features.BalanceMaintenance); err != nil {
		return false, err
	} else if !enabled {
		return false, nil
	}
	beneficiary, err := loadWallet(ctx, db, userID, beneficiaryID)
	if errors.Is(err, sql.ErrNoRows) {
		return false, nil
	}
	if err != nil {
		return false, err
	}
	if beneficiary.accType != "bank" || beneficiary.status != "active" || !beneficiary.enabled {
		return false, nil
	}
	if beneficiary.threshold == nil || beneficiary.target == nil || beneficiary.sourceID == nil {
		return false, nil
	}
	if beneficiary.balance >= *beneficiary.threshold {
		return false, nil
	}
	transferAmount := *beneficiary.target - beneficiary.balance
	if transferAmount <= 0 {
		return false, nil
	}

	source, err := loadWallet(ctx, db, userID, *beneficiary.sourceID)
	if errors.Is(err, sql.ErrNoRows) {
		return disableAndNotify(ctx, db, userID, beneficiary, walletSnap{name: *beneficiary.sourceID}, transferAmount)
	}
	if err != nil {
		return false, err
	}
	if source.accType != "bank" || source.status != "active" || source.balance < transferAmount {
		return disableAndNotify(ctx, db, userID, beneficiary, source, transferAmount)
	}

	desc := Description
	txDate := topupTransactionDate(asOf)
	_, err = transaction.CreateTransfer(ctx, db, userID, transaction.TransferInput{
		FromWalletID:    source.id,
		ToWalletID:      beneficiary.id,
		Amount:          transferAmount,
		Commission:      0,
		Description:     &desc,
		TransactionDate: txDate,
		CreatedAt:       createdAtAfterTrigger(ctx, db, userID, beneficiary.id, asOf),
	})
	if err != nil {
		return false, err
	}
	CheckAfterRefresh(ctx, db, userID, asOf, source.id)
	return true, nil
}

func normalizeTopupDate(asOf time.Time) time.Time {
	now := time_util.NowUTC()
	if asOf.IsZero() || asOf.After(now) {
		return now
	}
	return asOf
}

// topupTransactionDate is the trigger instant plus one second so the top-up
// is later in time. date_desc (newest first) then shows it above the trigger.
// If +1s would be in the future, keep the trigger date (created_at still sorts after).
func topupTransactionDate(asOf time.Time) time.Time {
	base := normalizeTopupDate(asOf)
	if asOf.IsZero() {
		return base
	}
	now := time_util.NowUTC()
	next := asOf.Add(time.Second)
	if next.After(now) {
		return base
	}
	return next
}

// createdAtAfterTrigger is 1s after the trigger's created_at so string/DESC
// sort treats the top-up as newer. RFC3339Nano of the same second sorts
// *before* the trigger's RFC3339 "...Z" and made the top-up look older.
func createdAtAfterTrigger(ctx context.Context, db *sql.DB, userID, walletID string, asOf time.Time) time.Time {
	if asOf.IsZero() {
		return time.Time{}
	}
	created, err := sqlcdb.New(db).GetLatestTransactionCreatedAtForWallet(ctx, sqlcdb.GetLatestTransactionCreatedAtForWalletParams{
		UserID:          userID,
		WalletID:        walletID,
		TransactionDate: time_util.FormatUTC(asOf),
	})
	if err != nil {
		return time.Time{}
	}
	t, err := time_util.ParseFlexibleUTC(created)
	if err != nil {
		return time.Time{}
	}
	t = t.Add(time.Second)
	if t.Nanosecond() == 0 {
		t = t.Add(time.Millisecond)
	}
	return t
}

func loadWallet(ctx context.Context, db *sql.DB, userID, walletID string) (walletSnap, error) {
	row, err := sqlcdb.New(db).GetWalletByID(ctx, sqlcdb.GetWalletByIDParams{ID: walletID, OwnerIds: []string{userID}})
	if err != nil {
		return walletSnap{}, err
	}
	return walletSnap{
		id:        row.ID,
		name:      row.Name,
		accType:   row.Type,
		status:    row.Status,
		balance:   row.CurrentBalance,
		currency:  row.Currency,
		enabled:   row.AutoTopupEnabled,
		threshold: row.AutoTopupThreshold,
		target:    row.AutoTopupTarget,
		sourceID:  row.AutoTopupSourceWalletID,
	}, nil
}

func disableAndNotify(ctx context.Context, db *sql.DB, userID string, beneficiary, source walletSnap, transferAmount int64) (bool, error) {
	now := time.Now().UTC().Format(time.RFC3339)
	q := sqlcdb.New(db)
	if err := q.DisableAutoTopup(ctx, sqlcdb.DisableAutoTopupParams{
		UpdatedAt: now,
		ID:        beneficiary.id,
		UserID:    userID,
	}); err != nil {
		return false, err
	}
	notifyAutoTopupDisabled(ctx, db, userID, beneficiary, source, transferAmount)
	return false, nil
}

func notifyAutoTopupDisabled(ctx context.Context, db *sql.DB, userID string, beneficiary, source walletSnap, transferAmount int64) {
	q := sqlcdb.New(db)
	if err := q.EnsureNotificationSettings(ctx, userID); err != nil {
		return
	}
	settings, err := q.GetNotificationSettings(ctx, userID)
	if err != nil || !settings.TriggerAutoTopupDisabled {
		return
	}
	localeCode, _, _, err := notify.UserFormatting(ctx, db, userID)
	if err != nil {
		return
	}
	currencyCode := beneficiary.currency
	if currencyCode == "" {
		currencyCode = source.currency
	}
	externalURL := notify.ResolveExternalURL(ctx, db)
	customTemplates, err := q.ListNotificationTemplates(ctx, userID)
	if err != nil {
		return
	}
	customMap := notify.ToTemplateMap(customTemplates)
	data := notify.FormatData{
		"wallet":         beneficiary.name,
		"source_wallet":  source.name,
		"amount":         notify.FormatAmountDisplay(transferAmount, currencyCode),
		"source_balance": notify.FormatAmountDisplay(source.balance, currencyCode),
		"wallet_url":     notify.WalletURLPlaceholderValue(externalURL, localeCode, beneficiary.id),
	}
	text, err := notify.Format(notify.TriggerAutoTopupDisabled, localeCode, customMap[notify.TriggerAutoTopupDisabled], data)
	if err != nil {
		return
	}
	dedupDate := time.Now().UTC().Format("2006-01-02")
	notify.Deliver(ctx, db, settings, userID, notify.TriggerAutoTopupDisabled, beneficiary.id, dedupDate, text, data)
}
