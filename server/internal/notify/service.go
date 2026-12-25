package notify

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/kai-zer-ru/buhgalter/internal/db"
	sqlcdb "github.com/kai-zer-ru/buhgalter/internal/db/sqlc"
	"github.com/kai-zer-ru/buhgalter/internal/features"
	"github.com/kai-zer-ru/buhgalter/internal/settings_cache"
	"github.com/kai-zer-ru/buhgalter/internal/time_util"
)

type TemplateView struct {
	TriggerType      string         `json:"trigger_type"`
	Template         string         `json:"template"`
	Placeholders     []string       `json:"placeholders"`
	IsCustom         bool           `json:"is_custom"`
	KeyboardTelegram InlineKeyboard `json:"keyboard_telegram"`
	KeyboardMax      InlineKeyboard `json:"keyboard_max"`
}

type SettingsView struct {
	SecretKeyConfigured           bool           `json:"secret_key_configured"`
	TelegramEnabled               bool           `json:"telegram_enabled"`
	TelegramConfigured            bool           `json:"telegram_configured"`
	TelegramChatID                *string        `json:"telegram_chat_id,omitempty"`
	MaxEnabled                    bool           `json:"max_enabled"`
	MaxConfigured                 bool           `json:"max_configured"`
	MaxProvider                   *string        `json:"max_provider,omitempty"`
	MaxUserID                     *int64         `json:"max_user_id,omitempty"`
	MaxRecipientID                *int64         `json:"max_recipient_id,omitempty"`
	TriggerDebt                   bool           `json:"trigger_debt"`
	TriggerCredit                 bool           `json:"trigger_credit"`
	TriggerPlanned                bool           `json:"trigger_planned"`
	TriggerNegativeBalance        bool           `json:"trigger_negative_balance"`
	TriggerBudget                 bool           `json:"trigger_budget"`
	TriggerAutoTopupDisabled      bool           `json:"trigger_auto_topup_disabled"`
	TriggerUserRegistration       bool           `json:"trigger_user_registration"`
	TriggerPasswordReset          bool           `json:"trigger_password_reset"`
	TriggerSubscription           bool           `json:"trigger_subscription"`
	TriggerSavings                bool           `json:"trigger_savings"`
	SavingsDeadlineDaysBefore     int64          `json:"savings_deadline_days_before"`
	DebtDaysBefore                int64          `json:"debt_days_before"`
	MyDebtOverdueDaysLimit        int64          `json:"my_debt_overdue_days_limit"`
	OwedDebtOverdueStartAfterDays int64          `json:"owed_debt_overdue_start_after_days"`
	OwedDebtOverdueDaysLimit      int64          `json:"owed_debt_overdue_days_limit"`
	CreditDaysBefore              int64          `json:"credit_days_before"`
	SubscriptionDaysBefore        int64          `json:"subscription_days_before"`
	NotificationTimeLocal         string         `json:"notification_time_local"`
	KeyboardTelegram              InlineKeyboard `json:"keyboard_telegram"`
	KeyboardMax                   InlineKeyboard `json:"keyboard_max"`
	Templates                     []TemplateView `json:"templates"`
}

type TemplateUpdate struct {
	TriggerType      string          `json:"trigger_type"`
	Template         string          `json:"template"`
	KeyboardTelegram *InlineKeyboard `json:"keyboard_telegram,omitempty"`
	KeyboardMax      *InlineKeyboard `json:"keyboard_max,omitempty"`
}

type UpdateSettingsInput struct {
	TelegramEnabled               *bool            `json:"telegram_enabled,omitempty"`
	TelegramBotToken              *string          `json:"telegram_bot_token,omitempty"`
	TelegramChatID                *string          `json:"telegram_chat_id,omitempty"`
	MaxEnabled                    *bool            `json:"max_enabled,omitempty"`
	MaxProvider                   *string          `json:"max_provider,omitempty"`
	MaxToken                      *string          `json:"max_token,omitempty"`
	MaxUserID                     *int64           `json:"max_user_id,omitempty"`
	MaxRecipientID                *int64           `json:"max_recipient_id,omitempty"`
	TriggerDebt                   *bool            `json:"trigger_debt,omitempty"`
	TriggerCredit                 *bool            `json:"trigger_credit,omitempty"`
	TriggerPlanned                *bool            `json:"trigger_planned,omitempty"`
	TriggerNegativeBalance        *bool            `json:"trigger_negative_balance,omitempty"`
	TriggerBudget                 *bool            `json:"trigger_budget,omitempty"`
	TriggerAutoTopupDisabled      *bool            `json:"trigger_auto_topup_disabled,omitempty"`
	TriggerUserRegistration       *bool            `json:"trigger_user_registration,omitempty"`
	TriggerPasswordReset          *bool            `json:"trigger_password_reset,omitempty"`
	TriggerSubscription           *bool            `json:"trigger_subscription,omitempty"`
	TriggerSavings                *bool            `json:"trigger_savings,omitempty"`
	SavingsDeadlineDaysBefore     *int64           `json:"savings_deadline_days_before,omitempty"`
	DebtDaysBefore                *int64           `json:"debt_days_before,omitempty"`
	MyDebtOverdueDaysLimit        *int64           `json:"my_debt_overdue_days_limit,omitempty"`
	OwedDebtOverdueStartAfterDays *int64           `json:"owed_debt_overdue_start_after_days,omitempty"`
	OwedDebtOverdueDaysLimit      *int64           `json:"owed_debt_overdue_days_limit,omitempty"`
	CreditDaysBefore              *int64           `json:"credit_days_before,omitempty"`
	SubscriptionDaysBefore        *int64           `json:"subscription_days_before,omitempty"`
	NotificationTimeLocal         *string          `json:"notification_time_local,omitempty"`
	KeyboardTelegram              *InlineKeyboard  `json:"keyboard_telegram,omitempty"`
	KeyboardMax                   *InlineKeyboard  `json:"keyboard_max,omitempty"`
	Templates                     []TemplateUpdate `json:"templates,omitempty"`
}

