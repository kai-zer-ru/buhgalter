package import_export

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/kai-zer-ru/buhgalter/internal/auth"
	"github.com/kai-zer-ru/buhgalter/internal/balance_hooks"
	"github.com/kai-zer-ru/buhgalter/internal/bank"
	"github.com/kai-zer-ru/buhgalter/internal/category"
	"github.com/kai-zer-ru/buhgalter/internal/category_seed"
	sqlcdb "github.com/kai-zer-ru/buhgalter/internal/db/sqlc"
	"github.com/kai-zer-ru/buhgalter/internal/deposit"
	"github.com/kai-zer-ru/buhgalter/internal/money"
	"github.com/kai-zer-ru/buhgalter/internal/transaction"
	"github.com/kai-zer-ru/buhgalter/internal/wallet"
	"github.com/kai-zer-ru/buhgalter/internal/wallet_balance"
)

type resolver struct {
	db                *sql.DB
	userID            string
	ownerIDs          []string
	viewer            auth.Scope
	wallets           map[string]string // lower(db name) -> id
	acctNames         map[string]string // lower(db name) -> canonical name
	fileWallets       map[string]string // lower(file name) -> resolved id (during import)
	categories        map[string]string
	catNames          map[string]string
	subcategories     map[string]string
	subByCategoryID   map[string]map[string]category.Subcategory
	catIsSystem       map[string]bool
	acctCurrency      map[string]string
	rowCurrency       string
	createdWallets    map[string]struct{}
	createdCategories map[string]struct{}
	walletMap         map[string]WalletMapEntry
	categoryMap       map[string]CategoryMapEntry
	subcategoryMap    map[string]SubcategoryMapEntry
	autoSubcategory   bool
	banks             []bank.Bank
	dryRun            bool
	nativeWallets     map[string]nativeWalletMeta
	firstWalletDate   map[string]string
	txIDMap           map[string]string
	txSubName         map[string]string
}

func newResolver(
	ctx context.Context,
	db *sql.DB,
	userID string,
	ownerIDs []string,
	walletMap map[string]WalletMapEntry,
	categoryMap map[string]CategoryMapEntry,
	subcategoryMap map[string]SubcategoryMapEntry,
	autoSubcategory bool,
	dryRun bool,
) (*resolver, error) {
	if len(ownerIDs) == 0 {
		ownerIDs = []string{userID}
	}
	sc := auth.Scope{UserID: userID}
	if len(ownerIDs) > 1 {
		sc.PrincipalID = ownerIDs[1]
	}
	r := &resolver{
		db:                db,
		userID:            userID,
		ownerIDs:          ownerIDs,
		viewer:            sc,
		wallets:           make(map[string]string),
		acctNames:         make(map[string]string),
		fileWallets:       make(map[string]string),
		categories:        make(map[string]string),
		catNames:          make(map[string]string),
		subcategories:     make(map[string]string),
		subByCategoryID:   make(map[string]map[string]category.Subcategory),
		catIsSystem:       make(map[string]bool),
		acctCurrency:      make(map[string]string),
		createdWallets:    make(map[string]struct{}),
		createdCategories: make(map[string]struct{}),
		walletMap:         walletMap,
		categoryMap:       categoryMap,
		subcategoryMap:    subcategoryMap,
		autoSubcategory:   autoSubcategory,
		dryRun:            dryRun,
		nativeWallets:     make(map[string]nativeWalletMeta),
		firstWalletDate:   make(map[string]string),
		txIDMap:           make(map[string]string),
		txSubName:         make(map[string]string),
	}
	accs, err := wallet.ListByScope(ctx, db, sc, "active")
	if err != nil {
		return nil, err
	}
	for _, a := range accs {
		key := strings.ToLower(a.Name)
		r.wallets[key] = a.ID
		r.acctNames[key] = a.Name
	}
	r.banks, err = bank.ListAll(ctx, db)
	if err != nil {
		return nil, err
	}
	cats, err := category.ListByUser(ctx, db, userID, "")
	if err != nil {
		return nil, err
	}
	allSubs, err := category.ListSubcategoriesByUser(ctx, db, userID)
	if err != nil {
		return nil, err
	}
	subsByCat := make(map[string][]category.Subcategory, len(cats))
	for _, sub := range allSubs {
		subsByCat[sub.CategoryID] = append(subsByCat[sub.CategoryID], sub)
	}
	for _, c := range cats {
		r.categories[catKey(c.Name, c.Type)] = c.ID
		r.catNames[catKey(c.Name, c.Type)] = c.Name
		r.catIsSystem[c.ID] = c.IsSystem
		byCategory := make(map[string]category.Subcategory)
		for _, sub := range subsByCat[c.ID] {
			r.subcategories[subKey(c.Name, sub.Name)] = sub.ID
			byCategory[strings.ToLower(strings.TrimSpace(sub.Name))] = sub
		}
		r.subByCategoryID[c.ID] = byCategory
	}
	return r, nil
}

func catKey(name, catType string) string {
	return strings.ToLower(strings.TrimSpace(name)) + "|" + catType
}

func subKey(catName, subName string) string {
	return strings.ToLower(strings.TrimSpace(catName)) + "|" + strings.ToLower(strings.TrimSpace(subName))
}

