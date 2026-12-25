package credit

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"regexp"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/kai-zer-ru/buhgalter/internal/balance_hooks"
	"github.com/kai-zer-ru/buhgalter/internal/category_seed"
	sqlcdb "github.com/kai-zer-ru/buhgalter/internal/db/sqlc"
	"github.com/kai-zer-ru/buhgalter/internal/money"
	"github.com/kai-zer-ru/buhgalter/internal/time_util"
	"github.com/kai-zer-ru/buhgalter/internal/wallet_balance"
)

type Credit struct {
	ID                        string          `json:"id"`
	OwnerUserID               string          `json:"-"`
	Scope                     string          `json:"scope,omitempty"`
	Name                      *string         `json:"name"`
	CreditKind                string          `json:"credit_kind"`
	PrincipalAmount           int64           `json:"principal_amount"`
	PrincipalAmountDisplay    string          `json:"principal_amount_display"`
	PropertyPrice             *int64          `json:"property_price,omitempty"`
	PropertyPriceDisplay      *string         `json:"property_price_display,omitempty"`
	DownPayment               int64           `json:"down_payment"`
	DownPaymentDisplay        string          `json:"down_payment_display"`
	DownPaymentAffectsBalance bool            `json:"down_payment_affects_balance"`
	DownPaymentTransactionID  *string         `json:"down_payment_transaction_id,omitempty"`
	PrincipalAffectsBalance   bool            `json:"principal_affects_balance"`
	PrincipalTransactionID    *string         `json:"principal_transaction_id,omitempty"`
	IssueDate                 string          `json:"issue_date"`
	TermMonths                int             `json:"term_months"`
	InterestRate              float64         `json:"interest_rate"`
	PaymentInterval           string          `json:"payment_interval"`
	PaidAmount                int64           `json:"paid_amount"`
	PaidAmountDisplay         string          `json:"paid_amount_display"`
	MonthlyPayment            int64           `json:"monthly_payment"`
	MonthlyPaymentDisplay     string          `json:"monthly_payment_display"`
	CalculatedMonthlyPayment  *int64          `json:"calculated_monthly_payment,omitempty"`
	RemainingAmount           int64           `json:"remaining_amount"`
	RemainingAmountDisplay    string          `json:"remaining_amount_display"`
	DebitWalletID             string          `json:"debit_wallet_id"`
	DebitWalletName           string          `json:"debit_wallet_name"`
	DebitTimeLocal            *string         `json:"debit_time_local,omitempty"`
	BankID                    *string         `json:"bank_id,omitempty"`
	BankName                  *string         `json:"bank_name,omitempty"`
	BankIDLocked              bool            `json:"bank_id_locked"`
	AddedRetroactively        bool            `json:"added_retroactively"`
	RecordedAt                string          `json:"recorded_at"`
	Status                    string          `json:"status"`
	ClosedAt                  *string         `json:"closed_at"`
	IsInstallment             bool            `json:"is_installment"`
	NextPaymentDate           *string         `json:"next_payment_date,omitempty"`
	NextPaymentAmount         *int64          `json:"next_payment_amount,omitempty"`
	Schedule                  []CreditPayment `json:"schedule,omitempty"`
	SchedulePreview           []ScheduleEntry `json:"schedule_preview,omitempty"`
	CreatedAt                 string          `json:"created_at"`
	UpdatedAt                 string          `json:"updated_at"`
}

type CreditPayment struct {
	ID               string  `json:"id"`
	CreditID         string  `json:"credit_id"`
	TransactionID    *string `json:"transaction_id"`
	TransactionKind  *string `json:"transaction_kind,omitempty"`
	Amount           int64   `json:"amount"`
	AmountDisplay    string  `json:"amount_display"`
	PaymentDate      string  `json:"payment_date"`
	Kind             string  `json:"kind"`
	IsApplied        bool    `json:"is_applied"`
	ExcludeFromStats bool    `json:"exclude_from_stats"`
	CreatedAt        string  `json:"created_at"`
}

type CreateInput struct {
	Name                      *string
	CreditKind                string
	PrincipalAmount           int64
	PropertyPrice             *int64
	DownPayment               int64
	DownPaymentAffectsBalance bool
	DownPaymentWalletID       *string
	IssueDate                 time.Time
	TermMonths                int
	InterestRate              float64
	PaymentInterval           PaymentInterval
	PaidAmount                int64
	MonthlyPayment            *int64
	DebitWalletID             string
	DebitTimeLocal            *string
	BankID                    *string
	AddedRetroactively        *bool
	RetroactiveDebitCount     int
	ScheduleSeed              []ScheduleSeed
	CreateTransactions        bool
	PrincipalAffectsBalance   bool
	FirstPaymentToday         bool
}

type UpdateInput struct {
	Name           *string
	MonthlyPayment *int64
	DebitWalletID  *string
	DebitTimeLocal *string
	BankID         *string
	BankIDSet      bool
}

type PayPaymentInput struct {
	Amount        int64
	PaymentDate   time.Time
	WalletID      string
	TransactionID string // optional: reuse existing expense as this payment
}

type CompleteInput struct {
	AffectsBalance bool
	PaymentDate    time.Time
}

var (
	ErrNotFound                   = errors.New("credit not found")
	ErrInvalidAmount              = errors.New("invalid amount")
	ErrInvalidTerm                = errors.New("invalid term")
	ErrInvalidWallet              = errors.New("invalid wallet")
	ErrWalletArchived             = errors.New("wallet is archived")
	ErrAlreadyClosed              = errors.New("credit already closed")
	ErrInvalidInterval            = errors.New("invalid payment interval")
	ErrInvalidPaymentDate         = errors.New("invalid payment date")
	ErrNoPendingPayment           = errors.New("no pending scheduled payment")
	ErrCannotRemoveRetroactive    = errors.New("cannot remove retroactive payment")
	ErrOnlyLatestPaymentDelete    = errors.New("only latest applied payment can be deleted")
	ErrInvalidRetroactiveDebit    = errors.New("invalid retroactive debit count")
	ErrCompleteParamsRequired     = errors.New("complete parameters required")
	ErrInvalidDebitTime           = errors.New("invalid debit time")
	ErrCreditBankLocked           = errors.New("credit bank can be edited only once")
	ErrInvalidBank                = errors.New("invalid bank")
	ErrPlannedNotAllowed          = errors.New("planned operation is not allowed for credit payments")
	ErrInvalidCreditKind          = errors.New("invalid credit kind")
	ErrInvalidMortgageFields      = errors.New("invalid mortgage fields")
	ErrPrincipalIncomePastPayment = errors.New("principal income not allowed when schedule has past payment")
	ErrInvalidPrincipalIncome     = errors.New("principal income not allowed for this credit type")
	ErrAttachForbidden            = errors.New("transaction cannot be attached")
	ErrTransactionNotFound        = errors.New("transaction not found")
	ErrCurrencyMismatch           = money.ErrCurrencyMismatch
)

const (
	CreditKindConsumer = "consumer"
	CreditKindMortgage = "mortgage"
)

var localTimePattern = regexp.MustCompile(`^([01]\d|2[0-3]):([0-5]\d)$`)

type PreviewInput struct {
	Principal         int64
	TermMonths        int
	InterestRate      float64
	PaymentInterval   PaymentInterval
	CreditKind        string
	IssueDate         time.Time
	MonthlyPayment    *int64
	SeedPayments      []ScheduleSeed
	FirstPaymentToday bool
}

func Queries(db sqlcdb.DBTX) *sqlcdb.Queries {
	return sqlcdb.New(db)
}

func List(ctx context.Context, db *sql.DB, userID, statusFilter string) ([]Credit, error) {
	return ListForOwners(ctx, db, []string{userID}, statusFilter)
}

func ListForOwners(ctx context.Context, db *sql.DB, ownerIDs []string, statusFilter string) ([]Credit, error) {
	if len(ownerIDs) == 0 {
		return []Credit{}, nil
	}
	rows, err := Queries(db).ListCreditsByUser(ctx, sqlcdb.ListCreditsByUserParams{
		OwnerIds: ownerIDs, Column1: statusFilter, Status: statusFilter,
	})
	if err != nil {
		return nil, err
	}
	out := make([]Credit, 0, len(rows))
	for _, row := range rows {
		c, err := creditFromListRow(ctx, db, row.UserID, row)
		if err != nil {
			return nil, err
		}
		out = append(out, c)
	}
	return out, nil
}

