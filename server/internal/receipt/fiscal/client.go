package fiscal

import (
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"time"
)

var (
	ErrNotFound    = errors.New("receipt not found")
	ErrUnavailable = errors.New("receipt provider unavailable")
	ErrFetchFailed = errors.New("receipt fetch failed")
)

type Item struct {
	Name     string  `json:"name"`
	Quantity float64 `json:"quantity"`
	Price    int64   `json:"price"`
	Sum      int64   `json:"sum"`
}

type ParsedReceipt struct {
	FiscalDriveNumber    string    `json:"fiscal_drive_number"`
	FiscalDocumentNumber string    `json:"fiscal_document_number"`
	FiscalSign           string    `json:"fiscal_sign"`
	DateTime             time.Time `json:"date_time"`
	TotalSum             int64     `json:"total_sum"`
	StoreName            string    `json:"store_name"`
	UserINN              string    `json:"user_inn,omitempty"`
	RetailPlace          string    `json:"retail_place,omitempty"`
	Items                []Item    `json:"items"`
	CheckURL             string    `json:"check_url"`
	AlreadyImported      bool      `json:"already_imported,omitempty"`
	AlreadyInLedger      bool      `json:"already_in_ledger,omitempty"`
}

type Payload struct {
	FiscalDriveNumber    string `json:"fiscal_drive_number"`
	FiscalDocumentNumber string `json:"fiscal_document_number"`
	FiscalSign           string `json:"fiscal_sign"`
	DateTime             string `json:"date_time"`
	TotalSum             int64  `json:"total_sum"`
	StoreName            string `json:"store_name"`
	UserINN              string `json:"user_inn,omitempty"`
	RetailPlace          string `json:"retail_place,omitempty"`
	Items                []Item `json:"items"`
}

type receiptJSON struct {
	DateTime    json.RawMessage `json:"dateTime"`
	TotalSum    int64           `json:"totalSum"`
	User        string          `json:"user"`
	UserINN     string          `json:"userInn"`
	RetailPlace string          `json:"retailPlace"`
	Items       []struct {
		Name     string  `json:"name"`
		Quantity float64 `json:"quantity"`
		Price    int64   `json:"price"`
		Sum      int64   `json:"sum"`
	} `json:"items"`
}

type ticketResponse struct {
	Code int `json:"code"`
	Data struct {
		JSON struct {
			Ticket struct {
				Document struct {
					Receipt receiptJSON `json:"receipt"`
				} `json:"document"`
			} `json:"ticket"`
		} `json:"json"`
	} `json:"data"`
}

func ParseReceiptResponse(p QRParams, data []byte) (ParsedReceipt, error) {
	return parseReceiptResponse(p, data)
}

func parseReceiptResponse(p QRParams, data []byte) (ParsedReceipt, error) {
	var wrapped ticketResponse
	if err := json.Unmarshal(data, &wrapped); err == nil {
		rcpt := wrapped.Data.JSON.Ticket.Document.Receipt
		if rcpt.TotalSum > 0 || len(rcpt.Items) > 0 {
			return mapReceiptJSON(p, rcpt)
		}
		if wrapped.Code != 0 && wrapped.Code != 1 {
			return ParsedReceipt{}, ErrNotFound
		}
	}

	var alt struct {
		Document struct {
			Receipt receiptJSON `json:"receipt"`
		} `json:"document"`
	}
	if err := json.Unmarshal(data, &alt); err == nil {
		rcpt := alt.Document.Receipt
		if rcpt.TotalSum > 0 || len(rcpt.Items) > 0 {
			return mapReceiptJSON(p, rcpt)
		}
	}

	var mobile struct {
		Ticket struct {
			Document struct {
				Receipt receiptJSON `json:"receipt"`
			} `json:"document"`
		} `json:"ticket"`
	}
	if err := json.Unmarshal(data, &mobile); err == nil {
		rcpt := mobile.Ticket.Document.Receipt
		if rcpt.TotalSum > 0 || len(rcpt.Items) > 0 {
			return mapReceiptJSON(p, rcpt)
		}
	}

	return ParsedReceipt{}, fmt.Errorf("%w: empty receipt body", ErrFetchFailed)
}