type PreviewInput struct {
	TriggerType      string          `json:"trigger_type"`
	Template         string          `json:"template"`
	KeyboardTelegram *InlineKeyboard `json:"keyboard_telegram,omitempty"`
	KeyboardMax      *InlineKeyboard `json:"keyboard_max,omitempty"`
}

type PreviewResult struct {
	Text             string         `json:"text"`
	KeyboardTelegram InlineKeyboard `json:"keyboard_telegram"`
	KeyboardMax      InlineKeyboard `json:"keyboard_max"`
}

func GetSettings(ctx context.Context, sqlDB *sql.DB, userID string) (SettingsView, error) {
	var view SettingsView
	err := db.WithBusyRetry(ctx, 6, func() error {
		var err error
		view, err = getSettingsOnce(ctx, sqlDB, userID)
		return err
	})
	return view, err
}

func getSettingsOnce(ctx context.Context, sqlDB *sql.DB, userID string) (SettingsView, error) {
	q := sqlcdb.New(sqlDB)
	if err := q.EnsureNotificationSettings(ctx, userID); err != nil {
		return SettingsView{}, err
	}
	settings, err := q.GetNotificationSettings(ctx, userID)
	if err != nil {
		return SettingsView{}, err
	}
	templates, err := q.ListNotificationTemplates(ctx, userID)
	if err != nil {
		return SettingsView{}, err
	}
	language, err := userLanguage(ctx, sqlDB, userID)
	if err != nil {
		return SettingsView{}, err
	}
	isAdmin, err := userIsAdmin(ctx, sqlDB, userID)
	if err != nil {
		return SettingsView{}, err
	}
	regEnabled, err := registrationEnabled(ctx, sqlDB)
	if err != nil {
		return SettingsView{}, err
	}
	custom := make(map[string]sqlcdb.NotificationTemplate, len(templates))
	for _, tpl := range templates {
		custom[tpl.TriggerType] = tpl
	}
	globalTG, _ := ParseInlineKeyboard(settings.KeyboardTelegram)
	globalMax, _ := ParseInlineKeyboard(settings.KeyboardMax)
	view := SettingsView{
		SecretKeyConfigured:           SecretKeyConfigured(ctx, sqlDB),
		TelegramEnabled:               settings.TelegramEnabled,
		TelegramConfigured:            strings.TrimSpace(derefStr(settings.TelegramBotToken)) != "" && strings.TrimSpace(derefStr(settings.TelegramChatID)) != "",
		TelegramChatID:                settings.TelegramChatID,
		MaxEnabled:                    settings.MaxEnabled,
		MaxConfigured:                 strings.TrimSpace(derefStr(settings.MaxToken)) != "" && (settings.MaxUserID != nil || settings.MaxRecipientID != nil),
		MaxProvider:                   settings.MaxProvider,
		MaxUserID:                     settings.MaxUserID,
		MaxRecipientID:                settings.MaxRecipientID,
		TriggerDebt:                   settings.TriggerDebt,
		TriggerCredit:                 settings.TriggerCredit,
		TriggerPlanned:                settings.TriggerPlanned,
		TriggerNegativeBalance:        settings.TriggerNegativeBalance,
		TriggerBudget:                 settings.TriggerBudget,
		TriggerAutoTopupDisabled:      settings.TriggerAutoTopupDisabled,
		TriggerUserRegistration:       isAdmin && regEnabled && settings.TriggerUserRegistration,
		TriggerPasswordReset:          isAdmin && settings.TriggerPasswordReset,
		TriggerSubscription:           settings.TriggerSubscription,
		TriggerSavings:                settings.TriggerSavings,
		SavingsDeadlineDaysBefore:     settings.SavingsDeadlineDaysBefore,
		DebtDaysBefore:                settings.DebtDaysBefore,
		MyDebtOverdueDaysLimit:        settings.MyDebtOverdueDaysLimit,
		OwedDebtOverdueStartAfterDays: settings.OwedDebtOverdueStartAfterDays,
		OwedDebtOverdueDaysLimit:      settings.OwedDebtOverdueDaysLimit,
		CreditDaysBefore:              settings.CreditDaysBefore,
		SubscriptionDaysBefore:        settings.SubscriptionDaysBefore,
		NotificationTimeLocal:         normalizeNotificationTimeLocal(settings.NotificationTimeLocal),
		KeyboardTelegram:              globalTG,
		KeyboardMax:                   globalMax,
		Templates:                     make([]TemplateView, 0, len(TriggerOrder)),
	}
	for _, trigger := range TriggerOrder {
		if !isAdmin && IsAdminOnlyTrigger(trigger) {
			continue
		}
		if RequiresRegistrationEnabled(trigger) && !regEnabled {
			continue
		}
		tpl, ok := custom[trigger]
		tplTG := EmptyInlineKeyboard()
		tplMax := EmptyInlineKeyboard()
		if ok {
			tplTG, _ = ParseInlineKeyboard(tpl.KeyboardTelegram)
			tplMax, _ = ParseInlineKeyboard(tpl.KeyboardMax)
		}
		view.Templates = append(view.Templates, TemplateView{
			TriggerType:      trigger,
			Template:         choose(ok, tpl.Template, DefaultTemplate(language, trigger)),
			Placeholders:     AvailablePlaceholders(trigger),
			IsCustom:         ok,
			KeyboardTelegram: tplTG,
			KeyboardMax:      tplMax,
		})
	}
	return view, nil
}

