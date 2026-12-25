package wallet_test

import (
	"errors"
	"testing"

	"github.com/kai-zer-ru/buhgalter/internal/wallet"
)

func TestParseAutoTopupInputInvalidThreshold(t *testing.T) {
	enabled := true
	bad := "not-a-number"
	_, err := wallet.ParseAutoTopupInput(wallet.UpdateRequest{
		AutoTopupEnabled:   &enabled,
		AutoTopupThreshold: &bad,
	})
	if !errors.Is(err, wallet.ErrInvalidAutoTopupThreshold) {
		t.Fatalf("got %v", err)
	}
}

func TestParseAutoTopupInputInvalidTarget(t *testing.T) {
	enabled := true
	bad := "12.34.56"
	_, err := wallet.ParseAutoTopupInput(wallet.UpdateRequest{
		AutoTopupEnabled: &enabled,
		AutoTopupTarget:  &bad,
	})
	if !errors.Is(err, wallet.ErrInvalidAutoTopupTarget) {
		t.Fatalf("got %v", err)
	}
}

func TestParseAutoTopupInputOmitsAutoTopup(t *testing.T) {
	in, err := wallet.ParseAutoTopupInput(wallet.UpdateRequest{Name: "x"})
	if err != nil || in != nil {
		t.Fatalf("in=%v err=%v", in, err)
	}
}

func TestParseAutoTopupInputValidAmounts(t *testing.T) {
	enabled := true
	thr := "100.50"
	tgt := "5000"
	in, err := wallet.ParseAutoTopupInput(wallet.UpdateRequest{
		AutoTopupEnabled:   &enabled,
		AutoTopupThreshold: &thr,
		AutoTopupTarget:    &tgt,
	})
	if err != nil {
		t.Fatal(err)
	}
	if in == nil {
		t.Fatal("expected auto-topup input")
	}
	if !in.Enabled || in.Threshold != 10050 || in.Target != 500000 {
		t.Fatalf("in=%+v", in)
	}
}
