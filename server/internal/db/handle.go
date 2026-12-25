package db

import "database/sql"

type Handle struct {
	m *Manager
}

func NewHandle(m *Manager) *Handle {
	return &Handle{m: m}
}

func (h *Handle) DB() *sql.DB {
	return h.m.DB()
}