func (r *resolver) resolveWallet(ctx context.Context, name string) (string, error) {
	name = strings.TrimSpace(name)
	if name == "" {
		return "", fmt.Errorf("пустое имя счёта")
	}
	key := strings.ToLower(name)

	if id, ok := r.fileWallets[key]; ok {
		if id == "" && r.dryRun {
			return "", nil
		}
		if id != "" {
			return id, nil
		}
	}

	if entry, ok := r.walletMap[name]; ok {
		switch entry.Mode {
		case "existing":
			if entry.WalletID == "" {
				return "", fmt.Errorf("не указан wallet_id для %q", name)
			}
			r.fileWallets[key] = entry.WalletID
			return entry.WalletID, nil
		case "create", "":
			return r.createWalletByFileName(ctx, name, key, entry)
		default:
			return "", fmt.Errorf("неизвестный mode для счёта %q", name)
		}
	}

	if id, ok := r.wallets[key]; ok {
		r.fileWallets[key] = id
		return id, nil
	}

	return r.createWalletByFileName(ctx, name, key, WalletMapEntry{})
}

func (r *resolver) mergeNativeWalletEntry(name string, entry WalletMapEntry) WalletMapEntry {
	meta, ok := r.nativeWallets[strings.ToLower(name)]
	if !ok {
		return entry
	}
	if entry.WalletType == "" {
		entry.WalletType = meta.Type
	}
	if entry.BankID == "" && meta.Bank != "" {
		if id := MatchBank(meta.Bank, r.banks); id != nil {
			entry.BankID = *id
		}
	}
	if entry.CreditLimit == "" && meta.hasLimit {
		entry.CreditLimit = FormatCubuxAmount(meta.CreditLimit)
	}
	if entry.InitialBalance == "" && meta.InitialBalance != 0 {
		entry.InitialBalance = FormatCubuxAmount(meta.InitialBalance)
	}
	return entry
}

func resolveCreateType(name string, entry WalletMapEntry, banks []bank.Bank) (string, *string, *int64, error) {
	switch entry.WalletType {
	case "cash":
		return "cash", nil, nil, nil
	case "bank":
		if entry.BankID != "" {
			id := entry.BankID
			return "bank", &id, nil, nil
		}
		if id := MatchBank(name, banks); id != nil {
			return "bank", id, nil, nil
		}
		return "bank", nil, nil, nil
	case "deposit":
		var bankID *string
		if entry.BankID != "" {
			id := entry.BankID
			bankID = &id
		}
		return "deposit", bankID, nil, nil
	case "credit_card":
		var bankID *string
		if entry.BankID != "" {
			id := entry.BankID
			bankID = &id
		} else if id := MatchBank(name, banks); id != nil {
			bankID = id
		}
		var creditLimit *int64
		if entry.CreditLimit != "" {
			v, err := money.ParseRubles(entry.CreditLimit)
			if err != nil {
				return "", nil, nil, err
			}
			creditLimit = &v
		}
		return "credit_card", bankID, creditLimit, nil
	}
	if id := MatchBank(name, banks); id != nil {
		return "bank", id, nil, nil
	}
	return "cash", nil, nil, nil
}

func (r *resolver) createWalletByFileName(ctx context.Context, name, key string, entry WalletMapEntry) (string, error) {
	entry = r.mergeNativeWalletEntry(name, entry)
	if r.dryRun {
		r.createdWallets[name] = struct{}{}
		r.fileWallets[key] = ""
		return "", nil
	}
	accType, bankID, creditLimit, err := resolveCreateType(name, entry, r.banks)
	if err != nil {
		return "", err
	}
	if accType == "credit_card" && (bankID == nil || *bankID == "") && len(r.banks) > 0 {
		id := r.banks[0].ID
		bankID = &id
	}
	initial := int64(0)
	if entry.InitialBalance != "" {
		v, err := money.ParseRubles(entry.InitialBalance)
		if err != nil {
			return "", err
		}
		initial = v
	}
	in := wallet.CreateInput{
		Name: name, Type: accType, BankID: bankID, InitialBalance: initial,
		CreditLimit: creditLimit, Currency: importWalletCurrency(r.rowCurrency),
	}
	if accType == "deposit" {
		opened := time.Now().Format("2006-01-02")
		if entry.OpenedOn != "" {
			opened = entry.OpenedOn
		} else if first := r.firstWalletDate[strings.ToLower(name)]; first != "" {
			opened = first
		}
		if meta, ok := r.nativeWallets[strings.ToLower(name)]; ok && meta.OpenedOn != "" {
			opened = meta.OpenedOn
		}
		dep := deposit.Input{OpenedOn: opened, RateEffectiveFrom: opened}
		if meta, ok := r.nativeWallets[strings.ToLower(name)]; ok {
			dep.TargetAmount = meta.TargetAmount
			dep.TargetDate = meta.TargetDate
			dep.InterestRate = meta.InterestRate
			dep.InterestPeriod = meta.InterestPeriod
			dep.InterestAnchor = meta.InterestAnchor
			dep.InterestTimeLocal = meta.InterestTimeLocal
			dep.AlertAtPercent = meta.AlertAtPercent
		}
		if entry.TargetAmount != "" {
			if v, err := money.ParseRubles(entry.TargetAmount); err == nil {
				dep.TargetAmount = &v
			}
		}
		if entry.TargetDate != "" {
			d := entry.TargetDate
			dep.TargetDate = &d
		}
		if entry.InterestRate != nil {
			dep.InterestRate = entry.InterestRate
		}
		if entry.InterestPeriod != "" {
			p := entry.InterestPeriod
			dep.InterestPeriod = &p
		}
		if entry.InterestAnchor != "" {
			a := entry.InterestAnchor
			dep.InterestAnchor = &a
		}
		if entry.InterestTimeLocal != "" {
			t := entry.InterestTimeLocal
			dep.InterestTimeLocal = &t
		}
		if entry.AlertAtPercent != nil {
			dep.AlertAtPercent = entry.AlertAtPercent
		}
		in.Deposit = &dep
	}
	created, err := wallet.Create(ctx, r.db, r.userID, in)
	if err != nil {
		return "", err
	}
	r.fileWallets[key] = created.ID
	r.wallets[key] = created.ID
	r.acctNames[key] = created.Name
	r.acctCurrency[created.ID] = created.Currency
	r.createdWallets[name] = struct{}{}
	return created.ID, nil
}

