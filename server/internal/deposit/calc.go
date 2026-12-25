package deposit

import (
	"math"
	"time"
)

const (
	PeriodDay     = "day"
	PeriodWorkDay = "work_day"
	PeriodWeek    = "week"
	PeriodMonth   = "month"
	PeriodYear    = "year"

	AnchorOpened   = "opened_on"
	AnchorCalendar = "calendar"
)

type Step struct {
	From time.Time
	To   time.Time
}

type BalanceEvent struct {
	At    time.Time
	Delta int64
}

func YearDays(day time.Time) float64 {
	if isLeap(day.Year()) {
		return 366
	}
	return 365
}

func isLeap(year int) bool {
	return year%4 == 0 && (year%100 != 0 || year%400 == 0)
}

func dateOnly(t time.Time) time.Time {
	y, m, d := t.Date()
	return time.Date(y, m, d, 0, 0, 0, 0, t.Location())
}

func addMonthsClamped(t time.Time, months int) time.Time {
	y, m, d := t.Date()
	target := time.Date(y, m+time.Month(months), 1, 0, 0, 0, 0, t.Location())
	last := target.AddDate(0, 1, -1).Day()
	if d > last {
		d = last
	}
	return time.Date(target.Year(), target.Month(), d, 0, 0, 0, 0, t.Location())
}

func nextYearDate(t time.Time) time.Time {
	y, m, d := t.Date()
	next := time.Date(y+1, m, 1, 0, 0, 0, 0, t.Location())
	last := next.AddDate(0, 1, -1).Day()
	if d > last {
		d = last
	}
	return time.Date(next.Year(), next.Month(), d, 0, 0, 0, 0, t.Location())
}

// DueSteps returns closed steps from opened through today (inclusive of the close date).
func DueSteps(opened, today time.Time, period, anchor string, cal *Calendar) []Step {
	opened = dateOnly(opened)
	today = dateOnly(today)
	if today.Before(opened) {
		return nil
	}
	var steps []Step
	switch period {
	case PeriodDay:
		for d := opened; !d.After(today); d = d.AddDate(0, 0, 1) {
			steps = append(steps, Step{From: d, To: d})
		}
	case PeriodWorkDay:
		cursor := opened
		var pendingFrom time.Time
		for !cursor.After(today) {
			if cal == nil || cal.Working(cursor) {
				from := cursor
				if !pendingFrom.IsZero() {
					from = pendingFrom
				}
				steps = append(steps, Step{From: from, To: cursor})
				pendingFrom = time.Time{}
			} else if pendingFrom.IsZero() {
				pendingFrom = cursor
			}
			cursor = cursor.AddDate(0, 0, 1)
		}
	case PeriodWeek:
		end := opened.AddDate(0, 0, 6)
		for !end.After(today) {
			steps = append(steps, Step{From: end.AddDate(0, 0, -6), To: end})
			end = end.AddDate(0, 0, 7)
		}
	case PeriodMonth:
		steps = periodSteps(opened, today, true, anchor)
	case PeriodYear:
		steps = periodSteps(opened, today, false, anchor)
	}
	return steps
}

// StepsInRange splits [from, to] into the same steps the scheduler would post.
// A tail that has not reached its close date stays one incomplete step.
func StepsInRange(opened, from, to time.Time, period, anchor string, cal *Calendar) []Step {
	opened = dateOnly(opened)
	from = dateOnly(from)
	to = dateOnly(to)
	if from.Before(opened) || to.Before(from) {
		return nil
	}
	closed := DueSteps(opened, to, period, anchor, cal)
	var out []Step
	lastTo := opened.AddDate(0, 0, -1)
	for _, s := range closed {
		if s.To.Before(from) {
			lastTo = s.To
			continue
		}
		start := s.From
		if start.Before(from) {
			start = from
		}
		end := s.To
		if end.After(to) {
			end = to
		}
		if end.Before(start) {
			continue
		}
		out = append(out, Step{From: start, To: end})
		if s.To.After(lastTo) {
			lastTo = s.To
		}
	}
	tail := lastTo.AddDate(0, 0, 1)
	if tail.Before(from) {
		tail = from
	}
	if !tail.After(to) {
		out = append(out, Step{From: tail, To: to})
	}
	return out
}