func UpdateSettings(ctx context.Context, db *sql.DB, userID string, in UpdateSettingsInput, box *SecretBox) (SettingsView, error) {
	tx, err := db.BeginTx(ctx, nil)
	if err != nil {
		return SettingsView{}, err
	}
	defer func() { _ = tx.Rollback() }()

	q := sqlcdb.New(tx)
	if err := q.EnsureNotificationSettings(ctx, userID); err != nil {
		return SettingsView{}, err
	}
	settings, err := q.GetNotificationSettings(ctx, userID)
	if err != nil {
		return SettingsView{}, err
	}
	isAdmin, err := userIsAdmin(ctx, db, userID)
	if err != nil {
		return SettingsView{}, err
	}

	triggerDebt := settings.TriggerDebt
	if in.TriggerDebt != nil {
		triggerDebt = *in.TriggerDebt
	}
	triggerCredit := settings.TriggerCredit
	if in.TriggerCredit != nil {
		triggerCredit = *in.TriggerCredit
	}
	triggerPlanned := settings.TriggerPlanned
	if in.TriggerPlanned != nil {
		triggerPlanned = *in.TriggerPlanned
	}
	triggerSubscription := settings.TriggerSubscription
	if in.TriggerSubscription != nil {
		triggerSubscription = *in.TriggerSubscription
	}
	if in.DebtDaysBefore != nil && !PolicySettingEnabled(triggerDebt, triggerCredit, triggerPlanned, triggerSubscription, "debt_days_before") {
		return SettingsView{}, fmt.Errorf("debt_days_before requires trigger_debt to be enabled")
	}
	if in.MyDebtOverdueDaysLimit != nil && !PolicySettingEnabled(triggerDebt, triggerCredit, triggerPlanned, triggerSubscription, "my_debt_overdue_days_limit") {
		return SettingsView{}, fmt.Errorf("my_debt_overdue_days_limit requires trigger_debt to be enabled")
	}
	if in.OwedDebtOverdueStartAfterDays != nil && !PolicySettingEnabled(triggerDebt, triggerCredit, triggerPlanned, triggerSubscription, "owed_debt_overdue_start_after_days") {
		return SettingsView{}, fmt.Errorf("owed_debt_overdue_start_after_days requires trigger_debt to be enabled")
	}
	if in.OwedDebtOverdueDaysLimit != nil && !PolicySettingEnabled(triggerDebt, triggerCredit, triggerPlanned, triggerSubscription, "owed_debt_overdue_days_limit") {
		return SettingsView{}, fmt.Errorf("owed_debt_overdue_days_limit requires trigger_debt to be enabled")
	}
	if in.CreditDaysBefore != nil && !PolicySettingEnabled(triggerDebt, triggerCredit, triggerPlanned, triggerSubscription, "credit_days_before") {
		return SettingsView{}, fmt.Errorf("credit_days_before requires trigger_credit to be enabled")
	}
	if in.SubscriptionDaysBefore != nil && !PolicySettingEnabled(triggerDebt, triggerCredit, triggerPlanned, triggerSubscription, "subscription_days_before") {
		return SettingsView{}, fmt.Errorf("subscription_days_before requires trigger_subscription to be enabled")
	}
	if in.NotificationTimeLocal != nil && !PolicySettingEnabled(triggerDebt, triggerCredit, triggerPlanned, triggerSubscription, "notification_time_local") {
		return SettingsView{}, fmt.Errorf("notification_time_local requires at least one scheduled trigger (debt, credit, planned, or subscription) to be enabled")
	}

	if in.MaxProvider != nil {
		provider := strings.TrimSpace(*in.MaxProvider)
		if provider != "" && provider != MaxProviderA161 && provider != MaxProviderOfficial {
			return SettingsView{}, fmt.Errorf("max_provider must be one of: a161, official")
		}
		settings.MaxProvider = strPtrOrNil(provider)
	}
	if in.DebtDaysBefore != nil {
		if *in.DebtDaysBefore < 0 || *in.DebtDaysBefore > 30 {
			return SettingsView{}, fmt.Errorf("debt_days_before must be in range 0..30")
		}
		settings.DebtDaysBefore = *in.DebtDaysBefore
	}
	if in.CreditDaysBefore != nil {
		if *in.CreditDaysBefore < 0 || *in.CreditDaysBefore > 30 {
			return SettingsView{}, fmt.Errorf("credit_days_before must be in range 0..30")
		}
		settings.CreditDaysBefore = *in.CreditDaysBefore
	}
	if in.SubscriptionDaysBefore != nil {
		if *in.SubscriptionDaysBefore < 0 || *in.SubscriptionDaysBefore > 30 {
			return SettingsView{}, fmt.Errorf("subscription_days_before must be in range 0..30")
		}
		settings.SubscriptionDaysBefore = *in.SubscriptionDaysBefore
	}
	if in.MyDebtOverdueDaysLimit != nil {
		if *in.MyDebtOverdueDaysLimit < 0 || *in.MyDebtOverdueDaysLimit > 365 {
			return SettingsView{}, fmt.Errorf("my_debt_overdue_days_limit must be in range 0..365")
		}
		settings.MyDebtOverdueDaysLimit = *in.MyDebtOverdueDaysLimit
	}
	if in.OwedDebtOverdueStartAfterDays != nil {
		if *in.OwedDebtOverdueStartAfterDays < 0 || *in.OwedDebtOverdueStartAfterDays > 365 {
			return SettingsView{}, fmt.Errorf("owed_debt_overdue_start_after_days must be in range 0..365")
		}
		settings.OwedDebtOverdueStartAfterDays = *in.OwedDebtOverdueStartAfterDays
	}
	if in.OwedDebtOverdueDaysLimit != nil {
		if *in.OwedDebtOverdueDaysLimit < 0 || *in.OwedDebtOverdueDaysLimit > 365 {
			return SettingsView{}, fmt.Errorf("owed_debt_overdue_days_limit must be in range 0..365")
		}
		settings.OwedDebtOverdueDaysLimit = *in.OwedDebtOverdueDaysLimit
	}
	if in.NotificationTimeLocal != nil {
		normalized, err := validateNotificationTimeLocal(*in.NotificationTimeLocal)
		if err != nil {
			return SettingsView{}, err
		}
		settings.NotificationTimeLocal = normalized
	}
	if in.TelegramEnabled != nil {
		settings.TelegramEnabled = *in.TelegramEnabled
	}
	if in.MaxEnabled != nil {
		settings.MaxEnabled = *in.MaxEnabled
	}
	if in.TriggerDebt != nil {
		settings.TriggerDebt = *in.TriggerDebt
	}
	if in.TriggerCredit != nil {
		settings.TriggerCredit = *in.TriggerCredit
	}
	if in.TriggerPlanned != nil {
		settings.TriggerPlanned = *in.TriggerPlanned
	}
	if in.TriggerSubscription != nil {
		settings.TriggerSubscription = *in.TriggerSubscription
	}
	if in.TriggerSavings != nil {
		settings.TriggerSavings = *in.TriggerSavings
	}
	if in.SavingsDeadlineDaysBefore != nil {
		if !settings.TriggerSavings {
			return SettingsView{}, fmt.Errorf("savings_deadline_days_before requires trigger_savings")
		}
		if *in.SavingsDeadlineDaysBefore < 0 || *in.SavingsDeadlineDaysBefore > 30 {
			return SettingsView{}, fmt.Errorf("savings_deadline_days_before must be in range 0..30")
		}
		settings.SavingsDeadlineDaysBefore = *in.SavingsDeadlineDaysBefore
	}
	if in.TriggerNegativeBalance != nil {
		settings.TriggerNegativeBalance = *in.TriggerNegativeBalance
	}
	if in.TriggerBudget != nil {
		settings.TriggerBudget = *in.TriggerBudget
	}
	if in.TriggerAutoTopupDisabled != nil {
		settings.TriggerAutoTopupDisabled = *in.TriggerAutoTopupDisabled
	}
	if in.TriggerUserRegistration != nil {
		if !isAdmin {
			return SettingsView{}, fmt.Errorf("trigger_user_registration is admin-only")
		}
		regEnabled, err := registrationEnabled(ctx, db)
		if err != nil {
			return SettingsView{}, err
		}
		if !regEnabled {
			return SettingsView{}, fmt.Errorf("trigger_user_registration requires registration to be enabled")
		}
		settings.TriggerUserRegistration = *in.TriggerUserRegistration
	}
	if in.TriggerPasswordReset != nil {
		if !isAdmin {
			return SettingsView{}, fmt.Errorf("trigger_password_reset is admin-only")
		}
		settings.TriggerPasswordReset = *in.TriggerPasswordReset
	}
	if in.TelegramChatID != nil {
		settings.TelegramChatID = strPtrOrNil(strings.TrimSpace(*in.TelegramChatID))
	}
	if in.MaxUserID != nil {
		settings.MaxUserID = in.MaxUserID
	}
	if in.MaxRecipientID != nil {
		settings.MaxRecipientID = in.MaxRecipientID
	}
	if in.TelegramBotToken != nil {
		encrypted, err := upsertSecret(*in.TelegramBotToken, box)
		if err != nil {
			return SettingsView{}, err
		}
		settings.TelegramBotToken = encrypted
	}
	if in.MaxToken != nil {
		encrypted, err := upsertSecret(*in.MaxToken, box)
		if err != nil {
			return SettingsView{}, err
		}
		settings.MaxToken = encrypted
	}
	if in.KeyboardTelegram != nil {
		kb := *in.KeyboardTelegram
		kb.Placement = nil
		EnsureButtonIDs(&kb)
		if err := ValidateTelegramKeyboard(kb); err != nil {
			return SettingsView{}, err
		}
		raw, err := MarshalInlineKeyboard(kb)
		if err != nil {
			return SettingsView{}, err
		}
		settings.KeyboardTelegram = raw
	}
	if in.KeyboardMax != nil {
		kb := *in.KeyboardMax
		kb.Placement = nil
		EnsureButtonIDs(&kb)
		if err := ValidateMaxKeyboard(kb); err != nil {
			return SettingsView{}, err
		}
		raw, err := MarshalInlineKeyboard(kb)
		if err != nil {
			return SettingsView{}, err
		}
		settings.KeyboardMax = raw
	}
	existingTemplates, err := q.ListNotificationTemplates(ctx, userID)
	if err != nil {
		return SettingsView{}, err
	}
	existingByTrigger := make(map[string]sqlcdb.NotificationTemplate, len(existingTemplates))
	for _, tpl := range existingTemplates {
		existingByTrigger[tpl.TriggerType] = tpl
	}
	for _, tpl := range in.Templates {
		trigger := strings.TrimSpace(tpl.TriggerType)
		if _, ok := triggerPlaceholders[trigger]; !ok {
			return SettingsView{}, fmt.Errorf("unknown trigger_type: %s", trigger)
		}
		if !isAdmin && IsAdminOnlyTrigger(trigger) {
			return SettingsView{}, fmt.Errorf("unknown trigger_type: %s", trigger)
		}
		if RequiresRegistrationEnabled(trigger) {
			regEnabled, err := registrationEnabled(ctx, db)
			if err != nil {
				return SettingsView{}, err
			}
			if !regEnabled {
				return SettingsView{}, fmt.Errorf("unknown trigger_type: %s", trigger)
			}
		}
		if !TemplateSettingEnabled(settings, trigger) {
			return SettingsView{}, fmt.Errorf("template %s requires its notification setting to be enabled", trigger)
		}
		template := strings.TrimSpace(tpl.Template)
		if len(template) < 1 || len(template) > 500 {
			return SettingsView{}, fmt.Errorf("template length must be in range 1..500")
		}
		if err := ValidateTemplate(trigger, template); err != nil {
			return SettingsView{}, err
		}
		kbTG := emptyKeyboardJSON
		kbMax := emptyKeyboardJSON
		if existing, ok := existingByTrigger[trigger]; ok {
			kbTG = keyboardJSONOrEmpty(existing.KeyboardTelegram)
			kbMax = keyboardJSONOrEmpty(existing.KeyboardMax)
		}
		if tpl.KeyboardTelegram != nil {
			globalKB, _ := ParseInlineKeyboard(settings.KeyboardTelegram)
			normalized := NormalizeTemplateKeyboard(&globalKB, *tpl.KeyboardTelegram)
			if err := ValidateTelegramKeyboard(normalized); err != nil {
				return SettingsView{}, err
			}
			raw, err := MarshalInlineKeyboard(normalized)
			if err != nil {
				return SettingsView{}, err
			}
			kbTG = raw
		}
		if tpl.KeyboardMax != nil {
			globalKB, _ := ParseInlineKeyboard(settings.KeyboardMax)
			normalized := NormalizeTemplateKeyboard(&globalKB, *tpl.KeyboardMax)
			if err := ValidateMaxKeyboard(normalized); err != nil {
				return SettingsView{}, err
			}
			raw, err := MarshalInlineKeyboard(normalized)
			if err != nil {
				return SettingsView{}, err
			}
			kbMax = raw
		}
		if err := q.UpsertNotificationTemplate(ctx, sqlcdb.UpsertNotificationTemplateParams{
			UserID:           userID,
			TriggerType:      trigger,
			Template:         template,
			KeyboardTelegram: kbTG,
			KeyboardMax:      kbMax,
			UpdatedAt:        time.Now().UTC().Format(time.RFC3339),
		}); err != nil {
			return SettingsView{}, err
		}
	}
	if err := q.UpsertNotificationSettings(ctx, sqlcdb.UpsertNotificationSettingsParams{
		UserID:                        userID,
		TelegramEnabled:               settings.TelegramEnabled,
		TelegramBotToken:              settings.TelegramBotToken,
		TelegramChatID:                settings.TelegramChatID,
		MaxEnabled:                    settings.MaxEnabled,
		MaxProvider:                   settings.MaxProvider,
		MaxToken:                      settings.MaxToken,
		MaxUserID:                     settings.MaxUserID,
		MaxRecipientID:                settings.MaxRecipientID,
		TriggerDebt:                   settings.TriggerDebt,
		TriggerCredit:                 settings.TriggerCredit,
		TriggerPlanned:                settings.TriggerPlanned,
		TriggerNegativeBalance:        settings.TriggerNegativeBalance,
		TriggerBudget:                 settings.TriggerBudget,
		TriggerAutoTopupDisabled:      settings.TriggerAutoTopupDisabled,
		TriggerUserRegistration:       settings.TriggerUserRegistration,
		TriggerPasswordReset:          settings.TriggerPasswordReset,
		TriggerSubscription:           settings.TriggerSubscription,
		TriggerSavings:                settings.TriggerSavings,
		SavingsDeadlineDaysBefore:     settings.SavingsDeadlineDaysBefore,
		DebtDaysBefore:                settings.DebtDaysBefore,
		MyDebtOverdueDaysLimit:        settings.MyDebtOverdueDaysLimit,
		OwedDebtOverdueStartAfterDays: settings.OwedDebtOverdueStartAfterDays,
		OwedDebtOverdueDaysLimit:      settings.OwedDebtOverdueDaysLimit,
		CreditDaysBefore:              settings.CreditDaysBefore,
		SubscriptionDaysBefore:        settings.SubscriptionDaysBefore,
		NotificationTimeLocal:         settings.NotificationTimeLocal,
		KeyboardTelegram:              keyboardJSONOrEmpty(settings.KeyboardTelegram),
		KeyboardMax:                   keyboardJSONOrEmpty(settings.KeyboardMax),
		UpdatedAt:                     time.Now().UTC().Format(time.RFC3339),
	}); err != nil {
		return SettingsView{}, err
	}
	if err := tx.Commit(); err != nil {
		return SettingsView{}, err
	}
	return GetSettings(ctx, db, userID)
}

