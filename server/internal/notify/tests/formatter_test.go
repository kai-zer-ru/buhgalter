package notify_test

import (
	"strings"
	"testing"
	"time"

	"github.com/kai-zer-ru/buhgalter/internal/notify"
	"github.com/kai-zer-ru/buhgalter/internal/time_util"
)

func TestFormatDefaultsForAllTriggers(t *testing.T) {
	const base = "https://buhgalter.example"
	data := notify.FormatData{
		"debtor":          "Денис",
		"amount":          "10 000.00 ₽",
		"due_date":        "01.07.2026",
		"days":            "2",
		"action":          "вернуть долг",
		"credit":          "Ипотека",
		"payment_date":    "02.07.2026",
		"when":            "завтра",
		"type":            "Расход",
		"description":     "Подписка",
		"date":            "01.07.2026 09:00",
		"requested_at":    "01.07.2026 09:00",
		"channel":         "telegram",
		"debt_url":        notify.DebtURLPlaceholderValue(base, "ru", notify.PreviewDebtID),
		"credit_url":      notify.CreditURLPlaceholderValue(base, "ru", notify.PreviewCreditID),
		"transaction_url": notify.TransactionURLPlaceholderValue(base, "ru", notify.PreviewTransactionID),
		"settings_url":    notify.SettingsURLPlaceholderValue(base, "ru"),
		"reset_url":       notify.ResetURLPlaceholderValue(base, "ru", notify.PreviewResetUserID),
		"moderation_url":  notify.ModerationURLPlaceholderValue(base, "ru", notify.PreviewResetUserID),
	}
	for _, trigger := range notify.TriggerOrder {
		text, err := notify.Format(trigger, "ru", nil, data)
		if err != nil {
			t.Fatalf("trigger %s: %v", trigger, err)
		}
		if text == "" {
			t.Fatalf("trigger %s: empty text", trigger)
		}
	}
}

func TestValidateTemplateUnknownPlaceholder(t *testing.T) {
	err := notify.ValidateTemplate(notify.TriggerDebtOverdue, "Просрочен: {debtor} {oops}")
	if err == nil {
		t.Fatal("expected validation error")
	}
}

func TestCustomTemplateOverride(t *testing.T) {
	custom := "Долг {debtor}: {amount}"
	text, err := notify.Format(notify.TriggerDebtOverdue, "ru", &custom, notify.FormatData{
		"debtor": "Иван",
		"amount": "1 000.00 ₽",
	})
	if err != nil {
		t.Fatal(err)
	}
	if text != "Долг Иван: 1 000.00 ₽" {
		t.Fatalf("unexpected text: %q", text)
	}
}

func TestRelativeWhen(t *testing.T) {
	now := mustTime("2026-06-01 12:00:00")
	if got := notify.RelativeWhen("ru", "2026-06-01 13:00:00", now, "Europe/Moscow"); got != "сегодня" {
		t.Fatalf("today: %q", got)
	}
	if got := notify.RelativeWhen("ru", "2026-06-02 13:00:00", now, "Europe/Moscow"); got != "завтра" {
		t.Fatalf("tomorrow: %q", got)
	}
}

func TestRelativeDays(t *testing.T) {
	if got := notify.RelativeDays("ru", 0); got != "сегодня" {
		t.Fatalf("ru today: %q", got)
	}
	if got := notify.RelativeDays("en", 0); got != "today" {
		t.Fatalf("en today: %q", got)
	}
	if got := notify.RelativeDays("ru", 1); got != "завтра" {
		t.Fatalf("ru tomorrow: %q", got)
	}
	if got := notify.RelativeDays("en", 1); got != "tomorrow" {
		t.Fatalf("en tomorrow: %q", got)
	}
	if got := notify.RelativeDays("ru", 3); got != "через 3 дн." {
		t.Fatalf("ru in 3: %q", got)
	}
	if got := notify.RelativeDays("en", 3); got != "in 3 days" {
		t.Fatalf("en in 3: %q", got)
	}
}

func TestDebtActionPhrase(t *testing.T) {
	if got := notify.DebtActionPhrase("ru", "borrowed"); got != "вернуть долг" {
		t.Fatalf("borrowed ru: %q", got)
	}
	if got := notify.DebtActionPhrase("ru", "lent"); got != "получить долг от" {
		t.Fatalf("lent ru: %q", got)
	}
	if got := notify.DebtActionPhrase("en", "borrowed"); got != "repay debt to" {
		t.Fatalf("borrowed en: %q", got)
	}
	if got := notify.DebtActionPhrase("en", "lent"); got != "collect debt from" {
		t.Fatalf("lent en: %q", got)
	}
}

func TestDebtDueSoonDefaultWordingByDirection(t *testing.T) {
	const debtURL = "https://example/debts"

	lentToday, err := notify.Format(notify.TriggerDebtDueSoon, "ru", nil, notify.FormatData{
		"debtor":   "Настя сестра",
		"amount":   "100.00 ₽",
		"due_date": "15.07.2026",
		"days":     "0",
		"when":     notify.RelativeDays("ru", 0),
		"action":   notify.DebtActionPhrase("ru", "lent"),
		"debt_url": debtURL,
	})
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(lentToday, "получить долг от Настя сестра") {
		t.Fatalf("lent wording missing: %q", lentToday)
	}
	if strings.Contains(lentToday, "вернуть") {
		t.Fatalf("lent must not say вернуть: %q", lentToday)
	}
	if !strings.Contains(lentToday, "сегодня") {
		t.Fatalf("expected сегодня: %q", lentToday)
	}
	if strings.Contains(lentToday, "через 0") {
		t.Fatalf("must not say через 0: %q", lentToday)
	}

	borrowedSoon, err := notify.Format(notify.TriggerDebtDueSoon, "ru", nil, notify.FormatData{
		"debtor":   "Денис",
		"amount":   "1 000.00 ₽",
		"due_date": "17.07.2026",
		"days":     "2",
		"when":     notify.RelativeDays("ru", 2),
		"action":   notify.DebtActionPhrase("ru", "borrowed"),
		"debt_url": debtURL,
	})
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(borrowedSoon, "вернуть долг Денис") {
		t.Fatalf("borrowed wording missing: %q", borrowedSoon)
	}
	if !strings.Contains(borrowedSoon, "через 2 дн.") {
		t.Fatalf("expected через 2 дн.: %q", borrowedSoon)
	}
}

func mustTime(s string) (resultTime time.Time) {
	tm, err := time_util.ParseUTC(s)
	if err != nil {
		panic(err)
	}
	return tm
}

func TestFormatAmountDisplayCurrencySymbol(t *testing.T) {
	cases := map[string]string{
		"":    "1 500.00 ₽",
		"RUB": "1 500.00 ₽",
		"usd": "1 500.00 $",
		"EUR": "1 500.00 €",
		"KZT": "1 500.00 ₸",
		"BYN": "1 500.00 Br",
		"GBP": "1 500.00 £",
		"XYZ": "1 500.00 XYZ",
	}
	for code, want := range cases {
		if got := notify.FormatAmountDisplay(150000, code); got != want {
			t.Fatalf("FormatAmountDisplay(%q) = %q, want %q", code, got, want)
		}
	}
}
