package notify

import (
	"net/url"
	"strings"
)

const (
	PreviewDebtID        = "00000000-0000-0000-0000-000000000002"
	PreviewCreditID      = "00000000-0000-0000-0000-000000000003"
	PreviewTransactionID = "00000000-0000-0000-0000-000000000004"
	PreviewWalletID      = "00000000-0000-0000-0000-000000000005"
)

func trimExternalURL(externalURL string) string {
	return strings.TrimRight(strings.TrimSpace(externalURL), "/")
}

func buildExternalPath(externalURL, path string) string {
	base := trimExternalURL(externalURL)
	path = strings.TrimSpace(path)
	if base == "" || path == "" {
		return ""
	}
	if !strings.HasPrefix(path, "/") {
		path = "/" + path
	}
	return base + path
}

func ExternalURLMissingHint(localeCode string) string {
	if NormalizeLocale(localeCode) == "en" {
		return "No external link — configure the external URL in admin settings."
	}
	return "Нет внешней ссылки — настройте внешний URL в админке."
}

func externalURLPlaceholderValue(externalURL, localeCode, path string) string {
	if link := buildExternalPath(externalURL, path); link != "" {
		return link
	}
	return ExternalURLMissingHint(localeCode)
}

func debtPath(debtID string) string {
	_ = debtID
	return "/debts"
}

func creditPath(creditID string) string {
	creditID = strings.TrimSpace(creditID)
	if creditID == "" {
		return ""
	}
	return "/credits/" + url.PathEscape(creditID)
}

func subscriptionPath(subscriptionID string) string {
	subscriptionID = strings.TrimSpace(subscriptionID)
	if subscriptionID == "" {
		return ""
	}
	return "/subscriptions/" + url.PathEscape(subscriptionID)
}

func transactionPath(transactionID string) string {
	_ = transactionID
	return "/transactions"
}

func settingsNotificationsPath() string {
	return "/settings/notifications"
}

func budgetPath() string {
	return "/budget"
}

func walletPath(walletID string) string {
	walletID = strings.TrimSpace(walletID)
	if walletID == "" {
		return ""
	}
	return "/wallets/" + url.PathEscape(walletID)
}

func walletURLPlaceholderValue(externalURL, localeCode, walletID string) string {
	return externalURLPlaceholderValue(externalURL, localeCode, walletPath(walletID))
}

func WalletURLPlaceholderValue(externalURL, localeCode, walletID string) string {
	return walletURLPlaceholderValue(externalURL, localeCode, walletID)
}

func budgetURLPlaceholderValue(externalURL, localeCode string) string {
	return externalURLPlaceholderValue(externalURL, localeCode, budgetPath())
}

func BudgetURLPlaceholderValue(externalURL, localeCode string) string {
	return budgetURLPlaceholderValue(externalURL, localeCode)
}

func DebtURLPlaceholderValue(externalURL, localeCode, debtID string) string {
	return externalURLPlaceholderValue(externalURL, localeCode, debtPath(debtID))
}

func CreditURLPlaceholderValue(externalURL, localeCode, creditID string) string {
	return externalURLPlaceholderValue(externalURL, localeCode, creditPath(creditID))
}

func subscriptionURLPlaceholderValue(externalURL, localeCode, subscriptionID string) string {
	return externalURLPlaceholderValue(externalURL, localeCode, subscriptionPath(subscriptionID))
}

func TransactionURLPlaceholderValue(externalURL, localeCode, transactionID string) string {
	return externalURLPlaceholderValue(externalURL, localeCode, transactionPath(transactionID))
}

func SettingsURLPlaceholderValue(externalURL, localeCode string) string {
	return externalURLPlaceholderValue(externalURL, localeCode, settingsNotificationsPath())
}

func ModerationURLPlaceholderValue(externalURL, localeCode, userID string) string {
	if link := buildAdminModerationURL(externalURL, userID); link != "" {
		return link
	}
	if NormalizeLocale(localeCode) == "en" {
		return "configure external URL in admin settings"
	}
	return "настройте внешний URL в админке"
}

func buildAdminModerationURL(externalURL, userID string) string {
	base := trimExternalURL(externalURL)
	userID = strings.TrimSpace(userID)
	if base == "" || userID == "" {
		return ""
	}
	return base + "/admin/users?moderate=" + url.QueryEscape(userID)
}
