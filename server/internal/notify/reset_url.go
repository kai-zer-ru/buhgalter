package notify

import (
	"net/url"
	"strings"
)

const PreviewResetUserID = "00000000-0000-0000-0000-000000000001"

func BuildAdminResetURL(externalURL, userID string) string {
	base := trimExternalURL(externalURL)
	userID = strings.TrimSpace(userID)
	if base == "" || userID == "" {
		return ""
	}
	return base + "/admin/users?reset=" + url.QueryEscape(userID)
}

func ResetURLPlaceholderValue(externalURL, localeCode, userID string) string {
	if link := BuildAdminResetURL(externalURL, userID); link != "" {
		return link
	}
	return ExternalURLMissingHint(localeCode)
}
