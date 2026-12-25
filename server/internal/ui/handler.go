package ui

import (
	"net/http"

	"github.com/kai-zer-ru/buhgalter/internal/app_error"
	"github.com/kai-zer-ru/buhgalter/internal/auth"
	"github.com/kai-zer-ru/buhgalter/internal/bank"
	"github.com/kai-zer-ru/buhgalter/internal/category"
	"github.com/kai-zer-ru/buhgalter/internal/credit"
	"github.com/kai-zer-ru/buhgalter/internal/db"
	"github.com/kai-zer-ru/buhgalter/internal/debt"
	"github.com/kai-zer-ru/buhgalter/internal/shop"
	"github.com/kai-zer-ru/buhgalter/internal/tag"
	"github.com/kai-zer-ru/buhgalter/internal/transaction_template"
	"github.com/kai-zer-ru/buhgalter/internal/wallet"
)

type Handler struct {
	Store   *db.Handle
	Version string
}

type WalletRef struct {
	ID       string  `json:"id"`
	Name     string  `json:"name"`
	Type     string  `json:"type"`
	Status   string  `json:"status"`
	BankID   *string `json:"bank_id,omitempty"`
	Currency string  `json:"currency"`
	Scope    string  `json:"scope,omitempty"`
}

type MetaResponse struct {
	Wallets              []WalletRef                     `json:"wallets"`
	Banks                []bank.Bank                     `json:"banks"`
	ExpenseCategories    []category.Category             `json:"expense_categories"`
	IncomeCategories     []category.Category             `json:"income_categories"`
	Debtors              []debt.Debtor                   `json:"debtors"`
	Shops                []shop.Shop                     `json:"shops"`
	Tags                 []tag.Tag                       `json:"tags"`
	TransactionTemplates []transaction_template.Template `json:"transaction_templates"`
	ActiveCredits        []credit.Credit                 `json:"active_credits"`
	ClosedCredits        []credit.Credit                 `json:"closed_credits"`
}

func (h *Handler) Meta(w http.ResponseWriter, r *http.Request) {
	info, ok := auth.Require(w, r)
	if !ok {
		return
	}
	ctx := r.Context()
	sqlDB := h.Store.DB()
	sc := info.Scope
	owners := sc.OwnerIDs()

	walletRows, err := wallet.ListByScope(ctx, sqlDB, sc, "")
	if err != nil {
		app_error.WriteInternal(w, r, err)
		return
	}
	wallets := make([]WalletRef, 0, len(walletRows))
	for _, row := range walletRows {
		wallets = append(wallets, WalletRef{
			ID: row.ID, Name: row.Name, Type: row.Type, Status: row.Status, BankID: row.BankID,
			Currency: row.Currency, Scope: row.Scope,
		})
	}

	banks, err := bank.ListAll(ctx, sqlDB)
	if err != nil {
		app_error.WriteInternal(w, r, err)
		return
	}

	expenseCategories, err := category.ListByScope(ctx, sqlDB, sc, "", "expense")
	if err != nil {
		app_error.WriteInternal(w, r, err)
		return
	}
	incomeCategories, err := category.ListByScope(ctx, sqlDB, sc, "", "income")
	if err != nil {
		app_error.WriteInternal(w, r, err)
		return
	}

	debtors, err := debt.ListDebtorsByScope(ctx, sqlDB, sc, "")
	if err != nil {
		app_error.WriteInternal(w, r, err)
		return
	}
	shops, err := shop.ListByScope(ctx, sqlDB, sc, "")
	if err != nil {
		app_error.WriteInternal(w, r, err)
		return
	}
	tags, err := tag.ListByScope(ctx, sqlDB, sc, "", "")
	if err != nil {
		app_error.WriteInternal(w, r, err)
		return
	}
	templates, err := transaction_template.ListByScope(ctx, sqlDB, sc, "")
	if err != nil {
		app_error.WriteInternal(w, r, err)
		return
	}

	activeCredits, err := credit.ListForOwners(ctx, sqlDB, owners, "active")
	if err != nil {
		app_error.WriteInternal(w, r, err)
		return
	}
	closedCredits, err := credit.ListForOwners(ctx, sqlDB, owners, "closed")
	if err != nil {
		app_error.WriteInternal(w, r, err)
		return
	}

	app_error.WriteJSON(w, http.StatusOK, MetaResponse{
		Wallets:              wallets,
		Banks:                banks,
		ExpenseCategories:    expenseCategories,
		IncomeCategories:     incomeCategories,
		Debtors:              debtors,
		Shops:                shops,
		Tags:                 tags,
		TransactionTemplates: templates,
		ActiveCredits:        activeCredits,
		ClosedCredits:        closedCredits,
	})
}
