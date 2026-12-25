package http_server_test

import (
	"testing"
	"time"

	"github.com/kai-zer-ru/buhgalter/internal/http_server"
)

func TestHTTPTimeoutsCoverBackupDump(t *testing.T) {
	if http_server.WriteTimeout < 5*time.Minute {
		t.Fatalf("WriteTimeout %s is too short for pg_dump", http_server.WriteTimeout)
	}
	if http_server.ReadTimeout < time.Minute {
		t.Fatalf("ReadTimeout %s is too short for restore upload", http_server.ReadTimeout)
	}
}
