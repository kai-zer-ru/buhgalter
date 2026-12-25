package family_test

import (
	"strings"
	"testing"

	"github.com/kai-zer-ru/buhgalter/internal/family"
)

func TestNormalizeInviteCode(t *testing.T) {
	code, err := family.GenerateInviteCode()
	if err != nil {
		t.Fatal(err)
	}
	if len(code) != 9 {
		t.Fatalf("len=%d", len(code))
	}
	formatted := family.FormatInviteCode(code)
	got, ok := family.NormalizeInviteCode(formatted)
	if !ok || got != code {
		t.Fatalf("format roundtrip %q → %q ok=%v", formatted, got, ok)
	}
	got, ok = family.NormalizeInviteCode(strings.ToLower(formatted))
	if !ok || got != code {
		t.Fatalf("lower roundtrip")
	}
	got, ok = family.NormalizeInviteCode(" " + code[:3] + " " + code[3:])
	if !ok || got != code {
		t.Fatalf("spaces roundtrip %q", got)
	}
	if _, ok := family.NormalizeInviteCode("ABC"); ok {
		t.Fatal("short accepted")
	}
	if _, ok := family.NormalizeInviteCode("000-000-000"); ok {
		t.Fatal("invalid alphabet accepted")
	}
}