func GetByID(ctx context.Context, db *sql.DB, userID, id string, withSchedule bool) (Credit, error) {
	return GetByIDForOwners(ctx, db, []string{userID}, id, withSchedule)
}

func GetByIDForOwners(ctx context.Context, db *sql.DB, ownerIDs []string, id string, withSchedule bool) (Credit, error) {
	if len(ownerIDs) == 0 {
		return Credit{}, ErrNotFound
	}
	row, err := Queries(db).GetCreditByID(ctx, sqlcdb.GetCreditByIDParams{ID: id, OwnerIds: ownerIDs})
	if errors.Is(err, sql.ErrNoRows) {
		return Credit{}, ErrNotFound
	}
	if err != nil {
		return Credit{}, err
	}
	c, err := creditFromGetRow(ctx, db, row.UserID, row)
	if err != nil {
		return Credit{}, err
	}
	if withSchedule {
		schedule, err := loadSchedule(ctx, db, id)
		if err != nil {
			return Credit{}, err
		}
		c.Schedule = schedule
	}
	return c, nil
}

func calculatedMonthlyPayment(principal int64, termMonths int, interestRate float64, creditKind string, interval PaymentInterval, issueDate time.Time) int64 {
	monthly := MonthlyPayment(principal, interestRate, termMonths)
	if normalizeCreditKind(creditKind) == CreditKindMortgage && interval == IntervalMonth {
		monthly = MonthlyPaymentMortgage(principal, interestRate, termMonths, issueDate)
	}
	return monthly
}

// Only an exact match counts as "no override": a whole-ruble truncation of the calculated
// amount (e.g. 323.00 vs 323.83) is a real user edit and must be applied.
func ResolvesToCalculatedPayment(calculated, userMonthly int64) bool {
	return userMonthly == calculated
}

func ResolveScheduleMonthly(principal int64, termMonths int, interestRate float64, creditKind string, interval PaymentInterval, issueDate time.Time, userMonthly *int64) (monthly int64, userSet bool) {
	monthly = calculatedMonthlyPayment(principal, termMonths, interestRate, creditKind, interval, issueDate)
	if userMonthly == nil {
		return monthly, false
	}
	if ResolvesToCalculatedPayment(monthly, *userMonthly) {
		return monthly, false
	}
	return *userMonthly, true
}

func validateUserMonthlyAboveCalculated(calculated, monthly int64) error {
	if calculated <= 0 || monthly <= calculated {
		return nil
	}
	// Allow up to 50% above auto-calculated payment.
	if monthly > calculated+calculated/2 {
		return ErrMonthlyPaymentTooHighForTerm
	}
	return nil
}

type PreviewResult struct {
	Schedule          []ScheduleEntry
	CalculatedMonthly int64
	EffectiveMonthly  int64
	UserSetPayment    bool
}

func PreviewSchedule(in PreviewInput) (PreviewResult, error) {
	autoMonthly := calculatedMonthlyPayment(
		in.Principal, in.TermMonths, in.InterestRate, in.CreditKind, in.PaymentInterval, in.IssueDate,
	)
	monthly, userSet := ResolveScheduleMonthly(
		in.Principal, in.TermMonths, in.InterestRate, in.CreditKind, in.PaymentInterval, in.IssueDate, in.MonthlyPayment,
	)
	if userSet && normalizeCreditKind(in.CreditKind) != CreditKindMortgage {
		if err := validateUserMonthlyAboveCalculated(autoMonthly, monthly); err != nil {
			return PreviewResult{}, err
		}
	}
	firstPaymentToday := in.FirstPaymentToday && normalizeCreditKind(in.CreditKind) != CreditKindMortgage
	entries, err := GenerateSchedule(ScheduleInput{
		Principal:         in.Principal,
		TermMonths:        in.TermMonths,
		MonthlyPayment:    monthly,
		UserSetPayment:    userSet,
		PaymentInterval:   in.PaymentInterval,
		CreditKind:        normalizeCreditKind(in.CreditKind),
		IssueDate:         in.IssueDate,
		InterestRate:      in.InterestRate,
		SeedPayments:      in.SeedPayments,
		FirstPaymentToday: firstPaymentToday,
	})
	if err != nil {
		return PreviewResult{}, err
	}
	for i := range entries {
		entries[i].AmountDisplay = money.FormatRubles(entries[i].Amount)
	}
	return PreviewResult{
		Schedule:          entries,
		CalculatedMonthly: autoMonthly,
		EffectiveMonthly:  monthly,
		UserSetPayment:    userSet,
	}, nil
}

