package credit_test

import (
	"testing"
	"time"

	"github.com/kai-zer-ru/buhgalter/internal/credit"
	"github.com/kai-zer-ru/buhgalter/internal/time_util"
)

func TestGenerateAutoScheduleEqualParts(t *testing.T) {
	issue, _ := time_util.ParseUTC("2024-01-15 00:00:00")
	entries, err := credit.GenerateAutoSchedule(120000, 12, 10000, credit.IntervalMonth, issue, 0, credit.CreditKindConsumer)
	if err != nil {
		t.Fatal(err)
	}
	if len(entries) != 12 {
		t.Fatalf("expected 12 entries, got %d", len(entries))
	}
	var sum int64
	for _, e := range entries {
		sum += e.Amount
	}
	if sum != 120000 {
		t.Fatalf("sum %d != principal", sum)
	}
}

func TestGenerateScheduleFromSeed(t *testing.T) {
	issue, _ := time_util.ParseUTC("2024-01-15 00:00:00")
	d1, _ := time_util.ParseUTC("2024-02-01 00:00:00")
	d2, _ := time_util.ParseUTC("2024-03-01 00:00:00")
	entries, err := credit.GenerateSchedule(credit.ScheduleInput{
		Principal:       100000,
		TermMonths:      5,
		MonthlyPayment:  20000,
		PaymentInterval: credit.IntervalMonth,
		IssueDate:       issue,
		InterestRate:    0,
		SeedPayments: []credit.ScheduleSeed{
			{PaymentDate: d1, Amount: 20000},
			{PaymentDate: d2, Amount: 20000},
		},
	})
	if err != nil {
		t.Fatal(err)
	}
	if len(entries) != 5 {
		t.Fatalf("expected 5, got %d", len(entries))
	}
	var sum int64
	for _, e := range entries {
		sum += e.Amount
	}
	if sum != 100000 {
		t.Fatalf("sum %d", sum)
	}
}

func TestGenerateScheduleWeekInterval(t *testing.T) {
	issue, _ := time_util.ParseUTC("2024-01-01 00:00:00")
	entries, err := credit.GenerateAutoSchedule(40000, 4, 10000, credit.IntervalWeek, issue, 0, credit.CreditKindConsumer)
	if err != nil {
		t.Fatal(err)
	}
	if len(entries) != 4 {
		t.Fatalf("expected 4, got %d", len(entries))
	}
	first, _ := time_util.ParseUTC(entries[0].PaymentDate)
	second, _ := time_util.ParseUTC(entries[1].PaymentDate)
	if second.Sub(first) != 7*24*time.Hour {
		t.Fatalf("expected 7 day step, got %v", second.Sub(first))
	}
}

func TestGenerateManualSchedule(t *testing.T) {
	d1, _ := time_util.ParseUTC("2024-02-01 00:00:00")
	d2, _ := time_util.ParseUTC("2024-03-15 00:00:00")
	d3, _ := time_util.ParseUTC("2024-05-01 00:00:00")
	entries, err := credit.GenerateSchedule(credit.ScheduleInput{
		Principal:       90000,
		TermMonths:      3,
		PaymentInterval: credit.IntervalManual,
		SeedPayments: []credit.ScheduleSeed{
			{PaymentDate: d1, Amount: 30000},
			{PaymentDate: d2, Amount: 30000},
			{PaymentDate: d3, Amount: 30000},
		},
	})
	if err != nil {
		t.Fatal(err)
	}
	if len(entries) != 3 {
		t.Fatalf("expected 3, got %d", len(entries))
	}
}

func TestGenerateManualScheduleAdjustsLast(t *testing.T) {
	d1, _ := time_util.ParseUTC("2024-02-01 00:00:00")
	d2, _ := time_util.ParseUTC("2024-03-15 00:00:00")
	d3, _ := time_util.ParseUTC("2024-05-01 00:00:00")
	entries, err := credit.GenerateSchedule(credit.ScheduleInput{
		Principal:       100000,
		TermMonths:      3,
		PaymentInterval: credit.IntervalManual,
		SeedPayments: []credit.ScheduleSeed{
			{PaymentDate: d1, Amount: 33333},
			{PaymentDate: d2, Amount: 33333},
			{PaymentDate: d3, Amount: 33333},
		},
	})
	if err != nil {
		t.Fatal(err)
	}
	if entries[2].Amount != 33334 {
		t.Fatalf("last payment want 33334, got %d", entries[2].Amount)
	}
	var sum int64
	for _, e := range entries {
		sum += e.Amount
	}
	if sum != 100000 {
		t.Fatalf("sum %d", sum)
	}
}

