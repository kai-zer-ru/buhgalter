package budget

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/google/uuid"
	sqlcdb "github.com/kai-zer-ru/buhgalter/internal/db/sqlc"
	"github.com/kai-zer-ru/buhgalter/internal/money"
	"github.com/kai-zer-ru/buhgalter/internal/time_util"
)

const (
	ScopeCategory    = "category"
	ScopeSubcategory = "subcategory"
	ScopeAllExpense  = "all_expense"
)

const (
	StatusOK       = "ok"
	StatusWarning  = "warning"
	StatusExceeded = "exceeded"
)

var (
	ErrNotFound          = errors.New("budget not found")
	ErrDuplicateActive   = errors.New("active budget already exists for this scope")
	ErrInvalidScope      = errors.New("invalid budget scope")
	ErrInvalidAmount     = errors.New("invalid budget amount")
	ErrInvalidMonth      = errors.New("invalid month")
	ErrInvalidCategory   = errors.New("invalid category")
	ErrInvalidSub        = errors.New("invalid subcategory")
	ErrInvalidWallet     = errors.New("invalid wallet")
	ErrWalletArchived    = errors.New("wallet archived")
	ErrInvalidCurrency   = errors.New("invalid currency")
	ErrCurrencyImmutable = errors.New("budget currency cannot be changed")
	ErrCurrencyMismatch  = money.ErrCurrencyMismatch
)

type Budget struct {
	ID              string  `json:"id"`
	OwnerUserID     string  `json:"-"`
	Name            string  `json:"name"`
	Scope           string  `json:"scope"`
	CategoryID      *string `json:"category_id"`
	CategoryName    *string `json:"category_name,omitempty"`
	CategoryIcon    *string `json:"category_icon,omitempty"`
	SubcategoryID   *string `json:"subcategory_id"`
	SubcategoryName *string `json:"subcategory_name,omitempty"`
	Amount          int64   `json:"amount"`
	AmountDisplay   string  `json:"amount_display"`
	WalletID        *string `json:"wallet_id"`
	WalletName      *string `json:"wallet_name,omitempty"`
	Currency        string  `json:"currency"`
	Month           string  `json:"month"`
	CopyForward     bool    `json:"copy_forward"`
	AlertAtPercent  int64   `json:"alert_at_percent"`
	IsActive        bool    `json:"is_active"`
	Period          *Period `json:"period,omitempty"`
	CreatedAt       string  `json:"created_at"`
	UpdatedAt       string  `json:"updated_at"`
}

type Period struct {
	PeriodStart    string `json:"period_start"`
	PlannedAmount  int64  `json:"planned_amount"`
	PlannedDisplay string `json:"planned_display"`
	RolloverAmount int64  `json:"rollover_amount"`
}

type SummaryItem struct {
	ID                     string  `json:"id"`
	Name                   string  `json:"name"`
	Currency               string  `json:"currency"`
	Scope                  string  `json:"scope"`
	CategoryID             *string `json:"category_id"`
	CategoryName           *string `json:"category_name,omitempty"`
	CategoryIcon           *string `json:"category_icon,omitempty"`
	SubcategoryID          *string `json:"subcategory_id"`
	SubcategoryName        *string `json:"subcategory_name,omitempty"`
	WalletID               *string `json:"wallet_id"`
	WalletName             *string `json:"wallet_name,omitempty"`
	Planned                int64   `json:"planned"`
	PlannedDisplay         string  `json:"planned_display"`
	Spent                  int64   `json:"spent"`
	SpentDisplay           string  `json:"spent_display"`
	Remaining              int64   `json:"remaining"`
	RemainingDisplay       string  `json:"remaining_display"`
	Percent                int     `json:"percent"`
	Status                 string  `json:"status"`
	AlertAtPercent         int64   `json:"alert_at_percent"`
	IsActive               bool    `json:"is_active"`
	CopyForward            bool    `json:"copy_forward"`
	ChildrenPlanned        int64   `json:"children_planned,omitempty"`
	ChildrenPlannedDisplay string  `json:"children_planned_display,omitempty"`
	ChildrenSpent          int64   `json:"children_spent,omitempty"`
	ChildrenSpentDisplay   string  `json:"children_spent_display,omitempty"`
}