func Create(ctx context.Context, db *sql.DB, userID string, in CreateInput) (Credit, error) {
	creditKind := normalizeCreditKind(in.CreditKind)
	if !isValidCreditKind(creditKind) {
		return Credit{}, ErrInvalidCreditKind
	}
	principalAmount, propertyPrice, downPayment, err := normalizeCreditAmounts(creditKind, in.PrincipalAmount, in.PropertyPrice, in.DownPayment)
	if err != nil {
		return Credit{}, err
	}
	if principalAmount <= 0 {
		return Credit{}, ErrInvalidAmount
	}
	if in.TermMonths <= 0 {
		return Credit{}, ErrInvalidTerm
	}
	if !in.PaymentInterval.Valid() {
		return Credit{}, ErrInvalidInterval
	}
	if err := validateActiveWallet(ctx, db, userID, in.DebitWalletID); err != nil {
		return Credit{}, err
	}
	if creditKind == CreditKindMortgage && downPayment > 0 && in.DownPaymentAffectsBalance &&
		in.DownPaymentWalletID != nil && strings.TrimSpace(*in.DownPaymentWalletID) != "" {
		if err := validateActiveWallet(ctx, db, userID, *in.DownPaymentWalletID); err != nil {
			return Credit{}, err
		}
		if err := validateSameCurrency(ctx, db, userID, in.DebitWalletID, *in.DownPaymentWalletID); err != nil {
			return Credit{}, err
		}
	}
	debitTimeLocal, err := normalizeDebitTimeLocal(in.DebitTimeLocal)
	if err != nil {
		return Credit{}, err
	}
	bankID := normalizeNullableID(in.BankID)
	if err := validateBank(ctx, db, bankID); err != nil {
		return Credit{}, err
	}

	if in.MonthlyPayment != nil && *in.MonthlyPayment <= 0 {
		return Credit{}, ErrInvalidAmount
	}
	monthly, userSet := ResolveScheduleMonthly(
		principalAmount, in.TermMonths, in.InterestRate, creditKind, in.PaymentInterval, in.IssueDate, in.MonthlyPayment,
	)
	if userSet && creditKind != CreditKindMortgage {
		calculated := calculatedMonthlyPayment(principalAmount, in.TermMonths, in.InterestRate, creditKind, in.PaymentInterval, in.IssueDate)
		if err := validateUserMonthlyAboveCalculated(calculated, monthly); err != nil {
			return Credit{}, err
		}
	}
	if in.PaymentInterval == IntervalManual && len(in.ScheduleSeed) > 0 {
		var sum int64
		for _, s := range in.ScheduleSeed {
			sum += s.Amount
		}
		monthly = sum / int64(len(in.ScheduleSeed))
	}

	firstPaymentToday := in.FirstPaymentToday && normalizeCreditKind(in.CreditKind) != CreditKindMortgage
	entries, err := GenerateSchedule(ScheduleInput{
		Principal:         principalAmount,
		TermMonths:        in.TermMonths,
		MonthlyPayment:    monthly,
		UserSetPayment:    userSet,
		PaymentInterval:   in.PaymentInterval,
		IssueDate:         in.IssueDate,
		InterestRate:      in.InterestRate,
		CreditKind:        creditKind,
		SeedPayments:      in.ScheduleSeed,
		FirstPaymentToday: firstPaymentToday,
	})
	if err != nil {
		return Credit{}, err
	}

	tz, err := userTimezone(ctx, db, userID)
	if err != nil {
		return Credit{}, err
	}
	todayStart, err := time_util.TodayStartUTC(tz, time_util.NowUTC())
	if err != nil {
		return Credit{}, err
	}

	addedRetro := false
	if in.AddedRetroactively != nil {
		addedRetro = *in.AddedRetroactively
	} else if in.IssueDate.Before(todayStart) {
		addedRetro = true
	}

	if in.PrincipalAffectsBalance {
		if creditKind != CreditKindConsumer || in.InterestRate == 0 {
			return Credit{}, ErrInvalidPrincipalIncome
		}
		if scheduleHasPastPayment(entries, todayStart) {
			return Credit{}, ErrPrincipalIncomePastPayment
		}
	}

	id := uuid.NewString()
	now := time.Now().UTC()
	nowStr := now.Format(time.RFC3339)
	recordedAt := time_util.FormatUTC(now)
	issueDate := time_util.FormatUTC(in.IssueDate)

	dbTx, err := db.BeginTx(ctx, nil)
	if err != nil {
		return Credit{}, err
	}
	defer func() { _ = dbTx.Rollback() }()

	q := Queries(dbTx)

	paidAmount := in.PaidAmount
	addedRetroInt := addedRetro

	if err := q.InsertCredit(ctx, sqlcdb.InsertCreditParams{
		ID: id, UserID: userID, Name: in.Name,
		CreditKind:      creditKind,
		PrincipalAmount: principalAmount, PropertyPrice: propertyPrice, DownPayment: downPayment,
		DownPaymentAffectsBalance: in.DownPaymentAffectsBalance,
		DownPaymentTransactionID:  nil,
		PrincipalAffectsBalance:   in.PrincipalAffectsBalance,
		PrincipalTransactionID:    nil,
		IssueDate:                 issueDate,
		TermMonths:                int64(in.TermMonths), InterestRate: in.InterestRate,
		PaymentInterval: string(in.PaymentInterval), PaidAmount: paidAmount,
		MonthlyPayment: monthly, DebitWalletID: in.DebitWalletID,
		DebitTimeLocal: debitTimeLocal, BankID: bankID, BankIDLocked: false,
		AddedRetroactively: addedRetroInt, RecordedAt: recordedAt,
		Status: "active", ClosedAt: nil, CreatedAt: nowStr, UpdatedAt: nowStr,
	}); err != nil {
		return Credit{}, err
	}

	debitRetro, err := retroactiveDebitEntrySet(entries, addedRetro, todayStart, in.RetroactiveDebitCount)
	if err != nil {
		return Credit{}, err
	}

	var retroPaid int64
	var downPaymentTxID *string
	var principalTxID *string
	if creditKind == CreditKindMortgage && downPayment > 0 && in.DownPaymentAffectsBalance {
		downPaymentWalletID := in.DebitWalletID
		if in.DownPaymentWalletID != nil && strings.TrimSpace(*in.DownPaymentWalletID) != "" {
			if err := validateActiveWallet(ctx, db, userID, *in.DownPaymentWalletID); err != nil {
				return Credit{}, err
			}
			downPaymentWalletID = *in.DownPaymentWalletID
		}
		tid, err := insertCreditExpenseTransaction(ctx, dbTx, userID, downPaymentWalletID, in.Name, downPayment, in.IssueDate, true)
		if err != nil {
			return Credit{}, err
		}
		downPaymentTxID = &tid
	}
	if in.PrincipalAffectsBalance {
		tid, err := insertCreditIncomeTransaction(ctx, dbTx, userID, in.DebitWalletID, in.Name, principalAmount, in.IssueDate, true)
		if err != nil {
			return Credit{}, err
		}
		principalTxID = &tid
	}
	for i, e := range entries {
		payDate, err := time_util.ParseUTC(e.PaymentDate)
		if err != nil {
			return Credit{}, err
		}
		kind := "scheduled"
		applied := false
		excludeStats := false
		if addedRetro && payDate.Before(todayStart) {
			kind = "retroactive"
			applied = true
			excludeStats = true
			retroPaid += e.Amount
		}

		var txID *string
		if _, debitRetro := debitRetro[i]; debitRetro {
			tid, err := insertCreditExpenseTransaction(ctx, dbTx, userID, in.DebitWalletID, in.Name, e.Amount, payDate, true)
			if err != nil {
				return Credit{}, err
			}
			txID = &tid
			excludeStats = false
		}
		// Auto-debit does not precreate future transactions.
		// Transactions are created only when the scheduled moment is reached by the scheduler.

		if err := q.InsertCreditPayment(ctx, sqlcdb.InsertCreditPaymentParams{
			ID: uuid.NewString(), CreditID: id, TransactionID: txID,
			Amount: e.Amount, PaymentDate: e.PaymentDate, Kind: kind,
			IsApplied: applied, ExcludeFromStats: excludeStats, CreatedAt: nowStr,
		}); err != nil {
			return Credit{}, err
		}
	}

	paidAmount = CapPaidToPrincipal(principalAmount, in.PaidAmount+retroPaid)
	if paidAmount != in.PaidAmount {
		if err := q.UpdateCreditPaidAmount(ctx, sqlcdb.UpdateCreditPaidAmountParams{
			PaidAmount: paidAmount, UpdatedAt: nowStr, ID: id, UserID: userID,
		}); err != nil {
			return Credit{}, err
		}
	}
	if downPaymentTxID != nil {
		if err := q.SetCreditDownPaymentTransaction(ctx, sqlcdb.SetCreditDownPaymentTransactionParams{
			DownPaymentTransactionID: downPaymentTxID,
			ID:                       id,
			UserID:                   userID,
		}); err != nil {
			return Credit{}, err
		}
	}
	if principalTxID != nil {
		if err := q.SetCreditPrincipalTransaction(ctx, sqlcdb.SetCreditPrincipalTransactionParams{
			PrincipalTransactionID: principalTxID,
			ID:                     id,
			UserID:                 userID,
		}); err != nil {
			return Credit{}, err
		}
	}

	if err := dbTx.Commit(); err != nil {
		return Credit{}, err
	}
	syncWalletBalances(ctx, db, userID, in.IssueDate, in.DebitWalletID)
	if creditKind == CreditKindMortgage && downPayment > 0 && in.DownPaymentAffectsBalance {
		downPaymentWalletID := in.DebitWalletID
		if in.DownPaymentWalletID != nil && strings.TrimSpace(*in.DownPaymentWalletID) != "" {
			downPaymentWalletID = *in.DownPaymentWalletID
		}
		if downPaymentWalletID != in.DebitWalletID {
			syncWalletBalances(ctx, db, userID, in.IssueDate, downPaymentWalletID)
		}
	}
	return GetByID(ctx, db, userID, id, true)
}

func scheduleHasPastPayment(entries []ScheduleEntry, todayStart time.Time) bool {
	for _, e := range entries {
		payDate, err := time_util.ParseUTC(e.PaymentDate)
		if err != nil {
			continue
		}
		if payDate.Before(todayStart) {
			return true
		}
	}
	return false
}

func retroactiveDebitEntrySet(entries []ScheduleEntry, addedRetro bool, todayStart time.Time, count int) (map[int]struct{}, error) {
	out := make(map[int]struct{})
	if count == 0 {
		return out, nil
	}
	if !addedRetro || count < 0 {
		return nil, ErrInvalidRetroactiveDebit
	}
	var retroIdx []int
	for i, e := range entries {
		payDate, err := time_util.ParseUTC(e.PaymentDate)
		if err != nil {
			return nil, err
		}
		if payDate.Before(todayStart) {
			retroIdx = append(retroIdx, i)
		}
	}
	if count > len(retroIdx) {
		return nil, ErrInvalidRetroactiveDebit
	}
	for _, i := range retroIdx[len(retroIdx)-count:] {
		out[i] = struct{}{}
	}
	return out, nil
}

