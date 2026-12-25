package family

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/kai-zer-ru/buhgalter/internal/category_seed"
	sqlcdb "github.com/kai-zer-ru/buhgalter/internal/db/sqlc"
)

var ErrLinkedPersonal = errors.New("share linked personal")

type ShareLink struct {
	Kind string `json:"kind"`
	ID   string `json:"id"`
}

type LinkedPersonalError struct {
	Links []ShareLink
}

func (e *LinkedPersonalError) Error() string { return ErrLinkedPersonal.Error() }

func (e *LinkedPersonalError) Unwrap() error { return ErrLinkedPersonal }

type MovedCounts struct {
	Transactions  int64 `json:"transactions"`
	Credits       int64 `json:"credits"`
	Subscriptions int64 `json:"subscriptions"`
	Recurring     int64 `json:"recurring"`
	Budgets       int64 `json:"budgets"`
	Debts         int64 `json:"debts"`
	Templates     int64 `json:"templates"`
}

type MoveOpts struct {
	OriginalOwner *string
	AllowDeleted  bool
}

func MoveWallet(ctx context.Context, db sqlcdb.DBTX, walletID, fromOwner, toOwner string, opts MoveOpts) (MovedCounts, error) {
	var moved MovedCounts
	if walletID == "" || fromOwner == "" || toOwner == "" || fromOwner == toOwner {
		return moved, sql.ErrNoRows
	}
	q := sqlcdb.New(db)

	acc, err := q.GetWalletPaymentLink(ctx, sqlcdb.GetWalletPaymentLinkParams{ID: walletID, UserID: fromOwner})
	if errors.Is(err, sql.ErrNoRows) {
		return moved, sql.ErrNoRows
	}
	if err != nil {
		return moved, err
	}
	deleted := acc.Status == "deleted"
	if deleted && !opts.AllowDeleted {
		return moved, sql.ErrNoRows
	}

	if !deleted {
		if links, err := linkedPersonal(ctx, q, acc, walletID, fromOwner); err != nil {
			return moved, err
		} else if len(links) > 0 {
			return moved, &LinkedPersonalError{Links: links}
		}
	}

	wasPrimary := !deleted && acc.IsPrimary && acc.Status == "active"
	now := time.Now().UTC().Format(time.RFC3339)

	rm := newRemapper(db, q, fromOwner, toOwner, now)
	if err := rm.remapTransactions(ctx, walletID); err != nil {
		return moved, err
	}
	if !deleted {
		if err := rm.remapBudgets(ctx, walletID); err != nil {
			return moved, err
		}
		if err := rm.remapSubscriptions(ctx, walletID); err != nil {
			return moved, err
		}
		if err := rm.remapRecurring(ctx, walletID); err != nil {
			return moved, err
		}
		if err := rm.remapTemplates(ctx, walletID); err != nil {
			return moved, err
		}
		if err := rm.remapDebts(ctx, walletID); err != nil {
			return moved, err
		}
	}

	n, err := q.ReassignTransactionsByWallet(ctx, sqlcdb.ReassignTransactionsByWalletParams{
		UserID: toOwner, UpdatedAt: now, WalletID: walletID, UserID_2: fromOwner,
	})
	if err != nil {
		return moved, err
	}
	moved.Transactions = n

	if !deleted {
		if n, err = q.ReassignCreditsByDebitWallet(ctx, sqlcdb.ReassignCreditsByDebitWalletParams{
			UserID: toOwner, UpdatedAt: now, DebitWalletID: walletID, UserID_2: fromOwner,
		}); err != nil {
			return moved, err
		}
		moved.Credits = n

		if n, err = q.ReassignSubscriptionsByWallet(ctx, sqlcdb.ReassignSubscriptionsByWalletParams{
			UserID: toOwner, UpdatedAt: now, WalletID: walletID, UserID_2: fromOwner,
		}); err != nil {
			return moved, err
		}
		moved.Subscriptions = n

		if n, err = q.ReassignRecurringByWallet(ctx, sqlcdb.ReassignRecurringByWalletParams{
			UserID: toOwner, UpdatedAt: now, WalletID: walletID, UserID_2: fromOwner,
		}); err != nil {
			return moved, err
		}
		moved.Recurring = n

		accPtr := walletID
		if n, err = q.ReassignTemplatesByWallet(ctx, sqlcdb.ReassignTemplatesByWalletParams{
			UserID: toOwner, UpdatedAt: now, WalletID: &accPtr, UserID_2: fromOwner,
		}); err != nil {
			return moved, err
		}
		moved.Templates = n

		if n, err = q.ReassignBudgetsByWallet(ctx, sqlcdb.ReassignBudgetsByWalletParams{
			UserID: toOwner, UpdatedAt: now, WalletID: &accPtr, UserID_2: fromOwner,
		}); err != nil {
			return moved, err
		}
		moved.Budgets = n

		if n, err = q.ReassignDebtsByOpenWallet(ctx, sqlcdb.ReassignDebtsByOpenWalletParams{
			UserID: toOwner, WalletID: walletID, UserID_2: fromOwner,
		}); err != nil {
			return moved, err
		}
		moved.Debts = n

		if _, err = q.ReassignReceiptImportsByWallet(ctx, sqlcdb.ReassignReceiptImportsByWalletParams{
			UserID: toOwner, UserID_2: fromOwner, WalletID: walletID,
		}); err != nil {
			return moved, err
		}

		accID := walletID
		if err := q.ClearCategoryRuleDefaultWallet(ctx, sqlcdb.ClearCategoryRuleDefaultWalletParams{
			DefaultWalletID: &accID, UserID: fromOwner,
		}); err != nil {
			return moved, err
		}
	}

	nAcc, err := q.ReassignWalletOwner(ctx, sqlcdb.ReassignWalletOwnerParams{
		UserID: toOwner, OriginalOwnerUserID: opts.OriginalOwner, UpdatedAt: now, ID: walletID, UserID_2: fromOwner,
	})
	if err != nil {
		return moved, err
	}
	if nAcc == 0 {
		return moved, sql.ErrNoRows
	}

	if wasPrimary {
		if err := q.ClearWalletPrimaryFlag(ctx, sqlcdb.ClearWalletPrimaryFlagParams{ID: walletID, UserID: toOwner}); err != nil {
			return moved, err
		}
		next, err := q.FirstActiveWalletID(ctx, fromOwner)
		if err == nil && next != "" {
			if err := q.SetWalletPrimary(ctx, sqlcdb.SetWalletPrimaryParams{ID: next, UserID: fromOwner}); err != nil {
				return moved, err
			}
		} else if err != nil && !errors.Is(err, sql.ErrNoRows) {
			return moved, err
		}
	}

	return moved, nil
}

