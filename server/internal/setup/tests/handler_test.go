package setup_test

import (
	"bytes"
	"database/sql"
	"encoding/json"
	"io"
	"mime/multipart"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/kai-zer-ru/buhgalter/internal/audit"
	"github.com/kai-zer-ru/buhgalter/internal/backup"
	"github.com/kai-zer-ru/buhgalter/internal/config"
	"github.com/kai-zer-ru/buhgalter/internal/db"
	"github.com/kai-zer-ru/buhgalter/internal/http_server"
	"github.com/kai-zer-ru/buhgalter/internal/legacy"
	"github.com/pressly/goose/v3"
	_ "modernc.org/sqlite"
)

func testServer(t *testing.T) (*httptest.Server, *db.Manager, string) {
	t.Helper()
	dir := t.TempDir()
	mgr := db.OpenTestManager(t)
	t.Cleanup(func() { _ = mgr.Close() })

	cfg := config.Config{Version: "test", StaticEmbed: false, DataDir: dir}
	logger, closer, err := http_server.InitLogger(filepath.Join(dir, "logs"), "prod")
	if err != nil {
		t.Fatalf("logger: %v", err)
	}
	t.Cleanup(func() { _ = closer.Close() })

	backupSvc := &backup.Service{Manager: mgr, BackupDir: http_server.BackupDir(dir)}
	auditLogger := audit.New(filepath.Join(dir, "logs", "audit"))
	srv := http_server.New(cfg, mgr, logger, auditLogger, backupSvc)
	return httptest.NewServer(srv.Handler()), mgr, dir
}

func TestHealth(t *testing.T) {
	ts, _, _ := testServer(t)
	defer ts.Close()

	resp, err := http.Get(ts.URL + "/api/v2/health")
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("status %d", resp.StatusCode)
	}
	var body struct {
		Status  string `json:"status"`
		Version string `json:"version"`
		DB      string `json:"db"`
	}
	if err := json.NewDecoder(resp.Body).Decode(&body); err != nil {
		t.Fatal(err)
	}
	if body.Status != "ok" || body.Version != "test" || body.DB != "connected" {
		t.Fatalf("body %+v", body)
	}
}

func TestHealthDBUnavailable(t *testing.T) {
	ts, mgr, _ := testServer(t)
	defer ts.Close()
	if err := mgr.Close(); err != nil {
		t.Fatal(err)
	}

	resp, err := http.Get(ts.URL + "/api/v2/health")
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusServiceUnavailable {
		t.Fatalf("status %d", resp.StatusCode)
	}
	var body struct {
		Status  string `json:"status"`
		Version string `json:"version"`
		DB      string `json:"db"`
	}
	if err := json.NewDecoder(resp.Body).Decode(&body); err != nil {
		t.Fatal(err)
	}
	if body.Status != "error" || body.Version != "test" || body.DB != "error" {
		t.Fatalf("body %+v", body)
	}
}

func TestSetupSuccessAndConflict(t *testing.T) {
	ts, _, _ := testServer(t)
	defer ts.Close()

	body, _ := json.Marshal(map[string]any{
		"admin_login":            "admin",
		"admin_display_name":     "Администратор",
		"admin_password":         "secret123",
		"admin_password_confirm": "secret123",
		"registration_enabled":   false,
		"external_url":           "https://buhgalter.mys-ite.ru",
	})
	resp, err := http.Post(ts.URL+"/api/v2/setup", "application/json", bytes.NewReader(body))
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusCreated {
		t.Fatalf("setup status %d", resp.StatusCode)
	}

	statusResp, err := http.Get(ts.URL + "/api/v2/setup/status")
	if err != nil {
		t.Fatal(err)
	}
	defer statusResp.Body.Close()
	var status struct {
		Configured  bool   `json:"configured"`
		ExternalURL string `json:"external_url"`
	}
	_ = json.NewDecoder(statusResp.Body).Decode(&status)
	if !status.Configured {
		t.Fatal("expected configured true")
	}
	if status.ExternalURL != "https://buhgalter.mys-ite.ru" {
		t.Fatalf("external_url = %q, want https://buhgalter.mys-ite.ru", status.ExternalURL)
	}

	resp2, err := http.Post(ts.URL+"/api/v2/setup", "application/json", bytes.NewReader(body))
	if err != nil {
		t.Fatal(err)
	}
	defer resp2.Body.Close()
	if resp2.StatusCode != http.StatusConflict {
		t.Fatalf("expected 409, got %d", resp2.StatusCode)
	}
}