type SummaryResult struct {
	Items               []SummaryItem `json:"items"`
	Month               string        `json:"month"`
	CanCopyFromPrevious bool          `json:"can_copy_from_previous"`
	AvailableCurrencies []string      `json:"available_currencies"`
}

type Input struct {
	Name           string
	Scope          string
	CategoryID     *string
	SubcategoryID  *string
	Amount         int64
	WalletID       *string
	Month          string
	CopyForward    bool
	AlertAtPercent int64
	IsActive       bool
	// Currency is optional on create ("" = wallet currency, else profile currency).
	// On update a different value is rejected; "" keeps the stored currency.
	Currency string
	// SkipCopyForward keeps a direct insert from also writing month+1.
	// Native import already has every month in the file.
	SkipCopyForward bool
}

func queries(db sqlcdb.DBTX) *sqlcdb.Queries { return sqlcdb.New(db) }

func List(ctx context.Context, db *sql.DB, userID, month string) ([]Budget, error) {
	return ListForOwners(ctx, db, []string{userID}, month)
}

func ListForOwners(ctx context.Context, db *sql.DB, ownerIDs []string, month string) ([]Budget, error) {
	if len(ownerIDs) == 0 {
		return []Budget{}, nil
	}
	userID := ownerIDs[0]
	month, err := resolveMonth(ctx, db, userID, month)
	if err != nil {
		return nil, err
	}
	rows, err := listBudgetRowsForOwners(ctx, db, ownerIDs, month)
	if err != nil {
		return nil, err
	}
	tz, err := userTimezone(ctx, db, userID)
	if err != nil {
		return nil, err
	}
	year, mon, err := parseMonth(month)
	if err != nil {
		return nil, ErrInvalidMonth
	}
	periodStart, _, err := monthBoundsExclusive(tz, year, mon)
	if err != nil {
		return nil, err
	}
	out := make([]Budget, 0, len(rows))
	for _, row := range rows {
		b := budgetFromListRow(row)
		period, err := ensurePeriod(ctx, db, row.ID, periodStart, row.Amount)
		if err != nil {
			return nil, err
		}
		b.Period = &period
		out = append(out, b)
	}
	return out, nil
}

func Get(ctx context.Context, db *sql.DB, userID, id string) (Budget, error) {
	return GetForOwners(ctx, db, []string{userID}, id)
}

func GetForOwners(ctx context.Context, db *sql.DB, ownerIDs []string, id string) (Budget, error) {
	if len(ownerIDs) == 0 {
		return Budget{}, ErrNotFound
	}
	row, err := queries(db).GetBudgetByID(ctx, sqlcdb.GetBudgetByIDParams{ID: id, OwnerIds: ownerIDs})
	if errors.Is(err, sql.ErrNoRows) {
		return Budget{}, ErrNotFound
	}
	if err != nil {
		return Budget{}, err
	}
	return budgetFromGetRow(row), nil
}

func Create(ctx context.Context, db *sql.DB, userID string, in Input) (Budget, error) {
	return insertBudget(ctx, db, userID, in)
}