func (r *resolver) resolveCategory(ctx context.Context, name, catType string) (*string, error) {
	name = strings.TrimSpace(name)
	if name == "" {
		return nil, nil
	}
	lookupKey := categoryMapLookupKey(name, catType)
	if entry, ok := r.categoryMap[lookupKey]; ok {
		switch entry.Mode {
		case "existing":
			if entry.CategoryID == "" {
				return nil, fmt.Errorf("не указан category_id для %q", name)
			}
			return &entry.CategoryID, nil
		case "create", "":
			return r.createCategoryByFileName(ctx, name, catType)
		default:
			return nil, fmt.Errorf("неизвестный mode для категории %q", name)
		}
	}

	key := catKey(name, catType)
	if id, ok := r.categories[key]; ok {
		return &id, nil
	}
	for k, id := range r.categories {
		parts := strings.SplitN(k, "|", 2)
		if len(parts) == 2 && parts[1] == catType && strings.EqualFold(parts[0], name) {
			return &id, nil
		}
	}
	return r.createCategoryByFileName(ctx, name, catType)
}

func (r *resolver) createCategoryByFileName(ctx context.Context, name, catType string) (*string, error) {
	lookup := catKey(name, catType)
	if id, ok := r.categories[lookup]; ok && id != "" {
		return &id, nil
	}
	if r.dryRun {
		r.createdCategories[name] = struct{}{}
		return nil, nil
	}
	created, err := category.Create(ctx, r.db, r.userID, name, catType, "default", 0)
	if err != nil {
		if errors.Is(err, category.ErrNameTaken) {
			// A category with this name already exists; reuse it instead of failing the import.
			if id, ok := r.categories[lookup]; ok && id != "" {
				return &id, nil
			}
			cats, listErr := category.ListByUser(ctx, r.db, r.userID, catType)
			if listErr == nil {
				for _, c := range cats {
					if strings.EqualFold(strings.TrimSpace(c.Name), strings.TrimSpace(name)) {
						r.categories[catKey(c.Name, catType)] = c.ID
						r.catNames[catKey(c.Name, catType)] = c.Name
						return &c.ID, nil
					}
				}
			}
		}
		return nil, err
	}
	r.categories[catKey(created.Name, catType)] = created.ID
	r.catNames[catKey(created.Name, catType)] = created.Name
	r.createdCategories[name] = struct{}{}
	return &created.ID, nil
}

func (r *resolver) resolveSubcategoryInput(
	catID *string,
	catName, catType, subName string,
) (*string, *string, error) {
	subName = strings.TrimSpace(subName)
	if subName == "" || catID == nil {
		return nil, nil, nil
	}
	if !r.autoSubcategory {
		key := SubcategoryMapLookupKey(catName, catType, subName)
		if entry, ok := r.subcategoryMap[key]; ok {
			switch entry.Mode {
			case "existing":
				if entry.SubcategoryID == "" {
					return nil, nil, fmt.Errorf("не указан subcategory_id для %q", subName)
				}
				id := entry.SubcategoryID
				return &id, nil, nil
			case "create", "":
				if r.catIsSystem[*catID] {
					return nil, nil, nil
				}
				name := subName
				return nil, &name, nil
			default:
				return nil, nil, fmt.Errorf("неизвестный mode для подкатегории %q", subName)
			}
		}
	}

	if byCategory, ok := r.subByCategoryID[*catID]; ok {
		if sub, ok := byCategory[strings.ToLower(subName)]; ok {
			id := sub.ID
			return &id, nil, nil
		}
	}
	if id, ok := r.subcategories[subKey(catName, subName)]; ok {
		return &id, nil, nil
	}
	if r.catIsSystem[*catID] {
		return nil, nil, nil
	}
	name := subName
	return nil, &name, nil
}

func loadExistingDedup(ctx context.Context, db *sql.DB, userID string) ([]string, error) {
	rows, err := sqlcdb.New(db).ListTransactionDedupRows(ctx, userID)
	if err != nil {
		return nil, err
	}
	hashes := make([]string, 0, len(rows))
	for _, row := range rows {
		timeStr := strings.TrimSpace(row.TxTime)
		if timeStr == "" {
			timeStr = "12:00:00"
		} else if len(timeStr) == 5 {
			timeStr += ":00"
		}
		cat := row.CategoryName
		if row.Type == "transfer" {
			cat = "Перевод"
		}
		hashes = append(hashes, DedupKey{
			Date: string(row.TxDate), Time: timeStr, Amount: row.Amount,
			Wallet: row.WalletName, DestWallet: row.TransferWalletName,
			Category: cat, Subcategory: row.SubcategoryName, Type: row.Type,
			Description: row.Description, Shop: row.ShopName, Tags: row.TagNames,
			Commission: int64(row.Commission),
		}.Hash())
	}
	return hashes, nil
}

