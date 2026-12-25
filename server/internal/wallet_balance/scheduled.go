package wallet_balance

import (
	"context"
	"database/sql"
	"encoding/json"
	"time"

	sqlcdb "github.com/kai-zer-ru/buhgalter/internal/db/sqlc"
	"github.com/kai-zer-ru/buhgalter/internal/schedule"
	"github.com/kai-zer-ru/buhgalter/internal/time_util"
)

const maxScheduledOccurrences = 64

type ScheduledEffects struct {
	Deltas          map[string]int64
	HasSubscription map[string]struct{}
	HasRecurring    map[string]struct{}
	HasCredit       map[string]struct{}
}

func ScheduledEffectsByUser(ctx context.Context, db *sql.DB, userID, tz string, now time.Time) (ScheduledEffects, error) {
	out := ScheduledEffects{
		Deltas:          make(map[string]int64),
		HasSubscription: make(map[string]struct{}),
		HasRecurring:    make(map[string]struct{}),
		HasCredit:       make(map[string]struct{}),
	}
	monthStart, monthEnd, err := time_util.MonthBoundsUTC(tz, now)
	if err != nil {
		return out, err
	}
	monthStartT, err := time_util.ParseUTC(monthStart)
	if err != nil {
		return out, err
	}
	monthEndT, err := time_util.ParseUTC(monthEnd)
	if err != nil {
		return out, err
	}

	q := queries(db)

	subs, err := q.ListActiveSubscriptionsForForecast(ctx, sqlcdb.ListActiveSubscriptionsForForecastParams{
		UserID: userID, NextRunAt: monthEnd,
	})
	if err != nil {
		return out, err
	}
	for _, s := range subs {
		in := schedule.Input{
			Period:     s.Period,
			Weekday:    s.Weekday,
			DayOfMonth: s.DayOfMonth,
			StartDate:  parseScheduleStart(s.StartDate),
			TimeLocal:  s.TimeLocal,
		}
		sum, err := sumSubscriptionCharges(in, tz, s.NextRunAt, s.UpcomingRunAts, s.Amount, monthStartT, monthEndT)
		if err != nil {
			continue
		}
		if sum == 0 {
			continue
		}
		out.Deltas[s.WalletID] -= sum
		out.HasSubscription[s.WalletID] = struct{}{}
	}

	recs, err := q.ListActiveRecurringForForecast(ctx, sqlcdb.ListActiveRecurringForForecastParams{
		UserID: userID, NextRunAt: monthEnd,
	})
	if err != nil {
		return out, err
	}
	for _, r := range recs {
		sum, err := sumScheduleCharges(schedule.Input{
			Period:     r.Period,
			Weekday:    r.Weekday,
			DayOfMonth: r.DayOfMonth,
			StartDate:  parseScheduleStart(r.StartDate),
			TimeLocal:  r.TimeLocal,
		}, tz, r.NextRunAt, r.Amount, monthStartT, monthEndT, false)
		if err != nil {
			continue
		}
		if sum == 0 {
			continue
		}
		switch r.Type {
		case "income":
			out.Deltas[r.WalletID] += sum
		default:
			out.Deltas[r.WalletID] -= sum
		}
		out.HasRecurring[r.WalletID] = struct{}{}
	}

	pays, err := q.CreditPaymentsUnappliedScheduledInMonth(ctx, sqlcdb.CreditPaymentsUnappliedScheduledInMonthParams{
		UserID: userID, PaymentDate: monthStart, PaymentDate_2: monthEnd,
	})
	if err != nil {
		return out, err
	}
	for _, p := range pays {
		if p.Amount <= 0 {
			continue
		}
		out.Deltas[p.DebitWalletID] -= p.Amount
		out.HasCredit[p.DebitWalletID] = struct{}{}
	}

	return out, nil
}

func parseScheduleStart(v string) time.Time {
	t, err := time_util.ParseUTC(v)
	if err != nil {
		return time.Time{}
	}
	return t
}

func inForecastMonth(t, monthStart, monthEnd time.Time) bool {
	return !t.Before(monthStart) && !t.After(monthEnd)
}

func sumSubscriptionCharges(
	in schedule.Input,
	tz, nextRunAt, upcomingJSON string,
	amount int64,
	monthStart, monthEnd time.Time,
) (int64, error) {
	if amount <= 0 {
		return 0, nil
	}
	if err := schedule.ValidatePeriodFields(in, true); err != nil {
		return 0, err
	}
	queue := decodeUpcomingJSON(upcomingJSON)
	if len(queue) == 0 {
		return sumScheduleCharges(in, tz, nextRunAt, amount, monthStart, monthEnd, true)
	}
	var total int64
	var prev, last time.Time
	beyondMonth := false
	for _, raw := range queue {
		t, err := time_util.ParseUTC(raw)
		if err != nil {
			continue
		}
		if t.After(monthEnd) {
			beyondMonth = true
			break
		}
		if inForecastMonth(t, monthStart, monthEnd) {
			total += amount
		}
		if !last.IsZero() {
			prev = last
		}
		last = t
	}
	if last.IsZero() {
		return total, nil
	}
	// Next stored date is already next month: do not invent another run from time_local/TZ.
	if beyondMonth {
		return total, nil
	}
	// Continue past stored queue (e.g. weekly within month) via learned interval or period.
	t := last
	useDelta := !prev.IsZero() && last.After(prev)
	delta := last.Sub(prev)
	for i := 0; i < maxScheduledOccurrences; i++ {
		var nextT time.Time
		if useDelta {
			nextT = t.Add(delta)
		} else {
			nextStr, err := schedule.NextRunAt(in, tz, t.Add(time.Second))
			if err != nil {
				return total, err
			}
			nextT, err = time_util.ParseUTC(nextStr)
			if err != nil {
				return total, err
			}
			if !nextT.After(t) {
				break
			}
		}
		if nextT.After(monthEnd) {
			break
		}
		if inForecastMonth(nextT, monthStart, monthEnd) {
			total += amount
		}
		t = nextT
	}
	return total, nil
}

func decodeUpcomingJSON(raw string) []string {
	if raw == "" || raw == "[]" {
		return nil
	}
	var dates []string
	if err := json.Unmarshal([]byte(raw), &dates); err != nil || len(dates) == 0 {
		return nil
	}
	return dates
}

func sumScheduleCharges(
	in schedule.Input,
	tz, nextRunAt string,
	amount int64,
	monthStart, monthEnd time.Time,
	allowExtended bool,
) (int64, error) {
	if amount <= 0 {
		return 0, nil
	}
	if err := schedule.ValidatePeriodFields(in, allowExtended); err != nil {
		return 0, err
	}
	t, err := time_util.ParseUTC(nextRunAt)
	if err != nil {
		return 0, err
	}
	var total int64
	for range maxScheduledOccurrences {
		if t.After(monthEnd) {
			break
		}
		if inForecastMonth(t, monthStart, monthEnd) {
			total += amount
		}
		nextStr, err := schedule.NextRunAt(in, tz, t.Add(time.Second))
		if err != nil {
			return total, err
		}
		nextT, err := time_util.ParseUTC(nextStr)
		if err != nil {
			return total, err
		}
		if !nextT.After(t) {
			break
		}
		t = nextT
	}
	return total, nil
}