func TestGenerateScheduleFullSeedAdjustsLast(t *testing.T) {
	issue, _ := time_util.ParseUTC("2024-01-15 00:00:00")
	seeds := make([]credit.ScheduleSeed, 12)
	d, _ := time_util.ParseUTC("2024-02-01 00:00:00")
	for i := range seeds {
		seeds[i] = credit.ScheduleSeed{PaymentDate: d.AddDate(0, i, 0), Amount: 25000}
	}
	entries, err := credit.GenerateSchedule(credit.ScheduleInput{
		Principal:       300001,
		TermMonths:      12,
		MonthlyPayment:  25000,
		PaymentInterval: credit.IntervalMonth,
		IssueDate:       issue,
		InterestRate:    0,
		SeedPayments:    seeds,
	})
	if err != nil {
		t.Fatal(err)
	}
	if entries[11].Amount != 25001 {
		t.Fatalf("last payment want 25001, got %d", entries[11].Amount)
	}
}

func TestGenerateScheduleLastPaymentAdjustment(t *testing.T) {
	issue, _ := time_util.ParseUTC("2024-01-01 00:00:00")
	entries, err := credit.GenerateAutoSchedule(100001, 3, 33333, credit.IntervalMonth, issue, 0, credit.CreditKindConsumer)
	if err != nil {
		t.Fatal(err)
	}
	var sum int64
	for _, e := range entries {
		sum += e.Amount
	}
	if sum != 100001 {
		t.Fatalf("sum %d", sum)
	}
}

func TestGenerateAutoScheduleUsesCreditKind(t *testing.T) {
	issue, _ := time_util.ParseUTC("2024-01-15 00:00:00")
	principal := int64(5_000_000)
	term := 12
	rate := 12.0
	monthlyMortgage := credit.MonthlyPaymentMortgage(principal, rate, term, issue)
	mortgage, err := credit.GenerateAutoSchedule(principal, term, monthlyMortgage, credit.IntervalMonth, issue, rate, credit.CreditKindMortgage)
	if err != nil {
		t.Fatal(err)
	}
	monthlyConsumer := credit.MonthlyPayment(principal, rate, term)
	consumer, err := credit.GenerateAutoSchedule(principal, term, monthlyConsumer, credit.IntervalMonth, issue, rate, credit.CreditKindConsumer)
	if err != nil {
		t.Fatal(err)
	}
	if len(mortgage) != term || len(consumer) != term {
		t.Fatalf("len mortgage=%d consumer=%d want %d", len(mortgage), len(consumer), term)
	}
	if mortgage[term-1].Amount == consumer[term-1].Amount {
		t.Fatal("mortgage last payment should differ from consumer annuity")
	}
}

func TestGenerateScheduleAnnuityTermMonths(t *testing.T) {
	issue, _ := time_util.ParseUTC("2024-01-15 00:00:00")
	principal := int64(1_000_000)
	term := 36
	rate := 12.0
	monthly := credit.MonthlyPayment(principal, rate, term)
	entries, err := credit.GenerateSchedule(credit.ScheduleInput{
		Principal:       principal,
		TermMonths:      term,
		MonthlyPayment:  monthly,
		PaymentInterval: credit.IntervalMonth,
		IssueDate:       issue,
		InterestRate:    rate,
	})
	if err != nil {
		t.Fatal(err)
	}
	if len(entries) != term {
		t.Fatalf("expected %d entries, got %d", term, len(entries))
	}
	last := entries[len(entries)-1]
	for i, e := range entries[:len(entries)-1] {
		if e.Amount != monthly {
			t.Fatalf("payment %d: amount %d want %d", i+1, e.Amount, monthly)
		}
	}
	if last.Amount >= monthly {
		t.Fatalf("last payment %d should be less than regular %d", last.Amount, monthly)
	}
	if last.Amount <= 0 {
		t.Fatalf("last payment must be positive, got %d", last.Amount)
	}
}

