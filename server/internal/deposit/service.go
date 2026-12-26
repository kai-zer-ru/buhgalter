package deposit

import (
	"context"
	"database/sql"
	"errors"
	"sort"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/kai-zer-ru/buhgalter/internal/category_seed"
	sqlcdb "github.com/kai-zer-ru/buhgalter/internal/db/sqlc"
	"github.com/kai-zer-ru/buhgalter/internal/time_util"
	"github.com/kai-zer-ru/buhgalter/internal/wallet_balance"
)

const InterestCategoryName = "Проценты"

var (
	ErrNotDeposit      = errors.New("not a deposit")
	ErrNoInterest      = errors.New("deposit has no interest")
	ErrOverlap         = errors.New("interest period overlaps")
	ErrBadPeriod       = errors.New("bad interest period")
	ErrBeforeOpen      = errors.New("before opened_on")
	ErrFutureDate      = errors.New("date in the future")
	ErrOpenedLocked    = errors.New("opened_on conflicts with operations")
	ErrTargetDate      = errors.New("target_date before opened_on")
	ErrFeatureDisabled = errors.New("savings goals disabled")
)

type Profile struct {
	WalletID          string         `json:"-"`
	OpenedOn          string         `json:"opened_on"`
	TargetAmount      *int64         `json:"target_amount,omitempty"`
	TargetDate        *string        `json:"target_date,omitempty"`
	InterestRate      *float64       `json:"interest_rate,omitempty"`
	InterestPeriod    *string        `json:"interest_period,omitempty"`
	InterestAnchor    *string        `json:"interest_anchor,omitempty"`
	InterestTimeLocal *string        `json:"interest_time_local,omitempty"`
	AlertAtPercent    *int64         `json:"alert_at_percent,omitempty"`
	ProgressPercent   *float64       `json:"progress_percent,omitempty"`
	Remaining         *int64         `json:"remaining,omitempty"`
	RemainingDisplay  *string        `json:"remaining_display,omitempty"`
	InterestReceived  int64          `json:"interest_received"`
	AccruedRanges     []AccruedRange `json:"accrued_ranges,omitempty"`
}

type AccruedRange struct {
	From string `json:"from"`
	To   string `json:"to"`
}

type Input struct {
	OpenedOn          string
	TargetAmount      *int64
	TargetDate        *string
	InterestRate      *float64
	InterestPeriod    *string
	InterestAnchor    *string
	InterestTimeLocal *string
	AlertAtPercent    *int64
	RateEffectiveFrom string
}

func ValidPeriod(p string) bool {
	switch p {
	case PeriodDay, PeriodWorkDay, PeriodWeek, PeriodMonth, PeriodYear:
		return true
	default:
		return false
	}
}