func mappedDedupKey(m MappedRow) (DedupKey, error) {
	date := m.Date.Format("2006-01-02")
	timeStr := "12:00:00"
	if m.HasTime {
		timeStr = m.Date.Format("15:04:05")
	}
	tags := strings.Join(m.Tags, ",")
	switch m.CubuxType {
	case "Расходы":
		return DedupKey{
			Date: date, Time: timeStr, Amount: m.DebitAmount, Wallet: m.DebitWallet,
			Category: m.Category, Subcategory: m.Subcategory, Type: "expense",
			Description: m.Description, Shop: m.Shop, Tags: tags,
		}, nil
	case "Доходы":
		return DedupKey{
			Date: date, Time: timeStr, Amount: m.CreditAmount, Wallet: m.CreditWallet,
			Category: m.Category, Subcategory: m.Subcategory, Type: "income",
			Description: m.Description, Shop: m.Shop, Tags: tags,
		}, nil
	case "Перевод":
		return DedupKey{
			Date: date, Time: timeStr, Amount: m.DebitAmount, Wallet: m.DebitWallet,
			DestWallet: m.CreditWallet, Category: "Перевод", Type: "transfer",
			Description: m.Description, Shop: m.Shop, Tags: tags, Commission: m.Commission,
		}, nil
	default:
		return DedupKey{}, fmt.Errorf("неизвестный тип")
	}
}

func dedupHashForMapped(m MappedRow) (string, string, int64, string, string, error) {
	key, err := mappedDedupKey(m)
	if err != nil {
		return "", "", 0, "", "", err
	}
	return key.Hash(), key.Date, key.Amount, key.Wallet, key.Type, nil
}

func fillImportOwnerIDs(ctx context.Context, db *sql.DB, userID string, opts *ImportOptions) {
	if len(opts.OwnerIDs) > 0 {
		return
	}
	opts.OwnerIDs = auth.LoadScope(ctx, db, userID).OwnerIDs()
}

func Preview(ctx context.Context, db *sql.DB, userID string, filename string, data []byte, opts ImportOptions) (Report, error) {
	fillImportOwnerIDs(ctx, db, userID, &opts)
	table, native, err := ParseImportFile(filename, data)
	if err != nil {
		return Report{}, err
	}
	if native != nil && opts.Preset != "custom" {
		opts.Preset = "buhgalter"
	}
	mapped, mapErrs := MapTable(table, opts)
	report, acctSet, _ := PreviewFromMapped(mapped)
	report.Errors = append(report.Errors, mapErrs...)
	report.TotalRows = len(table.Rows)

	res, err := newResolver(
		ctx, db, userID, opts.OwnerIDs, opts.WalletMap, opts.CategoryMap, opts.SubcategoryMap, opts.AutoSubcategory, true,
	)
	if err != nil {
		return Report{}, err
	}
	res.loadNativeMeta(native)
	_ = res.ensureNativeWallets(ctx)

	existing, err := loadExistingDedup(ctx, db, userID)
	if err != nil {
		return Report{}, err
	}
	dedup := NewDedupBag(existing)

	for _, m := range mapped {
		if hasMapErr(mapErrs, m.RowNum) {
			continue
		}
		hash, _, _, _, _, err := dedupHashForMapped(m)
		if err != nil {
			continue
		}
		if opts.Deduplicate && dedup.SkipExisting(hash) {
			report.SkippedDuplicates++
			continue
		}

		if err := res.touchRow(ctx, m); err != nil {
			report.Errors = append(report.Errors, RowError{Row: m.RowNum, Message: err.Error()})
		}
	}

	report.WalletMappings = enrichWalletMappings(
		BuildWalletMappings(acctSet, res.wallets, res.acctNames, res.banks),
		res.nativeWallets,
		res.banks,
	)
	report.WalletsToCreate = walletsToCreateFromMap(report.WalletMappings)
	fileCats := CollectFileCategories(mapped)
	report.CategoryMappings = BuildCategoryMappings(fileCats, res.categories, res.catNames)
	catMap := make(map[string]CategoryMapEntry, len(report.CategoryMappings))
	for _, m := range report.CategoryMappings {
		key := categoryMapLookupKey(m.FileName, m.Type)
		entry := CategoryMapEntry{Mode: m.Mode}
		if m.CategoryID != nil {
			entry.CategoryID = *m.CategoryID
		}
		catMap[key] = entry
	}
	for k, v := range opts.CategoryMap {
		catMap[k] = v
	}
	report.SubcategoryMappings = buildSubcategoryMappings(CollectFileSubcategories(mapped), catMap, res)
	report.CategoriesToCreate = categoriesToCreateFromMap(report.CategoryMappings)
	if len(res.createdWallets) > 0 {
		for n := range res.createdWallets {
			report.WalletsToCreate = appendUnique(report.WalletsToCreate, n)
		}
	}
	if len(res.createdCategories) > 0 {
		for n := range res.createdCategories {
			report.CategoriesToCreate = appendUnique(report.CategoriesToCreate, n)
		}
	}
	appendCurrencySkipLogs(ctx, res, mapped, &report)
	return report, nil
}

func (r *resolver) noteWalletDate(m MappedRow) {
	if r.firstWalletDate == nil {
		r.firstWalletDate = map[string]string{}
	}
	day := m.Date.Format("2006-01-02")
	for _, name := range []string{m.DebitWallet, m.CreditWallet} {
		key := strings.ToLower(strings.TrimSpace(name))
		if key == "" {
			continue
		}
		if prev, ok := r.firstWalletDate[key]; !ok || day < prev {
			r.firstWalletDate[key] = day
		}
	}
}

