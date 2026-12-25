package scheduler

import (
	"context"
	"database/sql"
	"log/slog"
	"sync"
	"time"

	"github.com/kai-zer-ru/buhgalter/internal/budget"
	"github.com/kai-zer-ru/buhgalter/internal/credit"
	sqlcdb "github.com/kai-zer-ru/buhgalter/internal/db/sqlc"
	"github.com/kai-zer-ru/buhgalter/internal/deposit"
	"github.com/kai-zer-ru/buhgalter/internal/features"
	"github.com/kai-zer-ru/buhgalter/internal/realtime"
	"github.com/kai-zer-ru/buhgalter/internal/recurring"
	"github.com/kai-zer-ru/buhgalter/internal/subscription"
	"github.com/kai-zer-ru/buhgalter/internal/time_util"
	"github.com/kai-zer-ru/buhgalter/internal/transaction"
)

type CreditRunner struct {
	DB     *sql.DB
	Audit  func(action, userID, login, ip string, details map[string]any) error
	Logger *slog.Logger
}

type Scheduler struct {
	Credit              *CreditRunner
	Recurring           *RecurringRunner
	Subscription        *SubscriptionRunner
	Future              *FutureRunner
	Budget              *BudgetRunner
	Deposit             *DepositRunner
	Logger              *slog.Logger
	stop                chan struct{}
	mu                  sync.Mutex
	CreditLastRun       map[string]string
	RecurringLastRun    map[string]string
	SubscriptionLastRun map[string]string
	budgetCopyLastRun   map[string]string
}

type BudgetRunner struct {
	DB *sql.DB
}

type DepositRunner struct {
	DB       *sql.DB
	Logger   *slog.Logger
	Calendar *deposit.Calendar
}

type RecurringRunner struct {
	DB     *sql.DB
	Logger *slog.Logger
}

type SubscriptionRunner struct {
	DB     *sql.DB
	Logger *slog.Logger
}

type FutureRunner struct {
	DB     *sql.DB
	Logger *slog.Logger
}

func New(creditRunner *CreditRunner, recurringRunner *RecurringRunner, subscriptionRunner *SubscriptionRunner, futureRunner *FutureRunner, logger *slog.Logger) *Scheduler {
	return &Scheduler{
		Credit:              creditRunner,
		Recurring:           recurringRunner,
		Subscription:        subscriptionRunner,
		Future:              futureRunner,
		Logger:              logger,
		stop:                make(chan struct{}),
		CreditLastRun:       make(map[string]string),
		RecurringLastRun:    make(map[string]string),
		SubscriptionLastRun: make(map[string]string),
		budgetCopyLastRun:   make(map[string]string),
	}
}

func (s *Scheduler) Start() {
	go s.loop()
}

func (s *Scheduler) Stop() {
	close(s.stop)
}

func (s *Scheduler) loop() {
	ticker := time.NewTicker(time.Minute)
	defer ticker.Stop()
	if s.Future != nil {
		s.runFutureActivation()
	}
	s.RunBudgetCopyForward(time.Now())
	if s.Deposit != nil {
		s.RunDepositInterest(time.Now())
	}
	for {
		select {
		case <-s.stop:
			return
		case now := <-ticker.C:
			if s.Credit != nil {
				s.RunCreditPayments(now)
			}
			if s.Recurring != nil {
				s.RunRecurring(now)
			}
			if s.Subscription != nil {
				s.RunSubscriptions(now)
			}
			if s.Future != nil {
				s.runFutureActivation()
			}
			s.RunBudgetCopyForward(now)
			if s.Deposit != nil {
				s.RunDepositInterest(now)
			}
		}
	}
}

func (s *Scheduler) tryClaim(last map[string]string, userID, dateKey string) bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	if last[userID] == dateKey {
		return false
	}
	last[userID] = dateKey
	return true
}

func (s *Scheduler) unclaim(last map[string]string, userID, dateKey string) {
	s.mu.Lock()
	if last[userID] == dateKey {
		delete(last, userID)
	}
	s.mu.Unlock()
}

