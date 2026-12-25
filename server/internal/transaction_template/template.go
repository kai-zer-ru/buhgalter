package transaction_template

import (
	"context"
	"database/sql"
	"errors"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/google/uuid"
	"github.com/kai-zer-ru/buhgalter/internal/auth"
	sqlcdb "github.com/kai-zer-ru/buhgalter/internal/db/sqlc"
	"github.com/kai-zer-ru/buhgalter/internal/scope"
	"github.com/kai-zer-ru/buhgalter/internal/tag"
)

const (
	MaxPerUser = 100
	MaxNameLen = 80
	MaxDescLen = 500
)

type Template struct {
	ID            string    `json:"id"`
	OwnerUserID   string    `json:"-"`
	Scope         string    `json:"scope,omitempty"`
	Name          string    `json:"name"`
	Type          string    `json:"type"`
	WalletID      *string   `json:"wallet_id,omitempty"`
	ToWalletID    *string   `json:"to_wallet_id,omitempty"`
	CategoryID    *string   `json:"category_id,omitempty"`
	SubcategoryID *string   `json:"subcategory_id,omitempty"`
	Amount        *int64    `json:"amount,omitempty"`
	Description   *string   `json:"description,omitempty"`
	ShopID        *string   `json:"shop_id,omitempty"`
	Icon          *string   `json:"icon,omitempty"`
	SortOrder     int       `json:"sort_order"`
	Tags          []tag.Ref `json:"tags"`
	CreatedAt     string    `json:"created_at"`
	UpdatedAt     string    `json:"updated_at"`
}

type Input struct {
	Name          string
	Type          string
	WalletID      *string
	ToWalletID    *string
	CategoryID    *string
	SubcategoryID *string
	Amount        *int64
	Description   *string
	ShopID        *string
	Icon          *string
	TagIDs        []string
}

var (
	ErrNotFound        = errors.New("transaction template not found")
	ErrInvalidName     = errors.New("invalid template name")
	ErrInvalidType     = errors.New("invalid template type")
	ErrInvalidAmount   = errors.New("invalid template amount")
	ErrInvalidWallet   = errors.New("invalid template wallet")
	ErrInvalidCategory = errors.New("invalid template category")
	ErrInvalidMerchant = errors.New("invalid template shop")
	ErrInvalidTag      = errors.New("invalid template tag")
	ErrLimitReached    = errors.New("template limit reached")
	ErrInvalidReorder  = errors.New("invalid template reorder")
)

func queries(db sqlcdb.DBTX) *sqlcdb.Queries {
	return sqlcdb.New(db)
}

func List(ctx context.Context, db *sql.DB, userID string) ([]Template, error) {
	return ListByScope(ctx, db, auth.Scope{UserID: userID}, "")
}

func ListByScope(ctx context.Context, db *sql.DB, sc auth.Scope, view string) ([]Template, error) {
	ids := scope.FilterOwnerIDs(sc, view)
	if len(ids) == 0 {
		return []Template{}, nil
	}
	rows, err := queries(db).ListTransactionTemplatesByUser(ctx, ids)
	if err != nil {
		return nil, err
	}
	out := make([]Template, 0, len(rows))
	tmplIDs := make([]string, 0, len(rows))
	for _, row := range rows {
		out = append(out, fromRow(row))
		tmplIDs = append(tmplIDs, row.ID)
	}
	if err := attachTags(ctx, db, out, tmplIDs); err != nil {
		return nil, err
	}
	decorateTemplates(sc, out)
	return out, nil
}

func Get(ctx context.Context, db *sql.DB, userID, id string) (Template, error) {
	return GetByScope(ctx, db, auth.Scope{UserID: userID}, id)
}

func GetByScope(ctx context.Context, db *sql.DB, sc auth.Scope, id string) (Template, error) {
	ids := sc.OwnerIDs()
	if len(ids) == 0 {
		return Template{}, ErrNotFound
	}
	row, err := queries(db).GetTransactionTemplateByID(ctx, sqlcdb.GetTransactionTemplateByIDParams{
		ID: id, OwnerIds: ids,
	})
	if errors.Is(err, sql.ErrNoRows) {
		return Template{}, ErrNotFound
	}
	if err != nil {
		return Template{}, err
	}
	t := fromRow(row)
	tags, err := listTags(ctx, db, id)
	if err != nil {
		return Template{}, err
	}
	t.Tags = tags
	t.Scope = scope.WalletScope(sc, t.OwnerUserID)
	return t, nil
}

