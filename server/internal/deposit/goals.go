package deposit

import (
	"context"
	"database/sql"
	"strconv"
	"time"

	sqlcdb "github.com/kai-zer-ru/buhgalter/internal/db/sqlc"
	"github.com/kai-zer-ru/buhgalter/internal/features"
	"github.com/kai-zer-ru/buhgalter/internal/money"
	"github.com/kai-zer-ru/buhgalter/internal/notify"
)

const (
	maskNear    = 1
	maskReached = 2
	maskSoon    = 4
	maskPassed  = 8
)

func CheckGoals(ctx context.Context, db *sql.DB, now time.Time) error {
	if enabled, err := features.IsEnabled(ctx, db, features.SavingsGoals); err != nil || !enabled {
		return err
	}
	if enabled, err := features.IsEnabled(ctx, db, features.Notifications); err != nil || !enabled {
		return err
	}
	rows, err := sqlcdb.New(db).ListActiveGoalDeposits(ctx)
	if err != nil {
		return err
	}
	for _, row := range rows {
		if err := checkOneGoal(ctx, db, row, now); err != nil {
			return err
		}
	}
	return nil
}

func checkOneGoal(ctx context.Context, db *sql.DB, row sqlcdb.ListActiveGoalDepositsRow, now time.Time) error {
	q := sqlcdb.New(db)
	if err := q.EnsureNotificationSettings(ctx, row.UserID); err != nil {
		return err
	}
	settings, err := q.GetNotificationSettings(ctx, row.UserID)
	if err != nil || !settings.TriggerSavings || row.TargetAmount == nil {
		return err
	}
	target := *row.TargetAmount
	bal := row.CurrentBalance
	mask := row.GoalNotifiedMask
	alert := int64(90)
	if row.AlertAtPercent != nil {
		alert = *row.AlertAtPercent
	}
	locale, _, _, err := notify.UserFormatting(ctx, db, row.UserID)
	if err != nil {
		return err
	}
	url := notify.ResolveExternalURL(ctx, db)
	templates, _ := q.ListNotificationTemplates(ctx, row.UserID)
	custom := notify.ToTemplateMap(templates)
	base := notify.FormatData{
		"name":       row.Name,
		"balance":    money.FormatRubles(bal),
		"target":     money.FormatRubles(target),
		"wallet_url": notify.WalletURLPlaceholderValue(url, locale, row.WalletID),
	}
	send := func(trigger, dedup string, data notify.FormatData) {
		text, err := notify.Format(trigger, locale, custom[trigger], data)
		if err != nil {
			return
		}
		notify.Deliver(ctx, db, settings, row.UserID, trigger, row.WalletID, dedup, text, data)
	}
	if bal >= target && mask&maskReached == 0 {
		send(notify.TriggerSavingsReached, "reached", base)
		mask |= maskReached | maskNear
	} else if alert > 0 && bal*100 >= target*alert && mask&maskNear == 0 && bal < target {
		data := notify.FormatData{}
		for k, v := range base {
			data[k] = v
		}
		pct := int64(0)
		if target > 0 {
			pct = bal * 100 / target
		}
		data["percent"] = strconv.FormatInt(pct, 10)
		send(notify.TriggerSavingsNear, "near", data)
		mask |= maskNear
	}
	if row.TargetDate != nil && *row.TargetDate != "" && bal < target {
		due, err := time.Parse("2006-01-02", *row.TargetDate)
		if err == nil {
			today := time.Date(now.Year(), now.Month(), now.Day(), 0, 0, 0, 0, time.UTC)
			days := int(due.Sub(today).Hours() / 24)
			data := notify.FormatData{}
			for k, v := range base {
				data[k] = v
			}
			data["due_date"] = *row.TargetDate
			data["days"] = strconv.Itoa(days)
			if days < 0 && mask&maskPassed == 0 {
				send(notify.TriggerSavingsDeadlinePassed, "passed", data)
				mask |= maskPassed
			} else if days >= 0 && int64(days) <= settings.SavingsDeadlineDaysBefore && mask&maskSoon == 0 {
				send(notify.TriggerSavingsDeadlineSoon, "soon", data)
				mask |= maskSoon
			}
		}
	}
	if mask != row.GoalNotifiedMask {
		return q.SetDepositGoalNotifiedMask(ctx, sqlcdb.SetDepositGoalNotifiedMaskParams{
			GoalNotifiedMask: mask, UpdatedAt: time.Now().UTC().Format(time.RFC3339), WalletID: row.WalletID,
		})
	}
	return nil
}
