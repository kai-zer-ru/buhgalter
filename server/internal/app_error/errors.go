package app_error

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"regexp"
	"strings"

	"github.com/kai-zer-ru/buhgalter/internal/locale"
)

type errSlotKey struct{}

type errSlot struct {
	err error
}

var (
	pgURLPassword = regexp.MustCompile(`(?i)(postgres(?:ql)?://[^:/?#\s]+):([^@/\s]+)@`)
	passwordKV    = regexp.MustCompile(`(?i)(password\s*=\s*)([^\s&]+)`)
)

const (
	Unauthorized           = "UNAUTHORIZED"
	Forbidden              = "FORBIDDEN"
	InvalidCredentials     = "INVALID_CREDENTIALS"
	RegistrationDisabled   = "REGISTRATION_DISABLED"
	FeatureDisabled        = "FEATURE_DISABLED"
	RateLimited            = "RATE_LIMITED"
	ValidationError        = "VALIDATION_ERROR"
	PasswordsMismatch      = "PASSWORDS_MISMATCH"
	InvalidCurrentPassword = "INVALID_CURRENT_PASSWORD"
	PasswordTooShort       = "PASSWORD_TOO_SHORT"
	PasswordTooWeak        = "PASSWORD_TOO_WEAK"
	PasswordUnchanged      = "PASSWORD_UNCHANGED"
	InternalError          = "INTERNAL_ERROR"
	NotFound               = "NOT_FOUND"
	Conflict               = "CONFLICT"
	AlreadyConfigured      = "ALREADY_CONFIGURED"
	ServiceUnavailable     = "SERVICE_UNAVAILABLE"
	UserPendingModeration  = "USER_PENDING_MODERATION"
	UserBanned             = "USER_BANNED"
	UserStatusInvalid      = "USER_STATUS_INVALID"
	UserStatusTransition   = "USER_STATUS_TRANSITION"
)

type ErrorBody struct {
	Code    string `json:"code"`
	Message string `json:"message"`
	Field   string `json:"field,omitempty"`
}

type Response struct {
	Error ErrorBody `json:"error"`
}

func WriteField(w http.ResponseWriter, status int, code, message, field string) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(Response{
		Error: ErrorBody{Code: code, Message: message, Field: field},
	})
}

func WriteL(w http.ResponseWriter, r *http.Request, status int, code, msgKey, fallback string) {
	WriteField(w, status, code, locale.T(r, msgKey, fallback), inferField(msgKey))
}

func WriteR(w http.ResponseWriter, r *http.Request, status int, code string, msgKey ...string) {
	key := code
	if len(msgKey) > 0 && strings.TrimSpace(msgKey[0]) != "" {
		key = msgKey[0]
	}
	WriteL(w, r, status, code, key, key)
}

func WithErrorSlot(ctx context.Context) context.Context {
	if ctx == nil {
		ctx = context.Background()
	}
	if _, ok := ctx.Value(errSlotKey{}).(*errSlot); ok {
		return ctx
	}
	return context.WithValue(ctx, errSlotKey{}, &errSlot{})
}

func NoteError(r *http.Request, err error) {
	if r == nil {
		return
	}
	slot, _ := r.Context().Value(errSlotKey{}).(*errSlot)
	if slot == nil {
		return
	}
	if err == nil {
		err = errors.New("internal error without cause")
	}
	slot.err = err
}

func RequestError(r *http.Request) error {
	if r == nil {
		return nil
	}
	slot, _ := r.Context().Value(errSlotKey{}).(*errSlot)
	if slot == nil {
		return nil
	}
	return slot.err
}

func RedactLog(msg string) string {
	msg = pgURLPassword.ReplaceAllString(msg, `${1}:[REDACTED]@`)
	return passwordKV.ReplaceAllString(msg, `${1}[REDACTED]`)
}

func WriteInternal(w http.ResponseWriter, r *http.Request, err error) {
	NoteError(r, err)
	WriteR(w, r, http.StatusInternalServerError, InternalError)
}

