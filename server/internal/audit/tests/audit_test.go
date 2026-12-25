package audit_test

import (
	"bufio"
	"encoding/json"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/kai-zer-ru/buhgalter/internal/audit"
)

func TestLogWritesJSONLAndClosesFile(t *testing.T) {
	dir := t.TempDir()
	logger := audit.New(dir)
	if err := logger.Log("wallet.update", "u1", "max", "127.0.0.1", map[string]any{"id": "a1"}); err != nil {
		t.Fatal(err)
	}

	path := filepath.Join(dir, time.Now().UTC().Format("2006-01-02")+".jsonl")
	f, err := os.Open(path)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = f.Close() }()

	sc := bufio.NewScanner(f)
	if !sc.Scan() {
		t.Fatal("expected one audit line")
	}
	var entry audit.Entry
	if err := json.Unmarshal(sc.Bytes(), &entry); err != nil {
		t.Fatal(err)
	}
	if entry.Action != "wallet.update" || entry.ActorID != "u1" || entry.ActorLogin != "max" {
		t.Fatalf("entry=%+v", entry)
	}
	if sc.Scan() {
		t.Fatalf("unexpected extra line %q", sc.Text())
	}
}
