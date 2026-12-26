package scope_test

import (
	"errors"
	"testing"

	"github.com/kai-zer-ru/buhgalter/internal/auth"
	"github.com/kai-zer-ru/buhgalter/internal/scope"
)

func TestOwnerIDs(t *testing.T) {
	solo := auth.Scope{UserID: "u1"}
	got := solo.OwnerIDs()
	if len(got) != 1 || got[0] != "u1" {
		t.Fatalf("solo: %v", got)
	}
	hh := auth.Scope{UserID: "u1", FamilyID: "h", PrincipalID: "p"}
	got = hh.OwnerIDs()
	if len(got) != 2 || got[0] != "u1" || got[1] != "p" {
		t.Fatalf("family: %v", got)
	}
}

func TestFilterOwnerIDs(t *testing.T) {
	solo := auth.Scope{UserID: "u1"}
	if got := scope.FilterOwnerIDs(solo, scope.Family); len(got) != 0 {
		t.Fatalf("solo family view: %v", got)
	}
	hh := auth.Scope{UserID: "u1", PrincipalID: "p"}
	if got := scope.FilterOwnerIDs(hh, scope.Personal); len(got) != 1 || got[0] != "u1" {
		t.Fatalf("personal: %v", got)
	}
	if got := scope.FilterOwnerIDs(hh, scope.Family); len(got) != 1 || got[0] != "p" {
		t.Fatalf("family: %v", got)
	}
	if got := scope.FilterOwnerIDs(hh, scope.All); len(got) != 2 {
		t.Fatalf("all: %v", got)
	}
}

func TestPrincipalForCreate(t *testing.T) {
	solo := auth.Scope{UserID: "u1"}
	got, err := scope.PrincipalForCreate(solo, "")
	if err != nil || got != "u1" {
		t.Fatalf("default personal: %q %v", got, err)
	}
	if _, err := scope.PrincipalForCreate(solo, scope.Family); !errors.Is(err, scope.ErrNoFamily) {
		t.Fatalf("solo family: %v", err)
	}
	hh := auth.Scope{UserID: "u1", PrincipalID: "p"}
	got, err = scope.PrincipalForCreate(hh, scope.Family)
	if err != nil || got != "p" {
		t.Fatalf("family: %q %v", got, err)
	}
}

func TestWalletScope(t *testing.T) {
	viewer := auth.Scope{UserID: "u1", PrincipalID: "p"}
	if scope.WalletScope(viewer, "u1") != scope.Personal {
		t.Fatal("personal")
	}
	if scope.WalletScope(viewer, "p") != scope.Family {
		t.Fatal("family")
	}
}