func linkedPersonal(ctx context.Context, q *sqlcdb.Queries, acc sqlcdb.GetWalletPaymentLinkRow, walletID, fromOwner string) ([]ShareLink, error) {
	var links []ShareLink
	if acc.PaymentWalletID != nil && strings.TrimSpace(*acc.PaymentWalletID) != "" && *acc.PaymentWalletID != walletID {
		oid, err := q.GetWalletOwnerID(ctx, *acc.PaymentWalletID)
		if err == nil && oid == fromOwner {
			links = append(links, ShareLink{Kind: "payment_wallet", ID: *acc.PaymentWalletID})
		}
	}
	if acc.AutoTopupEnabled && acc.AutoTopupSourceWalletID != nil && *acc.AutoTopupSourceWalletID != "" && *acc.AutoTopupSourceWalletID != walletID {
		oid, err := q.GetWalletOwnerID(ctx, *acc.AutoTopupSourceWalletID)
		if err == nil && oid == fromOwner {
			links = append(links, ShareLink{Kind: "auto_topup_source", ID: *acc.AutoTopupSourceWalletID})
		}
	}
	payAccs, err := q.ListCreditPaymentWalletIDs(ctx, sqlcdb.ListCreditPaymentWalletIDsParams{
		DebitWalletID: walletID, UserID: fromOwner, WalletID: walletID,
	})
	if err != nil {
		return nil, err
	}
	for _, id := range payAccs {
		oid, err := q.GetWalletOwnerID(ctx, id)
		if err == nil && oid == fromOwner {
			links = append(links, ShareLink{Kind: "credit_payment_wallet", ID: id})
		}
	}
	settle, err := q.ListDebtSettleWalletIDs(ctx, sqlcdb.ListDebtSettleWalletIDsParams{
		WalletID: walletID, UserID: fromOwner, WalletID_2: walletID,
	})
	if err != nil {
		return nil, err
	}
	for _, id := range settle {
		oid, err := q.GetWalletOwnerID(ctx, id)
		if err == nil && oid == fromOwner {
			links = append(links, ShareLink{Kind: "debt_settle_wallet", ID: id})
		}
	}
	return links, nil
}