func (r *resolver) touchRow(ctx context.Context, m MappedRow) error {
	r.noteWalletDate(m)
	switch m.CubuxType {
	case "Расходы":
		r.rowCurrency = m.DebitCurrency
		if _, err := r.resolveWallet(ctx, m.DebitWallet); err != nil {
			return err
		}
		catID, err := r.resolveCategory(ctx, m.Category, "expense")
		if err != nil {
			return err
		}
		if catID != nil {
			_, _, _ = r.resolveSubcategoryInput(catID, m.Category, "expense", m.Subcategory)
		}
	case "Доходы":
		r.rowCurrency = m.CreditCurrency
		if _, err := r.resolveWallet(ctx, m.CreditWallet); err != nil {
			return err
		}
		catID, err := r.resolveCategory(ctx, m.Category, "income")
		if err != nil {
			return err
		}
		if catID != nil {
			_, _, _ = r.resolveSubcategoryInput(catID, m.Category, "income", m.Subcategory)
		}
	case "Перевод":
		r.rowCurrency = m.DebitCurrency
		if _, err := r.resolveWallet(ctx, m.DebitWallet); err != nil {
			return err
		}
		r.rowCurrency = m.CreditCurrency
		if _, err := r.resolveWallet(ctx, m.CreditWallet); err != nil {
			return err
		}
	}
	return nil
}

type importProgressFn func(Report)

func Import(ctx context.Context, db *sql.DB, userID string, filename string, data []byte, opts ImportOptions) (Report, error) {
	return importWithProgress(ctx, db, userID, filename, data, opts, nil)
}

func ImportWithProgress(
	ctx context.Context,
	db *sql.DB,
	userID string,
	filename string,
	data []byte,
	opts ImportOptions,
	onProgress func(Report),
) (Report, error) {
	return importWithProgress(ctx, db, userID, filename, data, opts, onProgress)
}

func importWithProgress(
	ctx context.Context,
	db *sql.DB,
	userID string,
	filename string,
	data []byte,
	opts ImportOptions,
	onProgress importProgressFn,
) (Report, error) {
	fillImportOwnerIDs(ctx, db, userID, &opts)
	if !opts.Confirm {
		return Report{}, fmt.Errorf("confirm=true required")
	}
	claimed := false
	if opts.IdempotencyKey != "" {
		cached, err := claimOrAwaitIdempotency(ctx, db, userID, opts.IdempotencyKey)
		if err != nil && strings.Contains(err.Error(), "idempotency key released") {
			cached, err = claimOrAwaitIdempotency(ctx, db, userID, opts.IdempotencyKey)
		}
		if err != nil {
			return Report{}, err
		}
		if cached != nil {
			return *cached, nil
		}
		claimed = true
	}

	table, native, err := ParseImportFile(filename, data)
	if err != nil {
		releaseIdempotencyClaim(ctx, db, userID, opts.IdempotencyKey, claimed)
		return Report{}, err
	}
	if native != nil && opts.Preset != "custom" {
		opts.Preset = "buhgalter"
	}
	mapped, mapErrs := MapTable(table, opts)
	report, _, _ := PreviewFromMapped(mapped)
	report.Errors = append(report.Errors, mapErrs...)
	report.TotalRows = len(table.Rows)
	report.ProcessedRows = 0
	report.ValidRows = 0
	report.TransferRows = 0
	report.ListRows = 0
	report.SkippedDuplicates = 0
	report.Preview = nil

	res, err := newResolver(
		ctx, db, userID, opts.OwnerIDs, opts.WalletMap, opts.CategoryMap, opts.SubcategoryMap, opts.AutoSubcategory, false,
	)
	if err != nil {
		releaseIdempotencyClaim(ctx, db, userID, opts.IdempotencyKey, claimed)
		return Report{}, err
	}
	res.loadNativeMeta(native)
	if err := res.ensureNativeWallets(ctx); err != nil {
		releaseIdempotencyClaim(ctx, db, userID, opts.IdempotencyKey, claimed)
		return Report{}, err
	}
	if err := res.importNativeCatalogs(ctx, native); err != nil {
		releaseIdempotencyClaim(ctx, db, userID, opts.IdempotencyKey, claimed)
		return Report{}, err
	}

	existing, err := loadExistingDedup(ctx, db, userID)
	if err != nil {
		releaseIdempotencyClaim(ctx, db, userID, opts.IdempotencyKey, claimed)
		return Report{}, err
	}
	dedup := NewDedupBag(existing)

	lastProgressAt := time.Time{}
	emitProgress := func(force bool) {
		if onProgress == nil {
			return
		}
		if !force && report.ProcessedRows%25 != 0 {
			return
		}
		if !force && !lastProgressAt.IsZero() && time.Since(lastProgressAt) < 750*time.Millisecond {
			return
		}
		onProgress(cloneReportForProgress(report))
		lastProgressAt = time.Now()
	}
	emitProgress(true)

	mapErrRows := make(map[int]string, len(mapErrs))
	for _, e := range mapErrs {
		if _, exists := mapErrRows[e.Row]; exists {
			continue
		}
		mapErrRows[e.Row] = e.Message
	}

	for rowNum, msg := range mapErrRows {
		report.ProcessedRows++
		report.Logs = append(report.Logs, fmt.Sprintf("row %d: mapping error: %s", rowNum, msg))
		emitProgress(false)
	}

	for _, m := range mapped {
		if hasMapErr(mapErrs, m.RowNum) {
			continue
		}
		hash, _, _, _, _, err := dedupHashForMapped(m)
		if err != nil {
			report.Errors = append(report.Errors, RowError{Row: m.RowNum, Message: err.Error()})
			report.Logs = append(report.Logs, fmt.Sprintf("row %d: error: %s", m.RowNum, err.Error()))
			report.ProcessedRows++
			emitProgress(false)
			continue
		}
		if opts.Deduplicate && dedup.SkipExisting(hash) {
			report.SkippedDuplicates++
			report.Logs = append(report.Logs, fmt.Sprintf("row %d: skipped duplicate", m.RowNum))
			report.ProcessedRows++
			emitProgress(false)
			continue
		}
		if log := res.currencySkipLog(ctx, m); log != "" {
			report.Logs = append(report.Logs, log)
			report.ProcessedRows++
			emitProgress(false)
			continue
		}

		createdID, err := importRowWithRetry(ctx, db, userID, res, m)
		if err != nil {
			report.Errors = append(report.Errors, RowError{Row: m.RowNum, Message: err.Error()})
			report.Logs = append(report.Logs, fmt.Sprintf("row %d: error: %s", m.RowNum, err.Error()))
			report.ProcessedRows++
			emitProgress(false)
			continue
		}
		rememberImportedTx(res, m, createdID)
		report.ValidRows++
		if m.CubuxType == "Перевод" {
			report.TransferRows++
		}
		report.ListRows = report.ValidRows
		report.CreatedTransactions++
		report.ProcessedRows++
		report.Logs = append(report.Logs, fmt.Sprintf("row %d: imported", m.RowNum))
		emitProgress(false)
	}

	importNativeEntities(ctx, db, res, native, &report)
	if err := res.finalizeNativeWallets(ctx); err != nil {
		if claimed {
			if report.ValidRows > 0 {
				_ = saveIdempotency(ctx, db, userID, opts.IdempotencyKey, report)
			} else {
				releaseIdempotencyClaim(ctx, db, userID, opts.IdempotencyKey, true)
			}
		}
		return Report{}, err
	}

	for n := range res.createdWallets {
		report.WalletsToCreate = appendUnique(report.WalletsToCreate, n)
	}
	report.WalletMappings = enrichWalletMappings(
		BuildWalletMappings(CollectFileWallets(mapped), res.wallets, res.acctNames, res.banks),
		res.nativeWallets,
		res.banks,
	)
	fileCats := CollectFileCategories(mapped)
	report.CategoryMappings = BuildCategoryMappings(fileCats, res.categories, res.catNames)
	catMap := make(map[string]CategoryMapEntry, len(report.CategoryMappings))
	for _, m := range report.CategoryMappings {
		key := categoryMapLookupKey(m.FileName, m.Type)
		entry := CategoryMapEntry{Mode: m.Mode}
		if m.CategoryID != nil {
			entry.CategoryID = *m.CategoryID
		}
		catMap[key] = entry
	}
	for k, v := range opts.CategoryMap {
		catMap[k] = v
	}
	report.SubcategoryMappings = buildSubcategoryMappings(CollectFileSubcategories(mapped), catMap, res)
	for n := range res.createdCategories {
		report.CategoriesToCreate = appendUnique(report.CategoriesToCreate, n)
	}

	if claimed {
		if err := saveIdempotency(ctx, db, userID, opts.IdempotencyKey, report); err != nil {
			return Report{}, err
		}
	}
	if report.ValidRows > 0 {
		_ = wallet_balance.Refresh(ctx, db, userID)
		balance_hooks.NotifyAllRefresh(ctx, db, userID, time.Time{})
	}
	emitProgress(true)
	return report, nil
}

