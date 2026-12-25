package receipt

import (
	"strings"

	"github.com/kai-zer-ru/buhgalter/internal/receipt/fiscal"
)

func firstNonEmpty(values ...string) string {
	for _, v := range values {
		if v = strings.TrimSpace(v); v != "" {
			return v
		}
	}
	return ""
}

func NormalizeFiscalKey(fn, fd, fp string, receipt fiscal.ParsedReceipt) (string, string, string) {
	return strings.TrimSpace(firstNonEmpty(fn, receipt.FiscalDriveNumber)),
		strings.TrimSpace(firstNonEmpty(fd, receipt.FiscalDocumentNumber)),
		strings.TrimSpace(firstNonEmpty(fp, receipt.FiscalSign))
}