// Alfa-Bank-style amortization: equal payments, last one clears remaining debt (smaller).
func TestGenerateScheduleAlfaBankExample(t *testing.T) {
	issue, _ := time_util.ParseUTC("2024-01-15 00:00:00")
	principal := int64(31_000_000) // 310 000 ₽
	term := 36
	// Rate from first payment in bank schedule (10002.30 ₽ interest on 310 000 ₽).
	rate := 10002.30 / 310000.0 * 12 * 100
	monthly := credit.MonthlyPayment(principal, rate, term)

	entries, err := credit.GenerateSchedule(credit.ScheduleInput{
		Principal:       principal,
		TermMonths:      term,
		MonthlyPayment:  monthly,
		PaymentInterval: credit.IntervalMonth,
		IssueDate:       issue,
		InterestRate:    rate,
	})
	if err != nil {
		t.Fatal(err)
	}
	if len(entries) != term {
		t.Fatalf("expected %d entries, got %d", term, len(entries))
	}
	for i := 0; i < term-1; i++ {
		if entries[i].Amount != monthly {
			t.Fatalf("payment %d: amount %d want %d", i+1, entries[i].Amount, monthly)
		}
	}
	last := entries[term-1]
	if last.Amount >= monthly {
		t.Fatalf("last payment %d should be less than regular %d", last.Amount, monthly)
	}
	if last.Amount <= 0 {
		t.Fatalf("last payment must be positive, got %d", last.Amount)
	}
	var sum int64
	for _, e := range entries {
		sum += e.Amount
	}
	if sum <= principal {
		t.Fatalf("total payments %d should exceed principal %d (includes interest)", sum, principal)
	}
}

func TestGenerateScheduleMortgageAutoPaymentLongTerm(t *testing.T) {
	issue, _ := time_util.ParseUTC("2021-01-01 00:00:00")
	principal := int64(3_595_550_000) // 35 955 500.00
	term := 360
	rate := 20.0
	monthly := credit.MonthlyPaymentMortgage(principal, rate, term, issue)

	entries, err := credit.GenerateSchedule(credit.ScheduleInput{
		Principal:       principal,
		TermMonths:      term,
		MonthlyPayment:  monthly,
		UserSetPayment:  false,
		PaymentInterval: credit.IntervalMonth,
		CreditKind:      credit.CreditKindMortgage,
		IssueDate:       issue,
		InterestRate:    rate,
	})
	if err != nil {
		t.Fatalf("unexpected error: %v (monthly=%d)", err, monthly)
	}
	if len(entries) != term {
		t.Fatalf("expected %d entries, got %d", term, len(entries))
	}
	last := entries[term-1]
	if last.Amount <= 0 {
		t.Fatalf("last payment must be positive, got %d", last.Amount)
	}
	for i, e := range entries {
		if e.Amount <= 0 {
			t.Fatalf("payment %d: non-positive amount %d", i+1, e.Amount)
		}
	}
	for i := 0; i < term-1; i++ {
		if entries[i].Amount != monthly {
			t.Fatalf("payment %d: amount %d want %d", i+1, entries[i].Amount, monthly)
		}
	}
}