func Create(ctx context.Context, db *sql.DB, userID string, in Input) (Template, error) {
	count, err := queries(db).CountTransactionTemplatesByUser(ctx, userID)
	if err != nil {
		return Template{}, err
	}
	if count >= MaxPerUser {
		return Template{}, ErrLimitReached
	}
	norm, err := normalizeInput(ctx, db, userID, in)
	if err != nil {
		return Template{}, err
	}
	maxOrder, err := maxSortOrder(ctx, queries(db), userID)
	if err != nil {
		return Template{}, err
	}
	id := uuid.NewString()
	now := time.Now().UTC().Format(time.RFC3339)
	if err := queries(db).InsertTransactionTemplate(ctx, sqlcdb.InsertTransactionTemplateParams{
		ID:            id,
		UserID:        userID,
		Name:          norm.Name,
		Type:          norm.Type,
		WalletID:      norm.WalletID,
		ToWalletID:    norm.ToWalletID,
		CategoryID:    norm.CategoryID,
		SubcategoryID: norm.SubcategoryID,
		Amount:        norm.Amount,
		Description:   norm.Description,
		ShopID:        norm.ShopID,
		Icon:          norm.Icon,
		SortOrder:     maxOrder + 1,
		CreatedAt:     now,
		UpdatedAt:     now,
	}); err != nil {
		return Template{}, err
	}
	if err := replaceTags(ctx, db, userID, id, norm.TagIDs); err != nil {
		_, _ = queries(db).DeleteTransactionTemplate(ctx, sqlcdb.DeleteTransactionTemplateParams{ID: id, UserID: userID})
		return Template{}, err
	}
	return Get(ctx, db, userID, id)
}

func Update(ctx context.Context, db *sql.DB, userID, id string, in Input) (Template, error) {
	if _, err := Get(ctx, db, userID, id); err != nil {
		return Template{}, err
	}
	norm, err := normalizeInput(ctx, db, userID, in)
	if err != nil {
		return Template{}, err
	}
	now := time.Now().UTC().Format(time.RFC3339)
	n, err := queries(db).UpdateTransactionTemplate(ctx, sqlcdb.UpdateTransactionTemplateParams{
		Name:          norm.Name,
		Type:          norm.Type,
		WalletID:      norm.WalletID,
		ToWalletID:    norm.ToWalletID,
		CategoryID:    norm.CategoryID,
		SubcategoryID: norm.SubcategoryID,
		Amount:        norm.Amount,
		Description:   norm.Description,
		ShopID:        norm.ShopID,
		Icon:          norm.Icon,
		UpdatedAt:     now,
		ID:            id,
		UserID:        userID,
	})
	if err != nil {
		return Template{}, err
	}
	if n == 0 {
		return Template{}, ErrNotFound
	}
	if err := replaceTags(ctx, db, userID, id, norm.TagIDs); err != nil {
		return Template{}, err
	}
	return Get(ctx, db, userID, id)
}

func Delete(ctx context.Context, db *sql.DB, userID, id string) error {
	n, err := queries(db).DeleteTransactionTemplate(ctx, sqlcdb.DeleteTransactionTemplateParams{
		ID: id, UserID: userID,
	})
	if err != nil {
		return err
	}
	if n == 0 {
		return ErrNotFound
	}
	return nil
}

func Reorder(ctx context.Context, db *sql.DB, userID string, ids []string) error {
	existing, err := List(ctx, db, userID)
	if err != nil {
		return err
	}
	if len(ids) != len(existing) {
		return ErrInvalidReorder
	}
	seen := make(map[string]struct{}, len(ids))
	for _, id := range ids {
		if id == "" {
			return ErrInvalidReorder
		}
		if _, ok := seen[id]; ok {
			return ErrInvalidReorder
		}
		seen[id] = struct{}{}
	}
	for _, t := range existing {
		if _, ok := seen[t.ID]; !ok {
			return ErrInvalidReorder
		}
	}

	tx, err := db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback() }()

	q := queries(tx)
	now := time.Now().UTC().Format(time.RFC3339)
	for i, id := range ids {
		if err := q.UpdateTransactionTemplateSortOrder(ctx, sqlcdb.UpdateTransactionTemplateSortOrderParams{
			SortOrder: int64(i + 1),
			UpdatedAt: now,
			ID:        id,
			UserID:    userID,
		}); err != nil {
			return err
		}
	}
	return tx.Commit()
}

