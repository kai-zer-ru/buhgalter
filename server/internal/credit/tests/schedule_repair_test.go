package credit_test

import (
	"testing"
	"time"

	"github.com/kai-zer-ru/buhgalter/internal/credit"
	"github.com/kai-zer-ru/buhgalter/internal/time_util"
)

func TestComputeFallbackNextPayment(t *testing.T) {
	issue := time.Date(2022, 11, 10, 12, 27, 0, 0, time.UTC)
	f := credit.CreditFields{
		Status:     "active",
		IssueDate:  time_util.FormatUTC(issue),
		Interval:   string(credit.IntervalMonth),
		Principal:  315000000,
		PaidAmount: 49 * 3500000,
		Monthly:    3500000,
		TermMonths: 120,
	}

	d, a, err := credit.ComputeFallbackNextPayment(f)
	if err != nil {
		t.Fatal(err)
	}
	if d == nil || a == nil {
		t.Fatal("expected next payment")
	}
	if *a != 3500000 {
		t.Fatalf("amount %d", *a)
	}
	parsed, err := time_util.ParseUTC(*d)
	if err != nil {
		t.Fatal(err)
	}
	expected := issue
	for i := 0; i <= 49; i++ {
		expected = credit.NextPaymentDate(expected, credit.IntervalMonth)
	}
	if !parsed.Equal(expected) {
		t.Fatalf("date %v expected %v", parsed, expected)
	}
}

func TestComputeFallbackNextPaymentClosed(t *testing.T) {
	f := credit.CreditFields{
		Status:     "closed",
		Principal:  10000,
		PaidAmount: 10000,
	}
	d, a, err := credit.ComputeFallbackNextPayment(f)
	if err != nil {
		t.Fatal(err)
	}
	if d != nil || a != nil {
		t.Fatal("closed credit should have no next payment")
	}
}
