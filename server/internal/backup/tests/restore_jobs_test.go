package backup_test

import (
	"errors"
	"sync/atomic"
	"testing"
	"time"

	"github.com/kai-zer-ru/buhgalter/internal/backup"
)

func TestRestoreJobRejectsOverlap(t *testing.T) {
	svc := testBackupService(t)
	started := make(chan struct{})
	release := make(chan struct{})
	var runs atomic.Int32

	first, err := svc.StartRestoreJob(backup.RestoreSourceAdmin, "a.dump", func() (bool, error) {
		runs.Add(1)
		close(started)
		<-release
		return true, nil
	})
	if err != nil {
		t.Fatal(err)
	}
	select {
	case <-started:
	case <-time.After(2 * time.Second):
		t.Fatal("restore job did not start")
	}

	_, err = svc.StartRestoreJob(backup.RestoreSourceSetup, "b.dump", func() (bool, error) {
		runs.Add(1)
		return true, nil
	})
	if !errors.Is(err, backup.ErrRestoreRunning) {
		t.Fatalf("overlap err %v", err)
	}
	if !svc.RestoreRunning() {
		t.Fatal("expected restore running")
	}
	active, ok := svc.ActiveRestoreJob()
	if !ok || active.ID != first.ID {
		t.Fatalf("active %+v ok=%v", active, ok)
	}

	close(release)
	deadline := time.Now().Add(2 * time.Second)
	for time.Now().Before(deadline) {
		job, ok := svc.GetRestoreJob(first.ID)
		if ok && job.Status == backup.JobDone {
			if runs.Load() != 1 {
				t.Fatalf("runs=%d", runs.Load())
			}
			if svc.RestoreRunning() {
				t.Fatal("restore should clear after finish")
			}
			return
		}
		time.Sleep(10 * time.Millisecond)
	}
	t.Fatal("restore job did not finish")
}

func TestManualBackupRejectsWhileRestoreRunning(t *testing.T) {
	svc := testBackupService(t)
	release := make(chan struct{})
	_, err := svc.StartRestoreJob(backup.RestoreSourceAdmin, "a.dump", func() (bool, error) {
		<-release
		return true, nil
	})
	if err != nil {
		t.Fatal(err)
	}
	_, err = svc.StartManualJob("user-1")
	if !errors.Is(err, backup.ErrRestoreRunning) {
		close(release)
		t.Fatalf("backup during restore err %v", err)
	}
	close(release)
}
