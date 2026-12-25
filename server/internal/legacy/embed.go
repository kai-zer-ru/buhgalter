package legacy

import "embed"

//go:embed v1_migrations/*.sql
var V1MigrationsFS embed.FS
