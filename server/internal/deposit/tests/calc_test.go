package deposit_test

import (
	"testing"
	"time"

	"github.com/kai-zer-ru/buhgalter/internal/deposit"
)

func TestInterestCentsDaily(t *testing.T) {
	loc := time.UTC
	day := time.Date(2026, 1, 15, 0, 0, 0, 0, loc)
	got := deposit.InterestCents(day, day, day, 100_00, nil, []deposit.RateSpan{{From: day, Rate: 36.5}}, time.UTC)
	// 100 * 0.365 / 365 = 0.1 rub = 10 cents
	if got != 10 {
		t.Fatalf("got %d want 10", got)
	}
}

func TestInterestBelowOneMinorUnitIsZero(t *testing.T) {
	day := time.Date(2026, 1, 15, 0, 0, 0, 0, time.UTC)
	rates := []deposit.RateSpan{{From: day, Rate: 1}}
	// 1 minor unit * 1% / 365 is far below 1.
	if got := deposit.InterestCents(day, day, day, 1, nil, rates, time.UTC); got != 0 {
		t.Fatalf("sub-unit %d", got)
	}
	// 21 900 * 1% / 365 = 0.6 → half up to 1, the smallest amount we keep.
	if got := deposit.InterestCents(day, day, day, 21_900, nil, rates, time.UTC); got != 1 {
		t.Fatalf("one unit %d", got)
	}
}

func TestInterestStartsDayAfterFunding(t *testing.T) {
	day := time.Date(2026, 12, 13, 0, 0, 0, 0, time.UTC)
	funded := day.Add(15 * time.Hour)
	events := []deposit.BalanceEvent{{At: funded, Delta: 190000_00}}
	rates := []deposit.RateSpan{{From: day, Rate: 15.5}}
	if got := deposit.InterestCents(day, day, day, 0, events, rates, time.UTC); got != 0 {
		t.Fatalf("funding day %d", got)
	}
	next := day.AddDate(0, 0, 1)
	if got := deposit.InterestCents(day, next, next, 0, events, rates, time.UTC); got <= 0 {
		t.Fatalf("day after funding %d", got)
	}
}

func TestInterestUsesLocalMidnightNotAccrualHour(t *testing.T) {
	loc, err := time.LoadLocation("Asia/Irkutsk")
	if err != nil {
		t.Fatal(err)
	}
	day := time.Date(2026, 12, 14, 0, 0, 0, 0, time.UTC)
	// 02:00 local is after midnight, so this day still uses the previous balance.
	early := time.Date(2026, 12, 14, 2, 0, 0, 0, loc)
	events := []deposit.BalanceEvent{{At: early, Delta: 190000_00}}
	rates := []deposit.RateSpan{{From: day.AddDate(0, 0, -1), Rate: 15.5}}
	if got := deposit.InterestCents(day, day, day, 0, events, rates, loc); got != 0 {
		t.Fatalf("after local midnight %d", got)
	}
	next := day.AddDate(0, 0, 1)
	if got := deposit.InterestCents(day, next, next, 0, events, rates, loc); got <= 0 {
		t.Fatalf("next local midnight %d", got)
	}
}

func TestInterestCarriesRemainderToNextDay(t *testing.T) {
	opened := time.Date(2026, 12, 13, 0, 0, 0, 0, time.UTC)
	day14 := opened.AddDate(0, 0, 1)
	day15 := opened.AddDate(0, 0, 2)
	day16 := opened.AddDate(0, 0, 3)
	rates := []deposit.RateSpan{{From: opened, Rate: 15.5}}
	// Same balances as the Максим deposit: 190 000.00, then each posted day.
	events := []deposit.BalanceEvent{
		{At: opened.Add(15 * time.Hour), Delta: 190000_00},
		{At: day14.Add(8 * time.Hour), Delta: 8068},
		{At: day15.Add(8 * time.Hour), Delta: 8072},
	}
	if got := deposit.InterestCents(opened, day14, day14, 0, events, rates, time.UTC); got != 8068 {
		t.Fatalf("14 Dec %d want 8068", got)
	}
	if got := deposit.InterestCents(opened, day15, day15, 0, events, rates, time.UTC); got != 8072 {
		t.Fatalf("15 Dec %d want 8072", got)
	}
	// 80.753471 + leftover 0.004125 → 80.76. Independent half-up would stay 80.75.
	if got := deposit.InterestCents(opened, day16, day16, 0, events, rates, time.UTC); got != 8076 {
		t.Fatalf("16 Dec %d want 8076", got)
	}
}

func TestDueStepsWorkDayRollsNonWorking(t *testing.T) {
	cal := deposit.NewCalendar("")
	opened := time.Date(2026, 1, 9, 0, 0, 0, 0, time.UTC) // Friday, working in 2026 calendar? Jan 9 is in non-working list? Jan non-working 1-11, so 9 is non-working.
	today := time.Date(2026, 1, 12, 0, 0, 0, 0, time.UTC)
	steps := deposit.DueSteps(opened, today, deposit.PeriodWorkDay, deposit.AnchorOpened, cal)
	if len(steps) != 1 || steps[0].To.Day() != 12 {
		t.Fatalf("steps %+v", steps)
	}
	if steps[0].From.Day() != 9 {
		t.Fatalf("from %v", steps[0].From)
	}
}

func TestStepsInRangeDailyIsOneStepPerDay(t *testing.T) {
	opened := time.Date(2026, 12, 13, 0, 0, 0, 0, time.UTC)
	from := opened
	to := time.Date(2026, 12, 16, 0, 0, 0, 0, time.UTC)
	steps := deposit.StepsInRange(opened, from, to, deposit.PeriodDay, deposit.AnchorOpened, nil)
	if len(steps) != 4 {
		t.Fatalf("steps %d %+v", len(steps), steps)
	}
	for i, step := range steps {
		day := opened.AddDate(0, 0, i)
		if !step.From.Equal(day) || !step.To.Equal(day) {
			t.Fatalf("step %d %+v", i, step)
		}
	}
}
