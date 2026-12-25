package backup

import (
	"errors"
	"time"

	"github.com/google/uuid"
	"github.com/kai-zer-ru/buhgalter/internal/app_error"
)

const (
	RestoreSourceAdmin = "admin"
	RestoreSourceSetup = "setup"
)

var ErrRestoreRunning = errors.New("restore already running")

type RestoreJob struct {
	ID         string    `json:"id"`
	Status     JobStatus `json:"status"`
	Source     string    `json:"source"`
	Filename   string    `json:"filename,omitempty"`
	Configured *bool     `json:"configured,omitempty"`
	Error      *string   `json:"error_message,omitempty"`
	CreatedAt  string    `json:"created_at"`
	StartedAt  *string   `json:"started_at,omitempty"`
	FinishedAt *string   `json:"finished_at,omitempty"`
}

func (s *Service) SetRestoreListener(fn func(RestoreJob)) {
	s.restoreMu.Lock()
	s.onRestoreEvent = fn
	s.restoreMu.Unlock()
}

func (s *Service) RestoreRunning() bool {
	s.restoreMu.Lock()
	defer s.restoreMu.Unlock()
	return s.activeRestoreID != ""
}

func (s *Service) StartRestoreJob(source, filename string, run func() (configured bool, err error)) (RestoreJob, error) {
	s.jobMu.Lock()
	s.restoreMu.Lock()
	if s.activeID != "" {
		s.restoreMu.Unlock()
		s.jobMu.Unlock()
		return RestoreJob{}, ErrBackupRunning
	}
	if s.activeRestoreID != "" {
		s.restoreMu.Unlock()
		s.jobMu.Unlock()
		return RestoreJob{}, ErrRestoreRunning
	}
	if s.restoreJobs == nil {
		s.restoreJobs = make(map[string]*RestoreJob)
	}
	now := time.Now().UTC().Format(time.RFC3339)
	job := &RestoreJob{
		ID:        uuid.NewString(),
		Status:    JobQueued,
		Source:    source,
		Filename:  filename,
		CreatedAt: now,
	}
	s.restoreJobs[job.ID] = job
	s.activeRestoreID = job.ID
	s.lastRestoreID = job.ID
	s.pruneRestoreJobsLocked()
	out := *job
	s.restoreMu.Unlock()
	s.jobMu.Unlock()
	go s.runRestoreJob(job.ID, run)
	return out, nil
}

func (s *Service) GetRestoreJob(id string) (RestoreJob, bool) {
	s.restoreMu.Lock()
	defer s.restoreMu.Unlock()
	job, ok := s.restoreJobs[id]
	if !ok {
		return RestoreJob{}, false
	}
	return *job, true
}

func (s *Service) ActiveRestoreJob() (RestoreJob, bool) {
	s.restoreMu.Lock()
	defer s.restoreMu.Unlock()
	if s.activeRestoreID == "" {
		return RestoreJob{}, false
	}
	job, ok := s.restoreJobs[s.activeRestoreID]
	if !ok {
		return RestoreJob{}, false
	}
	return *job, true
}

func (s *Service) LastRestoreJob() (RestoreJob, bool) {
	s.restoreMu.Lock()
	defer s.restoreMu.Unlock()
	if s.lastRestoreID == "" {
		return RestoreJob{}, false
	}
	job, ok := s.restoreJobs[s.lastRestoreID]
	if !ok {
		return RestoreJob{}, false
	}
	return *job, true
}

func (s *Service) runRestoreJob(id string, run func() (configured bool, err error)) {
	s.setRestoreRunning(id)
	configured, err := run()
	s.finishRestoreJob(id, configured, err)
}

func (s *Service) setRestoreRunning(id string) {
	s.restoreMu.Lock()
	job, ok := s.restoreJobs[id]
	if ok {
		now := time.Now().UTC().Format(time.RFC3339)
		job.Status = JobRunning
		job.StartedAt = &now
	}
	snapshot := RestoreJob{}
	if ok {
		snapshot = *job
	}
	fn := s.onRestoreEvent
	s.restoreMu.Unlock()
	if ok && fn != nil {
		fn(snapshot)
	}
}

func (s *Service) finishRestoreJob(id string, configured bool, err error) {
	s.restoreMu.Lock()
	job, ok := s.restoreJobs[id]
	if ok {
		now := time.Now().UTC().Format(time.RFC3339)
		job.FinishedAt = &now
		if err != nil {
			msg := app_error.RedactLog(err.Error())
			job.Status = JobFailed
			job.Error = &msg
			if s.Logger != nil {
				s.Logger.Error("restore failed", "job_id", id, "err", err)
			}
		} else {
			job.Status = JobDone
			job.Configured = &configured
			if s.Logger != nil {
				s.Logger.Info("restore complete", "job_id", id, "filename", job.Filename)
			}
		}
	}
	if s.activeRestoreID == id {
		s.activeRestoreID = ""
	}
	snapshot := RestoreJob{}
	if ok {
		snapshot = *job
	}
	fn := s.onRestoreEvent
	s.restoreMu.Unlock()
	if s.Cache != nil {
		s.Cache.Clear()
	}
	if ok && fn != nil {
		fn(snapshot)
	}
}

func (s *Service) pruneRestoreJobsLocked() {
	if len(s.restoreJobs) <= 8 {
		return
	}
	for id, job := range s.restoreJobs {
		if id == s.activeRestoreID || id == s.lastRestoreID {
			continue
		}
		if job.Status == JobDone || job.Status == JobFailed {
			delete(s.restoreJobs, id)
		}
		if len(s.restoreJobs) <= 8 {
			return
		}
	}
}
