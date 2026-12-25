package import_export

import (
	"sort"
	"strings"

	"github.com/kai-zer-ru/buhgalter/internal/bank"
)

func BuildWalletMappings(
	fileWallets map[string]struct{},
	existingByLower map[string]string,
	existingNames map[string]string,
	banks []bank.Bank,
) []WalletMappingSuggestion {
	names := make([]string, 0, len(fileWallets))
	for name := range fileWallets {
		names = append(names, name)
	}
	sort.Strings(names)

	out := make([]WalletMappingSuggestion, 0, len(names))
	for _, name := range names {
		key := strings.ToLower(strings.TrimSpace(name))
		if id, ok := existingByLower[key]; ok {
			display := existingNames[key]
			out = append(out, WalletMappingSuggestion{
				FileName:   name,
				Mode:       "existing",
				WalletID:   &id,
				WalletName: &display,
			})
			continue
		}
		accType, bankID := suggestCreateWallet(name, banks)
		out = append(out, WalletMappingSuggestion{
			FileName:   name,
			Mode:       "create",
			WalletType: &accType,
			BankID:     bankID,
		})
	}
	return out
}

func CollectFileWallets(rows []MappedRow) map[string]struct{} {
	out := make(map[string]struct{})
	for _, m := range rows {
		for _, name := range fileWalletNames(m) {
			name = strings.TrimSpace(name)
			if name != "" {
				out[name] = struct{}{}
			}
		}
	}
	return out
}

func fileWalletNames(m MappedRow) []string {
	switch m.CubuxType {
	case "Расходы":
		return []string{m.DebitWallet}
	case "Доходы":
		return []string{m.CreditWallet}
	case "Перевод":
		return []string{m.DebitWallet, m.CreditWallet}
	default:
		return nil
	}
}

func walletsToCreateFromMap(mappings []WalletMappingSuggestion) []string {
	out := make([]string, 0)
	for _, m := range mappings {
		if m.Mode == "create" {
			out = append(out, m.FileName)
		}
	}
	return out
}