func cloneReportForProgress(src Report) Report {
	out := src
	out.Errors = append([]RowError(nil), src.Errors...)
	out.Logs = nil
	out.Preview = nil
	out.WalletMappings = nil
	out.SubcategoryMappings = nil
	out.CategoryMappings = nil
	out.WalletsToCreate = nil
	out.CategoriesToCreate = nil
	return out
}

func importRowWithRetry(ctx context.Context, db *sql.DB, userID string, res *resolver, m MappedRow) (string, error) {
	var id string
	err := withSQLiteBusyRetry(ctx, func() error {
		var err error
		id, err = importRow(ctx, db, userID, res, m)
		return err
	})
	return id, err
}

func withSQLiteBusyRetry(ctx context.Context, fn func() error) error {
	const maxBusyRetries = 7
	backoff := 40 * time.Millisecond
	for attempt := 0; ; attempt++ {
		err := fn()
		if err == nil {
			return nil
		}
		if !isSQLiteBusyError(err) || attempt >= maxBusyRetries {
			return err
		}
		timer := time.NewTimer(backoff)
		select {
		case <-ctx.Done():
			timer.Stop()
			return ctx.Err()
		case <-timer.C:
		}
		if backoff < 1200*time.Millisecond {
			backoff *= 2
		}
	}
}

func isSQLiteBusyError(err error) bool {
	if err == nil {
		return false
	}
	msg := strings.ToLower(err.Error())
	return strings.Contains(msg, "sqlite_busy") || strings.Contains(msg, "database is locked")
}

func rememberImportedTx(res *resolver, m MappedRow, id string) {
	if id == "" {
		return
	}
	if exportID := strings.TrimSpace(m.ExportID); exportID != "" {
		res.txIDMap[exportID] = id
	}
	if sub := strings.TrimSpace(m.Subscription); sub != "" {
		res.txSubName[id] = sub
	}
}