func (s *Scheduler) RunCreditPayments(now time.Time) {
	ctx := context.Background()
	if enabled, err := features.IsEnabled(ctx, s.Credit.DB, features.Credits); err != nil || !enabled {
		return
	}
	users, err := sqlcdb.New(s.Credit.DB).ListUsersWithTimezone(ctx)
	if err != nil {
		s.Logger.Error("credit scheduler: list users", "err", err)
		return
	}
	for _, u := range users {
		tz := u.Timezone
		if tz == "" {
			tz = "Europe/Moscow"
		}
		loc, err := time.LoadLocation(tz)
		if err != nil {
			continue
		}
		local := now.In(loc)
		dateKey := local.Format("2006-01-02 15:04")
		if !s.tryClaim(s.CreditLastRun, u.ID, dateKey) {
			continue
		}

		cutoff, err := endOfTodayUTC(tz, now)
		if err != nil {
			s.unclaim(s.CreditLastRun, u.ID, dateKey)
			continue
		}
		applied, err := credit.ApplyDuePayments(ctx, s.Credit.DB, u.ID, cutoff, local.Format("15:04"))
		if err != nil {
			s.unclaim(s.CreditLastRun, u.ID, dateKey)
			s.Logger.Error("credit auto-payment failed", "user_id", u.ID, "err", err)
			continue
		}
		if applied > 0 {
			s.Logger.Info("credit auto-payments applied", "user_id", u.ID, "count", applied)
			realtime.NotifyOwnerDataChanged(ctx, s.Credit.DB, u.ID)
			if s.Credit.Audit != nil {
				_ = s.Credit.Audit("credit.auto_payment", u.ID, "", "", map[string]any{"count": applied})
			}
		}
	}
}

func (s *Scheduler) RunRecurring(now time.Time) {
	ctx := context.Background()
	if enabled, err := features.IsEnabled(ctx, s.Recurring.DB, features.Recurring); err != nil || !enabled {
		return
	}
	users, err := sqlcdb.New(s.Recurring.DB).ListUsersWithTimezone(ctx)
	if err != nil {
		s.Logger.Error("recurring scheduler: list users", "err", err)
		return
	}
	for _, u := range users {
		tz := u.Timezone
		if tz == "" {
			tz = "Europe/Moscow"
		}
		loc, err := time.LoadLocation(tz)
		if err != nil {
			continue
		}
		local := now.In(loc)
		dateKey := local.Format("2006-01-02 15:04")
		if !s.tryClaim(s.RecurringLastRun, u.ID, dateKey) {
			continue
		}
		applied, err := recurring.ApplyDue(ctx, s.Recurring.DB, u.ID, now.UTC(), tz)
		if err != nil {
			s.unclaim(s.RecurringLastRun, u.ID, dateKey)
			s.Logger.Error("recurring scheduler failed", "user_id", u.ID, "err", err)
			continue
		}
		if applied > 0 {
			s.Logger.Info("recurring operations applied", "user_id", u.ID, "count", applied)
			realtime.NotifyOwnerDataChanged(ctx, s.Recurring.DB, u.ID)
		}
	}
}

func (s *Scheduler) RunSubscriptions(now time.Time) {
	ctx := context.Background()
	if enabled, err := features.IsEnabled(ctx, s.Subscription.DB, features.Subscriptions); err != nil || !enabled {
		return
	}
	users, err := sqlcdb.New(s.Subscription.DB).ListUsersWithTimezone(ctx)
	if err != nil {
		s.Logger.Error("subscription scheduler: list users", "err", err)
		return
	}
	for _, u := range users {
		tz := u.Timezone
		if tz == "" {
			tz = "Europe/Moscow"
		}
		loc, err := time.LoadLocation(tz)
		if err != nil {
			continue
		}
		local := now.In(loc)
		dateKey := local.Format("2006-01-02 15:04")
		if !s.tryClaim(s.SubscriptionLastRun, u.ID, dateKey) {
			continue
		}
		applied, err := subscription.ApplyDue(ctx, s.Subscription.DB, u.ID, now.UTC(), tz)
		if err != nil {
			s.unclaim(s.SubscriptionLastRun, u.ID, dateKey)
			s.Logger.Error("subscription scheduler failed", "user_id", u.ID, "err", err)
			continue
		}
		if applied > 0 {
			s.Logger.Info("subscriptions applied", "user_id", u.ID, "count", applied)
			realtime.NotifyOwnerDataChanged(ctx, s.Subscription.DB, u.ID)
		}
	}
}