func Update(ctx context.Context, db *sql.DB, userID, id string, in UpdateInput) (Credit, error) {
	existing, err := GetByID(ctx, db, userID, id, false)
	if err != nil {
		return Credit{}, err
	}
	if existing.Status == "closed" {
		return Credit{}, ErrAlreadyClosed
	}

	name := existing.Name
	if in.Name != nil {
		name = in.Name
	}
	monthly := existing.MonthlyPayment
	if in.MonthlyPayment != nil {
		if *in.MonthlyPayment <= 0 {
			return Credit{}, ErrInvalidAmount
		}
		monthly = *in.MonthlyPayment
	}
	debitWallet := existing.DebitWalletID
	if in.DebitWalletID != nil {
		if err := validateActiveWallet(ctx, db, userID, *in.DebitWalletID); err != nil {
			return Credit{}, err
		}
		if *in.DebitWalletID != existing.DebitWalletID {
			if err := validateSameCurrency(ctx, db, userID, existing.DebitWalletID, *in.DebitWalletID); err != nil {
				return Credit{}, err
			}
		}
		debitWallet = *in.DebitWalletID
	}
	debitTimeLocal := existing.DebitTimeLocal
	if in.DebitTimeLocal != nil {
		normalized, err := normalizeDebitTimeLocal(in.DebitTimeLocal)
		if err != nil {
			return Credit{}, err
		}
		debitTimeLocal = normalized
	}
	bankID := normalizeNullableID(existing.BankID)
	if in.BankIDSet {
		nextBankID := normalizeNullableID(in.BankID)
		if err := validateBank(ctx, db, nextBankID); err != nil {
			return Credit{}, err
		}
		bankID = nextBankID
	}

	dbTx, err := db.BeginTx(ctx, nil)
	if err != nil {
		return Credit{}, err
	}
	defer func() { _ = dbTx.Rollback() }()

	q := Queries(dbTx)
	nowStr := time.Now().UTC().Format(time.RFC3339)
	n, err := q.UpdateCredit(ctx, sqlcdb.UpdateCreditParams{
		Name:           name,
		MonthlyPayment: monthly,
		DebitWalletID:  debitWallet,
		DebitTimeLocal: debitTimeLocal,
		BankID:         bankID,
		BankIDLocked:   false,
		UpdatedAt:      nowStr,
		ID:             id,
		UserID:         userID,
	})
	if err != nil {
		return Credit{}, err
	}
	if n == 0 {
		return Credit{}, ErrNotFound
	}

	if in.DebitWalletID != nil && *in.DebitWalletID != existing.DebitWalletID {
		if err := updateFutureTransactionWallets(ctx, dbTx, userID, id, *in.DebitWalletID, nowStr); err != nil {
			return Credit{}, err
		}
	}

	if err := dbTx.Commit(); err != nil {
		return Credit{}, err
	}
	return GetByID(ctx, db, userID, id, true)
}

func PayNextScheduled(ctx context.Context, db *sql.DB, userID, creditID string, in PayPaymentInput) (Credit, error) {
	attachID := strings.TrimSpace(in.TransactionID)
	var attachDesc *string
	attachWalletID := ""
	if attachID != "" {
		row, err := loadAttachableExpense(ctx, db, userID, attachID)
		if err != nil {
			return Credit{}, err
		}
		if in.Amount <= 0 {
			in.Amount = row.Amount
		}
		if in.PaymentDate.IsZero() {
			payDate, err := time_util.ParseUTC(row.TransactionDate)
			if err != nil {
				return Credit{}, ErrInvalidPaymentDate
			}
			in.PaymentDate = payDate
		}
		if in.WalletID == "" {
			in.WalletID = row.WalletID
		}
		attachDesc = row.Description
		attachWalletID = row.WalletID
	}
	if in.Amount <= 0 {
		return Credit{}, ErrInvalidAmount
	}
	c, err := GetByID(ctx, db, userID, creditID, true)
	if err != nil {
		return Credit{}, err
	}
	if c.Status == "closed" {
		return Credit{}, ErrAlreadyClosed
	}
	remaining := RemainingAmount(c.PrincipalAmount, c.PaidAmount)
	if in.Amount > remaining {
		return Credit{}, ErrInvalidAmount
	}
	debitWalletID := c.DebitWalletID
	if in.WalletID != "" {
		debitWalletID = in.WalletID
	}
	if err := validateActiveWallet(ctx, db, userID, debitWalletID); err != nil {
		return Credit{}, err
	}
	// The payment wallet and an attached operation's wallet must share the credit's currency.
	for _, accID := range []string{debitWalletID, attachWalletID} {
		if accID == "" || accID == c.DebitWalletID {
			continue
		}
		if err := validateSameCurrency(ctx, db, userID, c.DebitWalletID, accID); err != nil {
			return Credit{}, err
		}
	}

	var targetID string
	var existingTxID *string
	for _, p := range c.Schedule {
		if p.Kind == "scheduled" && !p.IsApplied {
			targetID = p.ID
			existingTxID = p.TransactionID
			break
		}
	}
	if targetID == "" {
		return Credit{}, ErrNoPendingPayment
	}

	dbTx, err := db.BeginTx(ctx, nil)
	if err != nil {
		return Credit{}, err
	}
	defer func() { _ = dbTx.Rollback() }()

	q := Queries(dbTx)
	nowStr := time.Now().UTC().Format(time.RFC3339)
	payDate := time_util.FormatUTC(in.PaymentDate)
	txKind, err := resolveTransactionKind(ctx, dbTx, userID, in.PaymentDate)
	if err != nil {
		return Credit{}, err
	}
	catID, err := category_seed.CreditCategoryID(ctx, dbTx, userID)
	if err != nil {
		return Credit{}, err
	}
	descPtr := paymentDescription(c.Name, attachDesc)

	var txID string
	switch {
	case attachID != "":
		if existingTxID != nil && *existingTxID != "" && *existingTxID != attachID {
			if _, err := q.DeleteTransaction(ctx, sqlcdb.DeleteTransactionParams{
				ID: *existingTxID, UserID: userID,
			}); err != nil {
				return Credit{}, err
			}
		}
		txID = attachID
		if err := q.UpdateTransaction(ctx, sqlcdb.UpdateTransactionParams{
			WalletID:        debitWalletID,
			Type:            "expense",
			Kind:            txKind,
			Amount:          in.Amount,
			Description:     descPtr,
			CategoryID:      &catID,
			SubcategoryID:   nil,
			TransactionDate: payDate,
			UpdatedAt:       nowStr,
			ID:              txID,
			UserID:          userID,
		}); err != nil {
			return Credit{}, err
		}
		if _, err := q.UpdateTransactionAffectsBalance(ctx, sqlcdb.UpdateTransactionAffectsBalanceParams{
			AffectsBalance: true,
			UpdatedAt:      nowStr,
			ID:             txID,
			UserID:         userID,
		}); err != nil {
			return Credit{}, err
		}
	case existingTxID != nil && *existingTxID != "":
		txID = *existingTxID
		if err := q.UpdateTransaction(ctx, sqlcdb.UpdateTransactionParams{
			WalletID:        debitWalletID,
			Type:            "expense",
			Kind:            txKind,
			Amount:          in.Amount,
			Description:     descPtr,
			CategoryID:      &catID,
			SubcategoryID:   nil,
			StoreID:         nil,
			TransactionDate: payDate,
			UpdatedAt:       nowStr,
			ID:              txID,
			UserID:          userID,
		}); err != nil {
			return Credit{}, err
		}
		if _, err := q.UpdateTransactionAffectsBalance(ctx, sqlcdb.UpdateTransactionAffectsBalanceParams{
			AffectsBalance: true,
			UpdatedAt:      nowStr,
			ID:             txID,
			UserID:         userID,
		}); err != nil {
			return Credit{}, err
		}
	default:
		txID, err = insertCreditExpenseTransaction(ctx, dbTx, userID, debitWalletID, c.Name, in.Amount, in.PaymentDate, true)
		if err != nil {
			return Credit{}, err
		}
	}

	n, err := q.ApplyScheduledPayment(ctx, sqlcdb.ApplyScheduledPaymentParams{
		TransactionID: &txID,
		PaymentDate:   payDate,
		Amount:        in.Amount,
		ID:            targetID,
		CreditID:      creditID,
	})
	if err != nil {
		return Credit{}, err
	}
	if n == 0 {
		return Credit{}, ErrNoPendingPayment
	}

	newPaid := CapPaidToPrincipal(c.PrincipalAmount, c.PaidAmount+in.Amount)
	if err := q.UpdateCreditPaidAmount(ctx, sqlcdb.UpdateCreditPaidAmountParams{
		PaidAmount: newPaid, UpdatedAt: nowStr, ID: creditID, UserID: userID,
	}); err != nil {
		return Credit{}, err
	}

	if err := maybeAutoClose(ctx, dbTx, userID, creditID, c.PrincipalAmount, newPaid, nowStr); err != nil {
		return Credit{}, err
	}

	if err := cleanupPaymentDayDuplicates(ctx, dbTx, creditID, in.PaymentDate, userID, targetID); err != nil {
		return Credit{}, err
	}

	if err := dbTx.Commit(); err != nil {
		return Credit{}, err
	}
	syncWalletBalances(ctx, db, userID, in.PaymentDate, debitWalletID)
	return GetByID(ctx, db, userID, creditID, true)
}