func periodSteps(opened, today time.Time, monthly bool, anchor string) []Step {
	var steps []Step
	if anchor == AnchorCalendar {
		next := time.Date(opened.Year(), opened.Month(), 1, 0, 0, 0, 0, opened.Location())
		if monthly {
			if !opened.After(next) && opened.Equal(next) {
				next = next.AddDate(0, 1, 0)
			} else if !opened.Before(next) {
				next = next.AddDate(0, 1, 0)
			}
		} else {
			next = time.Date(opened.Year()+1, time.January, 1, 0, 0, 0, 0, opened.Location())
			if opened.Month() == time.January && opened.Day() == 1 {
				next = time.Date(opened.Year()+1, time.January, 1, 0, 0, 0, 0, opened.Location())
			}
		}
		from := opened
		for !next.After(today) {
			steps = append(steps, Step{From: from, To: next})
			from = next.AddDate(0, 0, 1)
			if monthly {
				next = next.AddDate(0, 1, 0)
			} else {
				next = next.AddDate(1, 0, 0)
			}
		}
		return steps
	}
	var end time.Time
	if monthly {
		end = addMonthsClamped(opened, 1)
	} else {
		end = nextYearDate(opened)
	}
	from := opened
	for !end.After(today) {
		steps = append(steps, Step{From: from, To: end})
		from = end.AddDate(0, 0, 1)
		if monthly {
			end = addMonthsClamped(end, 1)
		} else {
			end = nextYearDate(end)
		}
	}
	return steps
}

type RateSpan struct {
	From time.Time
	Rate float64
}

// InterestCents sums daily interest over [from, to] inclusive. Each day is
// rounded half up to the wallet's minor unit, and the leftover fraction carries
// to the next day, including days before from (replayed from opened). A result
// below 1 is 0: that step is not stored. A day's interest uses the balance at
// 00:00 of that calendar day in loc: money that arrived later, including the
// funding transfer and the accrual itself, starts earning the next day.
// loc nil means UTC.
func InterestCents(opened, from, to time.Time, initial int64, events []BalanceEvent, rates []RateSpan, loc *time.Location) int64 {
	if loc == nil {
		loc = time.UTC
	}
	opened = dateOnly(opened)
	from = dateOnly(from)
	to = dateOnly(to)
	if to.Before(from) {
		return 0
	}
	if opened.After(from) {
		opened = from
	}
	rem := 0.0
	var posted int64
	for d := opened; !d.After(to); d = d.AddDate(0, 0, 1) {
		total := dailyInterest(initial, events, rates, d, loc) + rem
		rounded := int64(math.Floor(total + 0.5))
		if rounded < 1 {
			rem = total
			rounded = 0
		} else {
			rem = total - float64(rounded)
		}
		if !d.Before(from) {
			posted += rounded
		}
	}
	if posted < 1 {
		return 0
	}
	return posted
}

func dailyInterest(initial int64, events []BalanceEvent, rates []RateSpan, day time.Time, loc *time.Location) float64 {
	bal := balanceOn(initial, events, day, loc)
	rate := rateOn(rates, day)
	if rate <= 0 || bal <= 0 {
		return 0
	}
	return float64(bal) * (rate / 100) / YearDays(day)
}

func balanceOn(initial int64, events []BalanceEvent, day time.Time, loc *time.Location) int64 {
	cutoff := time.Date(day.Year(), day.Month(), day.Day(), 0, 0, 0, 0, loc)
	bal := initial
	for _, ev := range events {
		if !ev.At.Before(cutoff) {
			break
		}
		bal += ev.Delta
	}
	return bal
}

func rateOn(rates []RateSpan, day time.Time) float64 {
	var rate float64
	for _, r := range rates {
		if r.From.After(day) {
			break
		}
		rate = r.Rate
	}
	return rate
}
