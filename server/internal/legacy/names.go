package legacy

// TableMap is the approved v1 → v2 table glossary. The importer is the only
// place that translates SQLite names into the PostgreSQL schema.
var TableMap = map[string]string{
	"accounts":           "wallets",
	"households":         "family",
	"household_members":  "family_members",
	"household_invites":  "family_invites",
	"merchants":          "shops",
	"merchant_aliases":   "shop_aliases",
	"feature_flags":      "features",
	"import_idempotency": "import_keys",
	"budget_alert_sent":  "budget_alerts",
}

// ColumnMap is applied after the table rename. Keys are v2 table names.
var ColumnMap = map[string]map[string]string{
	"wallets": {
		"payment_account_id":           "payment_wallet_id",
		"auto_topup_source_account_id": "auto_topup_source_wallet_id",
	},
	"family_members": {"household_id": "family_id"},
	"family_invites": {"household_id": "family_id"},
	"shop_aliases":   {"merchant_id": "shop_id"},
	"subscriptions":  {"account_id": "wallet_id"},
	"transactions": {
		"account_id":          "wallet_id",
		"transfer_account_id": "transfer_wallet_id",
		"merchant_id":         "shop_id",
	},
	"transaction_templates": {
		"account_id":    "wallet_id",
		"to_account_id": "to_wallet_id",
		"merchant_id":   "shop_id",
	},
	"category_rules":                       {"default_account_id": "default_wallet_id"},
	"recurring_operations":                 {"account_id": "wallet_id"},
	"credits":                              {"debit_account_id": "debit_wallet_id"},
	"budgets":                              {"account_id": "wallet_id"},
	"notification_intercept_bank_bindings": {"account_id": "wallet_id"},
	"notification_intercept_card_bindings": {"account_id": "wallet_id"},
	"receipt_imports":                      {"fns_check_url": "check_url"},
}

//func DestTable(src string) string {
//	if dst, ok := TableMap[src]; ok {
//		return dst
//	}
//	return src
//}

func DestColumn(destTable, srcCol string) string {
	if cols, ok := ColumnMap[destTable]; ok {
		if dst, ok := cols[srcCol]; ok {
			return dst
		}
	}
	switch srcCol {
	case "account_id":
		return "wallet_id"
	case "merchant_id":
		return "shop_id"
	case "household_id":
		return "family_id"
	default:
		return srcCol
	}
}