type remapper struct {
	db       sqlcdb.DBTX
	q        *sqlcdb.Queries
	from, to string
	now      string
	cats     map[string]string
	subs     map[string]string
	shops    map[string]string
	tags     map[string]string
	stores   map[string]string
	debtors  map[string]string
}

func newRemapper(db sqlcdb.DBTX, q *sqlcdb.Queries, from, to, now string) *remapper {
	return &remapper{
		db: db, q: q, from: from, to: to, now: now,
		cats: map[string]string{}, subs: map[string]string{}, shops: map[string]string{},
		tags: map[string]string{}, stores: map[string]string{}, debtors: map[string]string{},
	}
}

func (rm *remapper) remapTransactions(ctx context.Context, walletID string) error {
	rows, err := rm.q.ListTransactionCatalogRefsByWallet(ctx, sqlcdb.ListTransactionCatalogRefsByWalletParams{
		WalletID: walletID, UserID: rm.from,
	})
	if err != nil {
		return err
	}
	owners := []string{rm.from}
	for _, row := range rows {
		cat, err := rm.mapCategory(ctx, row.CategoryID)
		if err != nil {
			return err
		}
		sub, err := rm.mapSub(ctx, row.SubcategoryID, cat)
		if err != nil {
			return err
		}
		merch, err := rm.mapMerchant(ctx, row.ShopID)
		if err != nil {
			return err
		}
		storeID, err := rm.mapStore(ctx, row.StoreID)
		if err != nil {
			return err
		}
		if err := rm.q.UpdateTransactionCatalogRefs(ctx, sqlcdb.UpdateTransactionCatalogRefsParams{
			CategoryID: cat, SubcategoryID: sub, ShopID: merch, StoreID: storeID,
			UpdatedAt: rm.now, ID: row.ID, UserID: rm.from,
		}); err != nil {
			return err
		}
		tagIDs, err := rm.q.ListTransactionTagIDs(ctx, row.ID)
		if err != nil {
			return err
		}
		for _, tagID := range tagIDs {
			mapped, err := rm.mapTag(ctx, tagID)
			if err != nil {
				return err
			}
			if mapped != nil && *mapped != tagID {
				if err := rm.q.ReplaceTransactionTag(ctx, sqlcdb.ReplaceTransactionTagParams{
					TagID: *mapped, TransactionID: row.ID, TagID_2: tagID,
				}); err != nil {
					return err
				}
			}
		}
		_ = owners
	}
	return nil
}

func (rm *remapper) remapBudgets(ctx context.Context, walletID string) error {
	accPtr := walletID
	rows, err := rm.q.ListBudgetsCatalogByWallet(ctx, sqlcdb.ListBudgetsCatalogByWalletParams{WalletID: &accPtr, UserID: rm.from})
	if err != nil {
		return err
	}
	for _, row := range rows {
		cat, err := rm.mapCategory(ctx, row.CategoryID)
		if err != nil {
			return err
		}
		sub, err := rm.mapSub(ctx, row.SubcategoryID, cat)
		if err != nil {
			return err
		}
		if err := rm.q.UpdateBudgetCatalog(ctx, sqlcdb.UpdateBudgetCatalogParams{
			CategoryID: cat, SubcategoryID: sub, ID: row.ID,
		}); err != nil {
			return err
		}
	}
	return nil
}

