package api_cache

import "strings"

// InvalidateHints tells live clients which GET paths / entities to soft-reload.
// Empty Paths means coarse invalidate (full user cache bust on the client).
type InvalidateHints struct {
	Paths    []string
	Entities []string
}

func HintsForMutation(apiPath string) InvalidateHints {
	path, _, _ := strings.Cut(apiPath, "?")
	switch {
	case strings.HasPrefix(path, "/api/v2/transactions"):
		return InvalidateHints{
			Paths: []string{
				"/api/v2/transactions",
				"/api/v2/transactions/inbox",
				"/api/v2/transactions/inbox/count",
				"/api/v2/dashboard",
				"/api/v2/wallets",
				"/api/v2/wallets/summary",
				"/api/v2/stats",
				"/api/v2/budgets",
			},
			Entities: []string{"transaction", "wallet", "budget"},
		}
	case strings.HasPrefix(path, "/api/v2/transfers"):
		return InvalidateHints{
			Paths: []string{
				"/api/v2/transactions",
				"/api/v2/dashboard",
				"/api/v2/wallets",
				"/api/v2/wallets/summary",
				"/api/v2/stats",
				"/api/v2/budgets",
			},
			Entities: []string{"transaction", "wallet", "budget"},
		}
	case strings.HasPrefix(path, "/api/v2/wallets"):
		hints := InvalidateHints{
			Paths: []string{
				"/api/v2/wallets",
				"/api/v2/dashboard",
				"/api/v2/wallets/summary",
			},
			Entities: []string{"wallet"},
		}
		// Keep the concrete wallet URL so an open wallet page refetches.
		if path != "/api/v2/wallets" && path != "/api/v2/wallets/summary" {
			hints.Paths = append(hints.Paths, path)
		}
		return hints
	case strings.HasPrefix(path, "/api/v2/budgets"):
		return InvalidateHints{
			Paths:    []string{"/api/v2/budgets", "/api/v2/dashboard"},
			Entities: []string{"budget"},
		}
	case strings.HasPrefix(path, "/api/v2/credits"):
		return InvalidateHints{
			Paths: []string{
				"/api/v2/credits",
				"/api/v2/dashboard",
				"/api/v2/wallets",
				"/api/v2/wallets/summary",
				"/api/v2/transactions",
			},
			Entities: []string{"credit", "wallet", "transaction"},
		}
	case strings.HasPrefix(path, "/api/v2/debtors") || strings.HasPrefix(path, "/api/v2/debts"):
		return InvalidateHints{
			Paths: []string{
				"/api/v2/debtors",
				"/api/v2/dashboard",
				"/api/v2/wallets",
				"/api/v2/wallets/summary",
				"/api/v2/transactions",
			},
			Entities: []string{"debt", "wallet", "transaction"},
		}
	case strings.HasPrefix(path, "/api/v2/subscriptions"):
		return InvalidateHints{
			Paths: []string{
				"/api/v2/subscriptions",
				"/api/v2/dashboard",
				"/api/v2/wallets",
				"/api/v2/wallets/summary",
			},
			Entities: []string{"subscription", "wallet"},
		}
	case strings.HasPrefix(path, "/api/v2/recurring-operations"):
		return InvalidateHints{
			Paths: []string{
				"/api/v2/recurring-operations",
				"/api/v2/dashboard",
				"/api/v2/wallets",
				"/api/v2/transactions",
			},
			Entities: []string{"recurring", "wallet", "transaction"},
		}
	case strings.HasPrefix(path, "/api/v2/categories") || strings.HasPrefix(path, "/api/v2/subcategories"):
		return InvalidateHints{
			Paths:    []string{"/api/v2/categories", "/api/v2/ui/meta"},
			Entities: []string{"category"},
		}
	case strings.HasPrefix(path, "/api/v2/shops"):
		return InvalidateHints{
			Paths: []string{
				"/api/v2/shops",
				"/api/v2/ui/meta",
				"/api/v2/transactions",
				"/api/v2/transaction-templates",
			},
			Entities: []string{"shop", "transaction"},
		}
	case strings.HasPrefix(path, "/api/v2/tags"):
		return InvalidateHints{
			Paths:    []string{"/api/v2/tags"},
			Entities: []string{"tag"},
		}
	case strings.HasPrefix(path, "/api/v2/transaction-templates"):
		return InvalidateHints{
			Paths:    []string{"/api/v2/transaction-templates", "/api/v2/dashboard"},
			Entities: []string{"transaction_template"},
		}
	case strings.HasPrefix(path, "/api/v2/category-rules"):
		return InvalidateHints{
			Paths:    []string{"/api/v2/category-rules", "/api/v2/dashboard"},
			Entities: []string{"category_rule"},
		}
	case strings.HasPrefix(path, "/api/v2/import"):
		return LedgerHints()
	case strings.HasPrefix(path, "/api/v2/user/data"):
		return LedgerHints()
	case strings.HasPrefix(path, "/api/v2/family") || strings.HasPrefix(path, "/api/v2/family-invites"):
		return InvalidateHints{
			Paths:    []string{"/api/v2/family/me", "/api/v2/family/me/invites"},
			Entities: []string{"family"},
		}
	default:
		// Unknown write — coarse invalidate (empty Paths).
		return InvalidateHints{}
	}
}

func LedgerHints() InvalidateHints {
	return InvalidateHints{
		Paths: []string{
			"/api/v2/dashboard",
			"/api/v2/wallets",
			"/api/v2/wallets/summary",
			"/api/v2/transactions",
			"/api/v2/budgets",
			"/api/v2/credits",
			"/api/v2/debtors",
			"/api/v2/subscriptions",
			"/api/v2/recurring-operations",
			"/api/v2/stats",
			"/api/v2/transaction-templates",
			"/api/v2/category-rules",
			"/api/v2/ui/meta",
		},
		Entities: []string{
			"transaction", "wallet", "budget", "credit", "debt",
			"subscription", "recurring", "category",
		},
	}
}