func paymentDescription(creditName *string, existing *string) *string {
	if existing != nil && strings.TrimSpace(*existing) != "" {
		d := strings.TrimSpace(*existing)
		return &d
	}
	d := creditDescription(creditName)
	return &d
}

func loadAttachableExpense(ctx context.Context, db *sql.DB, userID, txID string) (sqlcdb.GetTransactionByIDRow, error) {
	row, err := Queries(db).GetTransactionByID(ctx, sqlcdb.GetTransactionByIDParams{ID: txID, OwnerIds: []string{userID}})
	if errors.Is(err, sql.ErrNoRows) {
		return sqlcdb.GetTransactionByIDRow{}, ErrTransactionNotFound
	}
	if err != nil {
		return sqlcdb.GetTransactionByIDRow{}, err
	}
	if row.Type != "expense" {
		return sqlcdb.GetTransactionByIDRow{}, ErrAttachForbidden
	}
	if row.TransferGroupID != nil {
		return sqlcdb.GetTransactionByIDRow{}, ErrAttachForbidden
	}
	if row.SubscriptionID != nil {
		return sqlcdb.GetTransactionByIDRow{}, ErrAttachForbidden
	}
	if row.CreditPaymentLinked != 0 {
		return sqlcdb.GetTransactionByIDRow{}, ErrAttachForbidden
	}
	return row, nil
}

func Complete(ctx context.Context, db *sql.DB, userID, id string, in CompleteInput) (Credit, error) {
	c, err := GetByID(ctx, db, userID, id, true)
	if err != nil {
		return Credit{}, err
	}
	if c.Status == "closed" {
		return Credit{}, ErrAlreadyClosed
	}

	remaining := RemainingAmount(c.PrincipalAmount, c.PaidAmount)
	if remaining > 0 && in.PaymentDate.IsZero() {
		return Credit{}, ErrCompleteParamsRequired
	}

	paymentDate := in.PaymentDate
	if paymentDate.IsZero() {
		paymentDate = time_util.NowUTC()
	}

	dbTx, err := db.BeginTx(ctx, nil)
	if err != nil {
		return Credit{}, err
	}
	defer func() { _ = dbTx.Rollback() }()

	q := Queries(dbTx)
	if err := cancelUnappliedPayments(ctx, dbTx, userID, id); err != nil {
		return Credit{}, err
	}

	nowStr := time.Now().UTC().Format(time.RFC3339)
	payDateStr := time_util.FormatUTC(paymentDate)

	if remaining > 0 {
		if in.AffectsBalance {
			if err := validateActiveWallet(ctx, db, userID, c.DebitWalletID); err != nil {
				return Credit{}, err
			}
			txID, err := insertCreditExpenseTransaction(ctx, dbTx, userID, c.DebitWalletID, c.Name, remaining, paymentDate, true)
			if err != nil {
				return Credit{}, err
			}
			if err := q.InsertCreditPayment(ctx, sqlcdb.InsertCreditPaymentParams{
				ID: uuid.NewString(), CreditID: id, TransactionID: &txID,
				Amount: remaining, PaymentDate: payDateStr, Kind: "auto",
				IsApplied: true, ExcludeFromStats: false, CreatedAt: nowStr,
			}); err != nil {
				return Credit{}, err
			}
		} else {
			txID, err := insertCreditExpenseTransaction(ctx, dbTx, userID, c.DebitWalletID, c.Name, remaining, paymentDate, false)
			if err != nil {
				return Credit{}, err
			}
			if err := q.InsertCreditPayment(ctx, sqlcdb.InsertCreditPaymentParams{
				ID: uuid.NewString(), CreditID: id, TransactionID: &txID,
				Amount: remaining, PaymentDate: payDateStr, Kind: "auto",
				IsApplied: true, ExcludeFromStats: false, CreatedAt: nowStr,
			}); err != nil {
				return Credit{}, err
			}
		}
	}

	if c.PaidAmount != c.PrincipalAmount {
		if err := q.UpdateCreditPaidAmount(ctx, sqlcdb.UpdateCreditPaidAmountParams{
			PaidAmount: c.PrincipalAmount, UpdatedAt: nowStr, ID: id, UserID: userID,
		}); err != nil {
			return Credit{}, err
		}
	}

	closedAt := payDateStr
	n, err := q.CloseCredit(ctx, sqlcdb.CloseCreditParams{
		ClosedAt: &closedAt, UpdatedAt: nowStr, ID: id, UserID: userID,
	})
	if err != nil {
		return Credit{}, err
	}
	if n == 0 {
		return Credit{}, ErrNotFound
	}

	if err := dbTx.Commit(); err != nil {
		return Credit{}, err
	}
	if remaining > 0 && in.AffectsBalance {
		syncWalletBalances(ctx, db, userID, paymentDate, c.DebitWalletID)
	}
	return GetByID(ctx, db, userID, id, true)
}

func Delete(ctx context.Context, db *sql.DB, userID, id, mode string) error {
	if mode != "cascade" && mode != "keep_transactions" {
		mode = "cascade"
	}
	_, err := GetByID(ctx, db, userID, id, false)
	if err != nil {
		return err
	}

	dbTx, err := db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer func() { _ = dbTx.Rollback() }()

	q := Queries(dbTx)
	creditRow, err := q.GetCreditByID(ctx, sqlcdb.GetCreditByIDParams{ID: id, OwnerIds: []string{userID}})
	if err != nil {
		return err
	}
	txIDs, err := q.ListCreditPaymentTransactionIDs(ctx, id)
	if err != nil {
		return err
	}
	if creditRow.DownPaymentTransactionID != nil {
		txIDs = append(txIDs, creditRow.DownPaymentTransactionID)
	}
	if creditRow.PrincipalTransactionID != nil {
		txIDs = append(txIDs, creditRow.PrincipalTransactionID)
	}

	if mode == "keep_transactions" {
		suffix := " (кредит удалён)"
		nowStr := time.Now().UTC().Format(time.RFC3339)
		for _, txID := range txIDs {
			if txID == nil {
				continue
			}
			row, err := q.GetTransactionByID(ctx, sqlcdb.GetTransactionByIDParams{ID: *txID, OwnerIds: []string{userID}})
			if errors.Is(err, sql.ErrNoRows) {
				continue
			}
			if err != nil {
				return err
			}
			desc := ""
			if row.Description != nil {
				desc = *row.Description
			}
			if !strings.Contains(desc, suffix) {
				desc += suffix
			}
			if err := q.UpdateTransaction(ctx, sqlcdb.UpdateTransactionParams{
				WalletID: row.WalletID, Type: row.Type, Kind: row.Kind,
				Amount: row.Amount, Description: &desc,
				CategoryID: row.CategoryID, SubcategoryID: row.SubcategoryID,
				StoreID:         row.StoreID,
				TransactionDate: row.TransactionDate, UpdatedAt: nowStr,
				ID: *txID, UserID: userID,
			}); err != nil {
				return err
			}
		}
		if err := q.UnlinkCreditPaymentTransactions(ctx, id); err != nil {
			return err
		}
	} else {
		if err := q.UnlinkCreditPaymentTransactions(ctx, id); err != nil {
			return err
		}
		nowStr := time.Now().UTC().Format(time.RFC3339)
		if err := q.ClearCreditLinkedTransactions(ctx, sqlcdb.ClearCreditLinkedTransactionsParams{
			UpdatedAt: nowStr, ID: id, UserID: userID,
		}); err != nil {
			return err
		}
		for _, txID := range txIDs {
			if txID == nil {
				continue
			}
			if _, err := q.DeleteTransaction(ctx, sqlcdb.DeleteTransactionParams{ID: *txID, UserID: userID}); err != nil {
				return err
			}
		}
	}

	n, err := q.DeleteCredit(ctx, sqlcdb.DeleteCreditParams{ID: id, UserID: userID})
	if err != nil {
		return err
	}
	if n == 0 {
		return ErrNotFound
	}
	if err := dbTx.Commit(); err != nil {
		return err
	}
	if mode == "cascade" {
		syncWalletBalances(ctx, db, userID, time.Time{}, creditRow.DebitWalletID)
	}
	return nil
}