func PreviewTemplate(ctx context.Context, db *sql.DB, userID string, in PreviewInput) (PreviewResult, error) {
	triggerType := strings.TrimSpace(in.TriggerType)
	template := strings.TrimSpace(in.Template)
	empty := PreviewResult{KeyboardTelegram: EmptyInlineKeyboard(), KeyboardMax: EmptyInlineKeyboard()}
	if _, ok := triggerPlaceholders[triggerType]; !ok {
		return empty, fmt.Errorf("unknown trigger_type: %s", triggerType)
	}
	if err := rejectRegistrationDependentTrigger(ctx, db, userID, triggerType); err != nil {
		return empty, err
	}
	if err := rejectTemplateWhenSettingDisabled(ctx, db, userID, triggerType); err != nil {
		return empty, err
	}
	if err := ValidateTemplate(triggerType, template); err != nil {
		return empty, err
	}
	if in.KeyboardTelegram != nil {
		if err := ValidateTelegramKeyboard(*in.KeyboardTelegram); err != nil {
			return empty, err
		}
	}
	if in.KeyboardMax != nil {
		if err := ValidateMaxKeyboard(*in.KeyboardMax); err != nil {
			return empty, err
		}
	}
	localeCode, timezone, currencyCode, err := userFormatting(ctx, db, userID)
	if err != nil {
		return empty, err
	}
	externalURL, err := settings_cache.ExternalURL(ctx, db)
	if err != nil {
		return empty, err
	}
	urlValue := ""
	if externalURL.Valid {
		urlValue = externalURL.String
	}
	data := previewData(triggerType, localeCode, timezone, currencyCode, "", urlValue)
	text, err := Format(triggerType, localeCode, &template, data)
	if err != nil {
		return empty, err
	}

	q := sqlcdb.New(db)
	if err := q.EnsureNotificationSettings(ctx, userID); err != nil {
		return empty, err
	}
	settings, err := q.GetNotificationSettings(ctx, userID)
	if err != nil {
		return empty, err
	}
	templates, err := q.ListNotificationTemplates(ctx, userID)
	if err != nil {
		return empty, err
	}
	triggerTG, triggerMax, shortfallTG, shortfallMax := templateKeyboardsRaw(templates, triggerType)
	if in.KeyboardTelegram != nil {
		raw, err := MarshalInlineKeyboard(*in.KeyboardTelegram)
		if err != nil {
			return empty, err
		}
		triggerTG = raw
	}
	if in.KeyboardMax != nil {
		raw, err := MarshalInlineKeyboard(*in.KeyboardMax)
		if err != nil {
			return empty, err
		}
		triggerMax = raw
	}
	kbTG := PrepareChannelKeyboard(settings.KeyboardTelegram, triggerTG, shortfallTG, data, nil, ChannelTelegram)
	kbMax := PrepareChannelKeyboard(settings.KeyboardMax, triggerMax, shortfallMax, data, nil, ChannelMax)
	result := PreviewResult{Text: text, KeyboardTelegram: EmptyInlineKeyboard(), KeyboardMax: EmptyInlineKeyboard()}
	if kbTG != nil {
		result.KeyboardTelegram = *kbTG
	}
	if kbMax != nil {
		result.KeyboardMax = *kbMax
	}
	return result, nil
}

