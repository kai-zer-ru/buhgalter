package db

import (
	"context"
	"database/sql"
)

type OpenHook func(ctx context.Context, db *sql.DB) error

var openHooks []OpenHook

func RegisterOpenHook(hook OpenHook) {
	openHooks = append(openHooks, hook)
}

func runOpenHooks(ctx context.Context, db *sql.DB) error {
	for _, hook := range openHooks {
		if err := hook(ctx, db); err != nil {
			return err
		}
	}
	return nil
}
