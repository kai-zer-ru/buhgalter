package db

import (
	"database/sql"
	"sync"
)

type Manager struct {
	mu          sync.RWMutex
	databaseURL string
	db          *sql.DB
}

func NewManager(databaseURL string) (*Manager, error) {
	sqlDB, err := Open(databaseURL)
	if err != nil {
		return nil, err
	}
	return &Manager{databaseURL: databaseURL, db: sqlDB}, nil
}

func (m *Manager) DB() *sql.DB {
	m.mu.RLock()
	defer m.mu.RUnlock()
	return m.db
}

func (m *Manager) DatabaseURL() string {
	m.mu.RLock()
	defer m.mu.RUnlock()
	return m.databaseURL
}

func (m *Manager) SetDatabaseURL(databaseURL string) {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.databaseURL = databaseURL
}

func (m *Manager) Path() string {
	return m.databaseURL
}

func (m *Manager) Reopen() error {
	m.mu.Lock()
	defer m.mu.Unlock()

	sqlDB, err := Open(m.databaseURL)
	if err != nil {
		return err
	}
	if m.db != nil {
		_ = m.db.Close()
	}
	m.db = sqlDB
	return nil
}

func (m *Manager) Close() error {
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.db == nil {
		return nil
	}
	err := m.db.Close()
	m.db = nil
	return err
}