func outgoingTransferTxID(tr transaction.Transfer) string {
	for _, leg := range tr.Legs {
		if leg.Type == "transfer" && leg.TransferIsOut {
			return leg.ID
		}
	}
	if len(tr.Legs) > 0 {
		return tr.Legs[0].ID
	}
	return ""
}

func importRow(ctx context.Context, db *sql.DB, userID string, res *resolver, m MappedRow) (string, error) {
	res.noteWalletDate(m)
	txDate := importTxDate(m)
	desc := StrPtr(m.Description)
	merchantName := StrPtr(m.Shop)

	switch m.CubuxType {
	case "Расходы":
		res.rowCurrency = m.DebitCurrency
		accID, err := res.resolveWallet(ctx, m.DebitWallet)
		if err != nil {
			return "", err
		}
		catID, err := res.resolveCategory(ctx, m.Category, "expense")
		if err != nil {
			return "", err
		}
		subID, subName, err := res.resolveSubcategoryInput(catID, m.Category, "expense", m.Subcategory)
		if err != nil {
			return "", err
		}
		created, err := transaction.Create(ctx, db, userID, transaction.CreateInput{
			WalletID: accID, Type: "expense", Amount: m.DebitAmount,
			Description: desc, CategoryID: catID, SubcategoryID: subID, SubcategoryName: subName,
			ShopName: merchantName, TagNames: m.Tags,
			TransactionDate: txDate,
		})
		if err != nil {
			return "", err
		}
		res.rememberCreatedSubcategory(catID, m.Category, subName, created.SubcategoryID)
		return created.ID, nil
	case "Доходы":
		res.rowCurrency = m.CreditCurrency
		accID, err := res.resolveWallet(ctx, m.CreditWallet)
		if err != nil {
			return "", err
		}
		catID, err := res.resolveCategory(ctx, m.Category, "income")
		if err != nil {
			return "", err
		}
		subID, subName, err := res.resolveSubcategoryInput(catID, m.Category, "income", m.Subcategory)
		if err != nil {
			return "", err
		}
		created, err := transaction.Create(ctx, db, userID, transaction.CreateInput{
			WalletID: accID, Type: "income", Amount: m.CreditAmount,
			Description: desc, CategoryID: catID, SubcategoryID: subID, SubcategoryName: subName,
			ShopName: merchantName, TagNames: m.Tags,
			TransactionDate: txDate, AllowDepositIncome: true,
		})
		if err != nil {
			return "", err
		}
		from, to := m.InterestPeriodFrom, m.InterestPeriodTo
		if from != "" && to != "" || m.Category == category_seed.InterestCategoryName {
			if from == "" || to == "" {
				day := txDate.UTC().Format("2006-01-02")
				from, to = day, day
			}
			if err := deposit.RestoreImported(ctx, db, accID, created.ID, from, to, m.CreditAmount, m.CreditAmount); err != nil {
				return "", err
			}
		}
		res.rememberCreatedSubcategory(catID, m.Category, subName, created.SubcategoryID)
		return created.ID, nil
	case "Перевод":
		res.rowCurrency = m.DebitCurrency
		fromID, err := res.resolveWallet(ctx, m.DebitWallet)
		if err != nil {
			return "", err
		}
		res.rowCurrency = m.CreditCurrency
		toID, err := res.resolveWallet(ctx, m.CreditWallet)
		if err != nil {
			return "", err
		}
		trIn := transaction.TransferInput{
			FromWalletID: fromID, ToWalletID: toID, Amount: m.DebitAmount,
			Commission: m.Commission, Description: desc, TransactionDate: txDate,
		}
		if money.Normalize(m.DebitCurrency) != money.Normalize(m.CreditCurrency) && m.CreditAmount > 0 {
			trIn.ToAmount = m.CreditAmount
		}
		tr, err := transaction.CreateTransfer(ctx, db, userID, trIn)
		if err != nil {
			return "", err
		}
		return outgoingTransferTxID(tr), nil
	default:
		return "", fmt.Errorf("неизвестный тип")
	}
}

func importTxDate(m MappedRow) time.Time {
	if m.HasTime {
		return m.Date.UTC()
	}
	return time.Date(m.Date.Year(), m.Date.Month(), m.Date.Day(), 12, 0, 0, 0, time.UTC)
}

func (r *resolver) rememberCreatedSubcategory(catID *string, catName string, subName *string, subID *string) {
	if catID == nil || subName == nil || subID == nil {
		return
	}
	name := strings.ToLower(strings.TrimSpace(*subName))
	if name == "" {
		return
	}
	r.subcategories[subKey(catName, *subName)] = *subID
	byCategory, ok := r.subByCategoryID[*catID]
	if !ok {
		byCategory = make(map[string]category.Subcategory)
		r.subByCategoryID[*catID] = byCategory
	}
	byCategory[name] = category.Subcategory{ID: *subID, Name: *subName, CategoryID: *catID}
}