func TestSetupPasswordMismatch(t *testing.T) {
	ts, _, _ := testServer(t)
	defer ts.Close()

	body, _ := json.Marshal(map[string]any{
		"admin_login":            "admin",
		"admin_password":         "secret123",
		"admin_password_confirm": "different",
		"admin_display_name":     "Admin",
		"registration_enabled":   false,
	})
	resp, err := http.Post(ts.URL+"/api/v2/setup", "application/json", bytes.NewReader(body))
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusBadRequest {
		t.Fatalf("expected 400, got %d", resp.StatusCode)
	}
}

func TestSetupMissingDisplayName(t *testing.T) {
	ts, _, _ := testServer(t)
	defer ts.Close()

	body, _ := json.Marshal(map[string]any{
		"admin_login":            "admin",
		"admin_display_name":     "",
		"admin_password":         "secret123",
		"admin_password_confirm": "secret123",
		"registration_enabled":   false,
	})
	resp, err := http.Post(ts.URL+"/api/v2/setup", "application/json", bytes.NewReader(body))
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusBadRequest {
		t.Fatalf("expected 400, got %d", resp.StatusCode)
	}
}

func TestSetupStatusSyncsMarkerFromDB(t *testing.T) {
	ts, _, dataDir := testServer(t)
	defer ts.Close()

	body, _ := json.Marshal(map[string]any{
		"admin_login":            "admin",
		"admin_display_name":     "Администратор",
		"admin_password":         "secret123",
		"admin_password_confirm": "secret123",
	})
	resp, err := http.Post(ts.URL+"/api/v2/setup", "application/json", bytes.NewReader(body))
	if err != nil {
		t.Fatal(err)
	}
	_ = resp.Body.Close()
	if resp.StatusCode != http.StatusCreated {
		t.Fatalf("setup status %d", resp.StatusCode)
	}

	// Simulate partial failure after DB commit: marker removed while DB stays configured.
	if err := os.Remove(filepath.Join(dataDir, ".configured.v2")); err != nil {
		t.Fatal(err)
	}

	statusResp, err := http.Get(ts.URL + "/api/v2/setup/status")
	if err != nil {
		t.Fatal(err)
	}
	defer statusResp.Body.Close()
	var status struct {
		Configured bool `json:"configured"`
	}
	if err := json.NewDecoder(statusResp.Body).Decode(&status); err != nil {
		t.Fatal(err)
	}
	if !status.Configured {
		t.Fatal("status must sync marker from configured DB")
	}

	resp2, err := http.Post(ts.URL+"/api/v2/setup", "application/json", bytes.NewReader(body))
	if err != nil {
		t.Fatal(err)
	}
	defer resp2.Body.Close()
	if resp2.StatusCode != http.StatusConflict {
		t.Fatalf("expected 409, got %d", resp2.StatusCode)
	}
}