func ApplyDuePayments(ctx context.Context, db *sql.DB, userID string, todayCutoff string, localTime string) (int, error) {
	rows, err := Queries(db).ListDueCreditPayments(ctx, todayCutoff)
	if err != nil {
		return 0, err
	}
	applied := 0
	for _, row := range rows {
		if row.UserID != userID {
			continue
		}
		if row.DebitTimeLocal == nil {
			continue
		}
		if strings.TrimSpace(*row.DebitTimeLocal) != localTime {
			continue
		}
		ok, err := processAutoPayment(ctx, db, row)
		if err != nil {
			return applied, err
		}
		if ok {
			applied++
		}
	}
	return applied, nil
}

func processAutoPayment(ctx context.Context, db *sql.DB, row sqlcdb.ListDueCreditPaymentsRow) (bool, error) {
	count, err := Queries(db).HasPaymentOnDate(ctx, sqlcdb.HasPaymentOnDateParams{
		CreditID: row.CreditID, PaymentDate: row.PaymentDate,
	})
	if err != nil {
		return false, err
	}
	if count > 0 {
		return false, nil
	}

	if row.TransactionID != nil {
		return applyPrecreatedPayment(ctx, db, row)
	}

	dbTx, err := db.BeginTx(ctx, nil)
	if err != nil {
		return false, err
	}
	defer func() { _ = dbTx.Rollback() }()

	q := Queries(dbTx)
	payDate, err := time_util.ParseUTC(row.PaymentDate)
	if err != nil {
		return false, err
	}
	tz, err := userTimezone(ctx, db, row.UserID)
	if err != nil {
		return false, err
	}
	txDate, err := PaymentTransactionDate(payDate, row.DebitTimeLocal, tz)
	if err != nil {
		return false, err
	}
	creditName := row.CreditName
	txID, err := insertCreditExpenseTransaction(ctx, dbTx, row.UserID, row.DebitWalletID, creditName, row.Amount, txDate, true)
	if err != nil {
		return false, err
	}

	n, err := q.ApplyCreditPayment(ctx, sqlcdb.ApplyCreditPaymentParams{
		Kind: "auto", TransactionID: &txID, ID: row.ID, CreditID: row.CreditID,
	})
	if err != nil {
		return false, err
	}
	if n == 0 {
		return false, nil
	}

	creditRow, err := q.GetCreditByID(ctx, sqlcdb.GetCreditByIDParams{ID: row.CreditID, OwnerIds: []string{row.UserID}})
	if err != nil {
		return false, err
	}
	newPaid := CapPaidToPrincipal(creditRow.PrincipalAmount, creditRow.PaidAmount+row.Amount)
	nowStr := time.Now().UTC().Format(time.RFC3339)
	if err := q.UpdateCreditPaidAmount(ctx, sqlcdb.UpdateCreditPaidAmountParams{
		PaidAmount: newPaid, UpdatedAt: nowStr, ID: row.CreditID, UserID: row.UserID,
	}); err != nil {
		return false, err
	}
	if err := maybeAutoClose(ctx, dbTx, row.UserID, row.CreditID, creditRow.PrincipalAmount, newPaid, nowStr); err != nil {
		return false, err
	}

	if err := dbTx.Commit(); err != nil {
		return false, err
	}
	syncWalletBalances(ctx, db, row.UserID, txDate, row.DebitWalletID)
	return true, nil
}

func applyPrecreatedPayment(ctx context.Context, db *sql.DB, row sqlcdb.ListDueCreditPaymentsRow) (bool, error) {
	dbTx, err := db.BeginTx(ctx, nil)
	if err != nil {
		return false, err
	}
	defer func() { _ = dbTx.Rollback() }()

	q := Queries(dbTx)
	n, err := q.MarkCreditPaymentApplied(ctx, sqlcdb.MarkCreditPaymentAppliedParams{
		ID: row.ID, CreditID: row.CreditID,
	})
	if err != nil {
		return false, err
	}
	if n == 0 {
		return false, nil
	}

	nowStr := time.Now().UTC().Format(time.RFC3339)
	if row.TransactionID != nil {
		if _, err := q.ActivateTransaction(ctx, sqlcdb.ActivateTransactionParams{
			UpdatedAt: nowStr,
			ID:        *row.TransactionID,
			UserID:    row.UserID,
		}); err != nil {
			return false, err
		}
	}

	creditRow, err := q.GetCreditByID(ctx, sqlcdb.GetCreditByIDParams{ID: row.CreditID, OwnerIds: []string{row.UserID}})
	if err != nil {
		return false, err
	}
	newPaid := CapPaidToPrincipal(creditRow.PrincipalAmount, creditRow.PaidAmount+row.Amount)
	if err := q.UpdateCreditPaidAmount(ctx, sqlcdb.UpdateCreditPaidAmountParams{
		PaidAmount: newPaid, UpdatedAt: nowStr, ID: row.CreditID, UserID: row.UserID,
	}); err != nil {
		return false, err
	}
	if err := maybeAutoClose(ctx, dbTx, row.UserID, row.CreditID, creditRow.PrincipalAmount, newPaid, nowStr); err != nil {
		return false, err
	}
	if err := dbTx.Commit(); err != nil {
		return false, err
	}
	asOf, _ := time_util.ParseUTC(row.PaymentDate)
	syncWalletBalances(ctx, db, row.UserID, asOf, row.DebitWalletID)
	return true, nil
}

func insertCreditExpenseTransaction(ctx context.Context, db sqlcdb.DBTX, userID, walletID string, creditName *string, amount int64, payDate time.Time, affectsBalance bool) (string, error) {
	catID, err := category_seed.CreditCategoryID(ctx, db, userID)
	if err != nil {
		return "", err
	}
	return insertCreditBalanceTransaction(ctx, db, userID, walletID, creditName, amount, payDate, affectsBalance, "expense", catID)
}

func insertCreditIncomeTransaction(ctx context.Context, db sqlcdb.DBTX, userID, walletID string, creditName *string, amount int64, payDate time.Time, affectsBalance bool) (string, error) {
	catID, err := category_seed.CreditIncomeCategoryID(ctx, db, userID)
	if err != nil {
		return "", err
	}
	return insertCreditBalanceTransaction(ctx, db, userID, walletID, creditName, amount, payDate, affectsBalance, "income", catID)
}

func insertCreditBalanceTransaction(ctx context.Context, db sqlcdb.DBTX, userID, walletID string, creditName *string, amount int64, payDate time.Time, affectsBalance bool, txType, catID string) (string, error) {
	kind, err := resolveTransactionKind(ctx, db, userID, payDate)
	if err != nil {
		return "", err
	}
	desc := creditDescription(creditName)
	id := uuid.NewString()
	nowStr := time.Now().UTC().Format(time.RFC3339)
	txDate := time_util.FormatUTC(payDate)
	affects := affectsBalance
	if err := Queries(db).InsertTransaction(ctx, sqlcdb.InsertTransactionParams{
		ID: id, UserID: userID, WalletID: walletID,
		Type: txType, Kind: kind, Amount: amount, Description: &desc,
		CategoryID: &catID, SubcategoryID: nil,
		TransferGroupID: nil, TransferWalletID: nil,
		StoreID: nil, ReceiptImportID: nil, ReceiptItemIndex: nil,
		TransactionDate: txDate, AffectsBalance: affects,
		CreatedAt: nowStr, UpdatedAt: nowStr,
	}); err != nil {
		return "", err
	}
	return id, nil
}

func creditDescription(name *string) string {
	if name != nil && *name != "" {
		return *name
	}
	return "Кредит"
}

func cancelUnappliedPayments(ctx context.Context, db sqlcdb.DBTX, userID, creditID string) error {
	q := Queries(db)
	payments, err := q.ListCreditPayments(ctx, creditID)
	if err != nil {
		return err
	}
	var txIDs []string
	for _, p := range payments {
		if p.IsApplied {
			continue
		}
		if p.TransactionID != nil {
			txIDs = append(txIDs, *p.TransactionID)
		}
	}
	if _, err := q.DeleteUnappliedCreditPayments(ctx, creditID); err != nil {
		return err
	}
	for _, txID := range txIDs {
		if _, err := q.DeleteTransaction(ctx, sqlcdb.DeleteTransactionParams{ID: txID, UserID: userID}); err != nil {
			return err
		}
	}
	return nil
}

