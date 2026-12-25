package notify_test

import (
	"testing"

	sqlcdb "github.com/kai-zer-ru/buhgalter/internal/db/sqlc"
	"github.com/kai-zer-ru/buhgalter/internal/notify"
)

func TestTemplateSettingEnabled(t *testing.T) {
	t.Parallel()

	allOn := sqlcdb.NotificationSetting{
		TriggerDebt:              true,
		TriggerCredit:            true,
		TriggerPlanned:           true,
		TriggerNegativeBalance:   true,
		TriggerBudget:            true,
		TriggerAutoTopupDisabled: true,
		TriggerPasswordReset:     true,
		TriggerUserRegistration:  true,
	}
	allOff := sqlcdb.NotificationSetting{}

	cases := []struct {
		trigger string
		on      bool
		off     bool
	}{
		{notify.TriggerDebtOverdue, true, false},
		{notify.TriggerDebtDueSoon, true, false},
		{notify.TriggerCreditPayment, true, false},
		{notify.TriggerPlannedOp, true, false},
		{notify.TriggerBalanceShortfall, true, false},
		{notify.TriggerBudgetThreshold, true, false},
		{notify.TriggerAutoTopupDisabled, true, false},
		{notify.TriggerPasswordReset, true, false},
		{notify.TriggerUserRegistration, true, false},
		{notify.TriggerTest, true, true},
	}
	for _, tc := range cases {
		if notify.TemplateSettingEnabled(allOn, tc.trigger) != tc.on {
			t.Fatalf("%s: expected enabled when settings on", tc.trigger)
		}
		if notify.TemplateSettingEnabled(allOff, tc.trigger) != tc.off {
			t.Fatalf("%s: expected disabled when settings off", tc.trigger)
		}
	}
}

func TestPolicySettingEnabled(t *testing.T) {
	t.Parallel()

	if !notify.PolicySettingEnabled(true, true, true, true, "debt_days_before") {
		t.Fatal("debt_days_before expected enabled when trigger_debt on")
	}
	if notify.PolicySettingEnabled(false, true, true, true, "debt_days_before") {
		t.Fatal("debt_days_before expected disabled when trigger_debt off")
	}
	if !notify.PolicySettingEnabled(false, true, false, true, "credit_days_before") {
		t.Fatal("credit_days_before expected enabled when trigger_credit on")
	}
	if notify.PolicySettingEnabled(false, false, false, false, "notification_time_local") {
		t.Fatal("notification_time_local expected disabled when all scheduled triggers off")
	}
	if !notify.PolicySettingEnabled(false, false, true, false, "notification_time_local") {
		t.Fatal("notification_time_local expected enabled when trigger_planned on")
	}
}
