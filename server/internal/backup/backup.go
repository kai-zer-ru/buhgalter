package backup

import (
	"context"
	"fmt"
	"io"
	"log/slog"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
	"sync"
	"time"

	"github.com/kai-zer-ru/buhgalter/internal/api_cache"
	"github.com/kai-zer-ru/buhgalter/internal/db"
	sqlcdb "github.com/kai-zer-ru/buhgalter/internal/db/sqlc"
)

type Service struct {
	Manager   *db.Manager
	BackupDir string
	Logger    *slog.Logger
	Cache     *api_cache.Cache

	createMu sync.Mutex
	jobMu    sync.Mutex
	jobs     map[string]*Job
	activeID string

	restoreMu       sync.Mutex
	restoreJobs     map[string]*RestoreJob
	activeRestoreID string
	lastRestoreID   string
	onRestoreEvent  func(RestoreJob)
}

type FileInfo struct {
	Filename  string `json:"filename"`
	Size      int64  `json:"size"`
	CreatedAt string `json:"created_at"`
}

func (s *Service) EnsureDir() error {
	return os.MkdirAll(s.BackupDir, 0o755)
}

func (s *Service) Create() (string, error) {
	s.createMu.Lock()
	defer s.createMu.Unlock()

	if err := s.EnsureDir(); err != nil {
		return "", err
	}

	name := fmt.Sprintf("buhgalter_%s.dump", time.Now().Format("20060102_150405"))
	dest := filepath.Join(s.BackupDir, name)
	args := []string{"--format=custom", "--no-owner", "--file", dest}
	if schema := schemaFromURL(s.Manager.DatabaseURL()); schema != "" {
		args = append(args, "--schema", schema)
	}
	args = append(args, s.Manager.DatabaseURL())
	cmd := exec.Command("pg_dump", args...)
	if out, err := cmd.CombinedOutput(); err != nil {
		_ = os.Remove(dest)
		return "", fmt.Errorf("pg_dump: %w: %s", err, strings.TrimSpace(string(out)))
	}

	if err := s.applyRetention(); err != nil {
		return name, err
	}
	return name, nil
}

func (s *Service) List() ([]FileInfo, error) {
	if err := s.EnsureDir(); err != nil {
		return nil, err
	}

	entries, err := os.ReadDir(s.BackupDir)
	if err != nil {
		return nil, err
	}

	var files []FileInfo
	for _, e := range entries {
		if e.IsDir() || (!strings.HasSuffix(e.Name(), ".dump") && !strings.HasSuffix(e.Name(), ".sql")) {
			continue
		}
		info, err := e.Info()
		if err != nil {
			continue
		}
		files = append(files, FileInfo{
			Filename:  e.Name(),
			Size:      info.Size(),
			CreatedAt: info.ModTime().UTC().Format(time.RFC3339),
		})
	}

	sort.Slice(files, func(i, j int) bool {
		return files[i].Filename > files[j].Filename
	})
	if files == nil {
		files = []FileInfo{}
	}
	return files, nil
}

func (s *Service) PathFor(filename string) (string, error) {
	if strings.Contains(filename, "..") || strings.Contains(filename, "/") || strings.Contains(filename, "\\") {
		return "", fmt.Errorf("invalid filename")
	}
	path := filepath.Join(s.BackupDir, filename)
	if _, err := os.Stat(path); err != nil {
		return "", err
	}
	return path, nil
}

func (s *Service) LatestPath() (string, error) {
	files, err := s.List()
	if err != nil {
		return "", err
	}
	if len(files) == 0 {
		name, err := s.Create()
		if err != nil {
			return "", err
		}
		return filepath.Join(s.BackupDir, name), nil
	}
	return filepath.Join(s.BackupDir, files[0].Filename), nil
}

func (s *Service) Restore(src io.Reader) error {
	tmpPath, err := s.SaveRestoreUpload(src)
	if err != nil {
		return err
	}
	defer func() { _ = os.Remove(tmpPath) }()
	return s.RestoreFile(tmpPath)
}