func (rm *remapper) remapSubscriptions(ctx context.Context, walletID string) error {
	rows, err := rm.q.ListSubscriptionsCatalogByWallet(ctx, sqlcdb.ListSubscriptionsCatalogByWalletParams{WalletID: walletID, UserID: rm.from})
	if err != nil {
		return err
	}
	for _, row := range rows {
		sub, err := rm.mapSub(ctx, row.SubcategoryID, nil)
		if err != nil {
			return err
		}
		if err := rm.q.UpdateSubscriptionCatalog(ctx, sqlcdb.UpdateSubscriptionCatalogParams{
			SubcategoryID: sub, ID: row.ID,
		}); err != nil {
			return err
		}
	}
	return nil
}

func (rm *remapper) remapRecurring(ctx context.Context, walletID string) error {
	rows, err := rm.q.ListRecurringCatalogByWallet(ctx, sqlcdb.ListRecurringCatalogByWalletParams{WalletID: walletID, UserID: rm.from})
	if err != nil {
		return err
	}
	for _, row := range rows {
		cat, err := rm.mapCategory(ctx, &row.CategoryID)
		if err != nil {
			return err
		}
		sub, err := rm.mapSub(ctx, row.SubcategoryID, cat)
		if err != nil {
			return err
		}
		var catID string
		if cat != nil {
			catID = *cat
		} else {
			catID = row.CategoryID
		}
		if err := rm.q.UpdateRecurringCatalog(ctx, sqlcdb.UpdateRecurringCatalogParams{
			CategoryID: catID, SubcategoryID: sub, ID: row.ID,
		}); err != nil {
			return err
		}
	}
	return nil
}

func (rm *remapper) remapTemplates(ctx context.Context, walletID string) error {
	accPtr := walletID
	rows, err := rm.q.ListTemplatesCatalogByWallet(ctx, sqlcdb.ListTemplatesCatalogByWalletParams{WalletID: &accPtr, UserID: rm.from})
	if err != nil {
		return err
	}
	for _, row := range rows {
		cat, err := rm.mapCategory(ctx, row.CategoryID)
		if err != nil {
			return err
		}
		sub, err := rm.mapSub(ctx, row.SubcategoryID, cat)
		if err != nil {
			return err
		}
		merch, err := rm.mapMerchant(ctx, row.ShopID)
		if err != nil {
			return err
		}
		if err := rm.q.UpdateTemplateCatalog(ctx, sqlcdb.UpdateTemplateCatalogParams{
			CategoryID: cat, SubcategoryID: sub, ShopID: merch, ID: row.ID,
		}); err != nil {
			return err
		}
	}
	return nil
}

func (rm *remapper) remapDebts(ctx context.Context, walletID string) error {
	rows, err := rm.q.ListDebtsOpenedOnWallet(ctx, sqlcdb.ListDebtsOpenedOnWalletParams{WalletID: walletID, UserID: rm.from})
	if err != nil {
		return err
	}
	for _, row := range rows {
		id, err := rm.mapDebtor(ctx, row.DebtorID)
		if err != nil {
			return err
		}
		if id != "" && id != row.DebtorID {
			if err := rm.q.UpdateDebtDebtor(ctx, sqlcdb.UpdateDebtDebtorParams{DebtorID: id, ID: row.ID}); err != nil {
				return err
			}
		}
	}
	return nil
}

