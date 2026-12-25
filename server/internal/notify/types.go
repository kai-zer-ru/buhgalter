package notify

import sqlcdb "github.com/kai-zer-ru/buhgalter/internal/db/sqlc"

const (
	TriggerDebtOverdue           = "debt_overdue"
	TriggerDebtDueSoon           = "debt_due_soon"
	TriggerCreditPayment         = "credit_payment"
	TriggerSubscriptionCharge    = "subscription_charge"
	TriggerPlannedOp             = "planned_operation"
	TriggerBalanceShortfall      = "balance_shortfall"
	TriggerBudgetThreshold       = "budget_threshold"
	TriggerAutoTopupDisabled     = "auto_topup_disabled"
	TriggerUserRegistration      = "user_registration"
	TriggerPasswordReset         = "password_reset"
	TriggerTest                  = "test"
	TriggerSavingsNear           = "savings_goal_near"
	TriggerSavingsReached        = "savings_goal_reached"
	TriggerSavingsDeadlineSoon   = "savings_deadline_soon"
	TriggerSavingsDeadlinePassed = "savings_deadline_passed"
)

const (
	ChannelTelegram = "telegram"
	ChannelMax      = "max"
)

const (
	MaxProviderA161     = "a161"
	MaxProviderOfficial = "official"
)

var TriggerOrder = []string{
	TriggerDebtOverdue,
	TriggerDebtDueSoon,
	TriggerCreditPayment,
	TriggerSubscriptionCharge,
	TriggerPlannedOp,
	TriggerBalanceShortfall,
	TriggerBudgetThreshold,
	TriggerAutoTopupDisabled,
	TriggerUserRegistration,
	TriggerPasswordReset,
	TriggerSavingsNear,
	TriggerSavingsReached,
	TriggerSavingsDeadlineSoon,
	TriggerSavingsDeadlinePassed,
	TriggerTest,
}

var triggerPlaceholders = map[string][]string{
	TriggerDebtOverdue:           {"debtor", "amount", "due_date", "debt_url"},
	TriggerDebtDueSoon:           {"debtor", "amount", "due_date", "days", "when", "action", "debt_url"},
	TriggerCreditPayment:         {"credit", "amount", "payment_date", "when", "credit_url"},
	TriggerSubscriptionCharge:    {"name", "amount", "date", "wallet", "description", "website_url", "subscription_url", "when"},
	TriggerPlannedOp:             {"type", "amount", "description", "date", "transaction_url"},
	TriggerBalanceShortfall:      {"amount", "wallet_url"},
	TriggerBudgetThreshold:       {"name", "spent", "planned", "percent", "budget_url"},
	TriggerAutoTopupDisabled:     {"wallet", "source_wallet", "amount", "source_balance", "wallet_url"},
	TriggerUserRegistration:      {"login", "display_name", "registered_at", "moderation_url"},
	TriggerPasswordReset:         {"login", "display_name", "requested_at", "reset_url"},
	TriggerTest:                  {"channel", "settings_url"},
	TriggerSavingsNear:           {"name", "balance", "target", "percent", "wallet_url"},
	TriggerSavingsReached:        {"name", "balance", "target", "wallet_url"},
	TriggerSavingsDeadlineSoon:   {"name", "balance", "target", "due_date", "days", "wallet_url"},
	TriggerSavingsDeadlinePassed: {"name", "balance", "target", "due_date", "wallet_url"},
}

func IsAdminOnlyTrigger(triggerType string) bool {
	return triggerType == TriggerPasswordReset || triggerType == TriggerUserRegistration
}

func RequiresRegistrationEnabled(triggerType string) bool {
	return triggerType == TriggerUserRegistration
}

func TemplateSettingEnabled(settings sqlcdb.NotificationSetting, triggerType string) bool {
	switch triggerType {
	case TriggerDebtOverdue, TriggerDebtDueSoon:
		return settings.TriggerDebt
	case TriggerCreditPayment:
		return settings.TriggerCredit
	case TriggerSubscriptionCharge:
		return settings.TriggerSubscription
	case TriggerPlannedOp:
		return settings.TriggerPlanned
	case TriggerBalanceShortfall:
		return settings.TriggerNegativeBalance
	case TriggerBudgetThreshold:
		return settings.TriggerBudget
	case TriggerAutoTopupDisabled:
		return settings.TriggerAutoTopupDisabled
	case TriggerPasswordReset:
		return settings.TriggerPasswordReset
	case TriggerUserRegistration:
		return settings.TriggerUserRegistration
	case TriggerSavingsNear, TriggerSavingsReached, TriggerSavingsDeadlineSoon, TriggerSavingsDeadlinePassed:
		return settings.TriggerSavings
	default:
		return true
	}
}

func PolicySettingEnabled(triggerDebt, triggerCredit, triggerPlanned, triggerSubscription bool, field string) bool {
	switch field {
	case "debt_days_before", "my_debt_overdue_days_limit", "owed_debt_overdue_start_after_days", "owed_debt_overdue_days_limit":
		return triggerDebt
	case "credit_days_before":
		return triggerCredit
	case "subscription_days_before":
		return triggerSubscription
	case "notification_time_local":
		return triggerDebt || triggerCredit || triggerPlanned || triggerSubscription
	default:
		return true
	}
}