func normalizeInput(ctx context.Context, db *sql.DB, userID string, in Input) (Input, error) {
	name := strings.TrimSpace(in.Name)
	if name == "" || utf8.RuneCountInString(name) > MaxNameLen {
		return Input{}, ErrInvalidName
	}
	typ := strings.TrimSpace(in.Type)
	if typ != "income" && typ != "expense" && typ != "transfer" {
		return Input{}, ErrInvalidType
	}
	if in.Amount != nil && *in.Amount <= 0 {
		return Input{}, ErrInvalidAmount
	}

	var desc *string
	if in.Description != nil {
		d := strings.TrimSpace(*in.Description)
		if utf8.RuneCountInString(d) > MaxDescLen {
			return Input{}, ErrInvalidName
		}
		if d != "" {
			desc = &d
		}
	}

	var icon *string
	if in.Icon != nil {
		ic := strings.TrimSpace(*in.Icon)
		if ic != "" {
			icon = &ic
		}
	}

	out := Input{
		Name:        name,
		Type:        typ,
		Amount:      in.Amount,
		Description: desc,
		Icon:        icon,
		TagIDs:      uniqueNonEmpty(in.TagIDs),
	}

	if typ == "transfer" {
		from := trimPtr(in.WalletID)
		to := trimPtr(in.ToWalletID)
		if from == nil || to == nil || *from == *to {
			return Input{}, ErrInvalidWallet
		}
		if err := requireActiveWallet(ctx, db, userID, *from); err != nil {
			return Input{}, err
		}
		if err := requireActiveWallet(ctx, db, userID, *to); err != nil {
			return Input{}, err
		}
		out.WalletID = from
		out.ToWalletID = to
		if len(out.TagIDs) > 0 {
			return Input{}, ErrInvalidTag
		}
		return out, nil
	}

	acc := trimPtr(in.WalletID)
	if acc != nil {
		if err := requireActiveWallet(ctx, db, userID, *acc); err != nil {
			return Input{}, err
		}
		out.WalletID = acc
	}
	cat := trimPtr(in.CategoryID)
	if cat != nil {
		row, err := queries(db).GetCategoryByID(ctx, sqlcdb.GetCategoryByIDParams{ID: *cat, OwnerIds: []string{userID}})
		if errors.Is(err, sql.ErrNoRows) {
			return Input{}, ErrInvalidCategory
		}
		if err != nil {
			return Input{}, err
		}
		if row.Type != typ || row.IsSystem {
			return Input{}, ErrInvalidCategory
		}
		out.CategoryID = cat
	}
	sub := trimPtr(in.SubcategoryID)
	if sub != nil {
		if cat == nil {
			return Input{}, ErrInvalidCategory
		}
		row, err := queries(db).GetSubcategoryByID(ctx, sqlcdb.GetSubcategoryByIDParams{ID: *sub, OwnerIds: []string{userID}})
		if errors.Is(err, sql.ErrNoRows) {
			return Input{}, ErrInvalidCategory
		}
		if err != nil {
			return Input{}, err
		}
		if row.CategoryID != *cat {
			return Input{}, ErrInvalidCategory
		}
		out.SubcategoryID = sub
	}
	merch := trimPtr(in.ShopID)
	if merch != nil {
		if _, err := queries(db).GetMerchantByID(ctx, sqlcdb.GetMerchantByIDParams{ID: *merch, OwnerIds: []string{userID}}); err != nil {
			if errors.Is(err, sql.ErrNoRows) {
				return Input{}, ErrInvalidMerchant
			}
			return Input{}, err
		}
		out.ShopID = merch
	}
	for _, tagID := range out.TagIDs {
		if _, err := queries(db).GetTagByID(ctx, sqlcdb.GetTagByIDParams{ID: tagID, OwnerIds: []string{userID}}); err != nil {
			if errors.Is(err, sql.ErrNoRows) {
				return Input{}, ErrInvalidTag
			}
			return Input{}, err
		}
	}
	return out, nil
}