func ResetTemplates(ctx context.Context, db *sql.DB, userID string, triggerType *string) error {
	q := sqlcdb.New(db)
	if triggerType == nil || strings.TrimSpace(*triggerType) == "" {
		_, err := q.DeleteNotificationTemplatesByUser(ctx, userID)
		return err
	}
	trigger := strings.TrimSpace(*triggerType)
	if _, ok := triggerPlaceholders[trigger]; !ok {
		return fmt.Errorf("unknown trigger_type: %s", trigger)
	}
	if err := rejectRegistrationDependentTrigger(ctx, db, userID, trigger); err != nil {
		return err
	}
	_, err := q.DeleteNotificationTemplate(ctx, sqlcdb.DeleteNotificationTemplateParams{
		UserID:      userID,
		TriggerType: trigger,
	})
	return err
}

func SendTest(ctx context.Context, db *sql.DB, userID string, channel string, box *SecretBox) error {
	q := sqlcdb.New(db)
	if err := q.EnsureNotificationSettings(ctx, userID); err != nil {
		return err
	}
	settings, err := q.GetNotificationSettings(ctx, userID)
	if err != nil {
		return err
	}
	localeCode, timezone, currencyCode, err := userFormatting(ctx, db, userID)
	if err != nil {
		return err
	}
	templates, err := q.ListNotificationTemplates(ctx, userID)
	if err != nil {
		return err
	}
	customMap := make(map[string]string, len(templates))
	for _, tpl := range templates {
		customMap[tpl.TriggerType] = tpl.Template
	}
	var custom *string
	if value, ok := customMap[TriggerTest]; ok {
		custom = &value
	}
	externalURL, err := settings_cache.ExternalURL(ctx, db)
	if err != nil {
		return err
	}
	urlValue := ""
	if externalURL.Valid {
		urlValue = externalURL.String
	}
	channelValue := strings.TrimSpace(channel)
	if channelValue == "" {
		channelValue = ChannelTelegram
	}
	data := previewData(TriggerTest, localeCode, timezone, currencyCode, channelValue, urlValue)
	text, err := Format(TriggerTest, localeCode, custom, data)
	if err != nil {
		return err
	}
	notifier, recipient, err := buildNotifier(settings, channel, box)
	if err != nil {
		_ = appendLog(ctx, q, userID, TriggerTest, channel, nil, nil, "error", text)
		return err
	}
	triggerTG, triggerMax, _, _ := templateKeyboardsRaw(templates, TriggerTest)
	kb := channelKeyboard(settings, channelValue, triggerTG, triggerMax, "", "", data, nil)
	if err := notifier.Send(ctx, recipient, text, kb); err != nil {
		_ = appendLog(ctx, q, userID, TriggerTest, channel, nil, nil, "error", text)
		return err
	}
	return appendLog(ctx, q, userID, TriggerTest, channel, nil, nil, "sent", text)
}