func TestSetupRestoreFromBackup(t *testing.T) {
	sourceTS, sourceMgr, _ := testServer(t)
	defer sourceTS.Close()

	setupBody, _ := json.Marshal(map[string]any{
		"admin_login":            "admin",
		"admin_display_name":     "Администратор",
		"admin_password":         "secret123",
		"admin_password_confirm": "secret123",
	})
	setupResp, err := http.Post(sourceTS.URL+"/api/v2/setup", "application/json", bytes.NewReader(setupBody))
	if err != nil {
		t.Fatal(err)
	}
	_ = setupResp.Body.Close()
	if setupResp.StatusCode != http.StatusCreated {
		t.Fatalf("source setup status %d", setupResp.StatusCode)
	}

	targetTS, targetMgr, _ := testServer(t)
	defer targetTS.Close()

	sourceBackupSvc := &backup.Service{
		Manager:   sourceMgr,
		BackupDir: t.TempDir(),
	}
	backupName, err := sourceBackupSvc.Create()
	if err != nil {
		t.Fatal(err)
	}
	dbFile, err := os.Open(filepath.Join(sourceBackupSvc.BackupDir, backupName))
	if err != nil {
		t.Fatal(err)
	}
	defer dbFile.Close()

	var body bytes.Buffer
	writer := multipart.NewWriter(&body)
	_ = writer.WriteField("confirm", "RESTORE")
	part, err := writer.CreateFormFile("file", backupName)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := io.Copy(part, dbFile); err != nil {
		t.Fatal(err)
	}
	if err := writer.Close(); err != nil {
		t.Fatal(err)
	}

	req, err := http.NewRequest(http.MethodPost, targetTS.URL+"/api/v2/setup/restore", &body)
	if err != nil {
		t.Fatal(err)
	}
	req.Header.Set("Content-Type", writer.FormDataContentType())
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	job := waitSetupRestoreJob(t, targetTS.URL, resp)
	var gooseVer int
	if err := targetMgr.DB().QueryRow(
		`SELECT version_id FROM goose_db_version ORDER BY id DESC LIMIT 1`).Scan(&gooseVer); err != nil {
		t.Logf("goose: %v", err)
	}
	var users int
	_ = targetMgr.DB().QueryRow(`SELECT COUNT(*) FROM users`).Scan(&users)
	t.Logf("after restore: goose=%d users=%d", gooseVer, users)

	if job.Configured == nil || !*job.Configured {
		t.Fatal("expected configured=true after restoring configured backup")
	}

	statusResp, err := http.Get(targetTS.URL + "/api/v2/setup/status")
	if err != nil {
		t.Fatal(err)
	}
	defer statusResp.Body.Close()
	var status struct {
		Configured bool `json:"configured"`
	}
	if err := json.NewDecoder(statusResp.Body).Decode(&status); err != nil {
		t.Fatal(err)
	}
	if !status.Configured {
		t.Fatal("expected configured=true in setup status")
	}
}