func TestGenerateScheduleMortgageUserSetPaymentSameAsCalculated(t *testing.T) {
	issue, _ := time_util.ParseUTC("2021-01-01 00:00:00")
	principal := int64(3_595_550_000)
	term := 360
	rate := 20.0
	monthly := credit.MonthlyPaymentMortgage(principal, rate, term, issue)

	_, errAuto := credit.GenerateSchedule(credit.ScheduleInput{
		Principal: principal, TermMonths: term, MonthlyPayment: monthly, UserSetPayment: false,
		PaymentInterval: credit.IntervalMonth, CreditKind: credit.CreditKindMortgage, IssueDate: issue, InterestRate: rate,
	})
	if errAuto != nil {
		t.Fatalf("auto: %v", errAuto)
	}
	_, errUser := credit.GenerateSchedule(credit.ScheduleInput{
		Principal: principal, TermMonths: term, MonthlyPayment: monthly, UserSetPayment: true,
		PaymentInterval: credit.IntervalMonth, CreditKind: credit.CreditKindMortgage, IssueDate: issue, InterestRate: rate,
	})
	if errUser != nil {
		t.Fatalf("user-set same as calculated: %v", errUser)
	}

	// Whole-ruble truncation is a real override (same rule as installment), not "same as calculated".
	rounded := (monthly / 100) * 100
	result, err := credit.PreviewSchedule(credit.PreviewInput{
		Principal: principal, TermMonths: term, InterestRate: rate,
		PaymentInterval: credit.IntervalMonth, IssueDate: issue, CreditKind: credit.CreditKindMortgage,
		MonthlyPayment: &rounded,
	})
	if err != nil {
		t.Fatalf("preview rounded payment: %v", err)
	}
	if len(result.Schedule) != term {
		t.Fatalf("preview len %d, want %d", len(result.Schedule), term)
	}
	if result.CalculatedMonthly != monthly {
		t.Fatalf("calculated %d, want %d", result.CalculatedMonthly, monthly)
	}
	if !result.UserSetPayment {
		t.Fatal("expected user-set payment for whole-ruble truncation")
	}
	if result.EffectiveMonthly != rounded {
		t.Fatalf("effective monthly %d, want truncated %d", result.EffectiveMonthly, rounded)
	}
}

func TestGenerateScheduleMortgageUserSetBankPayment(t *testing.T) {
	issue, _ := time_util.ParseUTC("2021-01-01 00:00:00")
	principal := int64(3_595_550_000)
	term := 360
	rate := 20.0
	bankPayment := int64(61_074_247) // e.g. Sber contract payment
	entries, err := credit.GenerateSchedule(credit.ScheduleInput{
		Principal: principal, TermMonths: term, MonthlyPayment: bankPayment, UserSetPayment: true,
		PaymentInterval: credit.IntervalMonth, CreditKind: credit.CreditKindMortgage, IssueDate: issue, InterestRate: rate,
	})
	if err != nil {
		t.Fatalf("user-set bank payment: %v", err)
	}
	if len(entries) != term {
		t.Fatalf("expected %d entries, got %d", term, len(entries))
	}
	for i, e := range entries {
		if e.Amount <= 0 {
			t.Fatalf("payment %d: non-positive amount %d", i+1, e.Amount)
		}
	}
	for i := 0; i < term-1; i++ {
		if entries[i].Amount != bankPayment {
			t.Fatalf("payment %d: amount %d want %d", i+1, entries[i].Amount, bankPayment)
		}
	}
	if entries[term-1].Amount != bankPayment {
		t.Fatalf("last payment %d want bank payment %d", entries[term-1].Amount, bankPayment)
	}
}

func TestGenerateInstallmentFirstPaymentToday(t *testing.T) {
	issue, _ := time_util.ParseUTC("2024-01-15 00:00:00")
	entries, err := credit.GenerateSchedule(credit.ScheduleInput{
		Principal:         120_000,
		TermMonths:        12,
		MonthlyPayment:    10_000,
		PaymentInterval:   credit.IntervalMonth,
		IssueDate:         issue,
		InterestRate:      0,
		FirstPaymentToday: true,
	})
	if err != nil {
		t.Fatal(err)
	}
	if len(entries) != 12 {
		t.Fatalf("expected 12 entries, got %d", len(entries))
	}
	first, _ := time_util.ParseUTC(entries[0].PaymentDate)
	if !first.Equal(issue) {
		t.Fatalf("first payment date %v, want %v", first, issue)
	}
	second, _ := time_util.ParseUTC(entries[1].PaymentDate)
	expectedSecond := issue.AddDate(0, 1, 0)
	if !second.Equal(expectedSecond) {
		t.Fatalf("second payment date %v, want %v", second, expectedSecond)
	}
}