func mapReceiptJSON(p QRParams, rcpt receiptJSON) (ParsedReceipt, error) {
	dt, err := ParseReceiptDateTime(rcpt.DateTime, p.DateTime)
	if err != nil {
		dt = p.DateTime
	}
	storeName := strings.TrimSpace(rcpt.RetailPlace)
	if storeName == "" {
		storeName = strings.TrimSpace(rcpt.User)
	}
	items := make([]Item, 0, len(rcpt.Items))
	for _, it := range rcpt.Items {
		items = append(items, Item{
			Name:     strings.TrimSpace(it.Name),
			Quantity: it.Quantity,
			Price:    it.Price,
			Sum:      it.Sum,
		})
	}
	total := rcpt.TotalSum
	if total <= 0 {
		total = p.TotalSumKopecks
	}
	return ParsedReceipt{
		FiscalDriveNumber:    p.FiscalDriveNumber,
		FiscalDocumentNumber: p.FiscalDocumentNumber,
		FiscalSign:           p.FiscalSign,
		DateTime:             dt,
		TotalSum:             total,
		StoreName:            storeName,
		UserINN:              rcpt.UserINN,
		RetailPlace:          rcpt.RetailPlace,
		Items:                items,
		CheckURL:             CheckURL(p),
	}, nil
}

func ParseReceiptDateTime(raw json.RawMessage, fallback time.Time) (time.Time, error) {
	if len(raw) == 0 {
		return fallback, errors.New("empty datetime")
	}
	var s string
	if err := json.Unmarshal(raw, &s); err == nil {
		s = strings.TrimSuffix(strings.TrimSpace(s), "Z")
		if t, err := time.ParseInLocation("2006-01-02T15:04:05", s, MoscowLocation()); err == nil {
			return t, nil
		}
		if t, err := time.Parse(time.RFC3339, s); err == nil {
			return t, nil
		}
	}
	var n json.Number
	if err := json.Unmarshal(raw, &n); err == nil {
		if i, err := n.Int64(); err == nil {
			return time.Unix(i, 0).In(MoscowLocation()), nil
		}
		if f, err := n.Float64(); err == nil {
			return time.Unix(int64(f), 0).In(MoscowLocation()), nil
		}
	}
	return fallback, errors.New("unparsed datetime")
}

func ToPayload(p ParsedReceipt) Payload {
	return Payload{
		FiscalDriveNumber:    p.FiscalDriveNumber,
		FiscalDocumentNumber: p.FiscalDocumentNumber,
		FiscalSign:           p.FiscalSign,
		DateTime:             p.DateTime.UTC().Format(time.RFC3339),
		TotalSum:             p.TotalSum,
		StoreName:            p.StoreName,
		UserINN:              p.UserINN,
		RetailPlace:          p.RetailPlace,
		Items:                p.Items,
	}
}

func PayloadFromJSON(raw string) (Payload, error) {
	var p Payload
	if err := json.Unmarshal([]byte(raw), &p); err != nil {
		return Payload{}, err
	}
	return p, nil
}

func ParsedFromPayload(p Payload, checkURL string) (ParsedReceipt, error) {
	dt, err := time.Parse(time.RFC3339, p.DateTime)
	if err != nil {
		return ParsedReceipt{}, err
	}
	url := strings.TrimSpace(checkURL)
	if url == "" {
		url = CheckURL(QRParams{
			FiscalDriveNumber:    p.FiscalDriveNumber,
			FiscalDocumentNumber: p.FiscalDocumentNumber,
			FiscalSign:           p.FiscalSign,
			TotalSumKopecks:      p.TotalSum,
			DateTime:             dt,
		})
	}
	return ParsedReceipt{
		FiscalDriveNumber:    p.FiscalDriveNumber,
		FiscalDocumentNumber: p.FiscalDocumentNumber,
		FiscalSign:           p.FiscalSign,
		DateTime:             dt,
		TotalSum:             p.TotalSum,
		StoreName:            p.StoreName,
		UserINN:              p.UserINN,
		RetailPlace:          p.RetailPlace,
		Items:                p.Items,
		CheckURL:             url,
	}, nil
}