func Update(ctx context.Context, db *sql.DB, userID, id string, in Input, month string) (Budget, error) {
	existing, err := Get(ctx, db, userID, id)
	if err != nil {
		return Budget{}, err
	}
	in.Month = existing.Month
	if c := money.Normalize(in.Currency); c != "" {
		if !money.Valid(c) {
			return Budget{}, ErrInvalidCurrency
		}
		if c != existing.Currency {
			return Budget{}, ErrCurrencyImmutable
		}
	}
	in.Currency = existing.Currency
	in, err = resolveScopeRefs(ctx, db, userID, in)
	if err != nil {
		return Budget{}, err
	}
	if err := validateInput(ctx, db, userID, in); err != nil {
		return Budget{}, err
	}
	if err := checkActiveUniqueness(ctx, db, userID, in, id); err != nil {
		return Budget{}, err
	}
	tx, err := db.BeginTx(ctx, nil)
	if err != nil {
		return Budget{}, err
	}
	defer func() { _ = tx.Rollback() }()
	now := time_util.FormatUTC(time_util.NowUTC())
	n, err := queries(tx).UpdateBudget(ctx, sqlcdb.UpdateBudgetParams{
		Name:           in.Name,
		Scope:          in.Scope,
		CategoryID:     in.CategoryID,
		SubcategoryID:  in.SubcategoryID,
		Amount:         in.Amount,
		WalletID:       in.WalletID,
		CopyForward:    in.CopyForward,
		AlertAtPercent: in.AlertAtPercent,
		IsActive:       in.IsActive,
		UpdatedAt:      now,
		ID:             id,
		UserID:         userID,
	})
	if isUniqueConstraintError(err) {
		return Budget{}, ErrDuplicateActive
	}
	if err != nil {
		return Budget{}, err
	}
	if n == 0 {
		return Budget{}, ErrNotFound
	}
	if month != "" && existing.Amount != in.Amount {
		if err := setPeriodPlanned(ctx, tx, userID, id, month, in.Amount); err != nil {
			return Budget{}, err
		}
	}
	if !in.SkipCopyForward {
		if err := copyForwardOnSave(ctx, tx, userID, in); err != nil {
			return Budget{}, err
		}
	}
	if err := tx.Commit(); err != nil {
		return Budget{}, err
	}
	return Get(ctx, db, userID, id)
}

func Delete(ctx context.Context, db *sql.DB, userID, id string) error {
	n, err := queries(db).DeleteBudget(ctx, sqlcdb.DeleteBudgetParams{ID: id, UserID: userID})
	if err != nil {
		return err
	}
	if n == 0 {
		return ErrNotFound
	}
	return nil
}

func Summary(ctx context.Context, db *sql.DB, userID, month string) (SummaryResult, error) {
	return SummaryForOwners(ctx, db, userID, []string{userID}, month)
}

func SummaryForOwners(ctx context.Context, db *sql.DB, tzUserID string, ownerIDs []string, month string) (SummaryResult, error) {
	month, err := resolveMonth(ctx, db, tzUserID, month)
	if err != nil {
		return SummaryResult{}, err
	}
	canCopy, err := canCopyFromPrevious(ctx, db, tzUserID, month)
	if err != nil {
		return SummaryResult{}, err
	}
	tz, err := userTimezone(ctx, db, tzUserID)
	if err != nil {
		return SummaryResult{}, err
	}
	year, mon, err := parseMonth(month)
	if err != nil {
		return SummaryResult{}, ErrInvalidMonth
	}
	periodStart, periodEnd, err := monthBoundsExclusive(tz, year, mon)
	if err != nil {
		return SummaryResult{}, err
	}
	rows, err := listBudgetRowsForOwners(ctx, db, ownerIDs, month)
	if err != nil {
		return SummaryResult{}, err
	}
	out := make([]SummaryItem, 0)
	for _, row := range rows {
		if !row.IsActive {
			continue
		}
		period, err := ensurePeriod(ctx, db, row.ID, periodStart, row.Amount)
		if err != nil {
			return SummaryResult{}, err
		}
		spent, err := spentForBudget(ctx, db, row.UserID, row.Scope, row.CategoryID, row.SubcategoryID, row.WalletID, periodStart, periodEnd, row.Currency)
		if err != nil {
			return SummaryResult{}, err
		}
		planned := period.PlannedAmount
		percent, status := computeStatus(spent, planned, row.AlertAtPercent)
		remaining := planned - spent
		out = append(out, SummaryItem{
			ID:               row.ID,
			Name:             row.Name,
			Currency:         money.ProfileOrDefault(row.Currency),
			Scope:            row.Scope,
			CategoryID:       row.CategoryID,
			CategoryName:     row.CategoryName,
			CategoryIcon:     row.CategoryIcon,
			SubcategoryID:    row.SubcategoryID,
			SubcategoryName:  row.SubcategoryName,
			WalletID:         row.WalletID,
			WalletName:       row.WalletName,
			Planned:          planned,
			PlannedDisplay:   money.FormatRubles(planned),
			Spent:            spent,
			SpentDisplay:     money.FormatRubles(spent),
			Remaining:        remaining,
			RemainingDisplay: money.FormatRubles(remaining),
			Percent:          percent,
			Status:           status,
			AlertAtPercent:   row.AlertAtPercent,
			IsActive:         true,
			CopyForward:      row.CopyForward,
		})
	}
	out = enrichAndSortSummary(out)
	return SummaryResult{Items: out, Month: month, CanCopyFromPrevious: canCopy}, nil
}