func getIdempotency(ctx context.Context, db *sql.DB, userID, key string) (*Report, error) {
	raw, err := sqlcdb.New(db).GetImportIdempotency(ctx, sqlcdb.GetImportIdempotencyParams{
		UserID: userID, IdempotencyKey: key,
	})
	if errors.Is(err, sql.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	if strings.TrimSpace(raw) == "" {
		return nil, errIdempotencyInFlight
	}
	var rep Report
	if err := json.Unmarshal([]byte(raw), &rep); err != nil {
		return nil, err
	}
	return &rep, nil
}

var errIdempotencyInFlight = errors.New("import idempotency in flight")

func claimOrAwaitIdempotency(ctx context.Context, db *sql.DB, userID, key string) (*Report, error) {
	now := time.Now().UTC().Format(time.RFC3339)
	err := sqlcdb.New(db).InsertImportIdempotency(ctx, sqlcdb.InsertImportIdempotencyParams{
		ID: uuid.NewString(), UserID: userID, IdempotencyKey: key,
		ResponseJson: "", CreatedAt: now,
	})
	if err == nil {
		return nil, nil
	}
	if !isUniqueConstraintError(err) {
		return nil, err
	}
	return awaitIdempotencyReport(ctx, db, userID, key)
}

func awaitIdempotencyReport(ctx context.Context, db *sql.DB, userID, key string) (*Report, error) {
	ticker := time.NewTicker(25 * time.Millisecond)
	defer ticker.Stop()
	deadline := time.Now().Add(2 * time.Minute)
	for {
		rep, err := getIdempotency(ctx, db, userID, key)
		if err == nil && rep != nil {
			return rep, nil
		}
		if err == nil && rep == nil {
			return nil, fmt.Errorf("import idempotency key released")
		}
		if err != nil && !errors.Is(err, errIdempotencyInFlight) {
			return nil, err
		}
		if time.Now().After(deadline) {
			return nil, fmt.Errorf("import idempotency wait timeout")
		}
		select {
		case <-ctx.Done():
			return nil, ctx.Err()
		case <-ticker.C:
		}
	}
}

func saveIdempotency(ctx context.Context, db *sql.DB, userID, key string, report Report) error {
	data, err := json.Marshal(report)
	if err != nil {
		return err
	}
	return withSQLiteBusyRetry(ctx, func() error {
		return sqlcdb.New(db).UpdateImportIdempotency(ctx, sqlcdb.UpdateImportIdempotencyParams{
			ResponseJson: string(data), UserID: userID, IdempotencyKey: key,
		})
	})
}

func deleteIdempotency(ctx context.Context, db *sql.DB, userID, key string) error {
	return sqlcdb.New(db).DeleteImportIdempotency(ctx, sqlcdb.DeleteImportIdempotencyParams{
		UserID: userID, IdempotencyKey: key,
	})
}

func releaseIdempotencyClaim(ctx context.Context, db *sql.DB, userID, key string, claimed bool) {
	if !claimed || key == "" {
		return
	}
	_ = deleteIdempotency(ctx, db, userID, key)
}

func isUniqueConstraintError(err error) bool {
	if err == nil {
		return false
	}
	return strings.Contains(err.Error(), "UNIQUE constraint failed")
}

func hasMapErr(errs []RowError, row int) bool {
	for _, e := range errs {
		if e.Row == row {
			return true
		}
	}
	return false
}

func appendUnique(slice []string, v string) []string {
	for _, s := range slice {
		if s == v {
			return slice
		}
	}
	return append(slice, v)
}

func StrPtr(s string) *string {
	s = strings.TrimSpace(s)
	if s == "" {
		return nil
	}
	return &s
}

func importWalletCurrency(code string) string {
	c := money.Normalize(code)
	if money.Valid(c) {
		return c
	}
	return ""
}

func (r *resolver) peekWalletID(name string) string {
	name = strings.TrimSpace(name)
	if name == "" {
		return ""
	}
	key := strings.ToLower(name)
	if id, ok := r.fileWallets[key]; ok && id != "" {
		return id
	}
	if entry, ok := r.walletMap[name]; ok && entry.Mode == "existing" && entry.WalletID != "" {
		return entry.WalletID
	}
	if id, ok := r.wallets[key]; ok && id != "" {
		return id
	}
	return ""
}

func (r *resolver) currencyOf(ctx context.Context, id string) string {
	if c, ok := r.acctCurrency[id]; ok {
		return c
	}
	acc, err := wallet.GetByScope(ctx, r.db, r.viewer, id)
	if err != nil {
		return ""
	}
	r.acctCurrency[id] = acc.Currency
	return acc.Currency
}

func (r *resolver) mismatchLog(ctx context.Context, name, rowCurrency string, rowNum int) string {
	cur := money.Normalize(rowCurrency)
	if cur == "" {
		return ""
	}
	id := r.peekWalletID(name)
	if id == "" {
		return ""
	}
	accCur := money.Normalize(r.currencyOf(ctx, id))
	if accCur == "" || accCur == cur {
		return ""
	}
	return fmt.Sprintf("row %d: skipped currency mismatch (%s vs wallet %s)", rowNum, cur, accCur)
}

func (r *resolver) currencySkipLog(ctx context.Context, m MappedRow) string {
	switch m.CubuxType {
	case "Расходы":
		return r.mismatchLog(ctx, m.DebitWallet, m.DebitCurrency, m.RowNum)
	case "Доходы":
		return r.mismatchLog(ctx, m.CreditWallet, m.CreditCurrency, m.RowNum)
	case "Перевод":
		if log := r.mismatchLog(ctx, m.DebitWallet, m.DebitCurrency, m.RowNum); log != "" {
			return log
		}
		return r.mismatchLog(ctx, m.CreditWallet, m.CreditCurrency, m.RowNum)
	default:
		return ""
	}
}

func appendCurrencySkipLogs(ctx context.Context, r *resolver, rows []MappedRow, report *Report) {
	for _, m := range rows {
		if log := r.currencySkipLog(ctx, m); log != "" {
			report.Logs = append(report.Logs, log)
			if report.ValidRows > 0 {
				report.ValidRows--
			}
		}
	}
}