func (rm *remapper) remapWalletless(ctx context.Context) error {
	budgets, err := rm.q.ListBudgetsWithoutWallet(ctx, rm.from)
	if err != nil {
		return err
	}
	for _, row := range budgets {
		cat, err := rm.mapCategory(ctx, row.CategoryID)
		if err != nil {
			return err
		}
		sub, err := rm.mapSub(ctx, row.SubcategoryID, cat)
		if err != nil {
			return err
		}
		if err := rm.q.UpdateBudgetCatalog(ctx, sqlcdb.UpdateBudgetCatalogParams{
			CategoryID: cat, SubcategoryID: sub, ID: row.ID,
		}); err != nil {
			return err
		}
	}
	if err := rm.q.ReassignBudgetsWithoutWallet(ctx, sqlcdb.ReassignBudgetsWithoutWalletParams{
		UserID: rm.to, UpdatedAt: rm.now, UserID_2: rm.from,
	}); err != nil {
		return err
	}

	rules, err := rm.q.ListCategoryRulesByOwner(ctx, rm.from)
	if err != nil {
		return err
	}
	for _, row := range rules {
		cat, err := rm.mapCategory(ctx, &row.CategoryID)
		if err != nil {
			return err
		}
		sub, err := rm.mapSub(ctx, row.SubcategoryID, cat)
		if err != nil {
			return err
		}
		var catID string
		if cat != nil {
			catID = *cat
		} else {
			catID = row.CategoryID
		}
		if err := rm.q.UpdateCategoryRuleCatalog(ctx, sqlcdb.UpdateCategoryRuleCatalogParams{
			CategoryID: catID, SubcategoryID: sub, ID: row.ID,
		}); err != nil {
			return err
		}
	}
	if err := rm.q.ReassignCategoryRulesOwner(ctx, sqlcdb.ReassignCategoryRulesOwnerParams{
		UserID: rm.to, UpdatedAt: rm.now, UserID_2: rm.from,
	}); err != nil {
		return err
	}

	tmpls, err := rm.q.ListTemplatesWithoutWallet(ctx, rm.from)
	if err != nil {
		return err
	}
	for _, row := range tmpls {
		cat, err := rm.mapCategory(ctx, row.CategoryID)
		if err != nil {
			return err
		}
		sub, err := rm.mapSub(ctx, row.SubcategoryID, cat)
		if err != nil {
			return err
		}
		merch, err := rm.mapMerchant(ctx, row.ShopID)
		if err != nil {
			return err
		}
		if err := rm.q.UpdateTemplateCatalog(ctx, sqlcdb.UpdateTemplateCatalogParams{
			CategoryID: cat, SubcategoryID: sub, ShopID: merch, ID: row.ID,
		}); err != nil {
			return err
		}
	}
	if err := rm.q.ReassignTemplatesWithoutWallet(ctx, sqlcdb.ReassignTemplatesWithoutWalletParams{
		UserID: rm.to, UpdatedAt: rm.now, UserID_2: rm.from,
	}); err != nil {
		return err
	}

	debts, err := rm.q.ListDebtsWithoutTransactions(ctx, rm.from)
	if err != nil {
		return err
	}
	for _, row := range debts {
		id, err := rm.mapDebtor(ctx, row.DebtorID)
		if err != nil {
			return err
		}
		if id != "" && id != row.DebtorID {
			if err := rm.q.UpdateDebtDebtor(ctx, sqlcdb.UpdateDebtDebtorParams{DebtorID: id, ID: row.ID}); err != nil {
				return err
			}
		}
		if err := rm.q.ReassignDebtOwner(ctx, sqlcdb.ReassignDebtOwnerParams{
			UserID: rm.to, ID: row.ID, UserID_2: rm.from,
		}); err != nil {
			return err
		}
	}
	return nil
}

func (rm *remapper) mapCategory(ctx context.Context, id *string) (*string, error) {
	if id == nil || strings.TrimSpace(*id) == "" {
		return nil, nil
	}
	srcID := *id
	if mapped, ok := rm.cats[srcID]; ok {
		return &mapped, nil
	}
	src, err := rm.q.GetCategoryByID(ctx, sqlcdb.GetCategoryByIDParams{ID: srcID, OwnerIds: []string{rm.from}})
	if errors.Is(err, sql.ErrNoRows) {
		return id, nil
	}
	if err != nil {
		return nil, err
	}
	var dest string
	if src.IsSystem {
		dest, err = systemCategoryID(ctx, rm.db, rm.to, src.Name, src.Type)
		if err != nil {
			return nil, err
		}
	} else {
		row, err := rm.q.GetCategoryByNameAndType(ctx, sqlcdb.GetCategoryByNameAndTypeParams{
			UserID: rm.to, Name: src.Name, Type: src.Type,
		})
		if err == nil {
			dest = row.ID
		} else if errors.Is(err, sql.ErrNoRows) {
			dest = uuid.NewString()
			sortV, _ := rm.q.MaxCategorySortOrder(ctx, sqlcdb.MaxCategorySortOrderParams{UserID: rm.to, Type: src.Type})
			sort := int64FromAny(sortV) + 1
			if err := rm.q.InsertCategory(ctx, sqlcdb.InsertCategoryParams{
				ID: dest, UserID: rm.to, Name: src.Name, Type: src.Type, Icon: src.Icon,
				SortOrder: sort, IsPrimary: false, IsSystem: false, CreatedAt: rm.now,
			}); err != nil {
				return nil, err
			}
		} else {
			return nil, err
		}
	}
	rm.cats[srcID] = dest
	return &dest, nil
}

