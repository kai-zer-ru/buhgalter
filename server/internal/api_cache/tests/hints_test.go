package api_cache_test

import (
	"testing"

	"github.com/kai-zer-ru/buhgalter/internal/api_cache"
)

func TestHintsForMutation_transaction(t *testing.T) {
	h := api_cache.HintsForMutation("/api/v2/transactions")
	if len(h.Paths) == 0 {
		t.Fatal("expected hint paths")
	}
	if !contains(h.Paths, "/api/v2/transactions") || !contains(h.Paths, "/api/v2/dashboard") {
		t.Fatalf("paths=%v", h.Paths)
	}
	if !contains(h.Entities, "transaction") {
		t.Fatalf("entities=%v", h.Entities)
	}
}

func TestHintsForMutation_walletDetail(t *testing.T) {
	h := api_cache.HintsForMutation("/api/v2/wallets/acc-1")
	if !contains(h.Paths, "/api/v2/wallets/acc-1") {
		t.Fatalf("missing concrete wallet path: %v", h.Paths)
	}
	if !contains(h.Paths, "/api/v2/wallets") {
		t.Fatalf("missing wallets list: %v", h.Paths)
	}
}

func TestHintsForMutation_transfers(t *testing.T) {
	h := api_cache.HintsForMutation("/api/v2/transfers")
	wantPaths := []string{
		"/api/v2/transactions",
		"/api/v2/dashboard",
		"/api/v2/wallets",
		"/api/v2/wallets/summary",
		"/api/v2/stats",
		"/api/v2/budgets",
	}
	for _, p := range wantPaths {
		if !contains(h.Paths, p) {
			t.Fatalf("missing path %s in %v", p, h.Paths)
		}
	}
	if !contains(h.Entities, "transaction") || !contains(h.Entities, "wallet") {
		t.Fatalf("entities=%v", h.Entities)
	}
}

func TestHintsForMutation_merchants(t *testing.T) {
	h := api_cache.HintsForMutation("/api/v2/shops/id/merge")
	for _, p := range []string{
		"/api/v2/shops",
		"/api/v2/ui/meta",
		"/api/v2/transactions",
		"/api/v2/transaction-templates",
	} {
		if !contains(h.Paths, p) {
			t.Fatalf("missing path %s in %v", p, h.Paths)
		}
	}
	if !contains(h.Entities, "shop") || !contains(h.Entities, "transaction") {
		t.Fatalf("entities=%v", h.Entities)
	}
}

func TestHintsForMutation_family(t *testing.T) {
	h := api_cache.HintsForMutation("/api/v2/family/me/invites")
	if !contains(h.Paths, "/api/v2/family/me") {
		t.Fatalf("paths=%v", h.Paths)
	}
	h2 := api_cache.HintsForMutation("/api/v2/family-invites/accept")
	if !contains(h2.Entities, "family") {
		t.Fatalf("entities=%v", h2.Entities)
	}
}

func TestHintsForMutation_unknownIsCoarse(t *testing.T) {
	h := api_cache.HintsForMutation("/api/v2/auth/logout")
	if len(h.Paths) != 0 {
		t.Fatalf("expected coarse (empty paths), got %v", h.Paths)
	}
}

func contains(ss []string, want string) bool {
	for _, s := range ss {
		if s == want {
			return true
		}
	}
	return false
}