func (s *Scheduler) RunBudgetCopyForward(now time.Time) {
	if s.Budget == nil || s.Budget.DB == nil {
		return
	}
	ctx := context.Background()
	if enabled, err := features.IsEnabled(ctx, s.Budget.DB, features.Budget); err != nil || !enabled {
		return
	}
	users, err := sqlcdb.New(s.Budget.DB).ListUsersWithTimezone(ctx)
	if err != nil {
		if s.Logger != nil {
			s.Logger.Error("budget copy-forward: list users", "err", err)
		}
		return
	}
	for _, u := range users {
		tz := u.Timezone
		if tz == "" {
			tz = "UTC"
		}
		loc, err := time.LoadLocation(tz)
		if err != nil {
			continue
		}
		local := now.In(loc)
		if local.Day() != 1 {
			continue
		}
		dateKey := local.Format("2006-01-02")
		if !s.tryClaim(s.budgetCopyLastRun, u.ID, dateKey) {
			continue
		}
		n, err := budget.CopyMissingNextMonthOnDate(ctx, s.Budget.DB, u.ID, local)
		if n > 0 && s.Logger != nil {
			s.Logger.Info("budget copy-forward created", "user_id", u.ID, "count", n)
		}
		if err != nil {
			s.unclaim(s.budgetCopyLastRun, u.ID, dateKey)
			if s.Logger != nil {
				s.Logger.Error("budget copy-forward failed", "user_id", u.ID, "err", err)
			}
		}
	}
}

func (s *Scheduler) runFutureActivation() {
	ctx := context.Background()
	users, count, err := transaction.ActivateAllDueFutureTransactions(ctx, s.Future.DB)
	if err != nil {
		s.Logger.Error("future activation failed", "err", err)
		return
	}
	if users > 0 {
		s.Logger.Info("future transactions activated", "users", users, "count", count)
	}
}

func (s *Scheduler) RunDepositInterest(now time.Time) {
	ctx := context.Background()
	if enabled, err := features.IsEnabled(ctx, s.Deposit.DB, features.SavingsGoals); err != nil || !enabled {
		return
	}
	users, err := sqlcdb.New(s.Deposit.DB).ListUsersWithTimezone(ctx)
	if err != nil {
		if s.Deposit.Logger != nil {
			s.Deposit.Logger.Error("deposit scheduler: list users", "err", err)
		}
		return
	}
	cal := s.Deposit.Calendar
	if cal == nil {
		cal = deposit.DefaultCalendar()
	}
	for _, u := range users {
		tz := u.Timezone
		if tz == "" {
			tz = "Europe/Moscow"
		}
		if err := deposit.RunDue(ctx, s.Deposit.DB, u.ID, tz, now, cal); err != nil && s.Deposit.Logger != nil {
			s.Deposit.Logger.Error("deposit interest failed", "user_id", u.ID, "err", err)
		}
	}
	_ = deposit.CheckGoals(ctx, s.Deposit.DB, now)
}

func endOfTodayUTC(tz string, now time.Time) (string, error) {
	loc, err := time.LoadLocation(tz)
	if err != nil {
		return "", err
	}
	inTZ := now.In(loc)
	year, month, day := inTZ.Date()
	end := time.Date(year, month, day, 23, 59, 59, 0, loc).UTC()
	return time_util.FormatUTC(end), nil
}