func (rm *remapper) mapSub(ctx context.Context, id *string, destCat *string) (*string, error) {
	if id == nil || strings.TrimSpace(*id) == "" {
		return nil, nil
	}
	srcID := *id
	if mapped, ok := rm.subs[srcID]; ok {
		return &mapped, nil
	}
	src, err := rm.q.GetSubcategoryByID(ctx, sqlcdb.GetSubcategoryByIDParams{ID: srcID, OwnerIds: []string{rm.from}})
	if errors.Is(err, sql.ErrNoRows) {
		return id, nil
	}
	if err != nil {
		return nil, err
	}
	parent := destCat
	if parent == nil {
		mapped, err := rm.mapCategory(ctx, &src.CategoryID)
		if err != nil {
			return nil, err
		}
		parent = mapped
	}
	if parent == nil {
		return id, nil
	}
	subs, err := rm.q.ListSubcategoriesByCategory(ctx, *parent)
	if err != nil {
		return nil, err
	}
	for _, s := range subs {
		if strings.EqualFold(s.Name, src.Name) {
			rm.subs[srcID] = s.ID
			return &s.ID, nil
		}
	}
	dest := uuid.NewString()
	sortV, _ := rm.q.MaxSubcategorySortOrder(ctx, *parent)
	if err := rm.q.InsertSubcategory(ctx, sqlcdb.InsertSubcategoryParams{
		ID: dest, CategoryID: *parent, Name: src.Name, Icon: src.Icon,
		SortOrder: int64FromAny(sortV) + 1, CreatedAt: rm.now,
	}); err != nil {
		return nil, err
	}
	rm.subs[srcID] = dest
	return &dest, nil
}

func (rm *remapper) mapMerchant(ctx context.Context, id *string) (*string, error) {
	if id == nil || strings.TrimSpace(*id) == "" {
		return nil, nil
	}
	srcID := *id
	if mapped, ok := rm.shops[srcID]; ok {
		return &mapped, nil
	}
	src, err := rm.q.GetMerchantByID(ctx, sqlcdb.GetMerchantByIDParams{ID: srcID, OwnerIds: []string{rm.from}})
	if errors.Is(err, sql.ErrNoRows) {
		return id, nil
	}
	if err != nil {
		return nil, err
	}
	row, err := rm.q.GetMerchantByName(ctx, sqlcdb.GetMerchantByNameParams{UserID: rm.to, Name: src.Name})
	if err == nil {
		rm.shops[srcID] = row.ID
		return &row.ID, nil
	}
	if !errors.Is(err, sql.ErrNoRows) {
		return nil, err
	}
	dest := uuid.NewString()
	if err := rm.q.InsertMerchant(ctx, sqlcdb.InsertMerchantParams{
		ID: dest, UserID: rm.to, Name: src.Name, Icon: src.Icon, CreatedAt: rm.now,
	}); err != nil {
		return nil, err
	}
	rm.shops[srcID] = dest
	return &dest, nil
}

func (rm *remapper) mapTag(ctx context.Context, srcID string) (*string, error) {
	if srcID == "" {
		return nil, nil
	}
	if mapped, ok := rm.tags[srcID]; ok {
		return &mapped, nil
	}
	src, err := rm.q.GetTagByID(ctx, sqlcdb.GetTagByIDParams{ID: srcID, OwnerIds: []string{rm.from}})
	if errors.Is(err, sql.ErrNoRows) {
		return &srcID, nil
	}
	if err != nil {
		return nil, err
	}
	row, err := rm.q.GetTagByName(ctx, sqlcdb.GetTagByNameParams{UserID: rm.to, Name: src.Name})
	if err == nil {
		rm.tags[srcID] = row.ID
		return &row.ID, nil
	}
	if !errors.Is(err, sql.ErrNoRows) {
		return nil, err
	}
	dest := uuid.NewString()
	if err := rm.q.InsertTag(ctx, sqlcdb.InsertTagParams{
		ID: dest, UserID: rm.to, Name: src.Name, CreatedAt: rm.now,
	}); err != nil {
		return nil, err
	}
	rm.tags[srcID] = dest
	return &dest, nil
}

