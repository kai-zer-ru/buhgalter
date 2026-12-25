package receipt

import (
	"context"
	"database/sql"
	"errors"
	"net/http"
	"strings"
	"sync"
	"time"

	"github.com/kai-zer-ru/buhgalter/internal/app_error"
	"github.com/kai-zer-ru/buhgalter/internal/db"
	sqlcdb "github.com/kai-zer-ru/buhgalter/internal/db/sqlc"
	"github.com/kai-zer-ru/buhgalter/internal/notify"
	"github.com/kai-zer-ru/buhgalter/internal/receipt/fiscal"
	"github.com/kai-zer-ru/buhgalter/internal/receipt/proverkacheka"
)

var ErrAPINotConfigured = errors.New("receipt api not configured")

func ResolveAPIToken(ctx context.Context, sqlDB *sql.DB) (string, error) {
	q := sqlcdb.New(sqlDB)
	enc, err := q.GetReceiptAPITokenEncrypted(ctx)
	if err != nil {
		return "", err
	}
	if strings.TrimSpace(enc) == "" {
		return "", nil
	}
	secret, err := notify.ResolveSecretKey(ctx, sqlDB)
	if err != nil {
		return "", err
	}
	box, err := notify.NewSecretBox(secret)
	if err != nil {
		return "", nil
	}
	token, err := box.Decrypt(enc)
	if err != nil {
		return "", nil
	}
	return strings.TrimSpace(token), nil
}

func APIConfigured(ctx context.Context, sqlDB *sql.DB) (bool, error) {
	token, err := ResolveAPIToken(ctx, sqlDB)
	return token != "", err
}

const receiptTokenCacheTTL = 5 * time.Minute

var (
	receiptTokenCacheMu  sync.Mutex
	receiptTokenCached   string
	receiptTokenCachedAt time.Time
)

func resolveCachedAPIToken(ctx context.Context, sqlDB *sql.DB) (string, error) {
	receiptTokenCacheMu.Lock()
	defer receiptTokenCacheMu.Unlock()
	if receiptTokenCached != "" && time.Since(receiptTokenCachedAt) < receiptTokenCacheTTL {
		return receiptTokenCached, nil
	}
	token, err := ResolveAPIToken(ctx, sqlDB)
	if err != nil {
		return "", err
	}
	receiptTokenCached = token
	receiptTokenCachedAt = time.Now()
	return token, nil
}

func InvalidateReceiptTokenCache() {
	receiptTokenCacheMu.Lock()
	receiptTokenCached = ""
	receiptTokenCachedAt = time.Time{}
	receiptTokenCacheMu.Unlock()
}

type TokenFetcher struct {
	DB *sql.DB
}

func (f TokenFetcher) FetchReceipt(ctx context.Context, qr string) (fiscal.ParsedReceipt, error) {
	token, err := resolveCachedAPIToken(ctx, f.DB)
	if err != nil {
		return fiscal.ParsedReceipt{}, err
	}
	if token == "" {
		return fiscal.ParsedReceipt{}, ErrAPINotConfigured
	}
	return proverkacheka.NewClient(token).FetchReceipt(ctx, qr)
}

func RequireAPIConfigured(store *db.Handle) func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			ok, err := APIConfigured(r.Context(), store.DB())
			if err != nil {
				app_error.WriteInternal(w, r, err)
				return
			}
			if !ok {
				writeAPINotConfigured(w, r)
				return
			}
			next.ServeHTTP(w, r)
		})
	}
}

func writeAPINotConfigured(w http.ResponseWriter, r *http.Request) {
	app_error.WriteL(w, r, http.StatusServiceUnavailable, "ERR_RECEIPT_API_NOT_CONFIGURED", "ERR_RECEIPT_API_NOT_CONFIGURED", "ERR_RECEIPT_API_NOT_CONFIGURED")
}

func StoreAPIToken(ctx context.Context, sqlDB *sql.DB, plainToken string) error {
	plainToken = strings.TrimSpace(plainToken)
	if plainToken == "" {
		return errors.New("empty token")
	}
	secret, err := notify.ResolveSecretKey(ctx, sqlDB)
	if err != nil {
		return err
	}
	secret = strings.TrimSpace(secret)
	if secret == "" {
		return errors.New("notification secret not configured")
	}
	box, err := notify.NewSecretBox(secret)
	if err != nil {
		return err
	}
	cipher, err := box.Encrypt(plainToken)
	if err != nil {
		return err
	}
	if err := sqlcdb.New(sqlDB).UpdateReceiptAPIToken(ctx, cipher); err != nil {
		return err
	}
	InvalidateReceiptTokenCache()
	return nil
}
