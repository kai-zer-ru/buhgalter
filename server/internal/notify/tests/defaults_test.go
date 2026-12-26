package notify_test

import (
	"testing"

	"github.com/kai-zer-ru/buhgalter/internal/notify"
)

func TestDefaultTemplateAndNormalizeLocale(t *testing.T) {
	tpl := notify.DefaultTemplate("ru", notify.TriggerDebtDueSoon)
	if tpl == "" {
		t.Fatal("expected ru template")
	}
	tplEn := notify.DefaultTemplate("en", notify.TriggerCreditPayment)
	if tplEn == "" {
		t.Fatal("expected en template")
	}
	if got := notify.NormalizeLocale("en"); got != "en" {
		t.Fatalf("locale %q", got)
	}
	if got := notify.LocalizedOperationType("ru", "expense"); got == "" {
		t.Fatal("expected localized type")
	}
}

func TestLocaleFileCandidates(t *testing.T) {
	paths := notify.LocaleFileCandidates("ru")
	if len(paths) == 0 {
		t.Fatal("expected locale paths")
	}
	_ = notify.LoadLocaleTemplate("ru", notify.TriggerDebtDueSoon)
}

//
//func TestSavingsLocaleTemplates(t *testing.T) {
//	triggers := []string{
//		notify.TriggerSavingsNear,
//		notify.TriggerSavingsReached,
//		notify.TriggerSavingsDeadlineSoon,
//		notify.TriggerSavingsDeadlinePassed,
//	}
//	for _, localeCode := range []string{"ru", "en"} {
//		for _, trigger := range triggers {
//			got := notify.LoadLocaleTemplate(localeCode, trigger)
//			if got == "" {
//				t.Fatalf("missing locale template %s %s", localeCode, trigger)
//			}
//			if def := notify.DefaultTemplate(localeCode, trigger); def != got {
//				t.Fatalf("default %s %s = %q, locale %q", localeCode, trigger, def, got)
//			}
//		}
//	}
//}

func TestNormalizeDescription(t *testing.T) {
	if got := notify.NormalizeDescription(nil); got != "—" {
		t.Fatalf("nil desc %q", got)
	}
	s := "  note  "
	if got := notify.NormalizeDescription(&s); got != "note" {
		t.Fatalf("trim %q", got)
	}
}