func WriteUnavailable(w http.ResponseWriter, r *http.Request, err error) {
	NoteError(r, err)
	WriteR(w, r, http.StatusServiceUnavailable, ServiceUnavailable)
}

func WriteDetail(w http.ResponseWriter, r *http.Request, status int, code, msgKey, detail string) {
	WriteField(w, status, code, locale.T(r, msgKey, detail), inferField(msgKey))
}

func WriteJSON(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(v)
}

func DecodeJSON(w http.ResponseWriter, r *http.Request, dst any) bool {
	if err := json.NewDecoder(r.Body).Decode(dst); err != nil {
		WriteR(w, r, http.StatusBadRequest, ValidationError, "ERR_INVALID_JSON")
		return false
	}
	return true
}

func DecodeJSONOptional(w http.ResponseWriter, r *http.Request, dst any) bool {
	if r.Body == nil {
		return true
	}
	if err := json.NewDecoder(r.Body).Decode(dst); err != nil && !errors.Is(err, io.EOF) {
		WriteR(w, r, http.StatusBadRequest, ValidationError, "ERR_INVALID_JSON")
		return false
	}
	return true
}

func inferField(msgKey string) string {
	switch msgKey {
	case "ERR_INVALID_JSON":
		return "body"
	case "ERR_INVALID_AMOUNT", "ERR_TX_AMOUNT_POSITIVE", "ERR_SETTLE_AMOUNT":
		return "amount"
	case "ERR_TRANSFER_TO_AMOUNT_REQUIRED", "ERR_TRANSFER_TO_AMOUNT_MISMATCH":
		return "to_amount"
	case "ERR_BUDGET_CURRENCY_IMMUTABLE":
		return "currency"
	case "ERR_INVALID_DUE_DATE":
		return "due_date"
	case "ERR_INVALID_DEBT_DATE":
		return "debt_date"
	case "ERR_PERIOD_DATE":
		return "period"
	case "ERR_GROUP_BY":
		return "group_by"
	case "ERR_WALLET_NOT_FOUND", "ERR_WALLET_ARCHIVED", "ERR_WALLET_ARCHIVED_EDIT", "ERR_WALLET_PRIMARY_ARCHIVED", "ERR_WALLET_PRIMARY_CREDIT_CARD", "ERR_CREDIT_CARD_ARCHIVE_NOT_FULLY_PAID", "ERR_CREDIT_CARD_LIMIT_DECREASE_NOT_FULLY_PAID", "ERR_WALLET_CREDIT_LIMIT_IMMUTABLE", "ERR_WALLET_INVALID_CREDIT_LIMIT":
		return "wallet_id"
	case "ERR_WALLET_BANK_REQUIRED", "ERR_WALLET_BANK_FORBIDDEN", "ERR_WALLET_BANK_NOT_FOUND":
		return "bank_id"
	case "ERR_CREDIT_INVALID_TERM":
		return "term_months"
	case "ERR_CREDIT_INVALID_INTERVAL":
		return "payment_interval"
	case "ERR_CREDIT_INVALID_PAYMENT":
		return "monthly_payment"
	case "ERR_CREDIT_INVALID_DEBIT_TIME":
		return "debit_time_local"
	case "ERR_CREDIT_INVALID_KIND":
		return "credit_kind"
	case "ERR_CREDIT_INVALID_MORTGAGE":
		return "property_price"
	case "ERR_CREDIT_COMPLETE_DATE":
		return "payment_date"
	case "ERR_CREDIT_INVALID_STATUS":
		return "status"
	case "CONFLICT_LOGIN_TAKEN", "ERR_LOGIN_LENGTH", "ERR_LOGIN_PASSWORD_REQUIRED":
		return "login"
	case "PASSWORD_TOO_SHORT", "PASSWORD_TOO_WEAK", "PASSWORDS_MISMATCH",
		"INVALID_CURRENT_PASSWORD", "PASSWORD_UNCHANGED":
		return "password"
	default:
		return ""
	}
}
