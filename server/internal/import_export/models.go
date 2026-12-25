package import_export

import "time"

type RawTable struct {
	Headers []string
	Rows    []RawRow
}

type RawRow struct {
	RowNum int
	Values []string
}

type ColumnMap map[string]string

const (
	ColType           = "type"
	ColDate           = "date"
	ColDebitAmount    = "debit_amount"
	ColDebitWallet    = "debit_wallet"
	ColCreditAmount   = "credit_amount"
	ColCreditWallet   = "credit_wallet"
	colDebitWallet    = "debit_wallet"
	colCreditWallet   = "credit_wallet"
	ColCategory       = "category"
	ColSubcategory    = "subcategory"
	ColDescription    = "description"
	ColProject        = "project"
	ColUser           = "user"
	ColDebitCurrency  = "debit_currency"
	ColCreditCurrency = "credit_currency"
	ColTime           = "time"
	ColMerchant       = "shop"
	ColTags           = "tags"
)

type MappedRow struct {
	RowNum             int
	CubuxType          string // Расходы | Доходы | Перевод (or mapped equivalents)
	Date               time.Time
	DebitAmount        int64
	CreditAmount       int64
	DebitWallet        string
	CreditWallet       string
	Category           string
	Subcategory        string
	Description        string
	Project            string
	User               string
	DebitCurrency      string
	CreditCurrency     string
	Shop               string
	Tags               []string
	HasTime            bool
	Commission         int64
	ExportID           string
	Subscription       string
	InterestPeriodFrom string
	InterestPeriodTo   string
}

type TxAction string

const (
	ActionCreateExpense  TxAction = "create_expense"
	ActionCreateIncome   TxAction = "create_income"
	ActionCreateTransfer TxAction = "create_transfer"
)

type PreviewItem struct {
	Row         int      `json:"row"`
	Action      TxAction `json:"action"`
	Wallet      string   `json:"wallet,omitempty"`
	ToWallet    string   `json:"to_wallet,omitempty"`
	Amount      int64    `json:"amount"`
	Category    string   `json:"category,omitempty"`
	Subcategory string   `json:"subcategory,omitempty"`
	Date        string   `json:"date"`
	Description string   `json:"description,omitempty"`
}

type RowError struct {
	Row     int    `json:"row"`
	Message string `json:"message"`
}

type WalletMapEntry struct {
	Mode              string   `json:"mode"` // create | existing
	WalletID          string   `json:"wallet_id,omitempty"`
	WalletType        string   `json:"wallet_type,omitempty"`     // cash | bank | credit_card | deposit (create)
	BankID            string   `json:"bank_id,omitempty"`         // bank / credit_card / deposit
	CreditLimit       string   `json:"credit_limit,omitempty"`    // credit_card create
	InitialBalance    string   `json:"initial_balance,omitempty"` // create
	OpenedOn          string   `json:"opened_on,omitempty"`
	TargetAmount      string   `json:"target_amount,omitempty"`
	TargetDate        string   `json:"target_date,omitempty"`
	InterestRate      *float64 `json:"interest_rate,omitempty"`
	InterestPeriod    string   `json:"interest_period,omitempty"`
	InterestAnchor    string   `json:"interest_anchor,omitempty"`
	InterestTimeLocal string   `json:"interest_time_local,omitempty"`
	AlertAtPercent    *int64   `json:"alert_at_percent,omitempty"`
}

type WalletMappingSuggestion struct {
	FileName       string  `json:"file_name"`
	Mode           string  `json:"mode"` // existing | create
	WalletID       *string `json:"wallet_id,omitempty"`
	WalletName     *string `json:"wallet_name,omitempty"`
	WalletType     *string `json:"wallet_type,omitempty"` // cash | bank | credit_card | deposit (create)
	BankID         *string `json:"bank_id,omitempty"`
	CreditLimit    *string `json:"credit_limit,omitempty"`
	InitialBalance *string `json:"initial_balance,omitempty"`
}

type CategoryMapEntry struct {
	Mode       string `json:"mode"` // create | existing
	CategoryID string `json:"category_id,omitempty"`
}

type CategoryMappingSuggestion struct {
	FileName     string  `json:"file_name"`
	Type         string  `json:"type"` // expense | income
	Mode         string  `json:"mode"` // existing | create
	CategoryID   *string `json:"category_id,omitempty"`
	CategoryName *string `json:"category_name,omitempty"`
}

type SubcategoryMapEntry struct {
	Mode          string `json:"mode"` // create | existing
	SubcategoryID string `json:"subcategory_id,omitempty"`
}

type SubcategoryMappingSuggestion struct {
	FileCategory    string  `json:"file_category"`
	FileSubcategory string  `json:"file_subcategory"`
	Type            string  `json:"type"` // expense | income
	Mode            string  `json:"mode"` // existing | create
	SubcategoryID   *string `json:"subcategory_id,omitempty"`
	SubcategoryName *string `json:"subcategory_name,omitempty"`
}

type ImportOptions struct {
	Preset          string
	Deduplicate     bool
	ColumnMap       ColumnMap
	WalletMap       map[string]WalletMapEntry
	CategoryMap     map[string]CategoryMapEntry
	SubcategoryMap  map[string]SubcategoryMapEntry
	AutoSubcategory bool
	Confirm         bool
	IdempotencyKey  string
	OwnerIDs        []string
}

type Report struct {
	TotalRows           int                            `json:"total_rows"`
	ProcessedRows       int                            `json:"processed_rows,omitempty"`
	ValidRows           int                            `json:"valid_rows"`
	TransferRows        int                            `json:"transfer_rows,omitempty"`
	ListRows            int                            `json:"list_rows,omitempty"`
	SkippedDuplicates   int                            `json:"skipped_duplicates"`
	CreatedTransactions int                            `json:"created_transactions,omitempty"`
	Errors              []RowError                     `json:"errors"`
	Logs                []string                       `json:"logs,omitempty"`
	Preview             []PreviewItem                  `json:"preview"`
	WalletsToCreate     []string                       `json:"wallets_to_create"`
	WalletMappings      []WalletMappingSuggestion      `json:"wallet_mappings"`
	CategoryMappings    []CategoryMappingSuggestion    `json:"category_mappings"`
	SubcategoryMappings []SubcategoryMappingSuggestion `json:"subcategory_mappings"`
	CategoriesToCreate  []string                       `json:"categories_to_create"`
}

type ExportFilters struct {
	From       string
	To         string
	WalletID   string
	CategoryID string
	Format     string // cubux | buhgalter
}
