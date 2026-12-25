package currency

import (
	"encoding/json"
	"net/http"

	"github.com/kai-zer-ru/buhgalter/internal/money"
)

func List(w http.ResponseWriter, _ *http.Request) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(http.StatusOK)
	_ = json.NewEncoder(w).Encode(money.Currencies())
}