func Save(ctx context.Context, db *sql.DB, walletID string, in Input, now time.Time) error {
	today, err := todayForWallet(ctx, db, walletID, now)
	if err != nil {
		return err
	}
	in, err = validateInput(in, today)
	if err != nil {
		return err
	}
	q := sqlcdb.New(db)
	stamp := now.UTC().Format(time.RFC3339)
	existing, err := q.GetDeposit(ctx, walletID)
	exists := err == nil
	if err != nil && !errors.Is(err, sql.ErrNoRows) {
		return err
	}
	if exists && in.OpenedOn != existing.OpenedOn {
		if err := assertOpenedOnChange(ctx, q, walletID, in.OpenedOn); err != nil {
			return err
		}
		if err := q.UpdateDepositRateHistoryFrom(ctx, sqlcdb.UpdateDepositRateHistoryFromParams{
			EffectiveFrom: in.OpenedOn, WalletID: walletID, EffectiveFrom_2: existing.OpenedOn,
		}); err != nil {
			return err
		}
	}
	rate := nullRate(in.InterestRate)
	if !exists {
		if err := q.InsertDeposit(ctx, sqlcdb.InsertDepositParams{
			WalletID: walletID, OpenedOn: in.OpenedOn, TargetAmount: in.TargetAmount, TargetDate: in.TargetDate,
			InterestRate: rate, InterestPeriod: in.InterestPeriod, InterestAnchor: in.InterestAnchor,
			InterestTimeLocal: in.InterestTimeLocal, AlertAtPercent: in.AlertAtPercent, CreatedAt: stamp, UpdatedAt: stamp,
		}); err != nil {
			return err
		}
	} else if err := q.UpdateDeposit(ctx, sqlcdb.UpdateDepositParams{
		OpenedOn: in.OpenedOn, TargetAmount: in.TargetAmount, TargetDate: in.TargetDate,
		InterestRate: rate, InterestPeriod: in.InterestPeriod, InterestAnchor: in.InterestAnchor,
		InterestTimeLocal: in.InterestTimeLocal, AlertAtPercent: in.AlertAtPercent, UpdatedAt: stamp, WalletID: walletID,
	}); err != nil {
		return err
	}
	if in.InterestRate != nil && *in.InterestRate > 0 && in.InterestPeriod != nil {
		changed := !exists || rateChanged(existing, in)
		if changed {
			from := in.RateEffectiveFrom
			if from == "" {
				if exists {
					from = today
				} else {
					from = in.OpenedOn
				}
			}
			if err := q.InsertDepositRateHistory(ctx, sqlcdb.InsertDepositRateHistoryParams{
				ID: uuid.NewString(), WalletID: walletID, InterestRate: *in.InterestRate,
				InterestPeriod: *in.InterestPeriod, InterestAnchor: in.InterestAnchor,
				EffectiveFrom: from, CreatedAt: stamp,
			}); err != nil {
				return err
			}
		}
	}
	return nil
}

func todayForWallet(ctx context.Context, db *sql.DB, walletID string, now time.Time) (string, error) {
	wal, err := sqlcdb.New(db).GetDepositWallet(ctx, walletID)
	if err != nil {
		return "", err
	}
	tz, err := sqlcdb.New(db).GetUserTimezone(ctx, wal.UserID)
	if err != nil || strings.TrimSpace(tz) == "" {
		tz = "Europe/Moscow"
	}
	loc, err := time.LoadLocation(tz)
	if err != nil {
		loc = time.UTC
	}
	return now.In(loc).Format("2006-01-02"), nil
}

func assertOpenedOnChange(ctx context.Context, q *sqlcdb.Queries, walletID, openedOn string) error {
	earliest, err := q.EarliestDepositOpDate(ctx, walletID)
	if err != nil && !errors.Is(err, sql.ErrNoRows) {
		return err
	}
	if err == nil && earliest != "" {
		day := earliest
		if len(day) >= 10 {
			day = day[:10]
		}
		if openedOn > day {
			return ErrOpenedLocked
		}
	}
	rows, err := q.ListDepositAccruals(ctx, walletID)
	if err != nil {
		return err
	}
	for _, row := range rows {
		if row.Skipped {
			continue
		}
		if openedOn > row.PeriodFrom {
			return ErrOpenedLocked
		}
	}
	return nil
}

func rateChanged(existing sqlcdb.Deposit, in Input) bool {
	if !existing.InterestRate.Valid || in.InterestRate == nil {
		return true
	}
	if existing.InterestRate.Float64 != *in.InterestRate {
		return true
	}
	if deref(existing.InterestPeriod, "") != deref(in.InterestPeriod, "") {
		return true
	}
	return anchorOrDefault(existing.InterestAnchor) != anchorOrDefault(in.InterestAnchor)
}

func anchorOrDefault(anchor *string) string {
	if anchor == nil || strings.TrimSpace(*anchor) == "" {
		return AnchorOpened
	}
	return *anchor
}

