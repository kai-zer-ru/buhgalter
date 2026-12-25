package backup_test

import (
	"errors"
	"testing"
	"time"

	"github.com/kai-zer-ru/buhgalter/internal/backup"
)

func waitJob(t *testing.T, svc *backup.Service, id string) backup.Job {
	t.Helper()
	deadline := time.Now().Add(30 * time.Second)
	for time.Now().Before(deadline) {
		job, ok := svc.GetJob(id)
		if !ok {
			t.Fatalf("job %s missing", id)
		}
		if job.Status == backup.JobDone || job.Status == backup.JobFailed {
			return job
		}
		time.Sleep(20 * time.Millisecond)
	}
	t.Fatalf("job %s did not finish", id)
	return backup.Job{}
}

func TestManualBackupJobCreatesDump(t *testing.T) {
	svc := testBackupService(t)
	job, err := svc.StartManualJob("user-1")
	if err != nil {
		t.Fatal(err)
	}
	if job.Status != backup.JobQueued && job.Status != backup.JobRunning {
		t.Fatalf("start status %s", job.Status)
	}
	active, ok := svc.ActiveJob()
	if !ok || active.ID != job.ID {
		t.Fatalf("active job %+v ok=%v", active, ok)
	}
	done := waitJob(t, svc, job.ID)
	if done.Status != backup.JobDone {
		t.Fatalf("status %s err %v", done.Status, done.Error)
	}
	if done.Filename == "" {
		t.Fatal("missing filename")
	}
	files, err := svc.List()
	if err != nil {
		t.Fatal(err)
	}
	if len(files) != 1 || files[0].Filename != done.Filename {
		t.Fatalf("list %+v", files)
	}
	if _, ok := svc.ActiveJob(); ok {
		t.Fatal("active job should clear after finish")
	}
}

func TestManualBackupJobRejectsOverlap(t *testing.T) {
	svc := testBackupService(t)
	first, err := svc.StartManualJob("user-1")
	if err != nil {
		t.Fatal(err)
	}
	deadline := time.Now().Add(2 * time.Second)
	var overlap error
	for time.Now().Before(deadline) {
		cur, ok := svc.GetJob(first.ID)
		if !ok {
			t.Fatal("first job missing")
		}
		if cur.Status == backup.JobDone || cur.Status == backup.JobFailed {
			break
		}
		_, overlap = svc.StartManualJob("user-1")
		if overlap != nil {
			break
		}
		time.Sleep(5 * time.Millisecond)
	}
	if !errors.Is(overlap, backup.ErrBackupRunning) {
		t.Fatalf("overlap err %v", overlap)
	}
	done := waitJob(t, svc, first.ID)
	if done.Status != backup.JobDone {
		t.Fatalf("status %s err %v", done.Status, done.Error)
	}
}