func setPeriodPlanned(ctx context.Context, db sqlcdb.DBTX, userID, budgetID, month string, amount int64) error {
	tz, err := userTimezone(ctx, db, userID)
	if err != nil {
		return err
	}
	year, mon, err := parseMonth(month)
	if err != nil {
		return ErrInvalidMonth
	}
	periodStart, _, err := monthBoundsExclusive(tz, year, mon)
	if err != nil {
		return err
	}
	if _, err := ensurePeriod(ctx, db, budgetID, periodStart, amount); err != nil {
		return err
	}
	now := time_util.FormatUTC(time_util.NowUTC())
	_, err = queries(db).UpdateBudgetPeriodPlannedAmount(ctx, sqlcdb.UpdateBudgetPeriodPlannedAmountParams{
		PlannedAmount: amount,
		UpdatedAt:     now,
		BudgetID:      budgetID,
		PeriodStart:   periodStart,
	})
	return err
}

func ensurePeriod(ctx context.Context, db sqlcdb.DBTX, budgetID, periodStart string, planned int64) (Period, error) {
	row, err := queries(db).GetBudgetPeriod(ctx, sqlcdb.GetBudgetPeriodParams{
		BudgetID: budgetID, PeriodStart: periodStart,
	})
	if err == nil {
		return Period{
			PeriodStart:    row.PeriodStart,
			PlannedAmount:  row.PlannedAmount,
			PlannedDisplay: money.FormatRubles(row.PlannedAmount),
			RolloverAmount: row.RolloverAmount,
		}, nil
	}
	if !errors.Is(err, sql.ErrNoRows) {
		return Period{}, err
	}
	id := uuid.NewString()
	now := time_util.FormatUTC(time_util.NowUTC())
	if err := queries(db).InsertBudgetPeriod(ctx, sqlcdb.InsertBudgetPeriodParams{
		ID:             id,
		BudgetID:       budgetID,
		PeriodStart:    periodStart,
		PlannedAmount:  planned,
		RolloverAmount: 0,
		CreatedAt:      now,
		UpdatedAt:      now,
	}); err != nil {
		if isUniqueConstraintError(err) {
			row, err := queries(db).GetBudgetPeriod(ctx, sqlcdb.GetBudgetPeriodParams{
				BudgetID: budgetID, PeriodStart: periodStart,
			})
			if err != nil {
				return Period{}, err
			}
			return Period{
				PeriodStart:    row.PeriodStart,
				PlannedAmount:  row.PlannedAmount,
				PlannedDisplay: money.FormatRubles(row.PlannedAmount),
				RolloverAmount: row.RolloverAmount,
			}, nil
		}
		return Period{}, err
	}
	return Period{
		PeriodStart:    periodStart,
		PlannedAmount:  planned,
		PlannedDisplay: money.FormatRubles(planned),
		RolloverAmount: 0,
	}, nil
}

func ComputeStatus(spent, planned, alertAt int64) (int, string) {
	return computeStatus(spent, planned, alertAt)
}

func computeStatus(spent, planned, alertAt int64) (int, string) {
	if planned <= 0 {
		return 0, StatusOK
	}
	percent := int(spent * 100 / planned)
	if spent > planned {
		return percent, StatusExceeded
	}
	if alertAt > 0 && int64(percent) >= alertAt {
		return percent, StatusWarning
	}
	return percent, StatusOK
}