func validateInput(in Input, today string) (Input, error) {
	if _, err := time.Parse("2006-01-02", in.OpenedOn); err != nil {
		return in, ErrBadPeriod
	}
	if today != "" && in.OpenedOn > today {
		return in, ErrFutureDate
	}
	if in.InterestRate != nil && *in.InterestRate > 0 {
		if in.InterestPeriod == nil || !ValidPeriod(*in.InterestPeriod) {
			return in, ErrBadPeriod
		}
		if in.InterestTimeLocal == nil || strings.TrimSpace(*in.InterestTimeLocal) == "" {
			t := "08:00"
			in.InterestTimeLocal = &t
		}
		if in.InterestAnchor == nil || strings.TrimSpace(*in.InterestAnchor) == "" {
			a := AnchorOpened
			in.InterestAnchor = &a
		}
	} else {
		in.InterestRate = nil
		in.InterestPeriod = nil
		in.InterestAnchor = nil
		in.InterestTimeLocal = nil
	}
	if in.TargetDate != nil && in.TargetAmount == nil {
		return in, ErrBadPeriod
	}
	if in.TargetDate != nil && *in.TargetDate != "" && *in.TargetDate < in.OpenedOn {
		return in, ErrTargetDate
	}
	if in.TargetAmount == nil {
		in.AlertAtPercent = nil
	}
	return in, nil
}

func AttachProgress(p *Profile, balance int64) {
	if p == nil || p.TargetAmount == nil || *p.TargetAmount <= 0 {
		return
	}
	pct := float64(balance) / float64(*p.TargetAmount) * 100
	p.ProgressPercent = &pct
	rem := max(*p.TargetAmount-balance, 0)
	p.Remaining = &rem
}

type PostResult struct {
	Amount        int64  `json:"amount"`
	Calculated    int64  `json:"calculated_amount"`
	TransactionID string `json:"transaction_id"`
	PeriodFrom    string `json:"period_from"`
	PeriodTo      string `json:"period_to"`
}

func Preview(ctx context.Context, db *sql.DB, walletID, from, to string) (PostResult, error) {
	fromT, err := time.Parse("2006-01-02", from)
	if err != nil {
		return PostResult{}, ErrBadPeriod
	}
	toT, err := time.Parse("2006-01-02", to)
	if err != nil || toT.Before(fromT) {
		return PostResult{}, ErrBadPeriod
	}
	row, err := sqlcdb.New(db).GetDeposit(ctx, walletID)
	if errors.Is(err, sql.ErrNoRows) {
		return PostResult{}, ErrNotDeposit
	}
	if err != nil {
		return PostResult{}, err
	}
	if !row.InterestRate.Valid || row.InterestRate.Float64 <= 0 {
		return PostResult{}, ErrNoInterest
	}
	if from < row.OpenedOn {
		return PostResult{}, ErrBeforeOpen
	}
	wal, err := sqlcdb.New(db).GetDepositWallet(ctx, walletID)
	if err != nil {
		return PostResult{}, err
	}
	steps := manualSteps(row, fromT, toT, DefaultCalendar())
	opened, err := time.Parse("2006-01-02", row.OpenedOn)
	if err != nil {
		return PostResult{}, ErrBadPeriod
	}
	total, err := previewSteps(ctx, db, walletID, wal.UserID, wal.InitialBalance, opened, steps)
	if err != nil {
		return PostResult{}, err
	}
	return PostResult{Amount: total, Calculated: total, PeriodFrom: from, PeriodTo: to}, nil
}

func previewSteps(ctx context.Context, db *sql.DB, walletID, userID string, initial int64, opened time.Time, steps []Step) (int64, error) {
	bals, rates, err := interestInputs(ctx, db, walletID)
	if err != nil {
		return 0, err
	}
	loc := ownerLocation(ctx, db, userID)
	var extra []BalanceEvent
	var total int64
	for _, step := range steps {
		merged := append([]BalanceEvent{}, bals...)
		merged = append(merged, extra...)
		sort.Slice(merged, func(i, j int) bool { return merged[i].At.Before(merged[j].At) })
		calc := InterestCents(opened, step.From, step.To, initial, merged, rates, loc)
		total += calc
		noon := time.Date(step.To.Year(), step.To.Month(), step.To.Day(), 12, 0, 0, 0, loc)
		extra = append(extra, BalanceEvent{At: noon, Delta: calc})
	}
	return total, nil
}

