package import_export

import (
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"sort"
	"strings"
)

type DedupKey struct {
	Date        string
	Time        string
	Amount      int64
	Wallet      string
	DestWallet  string
	Category    string
	Subcategory string
	Type        string
	Description string
	Shop        string
	Tags        string
	Commission  int64
}

func (k DedupKey) Hash() string {
	parts := []string{
		strings.TrimSpace(k.Date),
		strings.TrimSpace(k.Time),
		fmt.Sprintf("%d", k.Amount),
		strings.ToLower(strings.TrimSpace(k.Wallet)),
		strings.ToLower(strings.TrimSpace(k.DestWallet)),
		strings.ToLower(strings.TrimSpace(k.Category)),
		strings.ToLower(strings.TrimSpace(k.Subcategory)),
		k.Type,
		strings.ToLower(strings.TrimSpace(k.Description)),
		strings.ToLower(strings.TrimSpace(k.Shop)),
		normalizeTagKey(k.Tags),
		fmt.Sprintf("%d", k.Commission),
	}
	sum := sha256.Sum256([]byte(strings.Join(parts, "|")))
	return hex.EncodeToString(sum[:])
}

func normalizeTagKey(s string) string {
	names := parseTagList(s)
	if len(names) == 0 {
		return ""
	}
	lower := make([]string, len(names))
	for i, n := range names {
		lower[i] = strings.ToLower(n)
	}
	sort.Strings(lower)
	return strings.Join(lower, ",")
}

type DedupBag struct {
	remaining map[string]int
}

func NewDedupBag(existing []string) *DedupBag {
	b := &DedupBag{remaining: make(map[string]int, len(existing))}
	for _, h := range existing {
		b.remaining[h]++
	}
	return b
}

func (b *DedupBag) SkipExisting(hash string) bool {
	n := b.remaining[hash]
	if n <= 0 {
		return false
	}
	b.remaining[hash] = n - 1
	return true
}
