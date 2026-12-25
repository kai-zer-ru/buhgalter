package backup

import (
	"errors"
	"time"

	"github.com/google/uuid"
	"github.com/kai-zer-ru/buhgalter/internal/app_error"
)

type JobStatus string

const (
	JobQueued  JobStatus = "queued"
	JobRunning JobStatus = "running"
	JobDone    JobStatus = "done"
	JobFailed  JobStatus = "failed"
)

var ErrBackupRunning = errors.New("backup already running")

type Job struct {
	ID         string    `json:"id"`
	Status     JobStatus `json:"status"`
	Filename   string    `json:"filename,omitempty"`
	Error      *string   `json:"error_message,omitempty"`
	CreatedAt  string    `json:"created_at"`
	StartedAt  *string   `json:"started_at,omitempty"`
	FinishedAt *string   `json:"finished_at,omitempty"`
	userID     string    `json:"-"`
}

func (s *Service) StartManualJob(userID string) (Job, error) {
	s.jobMu.Lock()
	s.restoreMu.Lock()
	if s.activeID != "" {
		s.restoreMu.Unlock()
		s.jobMu.Unlock()
		return Job{}, ErrBackupRunning
	}
	if s.activeRestoreID != "" {
		s.restoreMu.Unlock()
		s.jobMu.Unlock()
		return Job{}, ErrRestoreRunning
	}
	if s.jobs == nil {
		s.jobs = make(map[string]*Job)
	}
	now := time.Now().UTC().Format(time.RFC3339)
	job := &Job{
		ID:        uuid.NewString(),
		Status:    JobQueued,
		CreatedAt: now,
		userID:    userID,
	}
	s.jobs[job.ID] = job
	s.activeID = job.ID
	s.pruneJobsLocked()
	out := *job
	s.restoreMu.Unlock()
	s.jobMu.Unlock()
	go s.runManualJob(job.ID)
	return out, nil
}

func (s *Service) GetJob(id string) (Job, bool) {
	s.jobMu.Lock()
	defer s.jobMu.Unlock()
	job, ok := s.jobs[id]
	if !ok {
		return Job{}, false
	}
	return *job, true
}

func (s *Service) ActiveJob() (Job, bool) {
	s.jobMu.Lock()
	defer s.jobMu.Unlock()
	if s.activeID == "" {
		return Job{}, false
	}
	job, ok := s.jobs[s.activeID]
	if !ok {
		return Job{}, false
	}
	return *job, true
}

func (s *Service) runManualJob(id string) {
	s.setJobRunning(id)
	name, err := s.Create()
	if err != nil {
		if s.Logger != nil {
			s.Logger.Error("manual backup failed", "job_id", id, "err", err)
		}
		s.finishJob(id, "", err)
		return
	}
	if s.Logger != nil {
		s.Logger.Info("manual backup created", "job_id", id, "filename", name)
	}
	s.finishJob(id, name, nil)
}

func (s *Service) setJobRunning(id string) {
	s.jobMu.Lock()
	defer s.jobMu.Unlock()
	job, ok := s.jobs[id]
	if !ok {
		return
	}
	now := time.Now().UTC().Format(time.RFC3339)
	job.Status = JobRunning
	job.StartedAt = &now
}

func (s *Service) finishJob(id, filename string, err error) {
	s.jobMu.Lock()
	job, ok := s.jobs[id]
	userID := ""
	if ok {
		now := time.Now().UTC().Format(time.RFC3339)
		job.FinishedAt = &now
		if err != nil {
			msg := app_error.RedactLog(err.Error())
			job.Status = JobFailed
			job.Error = &msg
		} else {
			job.Status = JobDone
			job.Filename = filename
		}
		userID = job.userID
	}
	if s.activeID == id {
		s.activeID = ""
	}
	s.jobMu.Unlock()
	if s.Cache != nil && userID != "" {
		s.Cache.InvalidateUser(userID)
	}
}

func (s *Service) pruneJobsLocked() {
	if len(s.jobs) <= 20 {
		return
	}
	for id, job := range s.jobs {
		if id == s.activeID {
			continue
		}
		if job.Status == JobDone || job.Status == JobFailed {
			delete(s.jobs, id)
		}
		if len(s.jobs) <= 20 {
			return
		}
	}
}