func TestSetupStatusOffersOldDB(t *testing.T) {
	ts, _, dir := testServer(t)
	defer ts.Close()

	if err := os.WriteFile(filepath.Join(dir, ".configured"), []byte("1\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	header := append([]byte("SQLite format 3"), make([]byte, 16)...)
	if err := os.WriteFile(filepath.Join(dir, "buhgalter.db"), header, 0o644); err != nil {
		t.Fatal(err)
	}

	resp, err := http.Get(ts.URL + "/api/v2/setup/status")
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	var status struct {
		Configured         bool   `json:"configured"`
		UserDataEmpty      bool   `json:"user_data_empty"`
		Database           string `json:"database"`
		V1ImportCandidates []struct {
			Filename string `json:"filename"`
		} `json:"v1_import_candidates"`
	}
	if err := json.NewDecoder(resp.Body).Decode(&status); err != nil {
		t.Fatal(err)
	}
	if status.Configured {
		t.Fatal("expected unconfigured")
	}
	if !status.UserDataEmpty {
		t.Fatal("expected empty user data")
	}
	if status.Database != "PostgreSQL" {
		t.Fatalf("database = %q", status.Database)
	}
	if len(status.V1ImportCandidates) != 1 || status.V1ImportCandidates[0].Filename != "buhgalter.db" {
		t.Fatalf("candidates = %+v", status.V1ImportCandidates)
	}
}

func TestSetupRestoreOldDB(t *testing.T) {
	ts, mgr, dir := testServer(t)
	defer ts.Close()

	src := filepath.Join(dir, "buhgalter.db")
	writeMinimalV1(t, src)

	var oldFieldBody bytes.Buffer
	oldFieldWriter := multipart.NewWriter(&oldFieldBody)
	_ = oldFieldWriter.WriteField("confirm", "RESTORE")
	_ = oldFieldWriter.WriteField("nearby", "buhgalter.db")
	if err := oldFieldWriter.Close(); err != nil {
		t.Fatal(err)
	}
	oldFieldReq, err := http.NewRequest(http.MethodPost, ts.URL+"/api/v2/setup/restore", &oldFieldBody)
	if err != nil {
		t.Fatal(err)
	}
	oldFieldReq.Header.Set("Content-Type", oldFieldWriter.FormDataContentType())
	oldFieldResp, err := http.DefaultClient.Do(oldFieldReq)
	if err != nil {
		t.Fatal(err)
	}
	_ = oldFieldResp.Body.Close()
	if oldFieldResp.StatusCode != http.StatusBadRequest {
		t.Fatalf("old form field status %d", oldFieldResp.StatusCode)
	}

	var body bytes.Buffer
	writer := multipart.NewWriter(&body)
	_ = writer.WriteField("confirm", "RESTORE")
	_ = writer.WriteField("old_db", "buhgalter.db")
	if err := writer.Close(); err != nil {
		t.Fatal(err)
	}
	req, err := http.NewRequest(http.MethodPost, ts.URL+"/api/v2/setup/restore", &body)
	if err != nil {
		t.Fatal(err)
	}
	req.Header.Set("Content-Type", writer.FormDataContentType())
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	job := waitSetupRestoreJob(t, ts.URL, resp)
	if job.Configured == nil || !*job.Configured {
		t.Fatal("expected configured=true after importing old_db")
	}

	var wallets int
	if err := mgr.DB().QueryRow(`SELECT COUNT(*) FROM wallets`).Scan(&wallets); err != nil {
		t.Fatal(err)
	}
	if wallets != 1 {
		t.Fatalf("wallets=%d", wallets)
	}
	if _, err := os.Stat(src); err != nil {
		t.Fatal("source sqlite must stay on disk")
	}
}

func waitSetupRestoreJob(t *testing.T, baseURL string, startResp *http.Response) struct {
	Status     string  `json:"status"`
	Configured *bool   `json:"configured"`
	Error      *string `json:"error_message"`
} {
	t.Helper()
	defer startResp.Body.Close()
	if startResp.StatusCode != http.StatusAccepted {
		t.Fatalf("restore start status %d", startResp.StatusCode)
	}
	var started struct {
		ID string `json:"id"`
	}
	if err := json.NewDecoder(startResp.Body).Decode(&started); err != nil {
		t.Fatal(err)
	}
	deadline := time.Now().Add(2 * time.Minute)
	for time.Now().Before(deadline) {
		resp, err := http.Get(baseURL + "/api/v2/restore/jobs/" + started.ID)
		if err != nil {
			t.Fatal(err)
		}
		var job struct {
			Status     string  `json:"status"`
			Configured *bool   `json:"configured"`
			Error      *string `json:"error_message"`
		}
		err = json.NewDecoder(resp.Body).Decode(&job)
		resp.Body.Close()
		if err != nil {
			t.Fatal(err)
		}
		switch job.Status {
		case "done":
			return job
		case "failed":
			t.Fatalf("restore job failed: %v", job.Error)
		}
		time.Sleep(1 * time.Second)
	}
	t.Fatal("restore job did not finish")
	return struct {
		Status     string  `json:"status"`
		Configured *bool   `json:"configured"`
		Error      *string `json:"error_message"`
	}{}
}

func writeMinimalV1(t *testing.T, path string) {
	t.Helper()
	sqlDB, err := sql.Open("sqlite", path)
	if err != nil {
		t.Fatal(err)
	}
	defer sqlDB.Close()

	goose.SetBaseFS(legacy.V1MigrationsFS)
	if err := goose.SetDialect("sqlite3"); err != nil {
		t.Fatal(err)
	}
	if err := goose.Up(sqlDB, "v1_migrations"); err != nil {
		t.Fatal(err)
	}
	goose.SetBaseFS(db.MigrationsFS)
	if err := goose.SetDialect("postgres"); err != nil {
		t.Fatal(err)
	}

	stmts := []string{
		`UPDATE system_settings SET is_configured = TRUE WHERE id = 1`,
		`INSERT INTO users (id, login, password_hash, display_name, is_admin, kind, created_at, updated_at)
		 VALUES ('u1', 'admin', 'hash', 'Admin', TRUE, 'person', '2026-01-01 00:00:00', '2026-01-01 00:00:00')`,
		`INSERT INTO accounts (id, user_id, name, type, created_at, updated_at) VALUES ('w1', 'u1', 'Cash', 'cash', '2026-01-01 00:00:00', '2026-01-01 00:00:00')`,
	}
	for _, stmt := range stmts {
		if _, err := sqlDB.Exec(stmt); err != nil {
			t.Fatalf("%s: %v", stmt, err)
		}
	}
}