func requireActiveWallet(ctx context.Context, db *sql.DB, userID, walletID string) error {
	row, err := queries(db).GetWalletByID(ctx, sqlcdb.GetWalletByIDParams{ID: walletID, OwnerIds: []string{userID}})
	if errors.Is(err, sql.ErrNoRows) {
		return ErrInvalidWallet
	}
	if err != nil {
		return err
	}
	if row.Status != "active" {
		return ErrInvalidWallet
	}
	return nil
}

func replaceTags(ctx context.Context, db *sql.DB, userID, templateID string, tagIDs []string) error {
	if err := queries(db).DeleteTransactionTemplateTags(ctx, templateID); err != nil {
		return err
	}
	for _, tagID := range tagIDs {
		if _, err := queries(db).GetTagByID(ctx, sqlcdb.GetTagByIDParams{ID: tagID, OwnerIds: []string{userID}}); err != nil {
			if errors.Is(err, sql.ErrNoRows) {
				return ErrInvalidTag
			}
			return err
		}
		if err := queries(db).InsertTransactionTemplateTag(ctx, sqlcdb.InsertTransactionTemplateTagParams{
			TemplateID: templateID, TagID: tagID,
		}); err != nil {
			return err
		}
	}
	return nil
}

func listTags(ctx context.Context, db *sql.DB, templateID string) ([]tag.Ref, error) {
	rows, err := queries(db).ListTagsByTemplateID(ctx, templateID)
	if err != nil {
		return nil, err
	}
	out := make([]tag.Ref, 0, len(rows))
	for _, row := range rows {
		out = append(out, tag.Ref{ID: row.ID, Name: row.Name})
	}
	return out, nil
}

func attachTags(ctx context.Context, db *sql.DB, items []Template, ids []string) error {
	for i := range items {
		items[i].Tags = []tag.Ref{}
	}
	if len(ids) == 0 {
		return nil
	}
	rows, err := queries(db).ListTagsForTemplates(ctx, ids)
	if err != nil {
		return err
	}
	byID := make(map[string]int, len(items))
	for i, item := range items {
		byID[item.ID] = i
	}
	for _, row := range rows {
		i, ok := byID[row.TemplateID]
		if !ok {
			continue
		}
		items[i].Tags = append(items[i].Tags, tag.Ref{ID: row.TagID, Name: row.TagName})
	}
	return nil
}

func decorateTemplates(sc auth.Scope, items []Template) {
	for i := range items {
		items[i].Scope = scope.WalletScope(sc, items[i].OwnerUserID)
	}
}

func fromRow(row sqlcdb.TransactionTemplate) Template {
	t := Template{
		ID:            row.ID,
		OwnerUserID:   row.UserID,
		Name:          row.Name,
		Type:          row.Type,
		WalletID:      row.WalletID,
		ToWalletID:    row.ToWalletID,
		CategoryID:    row.CategoryID,
		SubcategoryID: row.SubcategoryID,
		Amount:        row.Amount,
		ShopID:        row.ShopID,
		SortOrder:     int(row.SortOrder),
		Tags:          []tag.Ref{},
		CreatedAt:     row.CreatedAt,
		UpdatedAt:     row.UpdatedAt,
	}
	if row.Description != nil && *row.Description != "" {
		t.Description = row.Description
	}
	if row.Icon != nil && *row.Icon != "" {
		t.Icon = row.Icon
	}
	return t
}

func maxSortOrder(ctx context.Context, q *sqlcdb.Queries, userID string) (int64, error) {
	v, err := q.MaxTransactionTemplateSortOrder(ctx, userID)
	if err != nil {
		return 0, err
	}
	switch n := v.(type) {
	case int64:
		return n, nil
	case int:
		return int64(n), nil
	case int32:
		return int64(n), nil
	case float64:
		return int64(n), nil
	default:
		return 0, nil
	}
}

func trimPtr(p *string) *string {
	if p == nil {
		return nil
	}
	s := strings.TrimSpace(*p)
	if s == "" {
		return nil
	}
	return &s
}

func uniqueNonEmpty(ids []string) []string {
	seen := make(map[string]struct{}, len(ids))
	out := make([]string, 0, len(ids))
	for _, id := range ids {
		id = strings.TrimSpace(id)
		if id == "" {
			continue
		}
		if _, ok := seen[id]; ok {
			continue
		}
		seen[id] = struct{}{}
		out = append(out, id)
	}
	return out
}
