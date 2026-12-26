package import_export_test

import (
	"database/sql"
	"fmt"
	"log/slog"
	"path/filepath"
	"testing"

	"github.com/kai-zer-ru/buhgalter/internal/api_cache"
	"github.com/kai-zer-ru/buhgalter/internal/audit"
	"github.com/kai-zer-ru/buhgalter/internal/import_export"
)

func TestRecoverInterruptedJobs(t *testing.T) {
	ctx, sqlDB, userID := seedImportUser(t)
	now := "2026-01-01 00:00:00"
	_, err := sqlDB.ExecContext(ctx, `
		INSERT INTO import_jobs (id, user_id, filename, status, created_at, updated_at, started_at)
		VALUES ('job-1', $1, 'stale.csv', 'running', $2, $3, $4)`,
		userID, now, now, now)
	if err != nil {
		t.Fatal(err)
	}
	n, err := import_export.RecoverInterruptedJobs(ctx, sqlDB)
	if err != nil {
		t.Fatal(err)
	}
	if n != 1 {
		t.Fatalf("recovered %d", n)
	}
}

func TestImportJobLifecycle(t *testing.T) {
	ctx, sqlDB, userID := seedImportUser(t)
	job, err := import_export.CreateImportJobRecord(ctx, sqlDB, userID, "data.csv")
	if err != nil {
		t.Fatal(err)
	}
	if job.Status != import_export.ImportJobQueued {
		t.Fatalf("status %s", job.Status)
	}
	if err := import_export.SetImportJobRunning(ctx, sqlDB, userID, job.ID); err != nil {
		t.Fatal(err)
	}
	progress := import_export.Report{TotalRows: 4, ValidRows: 4, ProcessedRows: 2}
	if err := import_export.SetImportJobProgress(ctx, sqlDB, userID, job.ID, progress); err != nil {
		t.Fatal(err)
	}
	done := import_export.Report{TotalRows: 4, ValidRows: 4, CreatedTransactions: 4}
	if err := import_export.SetImportJobDone(ctx, sqlDB, userID, job.ID, done); err != nil {
		t.Fatal(err)
	}
	got, err := import_export.GetImportJobRecord(ctx, sqlDB, userID, job.ID)
	if err != nil {
		t.Fatal(err)
	}
	if got.Status != import_export.ImportJobDone || got.Report == nil || got.Report.CreatedTransactions != 4 {
		t.Fatalf("job %+v", got)
	}

	failJob, err := import_export.CreateImportJobRecord(ctx, sqlDB, userID, "bad.csv")
	if err != nil {
		t.Fatal(err)
	}
	if err := import_export.SetImportJobFailed(ctx, sqlDB, userID, failJob.ID, fmt.Errorf("parse error")); err != nil {
		t.Fatal(err)
	}
	failed, err := import_export.GetImportJobRecord(ctx, sqlDB, userID, failJob.ID)
	if err != nil {
		t.Fatal(err)
	}
	if failed.Status != import_export.ImportJobFailed || failed.Error == nil {
		t.Fatalf("failed job %+v", failed)
	}
	if !import_export.IsNotFound(fmt.Errorf("wrap: %w", sql.ErrNoRows)) {
		t.Fatal("isNotFound should detect sql.ErrNoRows")
	}
	_, err = import_export.GetImportJobRecord(ctx, sqlDB, userID, "missing")
	if !import_export.IsNotFound(err) {
		t.Fatalf("expected not found, got %v", err)
	}
}

func TestImportJobDoneWriteFailureDoesNotMarkFailed(t *testing.T) {
	ctx, handle, userID := seedImportHandle(t)
	sqlDB := handle.DB()
	job, err := import_export.CreateImportJobRecord(ctx, sqlDB, userID, "data.csv")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := sqlDB.ExecContext(ctx, `
	CREATE OR REPLACE FUNCTION test_fail_import_job_done()
	RETURNS trigger AS $$
	BEGIN
		RAISE EXCEPTION 'test-fail-done';
	END;
	$$ LANGUAGE plpgsql;
`); err != nil {
		t.Fatal(err)
	}
	if _, err := sqlDB.ExecContext(ctx, `
	CREATE TRIGGER test_fail_import_job_done
	BEFORE UPDATE ON import_jobs
	FOR EACH ROW
	WHEN (NEW.status = 'done')
	EXECUTE FUNCTION test_fail_import_job_done();
`); err != nil {
		t.Fatal(err)
	}

	h := &import_export.Handler{
		Store:  handle,
		Audit:  audit.New(filepath.Join(t.TempDir(), "audit")),
		Logger: slog.Default(),
		Cache:  api_cache.New(),
	}
	h.RunImportJob(job.ID, userID, "importuser", "127.0.0.1", "sample.csv", sampleCSVRows(), import_export.ImportOptions{
		Preset: "cubux", Deduplicate: true, Confirm: true,
	})

	got, err := import_export.GetImportJobRecord(ctx, sqlDB, userID, job.ID)
	if err != nil {
		t.Fatal(err)
	}
	if got.Status == import_export.ImportJobDone {
		t.Fatal("job must not be done if persist failed")
	}
	if got.Status == import_export.ImportJobFailed {
		t.Fatal("successful import must not be marked failed because done-write failed")
	}
	var n int
	if err := sqlDB.QueryRowContext(ctx, `SELECT COUNT(*) FROM transactions WHERE user_id = $1`, userID).Scan(&n); err != nil {
		t.Fatal(err)
	}
	if n == 0 {
		t.Fatal("ledger should be written even if job done persist failed")
	}
}

func TestNormalizeHeaderAndFormatCubuxAmount(t *testing.T) {
	if got := import_export.NormalizeHeader("  Сумма "); got != "Сумма" {
		t.Fatalf("header %q", got)
	}
	if got := import_export.FormatCubuxAmount(5050); got == "" {
		t.Fatal("expected amount string")
	}
}