func validateInput(ctx context.Context, db sqlcdb.DBTX, userID string, in Input) error {
	if in.Name == "" {
		return fmt.Errorf("name required")
	}
	if in.Amount <= 0 {
		return ErrInvalidAmount
	}
	if in.AlertAtPercent < 0 || in.AlertAtPercent > 100 {
		return fmt.Errorf("invalid alert_at_percent")
	}
	switch in.Scope {
	case ScopeCategory, ScopeSubcategory, ScopeAllExpense:
	default:
		return ErrInvalidScope
	}
	if in.Scope == ScopeCategory {
		if in.CategoryID == nil || *in.CategoryID == "" {
			return ErrInvalidCategory
		}
		if err := validateExpenseCategory(ctx, db, userID, *in.CategoryID); err != nil {
			return err
		}
	}
	if in.Scope == ScopeSubcategory {
		if in.SubcategoryID == nil || *in.SubcategoryID == "" {
			return ErrInvalidSub
		}
		sub, err := queries(db).GetSubcategoryByID(ctx, sqlcdb.GetSubcategoryByIDParams{
			ID: *in.SubcategoryID, OwnerIds: []string{userID},
		})
		if errors.Is(err, sql.ErrNoRows) {
			return ErrInvalidSub
		}
		if err != nil {
			return err
		}
		if err := validateExpenseCategory(ctx, db, userID, sub.CategoryID); err != nil {
			return err
		}
	}
	if in.WalletID != nil && *in.WalletID != "" {
		acc, err := queries(db).GetWalletByID(ctx, sqlcdb.GetWalletByIDParams{ID: *in.WalletID, OwnerIds: []string{userID}})
		if errors.Is(err, sql.ErrNoRows) {
			return ErrInvalidWallet
		}
		if err != nil {
			return err
		}
		if acc.Status != "active" {
			return ErrWalletArchived
		}
		if in.Currency != "" && acc.Currency != in.Currency {
			return ErrCurrencyMismatch
		}
	}
	return nil
}

func resolveCurrency(ctx context.Context, db sqlcdb.DBTX, userID string, in Input) (Input, error) {
	if c := money.Normalize(in.Currency); c != "" {
		if !money.Valid(c) {
			return Input{}, ErrInvalidCurrency
		}
		in.Currency = c
		return in, nil
	}
	if in.WalletID != nil && *in.WalletID != "" {
		acc, err := queries(db).GetWalletByID(ctx, sqlcdb.GetWalletByIDParams{ID: *in.WalletID, OwnerIds: []string{userID}})
		if errors.Is(err, sql.ErrNoRows) {
			return Input{}, ErrInvalidWallet
		}
		if err != nil {
			return Input{}, err
		}
		in.Currency = acc.Currency
		return in, nil
	}
	row, err := queries(db).GetUserFormatting(ctx, userID)
	if err != nil {
		return Input{}, err
	}
	in.Currency = money.Normalize(row.Currency)
	if !money.Valid(in.Currency) {
		in.Currency = money.DefaultCurrency
	}
	return in, nil
}

func resolveScopeRefs(ctx context.Context, db sqlcdb.DBTX, userID string, in Input) (Input, error) {
	if in.Scope != ScopeSubcategory {
		return in, nil
	}
	if in.SubcategoryID == nil || *in.SubcategoryID == "" {
		return Input{}, ErrInvalidSub
	}
	sub, err := queries(db).GetSubcategoryByID(ctx, sqlcdb.GetSubcategoryByIDParams{
		ID: *in.SubcategoryID, OwnerIds: []string{userID},
	})
	if errors.Is(err, sql.ErrNoRows) {
		return Input{}, ErrInvalidSub
	}
	if err != nil {
		return Input{}, err
	}
	catID := sub.CategoryID
	in.CategoryID = &catID
	return in, nil
}

func validateExpenseCategory(ctx context.Context, db sqlcdb.DBTX, userID, categoryID string) error {
	cat, err := queries(db).GetCategoryByID(ctx, sqlcdb.GetCategoryByIDParams{
		ID: categoryID, OwnerIds: []string{userID},
	})
	if errors.Is(err, sql.ErrNoRows) {
		return ErrInvalidCategory
	}
	if err != nil {
		return err
	}
	if cat.Type != "expense" {
		return ErrInvalidCategory
	}
	return nil
}

