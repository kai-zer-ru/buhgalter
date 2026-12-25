package family_test

import (
	"testing"

	"github.com/kai-zer-ru/buhgalter/internal/family"
)

func TestNormalizeKind(t *testing.T) {
	t.Parallel()
	cases := []struct {
		in   string
		want string
		err  bool
	}{
		{in: "", want: family.KindFamily},
		{in: "family", want: family.KindFamily},
		{in: " Family ", want: family.KindFamily},
		{in: "team", want: family.KindTeam},
		{in: "TEAM", want: family.KindTeam},
		{in: "clan", err: true},
	}
	for _, tc := range cases {
		got, err := family.NormalizeKind(tc.in)
		if tc.err {
			if err == nil {
				t.Fatalf("%q: want error", tc.in)
			}
			continue
		}
		if err != nil {
			t.Fatalf("%q: %v", tc.in, err)
		}
		if got != tc.want {
			t.Fatalf("%q: got %q want %q", tc.in, got, tc.want)
		}
	}
}

func TestDefaultFamilyName(t *testing.T) {
	t.Parallel()
	if got := family.DefaultFamilyName("Макс", "ru", family.KindFamily); got != "Семья Макс" {
		t.Fatalf("family ru: %q", got)
	}
	if got := family.DefaultFamilyName("Макс", "ru", family.KindTeam); got != "Команда Макс" {
		t.Fatalf("team ru: %q", got)
	}
	if got := family.DefaultFamilyName("Max", "en", family.KindFamily); got != "Max's family" {
		t.Fatalf("family en: %q", got)
	}
	if got := family.DefaultFamilyName("Max", "en", family.KindTeam); got != "Max's team" {
		t.Fatalf("team en: %q", got)
	}
}
