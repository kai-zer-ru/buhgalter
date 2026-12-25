package http_server

import "time"

// HTTP timeouts for the process listener. Backup, restore, import and export
// can outlive a short write deadline: pg_dump of the live DB already took >30s.
const (
	ReadTimeout  = 2 * time.Minute
	WriteTimeout = 10 * time.Minute
	IdleTimeout  = 60 * time.Second
)