func NotifyAdminsOnPasswordReset(ctx context.Context, db *sql.DB, targetUserID, login, displayName, requestedAt, entityID string) error {
	q := sqlcdb.New(db)
	secret, err := ResolveSecretKey(ctx, db)
	if err != nil {
		return nil
	}
	box, err := NewSecretBox(secret)
	if err != nil {
		return nil
	}
	externalURL, err := settings_cache.ExternalURL(ctx, db)
	if err != nil {
		return err
	}
	externalURLValue := ""
	if externalURL.Valid {
		externalURLValue = externalURL.String
	}
	adminIDs, err := q.ListAdminUserIDs(ctx)
	if err != nil {
		return err
	}
	for _, adminID := range adminIDs {
		if err := q.EnsureNotificationSettings(ctx, adminID); err != nil {
			continue
		}
		settings, err := q.GetNotificationSettings(ctx, adminID)
		if err != nil {
			continue
		}
		if !settings.TriggerPasswordReset {
			continue
		}
		localeCode, timezone, currencyCode, err := userFormatting(ctx, db, adminID)
		if err != nil {
			continue
		}
		templates, err := q.ListNotificationTemplates(ctx, adminID)
		if err != nil {
			continue
		}
		customMap := toTemplateMap(templates)
		display := strings.TrimSpace(displayName)
		if display == "" {
			display = login
		}
		data := FormatData{
			"login":        login,
			"display_name": display,
			"requested_at": time_util.FormatDisplayDateTimeShortInTimezone(requestedAt, timezone),
			"amount":       FormatAmountDisplay(0, currencyCode),
			"reset_url":    ResetURLPlaceholderValue(externalURLValue, localeCode, targetUserID),
		}
		text, err := Format(TriggerPasswordReset, localeCode, customMap[TriggerPasswordReset], data)
		if err != nil {
			continue
		}
		now := time.Now()
		loc, err := time.LoadLocation(defaultTZ(timezone))
		if err != nil {
			loc = time.UTC
		}
		dateKey := now.In(loc).Format("2006-01-02")
		triggerTG, triggerMax, _, _ := templateKeyboardsRaw(templates, TriggerPasswordReset)
		for _, channel := range activeChannels(settings) {
			exists, err := DedupExists(ctx, q, adminID, TriggerPasswordReset, channel, entityID, dateKey)
			if err != nil || exists {
				continue
			}
			notifier, recipient, err := buildNotifier(settings, channel, box)
			if err != nil {
				_ = appendLog(ctx, q, adminID, TriggerPasswordReset, channel, &entityID, &dateKey, "error", text)
				continue
			}
			kb := channelKeyboard(settings, channel, triggerTG, triggerMax, "", "", data, nil)
			if err := notifier.Send(ctx, recipient, text, kb); err != nil {
				_ = appendLog(ctx, q, adminID, TriggerPasswordReset, channel, &entityID, &dateKey, "error", text)
				continue
			}
			_ = appendLog(ctx, q, adminID, TriggerPasswordReset, channel, &entityID, &dateKey, "sent", text)
		}
	}
	return nil
}