func PostManual(ctx context.Context, db *sql.DB, userID, walletID, from, to string, override *int64, cal *Calendar) (PostResult, error) {
	fromT, err := time.Parse("2006-01-02", from)
	if err != nil {
		return PostResult{}, ErrBadPeriod
	}
	toT, err := time.Parse("2006-01-02", to)
	if err != nil || toT.Before(fromT) {
		return PostResult{}, ErrBadPeriod
	}
	row, err := sqlcdb.New(db).GetDeposit(ctx, walletID)
	if errors.Is(err, sql.ErrNoRows) {
		return PostResult{}, ErrNotDeposit
	}
	if err != nil {
		return PostResult{}, err
	}
	if !row.InterestRate.Valid || row.InterestRate.Float64 <= 0 {
		return PostResult{}, ErrNoInterest
	}
	if from < row.OpenedOn {
		return PostResult{}, ErrBeforeOpen
	}
	steps := manualSteps(row, fromT, toT, cal)
	if len(steps) == 0 {
		return PostResult{}, ErrBadPeriod
	}
	if override != nil && len(steps) > 1 {
		return PostResult{}, ErrBadPeriod
	}
	q := sqlcdb.New(db)
	for _, step := range steps {
		n, err := q.CountOverlappingDepositAccruals(ctx, sqlcdb.CountOverlappingDepositAccrualsParams{
			WalletID: walletID, PeriodFrom: step.From.Format("2006-01-02"), PeriodTo: step.To.Format("2006-01-02"),
		})
		if err != nil {
			return PostResult{}, err
		}
		if n > 0 {
			return PostResult{}, ErrOverlap
		}
	}
	var totalPosted, totalCalc int64
	var lastID, lastFrom, lastTo string
	for _, step := range steps {
		res, err := postOneStep(ctx, db, userID, walletID, row, step, override)
		if err != nil {
			return PostResult{}, err
		}
		totalPosted += res.Amount
		totalCalc += res.Calculated
		lastID = res.TransactionID
		lastFrom = res.PeriodFrom
		lastTo = res.PeriodTo
	}
	if len(steps) > 1 {
		lastFrom = from
		lastTo = to
	}
	return PostResult{Amount: totalPosted, Calculated: totalCalc, TransactionID: lastID, PeriodFrom: lastFrom, PeriodTo: lastTo}, nil
}

func manualSteps(row sqlcdb.Deposit, from, to time.Time, cal *Calendar) []Step {
	opened, err := time.Parse("2006-01-02", row.OpenedOn)
	if err != nil {
		return nil
	}
	period := PeriodDay
	if row.InterestPeriod != nil && *row.InterestPeriod != "" {
		period = *row.InterestPeriod
	}
	anchor := AnchorOpened
	if row.InterestAnchor != nil && *row.InterestAnchor != "" {
		anchor = *row.InterestAnchor
	}
	return StepsInRange(opened, from, to, period, anchor, cal)
}

func postOneStep(ctx context.Context, db *sql.DB, userID, walletID string, row sqlcdb.Deposit, step Step, override *int64) (PostResult, error) {
	from := step.From.Format("2006-01-02")
	to := step.To.Format("2006-01-02")
	wal, err := sqlcdb.New(db).GetDepositWallet(ctx, walletID)
	if err != nil {
		return PostResult{}, err
	}
	calc, err := amountFor(ctx, db, walletID, userID, wal.InitialBalance, row.OpenedOn, step.From, step.To)
	if err != nil {
		return PostResult{}, err
	}
	posted := calc
	if override != nil {
		posted = *override
	}
	// Less than one minor unit is not an operation. The step stays open, so a
	// later top-up can still make it large enough to post.
	if posted < 1 {
		return PostResult{Amount: 0, Calculated: calc, PeriodFrom: from, PeriodTo: to}, nil
	}
	txID, err := insertInterestTx(ctx, db, userID, walletID, posted, step.To, deref(row.InterestTimeLocal, "08:00"))
	if err != nil {
		return PostResult{}, err
	}
	if err := sqlcdb.New(db).InsertDepositAccrual(ctx, sqlcdb.InsertDepositAccrualParams{
		ID: uuid.NewString(), WalletID: walletID, TransactionID: &txID,
		PeriodFrom: from, PeriodTo: to, CalculatedAmount: calc, PostedAmount: posted,
		Skipped: false, CreatedAt: time.Now().UTC().Format(time.RFC3339),
	}); err != nil {
		return PostResult{}, err
	}
	return PostResult{Amount: posted, Calculated: calc, TransactionID: txID, PeriodFrom: from, PeriodTo: to}, nil
}