func updateFutureTransactionWallets(ctx context.Context, db sqlcdb.DBTX, userID, creditID, newWalletID, nowStr string) error {
	payments, err := Queries(db).ListCreditPayments(ctx, creditID)
	if err != nil {
		return err
	}
	for _, p := range payments {
		if p.IsApplied || p.TransactionID == nil {
			continue
		}
		_, err := Queries(db).UpdateFutureTransactionWallet(ctx, sqlcdb.UpdateFutureTransactionWalletParams{
			WalletID: newWalletID, UpdatedAt: nowStr, ID: *p.TransactionID, UserID: userID,
		})
		if err != nil {
			return err
		}
	}
	return nil
}

func maybeAutoClose(ctx context.Context, db sqlcdb.DBTX, userID, creditID string, principal, paid int64, nowStr string) error {
	if paid < principal {
		return nil
	}
	applied, err := Queries(db).CountAppliedCreditPayments(ctx, creditID)
	if err != nil {
		return err
	}
	total, err := Queries(db).CountCreditPayments(ctx, creditID)
	if err != nil {
		return err
	}
	if applied < total {
		return nil
	}
	closedAt := time_util.FormatUTC(time_util.NowUTC())
	_, err = Queries(db).CloseCredit(ctx, sqlcdb.CloseCreditParams{
		ClosedAt: &closedAt, UpdatedAt: nowStr, ID: creditID, UserID: userID,
	})
	return err
}

func loadSchedule(ctx context.Context, db *sql.DB, creditID string) ([]CreditPayment, error) {
	rows, err := Queries(db).ListCreditPayments(ctx, creditID)
	if err != nil {
		return nil, err
	}
	out := make([]CreditPayment, 0, len(rows))
	for _, r := range rows {
		out = append(out, paymentFromRow(r))
	}
	return out, nil
}

func paymentFromRow(r sqlcdb.ListCreditPaymentsRow) CreditPayment {
	return CreditPayment{
		ID: r.ID, CreditID: r.CreditID, TransactionID: r.TransactionID,
		TransactionKind: r.TransactionKind,
		Amount:          r.Amount, AmountDisplay: money.FormatRubles(r.Amount),
		PaymentDate: r.PaymentDate, Kind: r.Kind,
		IsApplied: r.IsApplied, ExcludeFromStats: r.ExcludeFromStats,
		CreatedAt: r.CreatedAt,
	}
}

// cleanupPaymentDayDuplicates removes legacy early rows and extra unapplied scheduled on the payment day.
func cleanupPaymentDayDuplicates(ctx context.Context, db sqlcdb.DBTX, creditID string, payDate time.Time, userID, keepID string) error {
	tz, err := userTimezoneDBTX(ctx, db, userID)
	if err != nil {
		return err
	}
	q := Queries(db)
	payments, err := q.ListCreditPayments(ctx, creditID)
	if err != nil {
		return err
	}
	for _, p := range payments {
		if p.ID == keepID {
			continue
		}
		scheduled, err := time_util.ParseUTC(p.PaymentDate)
		if err != nil {
			continue
		}
		if !sameCalendarDayInTZ(scheduled, payDate, tz) {
			continue
		}
		remove := p.Kind == "early" || (p.Kind == "scheduled" && !p.IsApplied)
		if !remove {
			continue
		}
		if _, err := q.DeleteCreditPaymentByID(ctx, sqlcdb.DeleteCreditPaymentByIDParams{
			ID: p.ID, CreditID: creditID,
		}); err != nil {
			return err
		}
	}
	return nil
}

func sameCalendarDayInTZ(a, b time.Time, tz string) bool {
	loc, err := time.LoadLocation(tz)
	if err != nil {
		return false
	}
	aa := a.In(loc)
	bb := b.In(loc)
	return aa.Year() == bb.Year() && aa.Month() == bb.Month() && aa.Day() == bb.Day()
}

func creditFromListRow(ctx context.Context, db *sql.DB, userID string, row sqlcdb.ListCreditsByUserRow) (Credit, error) {
	return enrichCredit(ctx, db, userID, CreditFields{
		id: row.ID, name: row.Name, creditKind: row.CreditKind, Principal: row.PrincipalAmount,
		propertyPrice: row.PropertyPrice, downPayment: row.DownPayment,
		downPaymentAffectsBalance: row.DownPaymentAffectsBalance, downPaymentTransactionID: row.DownPaymentTransactionID,
		principalAffectsBalance: row.PrincipalAffectsBalance, principalTransactionID: row.PrincipalTransactionID,
		IssueDate:  row.IssueDate,
		TermMonths: int(row.TermMonths), interestRate: row.InterestRate,
		Interval: row.PaymentInterval, PaidAmount: row.PaidAmount,
		Monthly: row.MonthlyPayment, debitWalletID: row.DebitWalletID,
		debitWalletName: row.DebitWalletName, debitTimeLocal: row.DebitTimeLocal,
		bankID: row.BankID, bankName: row.BankName, bankIDLocked: row.BankIDLocked,
		addedRetro: row.AddedRetroactively,
		recordedAt: row.RecordedAt, Status: row.Status, closedAt: row.ClosedAt,
		createdAt: row.CreatedAt, updatedAt: row.UpdatedAt,
	})
}

func creditFromGetRow(ctx context.Context, db *sql.DB, userID string, row sqlcdb.GetCreditByIDRow) (Credit, error) {
	return enrichCredit(ctx, db, userID, CreditFields{
		id: row.ID, name: row.Name, creditKind: row.CreditKind, Principal: row.PrincipalAmount,
		propertyPrice: row.PropertyPrice, downPayment: row.DownPayment,
		downPaymentAffectsBalance: row.DownPaymentAffectsBalance, downPaymentTransactionID: row.DownPaymentTransactionID,
		principalAffectsBalance: row.PrincipalAffectsBalance, principalTransactionID: row.PrincipalTransactionID,
		IssueDate:  row.IssueDate,
		TermMonths: int(row.TermMonths), interestRate: row.InterestRate,
		Interval: row.PaymentInterval, PaidAmount: row.PaidAmount,
		Monthly: row.MonthlyPayment, debitWalletID: row.DebitWalletID,
		debitWalletName: row.DebitWalletName, debitTimeLocal: row.DebitTimeLocal,
		bankID: row.BankID, bankName: row.BankName, bankIDLocked: row.BankIDLocked,
		addedRetro: row.AddedRetroactively,
		recordedAt: row.RecordedAt, Status: row.Status, closedAt: row.ClosedAt,
		createdAt: row.CreatedAt, updatedAt: row.UpdatedAt,
	})
}

type CreditFields struct {
	id, IssueDate, Interval, debitWalletID, debitWalletName                      string
	recordedAt, Status, createdAt, updatedAt                                     string
	name, debitTimeLocal, bankID, bankName                                       *string
	closedAt                                                                     *string
	creditKind                                                                   string
	Principal, PaidAmount, Monthly, downPayment                                  int64
	propertyPrice                                                                *int64
	downPaymentTransactionID                                                     *string
	principalTransactionID                                                       *string
	TermMonths                                                                   int
	interestRate                                                                 float64
	addedRetro, bankIDLocked, downPaymentAffectsBalance, principalAffectsBalance bool
}

