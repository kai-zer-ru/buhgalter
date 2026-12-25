package receipt

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"strings"
	"time"

	sqlcdb "github.com/kai-zer-ru/buhgalter/internal/db/sqlc"
	"github.com/kai-zer-ru/buhgalter/internal/receipt/fiscal"
)

// DB cache first, then external API.
func ParseForUser(ctx context.Context, db *sql.DB, userID, qr string, fetcher Fetcher) (fiscal.ParsedReceipt, error) {
	params, err := fiscal.ParseQR(qr)
	if err != nil {
		return fiscal.ParsedReceipt{}, err
	}
	if out, ok, err := previewFromFiscalCache(ctx, db, userID, params); err != nil {
		return fiscal.ParsedReceipt{}, err
	} else if ok {
		return finishParsedReceipt(ctx, db, userID, out), nil
	}
	if out, ok, err := previewFromReceiptImport(ctx, db, userID, params); err != nil {
		return fiscal.ParsedReceipt{}, err
	} else if ok {
		_ = saveFiscalPreview(ctx, db, userID, params, out)
		return finishParsedReceipt(ctx, db, userID, out), nil
	}
	out, err := fetcher.FetchReceipt(ctx, qr)
	if err != nil {
		return fiscal.ParsedReceipt{}, err
	}
	if err := saveFiscalPreview(ctx, db, userID, params, out); err != nil {
		return fiscal.ParsedReceipt{}, err
	}
	return finishParsedReceipt(ctx, db, userID, out), nil
}

func finishParsedReceipt(ctx context.Context, db *sql.DB, userID string, out fiscal.ParsedReceipt) fiscal.ParsedReceipt {
	applyLedgerFlags(ctx, db, userID, &out)
	return out
}

func previewFromFiscalCache(ctx context.Context, db *sql.DB, userID string, params fiscal.QRParams) (fiscal.ParsedReceipt, bool, error) {
	raw, err := queries(db).GetReceiptFiscalPreview(ctx, sqlcdb.GetReceiptFiscalPreviewParams{
		UserID:               userID,
		FiscalDriveNumber:    params.FiscalDriveNumber,
		FiscalDocumentNumber: params.FiscalDocumentNumber,
		FiscalSign:           params.FiscalSign,
	})
	if errors.Is(err, sql.ErrNoRows) {
		return fiscal.ParsedReceipt{}, false, nil
	}
	if err != nil {
		return fiscal.ParsedReceipt{}, false, err
	}
	out, err := parsedReceiptFromJSON(raw)
	if err != nil {
		return fiscal.ParsedReceipt{}, false, err
	}
	return out, true, nil
}

func saveFiscalPreview(ctx context.Context, db *sql.DB, userID string, params fiscal.QRParams, receipt fiscal.ParsedReceipt) error {
	if !isValidPreviewReceipt(receipt, params) {
		return nil
	}
	raw, err := json.Marshal(receipt)
	if err != nil {
		return err
	}
	now := time.Now().UTC().Format(time.RFC3339)
	return queries(db).UpsertReceiptFiscalPreview(ctx, sqlcdb.UpsertReceiptFiscalPreviewParams{
		UserID:               userID,
		FiscalDriveNumber:    params.FiscalDriveNumber,
		FiscalDocumentNumber: params.FiscalDocumentNumber,
		FiscalSign:           params.FiscalSign,
		ResultJson:           string(raw),
		FetchedAt:            now,
	})
}

func isValidPreviewReceipt(receipt fiscal.ParsedReceipt, params fiscal.QRParams) bool {
	if receipt.TotalSum <= 0 && len(receipt.Items) == 0 {
		return false
	}
	if strings.TrimSpace(receipt.FiscalDriveNumber) == "" {
		return false
	}
	if receipt.FiscalDriveNumber != params.FiscalDriveNumber ||
		receipt.FiscalDocumentNumber != params.FiscalDocumentNumber ||
		receipt.FiscalSign != params.FiscalSign {
		return false
	}
	return true
}

func parsedReceiptFromJSON(raw string) (fiscal.ParsedReceipt, error) {
	var out fiscal.ParsedReceipt
	if err := json.Unmarshal([]byte(raw), &out); err != nil {
		return fiscal.ParsedReceipt{}, err
	}
	if strings.TrimSpace(out.CheckURL) == "" {
		out.CheckURL = fiscal.CheckURL(fiscal.QRParams{
			DateTime:             out.DateTime,
			TotalSumKopecks:      out.TotalSum,
			FiscalDriveNumber:    out.FiscalDriveNumber,
			FiscalDocumentNumber: out.FiscalDocumentNumber,
			FiscalSign:           out.FiscalSign,
			OperationType:        "1",
		})
	}
	return out, nil
}

func previewFromReceiptImport(ctx context.Context, db *sql.DB, userID string, params fiscal.QRParams) (fiscal.ParsedReceipt, bool, error) {
	q := queries(db)
	importID, err := q.GetReceiptImportByFiscalKey(ctx, sqlcdb.GetReceiptImportByFiscalKeyParams{
		UserID:               userID,
		FiscalDriveNumber:    params.FiscalDriveNumber,
		FiscalDocumentNumber: params.FiscalDocumentNumber,
		FiscalSign:           params.FiscalSign,
	})
	if errors.Is(err, sql.ErrNoRows) {
		return fiscal.ParsedReceipt{}, false, nil
	}
	if err != nil {
		return fiscal.ParsedReceipt{}, false, err
	}
	row, err := q.GetReceiptImportByID(ctx, sqlcdb.GetReceiptImportByIDParams{ID: importID, OwnerIds: []string{userID}})
	if err != nil {
		return fiscal.ParsedReceipt{}, false, err
	}
	payload, err := fiscal.PayloadFromJSON(row.PayloadJson)
	if err != nil {
		return fiscal.ParsedReceipt{}, false, err
	}
	out, err := fiscal.ParsedFromPayload(payload, row.CheckUrl)
	if err != nil {
		return fiscal.ParsedReceipt{}, false, err
	}
	return out, true, nil
}