func checkActiveUniqueness(ctx context.Context, db sqlcdb.DBTX, userID string, in Input, excludeID string) error {
	if !in.IsActive {
		return nil
	}
	exclude := ""
	if excludeID != "" {
		exclude = excludeID
	}
	cnt, err := queries(db).CountActiveBudgetConflict(ctx, sqlcdb.CountActiveBudgetConflictParams{
		UserID:        userID,
		Scope:         in.Scope,
		CategoryID:    in.CategoryID,
		SubcategoryID: in.SubcategoryID,
		Month:         in.Month,
		Currency:      in.Currency,
		ExcludeID:     exclude,
	})
	if err != nil {
		return err
	}
	if cnt > 0 {
		return ErrDuplicateActive
	}
	return nil
}

func isUniqueConstraintError(err error) bool {
	return err != nil && strings.Contains(err.Error(), "duplicate key value violates unique constraint")
}

func userTimezone(ctx context.Context, db sqlcdb.DBTX, userID string) (string, error) {
	tz, err := queries(db).GetUserTimezone(ctx, userID)
	if err != nil {
		return "", err
	}
	if tz == "" {
		return "UTC", nil
	}
	return tz, nil
}

func budgetFromListRow(row sqlcdb.ListBudgetsByUserRow) Budget {
	return Budget{
		ID:              row.ID,
		OwnerUserID:     row.UserID,
		Name:            row.Name,
		Scope:           row.Scope,
		CategoryID:      row.CategoryID,
		CategoryName:    row.CategoryName,
		CategoryIcon:    row.CategoryIcon,
		SubcategoryID:   row.SubcategoryID,
		SubcategoryName: row.SubcategoryName,
		Amount:          row.Amount,
		AmountDisplay:   money.FormatRubles(row.Amount),
		WalletID:        row.WalletID,
		WalletName:      row.WalletName,
		Currency:        row.Currency,
		Month:           row.Month,
		CopyForward:     row.CopyForward,
		AlertAtPercent:  row.AlertAtPercent,
		IsActive:        row.IsActive,
		CreatedAt:       row.CreatedAt,
		UpdatedAt:       row.UpdatedAt,
	}
}

func budgetFromGetRow(row sqlcdb.GetBudgetByIDRow) Budget {
	return Budget{
		ID:              row.ID,
		OwnerUserID:     row.UserID,
		Name:            row.Name,
		Scope:           row.Scope,
		CategoryID:      row.CategoryID,
		CategoryName:    row.CategoryName,
		CategoryIcon:    row.CategoryIcon,
		SubcategoryID:   row.SubcategoryID,
		SubcategoryName: row.SubcategoryName,
		Amount:          row.Amount,
		AmountDisplay:   money.FormatRubles(row.Amount),
		WalletID:        row.WalletID,
		WalletName:      row.WalletName,
		Currency:        row.Currency,
		Month:           row.Month,
		CopyForward:     row.CopyForward,
		AlertAtPercent:  row.AlertAtPercent,
		IsActive:        row.IsActive,
		CreatedAt:       row.CreatedAt,
		UpdatedAt:       row.UpdatedAt,
	}
}

func MonthBounds(ctx context.Context, db *sql.DB, userID, month string) (start, endExclusive string, err error) {
	tz, err := userTimezone(ctx, db, userID)
	if err != nil {
		return "", "", err
	}
	year, mon, err := parseMonth(month)
	if err != nil {
		return "", "", ErrInvalidMonth
	}
	return monthBoundsExclusive(tz, year, mon)
}

func CurrentMonthQuery(ctx context.Context, db *sql.DB, userID string) (string, error) {
	return currentMonth(ctx, db, userID)
}

func currentMonth(ctx context.Context, db sqlcdb.DBTX, userID string) (string, error) {
	tz, err := userTimezone(ctx, db, userID)
	if err != nil {
		return "", err
	}
	loc, err := time.LoadLocation(tz)
	if err != nil {
		return "", err
	}
	now := time_util.NowUTC().In(loc)
	return monthQueryValue(now.Year(), now.Month()), nil
}