func enrichCredit(ctx context.Context, db *sql.DB, userID string, f CreditFields) (Credit, error) {
	remaining := RemainingAmount(f.Principal, f.PaidAmount)
	if f.Status == "closed" {
		remaining = 0
	}
	c := Credit{
		ID: f.id, OwnerUserID: userID, Name: f.name,
		CreditKind:      normalizeCreditKind(f.creditKind),
		PrincipalAmount: f.Principal, PrincipalAmountDisplay: money.FormatRubles(f.Principal),
		PropertyPrice: f.propertyPrice, DownPayment: f.downPayment, DownPaymentDisplay: money.FormatRubles(f.downPayment),
		DownPaymentAffectsBalance: f.downPaymentAffectsBalance, DownPaymentTransactionID: f.downPaymentTransactionID,
		PrincipalAffectsBalance: f.principalAffectsBalance, PrincipalTransactionID: f.principalTransactionID,
		IssueDate: f.IssueDate, TermMonths: f.TermMonths, InterestRate: f.interestRate,
		PaymentInterval: f.Interval,
		PaidAmount:      f.PaidAmount, PaidAmountDisplay: money.FormatRubles(f.PaidAmount),
		MonthlyPayment: f.Monthly, MonthlyPaymentDisplay: money.FormatRubles(f.Monthly),
		RemainingAmount: remaining, RemainingAmountDisplay: money.FormatRubles(remaining),
		DebitWalletID: f.debitWalletID, DebitWalletName: f.debitWalletName,
		DebitTimeLocal: f.debitTimeLocal, BankID: f.bankID, BankName: f.bankName, BankIDLocked: f.bankIDLocked,
		AddedRetroactively: f.addedRetro, RecordedAt: f.recordedAt,
		Status: f.Status, ClosedAt: f.closedAt,
		IsInstallment: f.interestRate == 0,
		CreatedAt:     f.createdAt, UpdatedAt: f.updatedAt,
	}
	if f.propertyPrice != nil {
		formatted := money.FormatRubles(*f.propertyPrice)
		c.PropertyPriceDisplay = &formatted
	}

	if f.Status == "active" {
		if err := repairMissingSchedule(ctx, db, userID, f); err != nil {
			return Credit{}, err
		}
	}

	next, err := Queries(db).ListCreditPayments(ctx, f.id)
	if err != nil {
		return Credit{}, err
	}
	for _, p := range next {
		if !p.IsApplied {
			d := p.PaymentDate
			a := p.Amount
			c.NextPaymentDate = &d
			c.NextPaymentAmount = &a
			break
		}
	}
	if c.NextPaymentDate == nil && c.Status == "active" && c.RemainingAmount > 0 {
		d, a, err := ComputeFallbackNextPayment(f)
		if err != nil {
			return Credit{}, err
		}
		if d != nil {
			c.NextPaymentDate = d
			c.NextPaymentAmount = a
		}
	}
	return c, nil
}

func validateActiveWallet(ctx context.Context, db *sql.DB, userID, walletID string) error {
	row, err := Queries(db).GetWalletByID(ctx, sqlcdb.GetWalletByIDParams{ID: walletID, OwnerIds: []string{userID}})
	if errors.Is(err, sql.ErrNoRows) {
		return ErrInvalidWallet
	}
	if err != nil {
		return err
	}
	if row.Status != "active" {
		return ErrWalletArchived
	}
	return nil
}

func validateSameCurrency(ctx context.Context, db *sql.DB, userID, refWalletID, walletID string) error {
	ref, err := Queries(db).GetWalletByID(ctx, sqlcdb.GetWalletByIDParams{ID: refWalletID, OwnerIds: []string{userID}})
	if errors.Is(err, sql.ErrNoRows) {
		return ErrInvalidWallet
	}
	if err != nil {
		return err
	}
	acc, err := Queries(db).GetWalletByID(ctx, sqlcdb.GetWalletByIDParams{ID: walletID, OwnerIds: []string{userID}})
	if errors.Is(err, sql.ErrNoRows) {
		return ErrInvalidWallet
	}
	if err != nil {
		return err
	}
	if ref.Currency != acc.Currency {
		return ErrCurrencyMismatch
	}
	return nil
}

func validateBank(ctx context.Context, db *sql.DB, bankID *string) error {
	if bankID == nil {
		return nil
	}
	ok, err := Queries(db).BankExists(ctx, *bankID)
	if err != nil {
		return err
	}
	if !ok {
		return ErrInvalidBank
	}
	return nil
}

func normalizeDebitTimeLocal(value *string) (*string, error) {
	if value == nil {
		return nil, nil
	}
	trimmed := strings.TrimSpace(*value)
	if trimmed == "" {
		return nil, nil
	}
	if !localTimePattern.MatchString(trimmed) {
		return nil, ErrInvalidDebitTime
	}
	return &trimmed, nil
}

func PaymentTransactionDate(payDate time.Time, debitTimeLocal *string, tz string) (time.Time, error) {
	if debitTimeLocal == nil || strings.TrimSpace(*debitTimeLocal) == "" {
		return payDate, nil
	}
	loc, err := time.LoadLocation(tz)
	if err != nil {
		return time.Time{}, fmt.Errorf("invalid timezone: %w", err)
	}
	hour, minute, err := parseDebitTimeLocal(*debitTimeLocal)
	if err != nil {
		return time.Time{}, err
	}
	local := payDate.In(loc)
	return time.Date(local.Year(), local.Month(), local.Day(), hour, minute, 0, 0, loc).UTC(), nil
}

func parseDebitTimeLocal(v string) (hour, minute int, err error) {
	t, err := time.Parse("15:04", strings.TrimSpace(v))
	if err != nil {
		return 0, 0, ErrInvalidDebitTime
	}
	return t.Hour(), t.Minute(), nil
}

func normalizeNullableID(value *string) *string {
	if value == nil {
		return nil
	}
	trimmed := strings.TrimSpace(*value)
	if trimmed == "" {
		return nil
	}
	return &trimmed
}

func normalizeCreditKind(kind string) string {
	trimmed := strings.TrimSpace(kind)
	if trimmed == "" {
		return CreditKindConsumer
	}
	return trimmed
}

func isValidCreditKind(kind string) bool {
	return kind == CreditKindConsumer || kind == CreditKindMortgage
}

func normalizeCreditAmounts(kind string, principal int64, propertyPrice *int64, downPayment int64) (int64, *int64, int64, error) {
	if downPayment < 0 {
		return 0, nil, 0, ErrInvalidMortgageFields
	}
	if kind == CreditKindMortgage {
		if propertyPrice == nil || *propertyPrice <= 0 {
			return 0, nil, 0, ErrInvalidMortgageFields
		}
		if downPayment >= *propertyPrice {
			return 0, nil, 0, ErrInvalidMortgageFields
		}
		financed := *propertyPrice - downPayment
		return financed, propertyPrice, downPayment, nil
	}
	if principal <= 0 {
		return principal, nil, 0, nil
	}
	return principal, nil, 0, nil
}

func userTimezone(ctx context.Context, db *sql.DB, userID string) (string, error) {
	tz, err := Queries(db).GetUserTimezone(ctx, userID)
	if err != nil {
		return "", err
	}
	if tz == "" {
		return "Europe/Moscow", nil
	}
	return tz, nil
}

func userTimezoneDBTX(ctx context.Context, db sqlcdb.DBTX, userID string) (string, error) {
	tz, err := sqlcdb.New(db).GetUserTimezone(ctx, userID)
	if err != nil {
		return "", err
	}
	if tz == "" {
		return "Europe/Moscow", nil
	}
	return tz, nil
}

func resolveTransactionKind(ctx context.Context, db sqlcdb.DBTX, userID string, txDate time.Time) (string, error) {
	tz, err := userTimezoneDBTX(ctx, db, userID)
	if err != nil {
		return "", err
	}
	future, err := time_util.IsFutureInTZ(txDate, time_util.NowUTC(), tz)
	if err != nil {
		return "", err
	}
	if future {
		return "future", nil
	}
	return "manual", nil
}

func syncWalletBalances(ctx context.Context, db *sql.DB, userID string, asOf time.Time, walletIDs ...string) {
	ids := make([]string, 0, len(walletIDs))
	for _, id := range walletIDs {
		if strings.TrimSpace(id) != "" {
			ids = append(ids, id)
		}
	}
	if len(ids) == 0 {
		return
	}
	_ = wallet_balance.Refresh(ctx, db, userID, ids...)
	balance_hooks.NotifyRefresh(ctx, db, userID, asOf, ids...)
}

func TodayCutoffUTC(tz string, now time.Time) (string, error) {
	loc, err := time.LoadLocation(tz)
	if err != nil {
		return "", fmt.Errorf("invalid timezone: %w", err)
	}
	inTZ := now.In(loc)
	year, month, day := inTZ.Date()
	end := time.Date(year, month, day, 23, 59, 59, 0, loc).UTC()
	return time_util.FormatUTC(end), nil
}