func appendLog(ctx context.Context, q *sqlcdb.Queries, userID, triggerType, channel string, entityID, dedupDate *string, status, message string) error {
	msg := message
	return q.InsertNotificationLog(ctx, sqlcdb.InsertNotificationLogParams{
		ID:          uuid.NewString(),
		UserID:      userID,
		TriggerType: triggerType,
		Channel:     channel,
		EntityID:    entityID,
		DedupDate:   dedupDate,
		Status:      status,
		Message:     &msg,
		CreatedAt:   time.Now().UTC().Format(time.RFC3339),
	})
}

func DedupExists(ctx context.Context, q *sqlcdb.Queries, userID, triggerType, channel string, entityID, dedupDate string) (bool, error) {
	count, err := q.ExistsNotificationDedup(ctx, sqlcdb.ExistsNotificationDedupParams{
		UserID:      userID,
		TriggerType: triggerType,
		Channel:     channel,
		EntityID:    strPtrOrNil(entityID),
		DedupDate:   strPtrOrNil(dedupDate),
	})
	return count > 0, err
}

func buildNotifier(settings sqlcdb.NotificationSetting, channel string, box *SecretBox) (Notifier, string, error) {
	switch strings.TrimSpace(channel) {
	case ChannelTelegram:
		token, err := decryptSecret(settings.TelegramBotToken, box)
		if err != nil {
			return nil, "", err
		}
		notifier := &TelegramNotifier{
			Token:  token,
			ChatID: derefStr(settings.TelegramChatID),
		}
		return notifier, derefStr(settings.TelegramChatID), notifier.ValidateConfig()
	case ChannelMax:
		token, err := decryptSecret(settings.MaxToken, box)
		if err != nil {
			return nil, "", err
		}
		provider := derefStr(settings.MaxProvider)
		if provider == MaxProviderOfficial {
			recipient := intToString(settings.MaxRecipientID)
			notifier := &MaxOfficialNotifier{
				Token:       token,
				RecipientID: recipient,
			}
			return notifier, recipient, notifier.ValidateConfig()
		}
		recipient := intToString(settings.MaxUserID)
		notifier := &MaxA161Notifier{
			Token:  token,
			UserID: recipient,
		}
		return notifier, recipient, notifier.ValidateConfig()
	default:
		return nil, "", errors.New("unsupported channel")
	}
}

func upsertSecret(raw string, box *SecretBox) (*string, error) {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return nil, nil
	}
	if box == nil {
		return nil, errors.New("encryption is not configured")
	}
	encrypted, err := box.Encrypt(raw)
	if err != nil {
		return nil, err
	}
	return &encrypted, nil
}

func decryptSecret(raw *string, box *SecretBox) (string, error) {
	if raw == nil || strings.TrimSpace(*raw) == "" {
		return "", nil
	}
	if box == nil {
		return "", errors.New("decryption is not configured")
	}
	return box.Decrypt(*raw)
}

func userLanguage(ctx context.Context, db *sql.DB, userID string) (string, error) {
	language, err := sqlcdb.New(db).GetUserLanguage(ctx, userID)
	if err != nil {
		return "", err
	}
	return NormalizeLocale(language), nil
}

func userIsAdmin(ctx context.Context, db *sql.DB, userID string) (bool, error) {
	isAdmin, err := sqlcdb.New(db).GetUserIsAdmin(ctx, userID)
	if err != nil {
		return false, err
	}
	return isAdmin, nil
}

func registrationEnabled(ctx context.Context, db *sql.DB) (bool, error) {
	return features.IsEnabled(ctx, db, features.Registration)
}

func rejectTemplateWhenSettingDisabled(ctx context.Context, db *sql.DB, userID, triggerType string) error {
	q := sqlcdb.New(db)
	if err := q.EnsureNotificationSettings(ctx, userID); err != nil {
		return err
	}
	settings, err := q.GetNotificationSettings(ctx, userID)
	if err != nil {
		return err
	}
	if TemplateSettingEnabled(settings, triggerType) {
		return nil
	}
	return fmt.Errorf("template %s requires its notification setting to be enabled", triggerType)
}

func rejectRegistrationDependentTrigger(ctx context.Context, db *sql.DB, userID, triggerType string) error {
	if !RequiresRegistrationEnabled(triggerType) {
		return nil
	}
	isAdmin, err := userIsAdmin(ctx, db, userID)
	if err != nil {
		return err
	}
	if !isAdmin {
		return fmt.Errorf("unknown trigger_type: %s", triggerType)
	}
	regEnabled, err := registrationEnabled(ctx, db)
	if err != nil {
		return err
	}
	if !regEnabled {
		return fmt.Errorf("unknown trigger_type: %s", triggerType)
	}
	return nil
}

func userFormatting(ctx context.Context, db *sql.DB, userID string) (localeCode, timezone, currencyCode string, err error) {
	row, err := sqlcdb.New(db).GetUserFormatting(ctx, userID)
	if err != nil {
		return "", "", "", err
	}
	localeCode = row.Language
	timezone = row.Timezone
	currencyCode = row.Currency
	if strings.TrimSpace(timezone) == "" {
		timezone = "Europe/Moscow"
	}
	if strings.TrimSpace(currencyCode) == "" {
		currencyCode = "RUB"
	}
	return NormalizeLocale(localeCode), timezone, currencyCode, nil
}