func TestGenerateCreditFirstPaymentToday(t *testing.T) {
	issue, _ := time_util.ParseUTC("2024-01-15 00:00:00")
	monthly := credit.MonthlyPayment(1_000_000, 12, 12)
	entries, err := credit.GenerateSchedule(credit.ScheduleInput{
		Principal:         1_000_000,
		TermMonths:        12,
		MonthlyPayment:    monthly,
		PaymentInterval:   credit.IntervalMonth,
		IssueDate:         issue,
		InterestRate:      12,
		CreditKind:        credit.CreditKindConsumer,
		FirstPaymentToday: true,
	})
	if err != nil {
		t.Fatal(err)
	}
	if len(entries) != 12 {
		t.Fatalf("expected 12 entries, got %d", len(entries))
	}
	first, _ := time_util.ParseUTC(entries[0].PaymentDate)
	if !first.Equal(issue) {
		t.Fatalf("first payment date %v, want %v", first, issue)
	}
}

func TestResolveScheduleMonthlyWholeRubleOverride(t *testing.T) {
	calculated := int64(61_737) // 617.37 ₽
	user := int64(61_800)       // 618.00 ₽
	if credit.ResolvesToCalculatedPayment(calculated, user) {
		t.Fatal("618 should be treated as custom payment")
	}
	_, userSet := credit.ResolveScheduleMonthly(493_900, 8, 0, credit.CreditKindConsumer, credit.IntervalWeek, time.Time{}, &user)
	if !userSet {
		t.Fatal("expected user-set payment for 618 vs 617.37")
	}
}

func TestResolveScheduleMonthlyTruncatedRublesIsOverride(t *testing.T) {
	// Installment: 1943.00 / 6 → 323.83; user sets 323.00 intentionally.
	calculated := int64(32_383)
	truncated := (calculated / 100) * 100 // 323.00
	if credit.ResolvesToCalculatedPayment(calculated, truncated) {
		t.Fatal("whole-ruble truncation must not erase user payment override")
	}
	user := truncated
	monthly, userSet := credit.ResolveScheduleMonthly(
		194_300, 6, 0, credit.CreditKindConsumer, credit.IntervalWeek, time.Time{}, &user,
	)
	if !userSet {
		t.Fatal("expected user-set payment for 323.00 vs 323.83")
	}
	if monthly != truncated {
		t.Fatalf("effective monthly %d, want %d", monthly, truncated)
	}
}

func TestPreviewScheduleUserSetMonthly(t *testing.T) {
	issue, _ := time_util.ParseUTC("2024-01-15 00:00:00")
	custom := int64(9_000)
	result, err := credit.PreviewSchedule(credit.PreviewInput{
		Principal:       120_000,
		IssueDate:       issue,
		TermMonths:      12,
		InterestRate:    0,
		PaymentInterval: credit.IntervalMonth,
		MonthlyPayment:  &custom,
	})
	if err != nil {
		t.Fatal(err)
	}
	if result.CalculatedMonthly != 10_000 {
		t.Fatalf("calculated %d, want 10000", result.CalculatedMonthly)
	}
	if result.EffectiveMonthly != custom {
		t.Fatalf("effective %d, want %d", result.EffectiveMonthly, custom)
	}
	if !result.UserSetPayment {
		t.Fatal("expected user-set payment")
	}
}

func TestPreviewScheduleTruncatedWholeRublesOverride(t *testing.T) {
	issue, _ := time_util.ParseUTC("2026-07-24 00:00:00")
	// 1943.00 / 6 = 323.83 calculated; user sets 323.00
	custom := int64(32_300)
	result, err := credit.PreviewSchedule(credit.PreviewInput{
		Principal:       194_300,
		IssueDate:       issue,
		TermMonths:      6,
		InterestRate:    0,
		PaymentInterval: credit.IntervalWeek,
		MonthlyPayment:  &custom,
	})
	if err != nil {
		t.Fatal(err)
	}
	if result.CalculatedMonthly != 32_383 {
		t.Fatalf("calculated %d, want 32383", result.CalculatedMonthly)
	}
	if !result.UserSetPayment {
		t.Fatal("expected user-set payment")
	}
	if result.EffectiveMonthly != custom {
		t.Fatalf("effective %d, want %d", result.EffectiveMonthly, custom)
	}
	if len(result.Schedule) < 2 {
		t.Fatalf("schedule len %d", len(result.Schedule))
	}
	// First payments use override; last is adjusted to sum to principal.
	if result.Schedule[0].Amount != custom {
		t.Fatalf("first amount %d, want %d", result.Schedule[0].Amount, custom)
	}
}
