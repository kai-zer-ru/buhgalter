package notify_test

import (
	"testing"

	"github.com/kai-zer-ru/buhgalter/internal/notify"
)

func TestExternalURLPlaceholderValue(t *testing.T) {
	t.Parallel()

	const base = "https://buhgalter.example"
	if got := notify.DebtURLPlaceholderValue(base, "ru", "debt-1"); got != base+"/debts" {
		t.Fatalf("debt url: %q", got)
	}
	if got := notify.CreditURLPlaceholderValue(base, "ru", "cr-1"); got != base+"/credits/cr-1" {
		t.Fatalf("credit url: %q", got)
	}
	if got := notify.TransactionURLPlaceholderValue(base, "en", "tx-1"); got != base+"/transactions" {
		t.Fatalf("transaction url: %q", got)
	}
	if got := notify.SettingsURLPlaceholderValue(base, "ru"); got != base+"/settings/notifications" {
		t.Fatalf("settings url: %q", got)
	}
	if got := notify.DebtURLPlaceholderValue("", "ru", "debt-1"); got != notify.ExternalURLMissingHint("ru") {
		t.Fatalf("missing external url: %q", got)
	}
}

func TestModerationURLPlaceholderValue(t *testing.T) {
	t.Parallel()

	const base = "https://buhgalter.example"
	userID := "00000000-0000-0000-0000-000000000099"
	want := base + "/admin/users?moderate=" + userID
	if got := notify.ModerationURLPlaceholderValue(base, "ru", userID); got != want {
		t.Fatalf("moderation url: %q", got)
	}
	if got := notify.ModerationURLPlaceholderValue("", "en", userID); got != "configure external URL in admin settings" {
		t.Fatalf("missing moderation hint: %q", got)
	}
}

func TestApplyPreviewURLs(t *testing.T) {
	t.Parallel()

	const base = "https://host.example"
	data := notify.FormatData{}
	notify.ApplyPreviewURLs(notify.TriggerCreditPayment, data, base, "ru", "RUB")
	if data["credit_url"] != base+"/credits/"+notify.PreviewCreditID {
		t.Fatalf("preview credit url: %q", data["credit_url"])
	}

	shortfall := notify.FormatData{}
	notify.ApplyPreviewURLs(notify.TriggerBalanceShortfall, shortfall, base, "ru", "RUB")
	if shortfall["wallet_url"] != base+"/wallets/"+notify.PreviewWalletID {
		t.Fatalf("preview shortfall wallet_url: %q", shortfall["wallet_url"])
	}
}