func RunDue(ctx context.Context, db *sql.DB, userID, timezone string, now time.Time, cal *Calendar) error {
	loc, err := time.LoadLocation(timezone)
	if err != nil {
		loc = time.UTC
	}
	local := now.In(loc)
	rows, err := sqlcdb.New(db).ListActiveInterestDeposits(ctx)
	if err != nil {
		return err
	}
	for _, row := range rows {
		if row.UserID != userID || row.InterestPeriod == nil {
			continue
		}
		opened, err := time.ParseInLocation("2006-01-02", row.OpenedOn, loc)
		if err != nil {
			continue
		}
		anchor := AnchorOpened
		if row.InterestAnchor != nil && *row.InterestAnchor != "" {
			anchor = *row.InterestAnchor
		}
		hhmm := deref(row.InterestTimeLocal, "08:00")
		today := dateOnlyIn(local)
		if !stepReady(today, hhmm, local) {
			continue
		}
		steps := DueSteps(opened, today, *row.InterestPeriod, anchor, cal)
		if len(steps) == 0 {
			continue
		}
		step := steps[len(steps)-1]
		if step.To.Format("2006-01-02") != today.Format("2006-01-02") {
			continue
		}
		fromS := step.From.Format("2006-01-02")
		toS := step.To.Format("2006-01-02")
		n, err := sqlcdb.New(db).CountCoveredDepositAccruals(ctx, sqlcdb.CountCoveredDepositAccrualsParams{
			WalletID: row.WalletID, PeriodFrom: fromS, PeriodTo: toS,
		})
		if err != nil || n > 0 {
			continue
		}
		if _, err := PostManual(ctx, db, userID, row.WalletID, fromS, toS, nil, cal); err != nil && !errors.Is(err, ErrOverlap) {
			return err
		}
	}
	return nil
}

func parseHHMM(hhmm string) (hour, minute int, ok bool) {
	t, err := time.Parse("15:04", strings.TrimSpace(hhmm))
	if err != nil {
		return 0, 0, false
	}
	return t.Hour(), t.Minute(), true
}

func stepReady(day time.Time, hhmm string, now time.Time) bool {
	h, m, ok := parseHHMM(hhmm)
	if !ok {
		return !now.Before(day)
	}
	at := time.Date(day.Year(), day.Month(), day.Day(), h, m, 0, 0, now.Location())
	return !now.Before(at)
}

func dateOnlyIn(t time.Time) time.Time {
	y, m, d := t.Date()
	return time.Date(y, m, d, 0, 0, 0, 0, t.Location())
}

func amountFor(ctx context.Context, db *sql.DB, walletID, userID string, initial int64, openedOn string, from, to time.Time) (int64, error) {
	bals, rates, err := interestInputs(ctx, db, walletID)
	if err != nil {
		return 0, err
	}
	opened, err := time.Parse("2006-01-02", openedOn)
	if err != nil {
		return 0, ErrBadPeriod
	}
	return InterestCents(opened, from, to, initial, bals, rates, ownerLocation(ctx, db, userID)), nil
}

func ownerLocation(ctx context.Context, db *sql.DB, userID string) *time.Location {
	if tz, err := sqlcdb.New(db).GetUserTimezone(ctx, userID); err == nil && tz != "" {
		if loaded, err := time.LoadLocation(tz); err == nil {
			return loaded
		}
	}
	return time.UTC
}