func (rm *remapper) mapStore(ctx context.Context, id *string) (*string, error) {
	if id == nil || strings.TrimSpace(*id) == "" {
		return nil, nil
	}
	srcID := *id
	if mapped, ok := rm.stores[srcID]; ok {
		return &mapped, nil
	}
	src, err := rm.q.GetStoreByID(ctx, sqlcdb.GetStoreByIDParams{ID: srcID, OwnerIds: []string{rm.from}})
	if errors.Is(err, sql.ErrNoRows) {
		return id, nil
	}
	if err != nil {
		return nil, err
	}
	norm := strings.ToLower(strings.TrimSpace(src.Name))
	row, err := rm.q.GetStoreByNormalizedName(ctx, sqlcdb.GetStoreByNormalizedNameParams{UserID: rm.to, NameNormalized: norm})
	if err == nil {
		rm.stores[srcID] = row.ID
		return &row.ID, nil
	}
	if !errors.Is(err, sql.ErrNoRows) {
		return nil, err
	}
	dest := uuid.NewString()
	if err := rm.q.InsertStore(ctx, sqlcdb.InsertStoreParams{
		ID: dest, UserID: rm.to, Name: src.Name, NameNormalized: norm, CreatedAt: rm.now,
	}); err != nil {
		return nil, err
	}
	rm.stores[srcID] = dest
	return &dest, nil
}

func (rm *remapper) mapDebtor(ctx context.Context, srcID string) (string, error) {
	if srcID == "" {
		return "", nil
	}
	if mapped, ok := rm.debtors[srcID]; ok {
		return mapped, nil
	}
	src, err := rm.q.GetDebtorByID(ctx, sqlcdb.GetDebtorByIDParams{ID: srcID, OwnerIds: []string{rm.from}})
	if errors.Is(err, sql.ErrNoRows) {
		return srcID, nil
	}
	if err != nil {
		return "", err
	}
	row, err := rm.q.GetDebtorByName(ctx, sqlcdb.GetDebtorByNameParams{UserID: rm.to, Name: src.Name})
	if err == nil {
		rm.debtors[srcID] = row.ID
		return row.ID, nil
	}
	if !errors.Is(err, sql.ErrNoRows) {
		return "", err
	}
	dest := uuid.NewString()
	if err := rm.q.InsertDebtor(ctx, sqlcdb.InsertDebtorParams{
		ID: dest, UserID: rm.to, Name: src.Name, CreatedAt: rm.now,
	}); err != nil {
		return "", err
	}
	rm.debtors[srcID] = dest
	return dest, nil
}

func systemCategoryID(ctx context.Context, db sqlcdb.DBTX, userID, name, catType string) (string, error) {
	q := sqlcdb.New(db)
	switch {
	case name == category_seed.TransferCategoryName:
		return category_seed.TransferCategoryID(ctx, db, userID)
	case name == category_seed.CommissionCategoryName:
		return category_seed.CommissionCategoryID(ctx, db, userID)
	case name == category_seed.CreditCategoryName && catType == "expense":
		return category_seed.CreditCategoryID(ctx, db, userID)
	case name == category_seed.CreditCategoryName && catType == "income":
		return category_seed.CreditIncomeCategoryID(ctx, db, userID)
	case name == category_seed.DebtCategoryName:
		return category_seed.DebtCategoryID(ctx, db, userID, catType)
	case name == category_seed.SubscriptionsCategoryName:
		return category_seed.SubscriptionsCategoryID(ctx, db, userID)
	default:
		row, err := q.GetCategoryByNameAndType(ctx, sqlcdb.GetCategoryByNameAndTypeParams{
			UserID: userID, Name: name, Type: catType,
		})
		if err != nil {
			return "", fmt.Errorf("system category %s: %w", name, err)
		}
		return row.ID, nil
	}
}

func int64FromAny(v any) int64 {
	switch n := v.(type) {
	case int64:
		return n
	case int:
		return int64(n)
	case int32:
		return int64(n)
	case float64:
		return int64(n)
	default:
		return 0
	}
}