func (s *Service) SaveRestoreUpload(src io.Reader) (string, error) {
	if err := s.EnsureDir(); err != nil {
		return "", err
	}
	tmp, err := os.CreateTemp(s.BackupDir, "restore-*")
	if err != nil {
		return "", err
	}
	tmpPath := tmp.Name()
	if _, err := io.Copy(tmp, src); err != nil {
		_ = tmp.Close()
		_ = os.Remove(tmpPath)
		return "", err
	}
	if err := tmp.Close(); err != nil {
		_ = os.Remove(tmpPath)
		return "", err
	}
	return tmpPath, nil
}

func (s *Service) RestoreFile(tmpPath string) error {
	if err := s.Manager.Close(); err != nil {
		return err
	}

	args := []string{"--clean", "--if-exists", "--no-owner", "--dbname", s.Manager.DatabaseURL()}
	args = append(args, tmpPath)
	cmd := exec.Command("pg_restore", args...)
	out, err := cmd.CombinedOutput()
	if err != nil {
		_ = s.Manager.Reopen()
		return fmt.Errorf("pg_restore: %w: %s", err, strings.TrimSpace(string(out)))
	}

	if err := s.Manager.Reopen(); err != nil {
		return err
	}

	target := schemaFromURL(s.Manager.DatabaseURL())
	if target != "" {
		if err := s.remapSchema(tmpPath, target); err != nil {
			return fmt.Errorf("schema remap: %w", err)
		}
	}
	return nil
}

func (s *Service) remapSchema(tmpPath, target string) error {
	toc, err := exec.Command("pg_restore", "--list", tmpPath).Output()
	if err != nil {
		return fmt.Errorf("pg_restore --list: %w", err)
	}
	m := regexp.MustCompile(`SCHEMA - (\S+)`).FindSubmatch(toc)
	if m == nil {
		return nil
	}
	from := string(m[1])
	if from == target {
		return nil
	}
	q := func(n string) string { return `"` + strings.ReplaceAll(n, `"`, `""`) + `"` }
	old := q(target + "__restore_old")
	stmts := []string{
		fmt.Sprintf(`DROP SCHEMA IF EXISTS %s CASCADE`, old),
		fmt.Sprintf(`ALTER SCHEMA %s RENAME TO %s`, q(target), old),
		fmt.Sprintf(`ALTER SCHEMA %s RENAME TO %s`, q(from), q(target)),
		fmt.Sprintf(`DROP SCHEMA %s CASCADE`, old),
	}
	for _, stmt := range stmts {
		if _, err := s.Manager.DB().Exec(stmt); err != nil {
			return fmt.Errorf("%q: %w", stmt, err)
		}
	}
	return nil
}

func schemaFromURL(databaseURL string) string {
	u, err := url.Parse(databaseURL)
	if err != nil {
		return ""
	}
	opt := u.Query().Get("options")
	const prefix = "-csearch_path="
	if after, ok := strings.CutPrefix(opt, prefix); ok {
		return strings.TrimSpace(after)
	}
	return ""
}

func (s *Service) applyRetention() error {
	retention, err := sqlcdb.New(s.Manager.DB()).GetBackupRetention(context.Background())
	if err != nil {
		return err
	}
	if retention <= 0 {
		return nil
	}

	files, err := s.List()
	if err != nil {
		return err
	}
	if len(files) <= int(retention) {
		return nil
	}
	for _, f := range files[retention:] {
		_ = os.Remove(filepath.Join(s.BackupDir, f.Filename))
	}
	return nil
}

type Settings struct {
	BackupEnabled   bool   `json:"backup_enabled"`
	BackupTime      string `json:"backup_time"`
	BackupRetention int    `json:"backup_retention"`
}

func (s *Service) GetSettings() (Settings, error) {
	row, err := sqlcdb.New(s.Manager.DB()).GetBackupSettings(context.Background())
	if err != nil {
		return Settings{}, err
	}
	backupTime := ""
	if row.BackupTime != nil {
		backupTime = *row.BackupTime
	}
	return Settings{
		BackupEnabled:   row.BackupEnabled,
		BackupTime:      backupTime,
		BackupRetention: int(row.BackupRetention),
	}, nil
}

func (s *Service) UpdateSettings(enabled bool, backupTime string, retention int) error {
	if retention < 1 {
		retention = 1
	}
	bt := backupTime
	return sqlcdb.New(s.Manager.DB()).UpdateBackupSettings(context.Background(), sqlcdb.UpdateBackupSettingsParams{
		BackupEnabled:   enabled,
		BackupTime:      &bt,
		BackupRetention: int64(retention),
	})
}