func interestInputs(ctx context.Context, db *sql.DB, walletID string) ([]BalanceEvent, []RateSpan, error) {
	q := sqlcdb.New(db)
	events, err := q.ListDepositBalanceEvents(ctx, walletID)
	if err != nil {
		return nil, nil, err
	}
	var bals []BalanceEvent
	for _, ev := range events {
		at, err := time.ParseInLocation(time_util.Layout, ev.TransactionDate, time.UTC)
		if err != nil {
			at, _ = time.Parse("2006-01-02", ev.TransactionDate[:min(10, len(ev.TransactionDate))])
		}
		delta := ev.Amount
		switch ev.Type {
		case "expense":
			delta = -ev.Amount
		case "transfer":
			out := true
			if ev.TransferGroupID != nil {
				created, err := q.TransferGroupOutCreatedAt(ctx, ev.TransferGroupID)
				if err == nil && ev.CreatedAt != created {
					out = false
				}
			}
			if out {
				delta = -ev.Amount
			}
		}
		bals = append(bals, BalanceEvent{At: at, Delta: delta})
	}
	hist, err := q.ListDepositRateHistory(ctx, walletID)
	if err != nil {
		return nil, nil, err
	}
	var rates []RateSpan
	for _, h := range hist {
		fromDay, err := time.Parse("2006-01-02", h.EffectiveFrom)
		if err != nil {
			continue
		}
		rates = append(rates, RateSpan{From: fromDay, Rate: h.InterestRate})
	}
	return bals, rates, nil
}

func interestInstant(ctx context.Context, db *sql.DB, userID string, day time.Time, hhmm string) time.Time {
	loc := time.UTC
	if tz, err := sqlcdb.New(db).GetUserTimezone(ctx, userID); err == nil && tz != "" {
		if loaded, err := time.LoadLocation(tz); err == nil {
			loc = loaded
		}
	}
	h, m, ok := parseHHMM(hhmm)
	if !ok {
		h, m = 8, 0
	}
	return time.Date(day.Year(), day.Month(), day.Day(), h, m, 0, 0, loc)
}

func insertInterestTx(ctx context.Context, db *sql.DB, userID, walletID string, amount int64, day time.Time, hhmm string) (string, error) {
	if err := category_seed.EnsureInterestCategory(ctx, db, userID); err != nil {
		return "", err
	}
	cat, err := sqlcdb.New(db).GetCategoryByNameAndType(ctx, sqlcdb.GetCategoryByNameAndTypeParams{
		UserID: userID, Name: InterestCategoryName, Type: "income",
	})
	if err != nil {
		return "", err
	}
	when := interestInstant(ctx, db, userID, day, hhmm)
	id := uuid.NewString()
	now := time.Now().UTC().Format(time.RFC3339)
	desc := "Проценты"
	if err := sqlcdb.New(db).InsertTransaction(ctx, sqlcdb.InsertTransactionParams{
		ID: id, UserID: userID, WalletID: walletID, Type: "income", Kind: "manual",
		Amount: amount, Description: &desc, CategoryID: &cat.ID,
		TransactionDate: time_util.FormatUTC(when), AffectsBalance: true,
		CreatedAt: now, UpdatedAt: now,
	}); err != nil {
		return "", err
	}
	if err := wallet_balance.Refresh(ctx, db, userID, walletID); err != nil {
		return "", err
	}
	return id, nil
}

func RestoreImported(ctx context.Context, db *sql.DB, walletID, txID, from, to string, posted, calculated int64) error {
	if _, err := sqlcdb.New(db).GetDeposit(ctx, walletID); err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return nil
		}
		return err
	}
	if from == "" || to == "" {
		return nil
	}
	n, err := sqlcdb.New(db).CountOverlappingDepositAccruals(ctx, sqlcdb.CountOverlappingDepositAccrualsParams{
		WalletID: walletID, PeriodFrom: from, PeriodTo: to,
	})
	if err != nil {
		return err
	}
	if n > 0 {
		return nil
	}
	if calculated <= 0 {
		calculated = posted
	}
	return sqlcdb.New(db).InsertDepositAccrual(ctx, sqlcdb.InsertDepositAccrualParams{
		ID: uuid.NewString(), WalletID: walletID, TransactionID: &txID,
		PeriodFrom: from, PeriodTo: to, CalculatedAmount: calculated, PostedAmount: posted,
		Skipped: false, CreatedAt: time.Now().UTC().Format(time.RFC3339),
	})
}

func nullRate(v *float64) sql.NullFloat64 {
	if v == nil {
		return sql.NullFloat64{}
	}
	return sql.NullFloat64{Float64: *v, Valid: true}
}

func deref(p *string, fallback string) string {
	if p == nil || strings.TrimSpace(*p) == "" {
		return fallback
	}
	return *p
}