func previewData(triggerType, localeCode, timezone, currencyCode, channel, externalURL string) FormatData {
	now := time.Now().UTC()
	futureDate := now.Add(48 * time.Hour).Format("2006-01-02 15:04:05")
	channelValue := strings.TrimSpace(channel)
	if channelValue == "" {
		channelValue = ChannelTelegram
	}
	data := FormatData{
		"debtor":        choose(NormalizeLocale(localeCode) == "ru", "Денис", "Denis"),
		"amount":        FormatAmountDisplay(1000000, currencyCode),
		"due_date":      time_util.FormatDisplayDateInTimezone(now.Add(-24*time.Hour).Format(time_util.Layout), timezone),
		"days":          "2",
		"action":        DebtActionPhrase(localeCode, "borrowed"),
		"credit":        choose(NormalizeLocale(localeCode) == "ru", "Ипотека", "Mortgage"),
		"payment_date":  time_util.FormatDisplayDateInTimezone(futureDate, timezone),
		"when":          RelativeWhen(localeCode, futureDate, now, timezone),
		"type":          LocalizedOperationType(localeCode, "expense"),
		"description":   choose(NormalizeLocale(localeCode) == "ru", "Подписка", "Subscription"),
		"date":          time_util.FormatDisplayDateTimeShortInTimezone(now.Format(time_util.Layout), timezone),
		"login":         choose(NormalizeLocale(localeCode) == "ru", "user1", "user1"),
		"display_name":  choose(NormalizeLocale(localeCode) == "ru", "Пользователь", "User"),
		"requested_at":  time_util.FormatDisplayDateTimeShortInTimezone(now.Format(time_util.Layout), timezone),
		"registered_at": time_util.FormatDisplayDateTimeShortInTimezone(now.Format(time_util.Layout), timezone),
		"channel":       channelValue,
	}
	ApplyPreviewURLs(triggerType, data, externalURL, localeCode, currencyCode)
	return data
}

func ApplyPreviewURLs(triggerType string, data FormatData, externalURL, localeCode, currencyCode string) {
	switch triggerType {
	case TriggerDebtOverdue, TriggerDebtDueSoon:
		data["debt_url"] = DebtURLPlaceholderValue(externalURL, localeCode, PreviewDebtID)
	case TriggerCreditPayment:
		data["credit_url"] = CreditURLPlaceholderValue(externalURL, localeCode, PreviewCreditID)
	case TriggerSubscriptionCharge:
		data["name"] = choose(NormalizeLocale(localeCode) == "ru", "Яндекс Плюс", "Yandex Plus")
		data["amount"] = FormatAmountDisplay(29900, currencyCode)
		data["wallet"] = choose(NormalizeLocale(localeCode) == "ru", "Карта", "Card")
		data["description"] = choose(NormalizeLocale(localeCode) == "ru", "своя", "mine")
		data["website_url"] = "https://plus.yandex.ru"
		data["date"] = "2026-08-05"
		data["when"] = choose(NormalizeLocale(localeCode) == "ru", "завтра", "tomorrow")
		data["subscription_url"] = subscriptionURLPlaceholderValue(externalURL, localeCode, "preview-subscription")
	case TriggerPlannedOp:
		data["transaction_url"] = TransactionURLPlaceholderValue(externalURL, localeCode, PreviewTransactionID)
	case TriggerBudgetThreshold:
		data["name"] = choose(NormalizeLocale(localeCode) == "ru", "Продукты", "Groceries")
		data["spent"] = FormatAmountDisplay(240000, currencyCode)
		data["planned"] = FormatAmountDisplay(300000, currencyCode)
		data["percent"] = "80"
		data["budget_url"] = budgetURLPlaceholderValue(externalURL, localeCode)
	case TriggerAutoTopupDisabled:
		data["wallet"] = choose(NormalizeLocale(localeCode) == "ru", "Яндекс", "Yandex")
		data["source_wallet"] = choose(NormalizeLocale(localeCode) == "ru", "Сбер", "Sber")
		data["amount"] = FormatAmountDisplay(250000, currencyCode)
		data["source_balance"] = FormatAmountDisplay(100000, currencyCode)
		data["wallet_url"] = walletURLPlaceholderValue(externalURL, localeCode, PreviewWalletID)
	case TriggerBalanceShortfall:
		data["wallet_url"] = walletURLPlaceholderValue(externalURL, localeCode, PreviewWalletID)
	case TriggerTest:
		data["settings_url"] = SettingsURLPlaceholderValue(externalURL, localeCode)
	case TriggerPasswordReset:
		data["reset_url"] = ResetURLPlaceholderValue(externalURL, localeCode, PreviewResetUserID)
	case TriggerUserRegistration:
		data["moderation_url"] = ModerationURLPlaceholderValue(externalURL, localeCode, PreviewResetUserID)
	}
}

func derefStr(value *string) string {
	if value == nil {
		return ""
	}
	return *value
}

func intToString(value *int64) string {
	if value == nil {
		return ""
	}
	return fmt.Sprintf("%d", *value)
}

func strPtrOrNil(value string) *string {
	value = strings.TrimSpace(value)
	if value == "" {
		return nil
	}
	return &value
}

func choose[T any](ok bool, a T, b T) T {
	if ok {
		return a
	}
	return b
}

func normalizeNotificationTimeLocal(value string) string {
	value = strings.TrimSpace(value)
	if value == "" {
		return "00:00"
	}
	return value
}

func validateNotificationTimeLocal(value string) (string, error) {
	candidate := normalizeNotificationTimeLocal(value)
	if _, err := time.Parse("15:04", candidate); err != nil {
		return "", fmt.Errorf("notification_time_local must be in HH:MM format")
	}
	return candidate, nil
}
