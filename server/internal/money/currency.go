package money

import (
	"errors"
	"math/big"
	"sort"
	"strings"
)

type Currency struct {
	Code   string `json:"code"`
	Symbol string `json:"symbol"`
}

const DefaultCurrency = "RUB"

var currencies = []Currency{
	{Code: "RUB", Symbol: "₽"},
	{Code: "USD", Symbol: "$"},
	{Code: "EUR", Symbol: "€"},
	{Code: "CNY", Symbol: "¥"},
	{Code: "KZT", Symbol: "₸"},
	{Code: "BYN", Symbol: "Br"},
	{Code: "TRY", Symbol: "₺"},
	{Code: "GBP", Symbol: "£"},
}

func Currencies() []Currency {
	out := make([]Currency, len(currencies))
	copy(out, currencies)
	return out
}

func Normalize(code string) string {
	return strings.ToUpper(strings.TrimSpace(code))
}

func Valid(code string) bool {
	for _, c := range currencies {
		if c.Code == code {
			return true
		}
	}
	return false
}

func Symbol(code string) string {
	for _, c := range currencies {
		if c.Code == code {
			return c.Symbol
		}
	}
	return code
}

var ErrCurrencyMismatch = errors.New("currency mismatch")

var ErrInvalidCurrency = errors.New("invalid currency")

func ProfileOrDefault(code string) string {
	c := Normalize(code)
	if Valid(c) {
		return c
	}
	return DefaultCurrency
}

func ParseQueryCurrency(raw, profile string) (string, error) {
	c := Normalize(raw)
	if c == "" {
		return ProfileOrDefault(profile), nil
	}
	if !Valid(c) {
		return "", ErrInvalidCurrency
	}
	return c, nil
}

func OrderWithProfileFirst(profile string, codes []string) []string {
	profile = ProfileOrDefault(profile)
	seen := map[string]struct{}{profile: {}}
	rest := make([]string, 0, len(codes))
	for _, raw := range codes {
		c := Normalize(raw)
		if c == "" {
			continue
		}
		if _, ok := seen[c]; ok {
			continue
		}
		seen[c] = struct{}{}
		rest = append(rest, c)
	}
	sort.Strings(rest)
	return append([]string{profile}, rest...)
}

func OrderPresentWithProfileFirst(profile string, codes []string) []string {
	profile = Normalize(profile)
	seen := map[string]struct{}{}
	uniq := make([]string, 0, len(codes))
	hasProfile := false
	for _, raw := range codes {
		c := Normalize(raw)
		if c == "" {
			continue
		}
		if _, ok := seen[c]; ok {
			continue
		}
		seen[c] = struct{}{}
		if c == profile {
			hasProfile = true
			continue
		}
		uniq = append(uniq, c)
	}
	sort.Strings(uniq)
	if hasProfile {
		return append([]string{profile}, uniq...)
	}
	return uniq
}

func Rate(amount, toAmount int64) string {
	if amount == 0 {
		return ""
	}
	return new(big.Rat).SetFrac64(toAmount, amount).FloatString(6)
}
