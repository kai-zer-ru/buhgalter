package notify_test

import (
	"context"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/kai-zer-ru/buhgalter/internal/db"
	sqlcdb "github.com/kai-zer-ru/buhgalter/internal/db/sqlc"
	"github.com/kai-zer-ru/buhgalter/internal/notify"
)

func TestDedupExistsCompositeKey(t *testing.T) {
	t.Parallel()

	manager := db.OpenTestManager(t)

	ctx := context.Background()
	q := sqlcdb.New(manager.DB())
	userID := "u-dedup"
	now := time.Now().UTC().Format(time.RFC3339)

	_, err := manager.DB().ExecContext(ctx, `
		INSERT INTO users (id, login, password_hash, display_name, is_admin, language, currency, timezone, theme, created_at, updated_at)
		VALUES ($1, 'dedup', 'hash', 'Dedup', FALSE, 'ru', 'RUB', 'Europe/Moscow', 'light', $2, $3)`,
		userID, now, now)
	if err != nil {
		t.Fatal(err)
	}

	entityID := "debt-1"
	dedupDate := "2026-06-24"
	message := "msg"
	if err := q.InsertNotificationLog(ctx, sqlcdb.InsertNotificationLogParams{
		ID:          uuid.NewString(),
		UserID:      userID,
		TriggerType: notify.TriggerDebtOverdue,
		Channel:     notify.ChannelTelegram,
		EntityID:    &entityID,
		DedupDate:   &dedupDate,
		Status:      "sent",
		Message:     &message,
		CreatedAt:   now,
	}); err != nil {
		t.Fatal(err)
	}

	exists, err := notify.DedupExists(ctx, q, userID, notify.TriggerDebtOverdue, notify.ChannelTelegram, entityID, dedupDate)
	if err != nil {
		t.Fatal(err)
	}
	if !exists {
		t.Fatal("expected dedup hit for exact composite key")
	}

	if err := q.InsertNotificationLog(ctx, sqlcdb.InsertNotificationLogParams{
		ID:          uuid.NewString(),
		UserID:      userID,
		TriggerType: notify.TriggerDebtOverdue,
		Channel:     notify.ChannelTelegram,
		EntityID:    &entityID,
		DedupDate:   &dedupDate,
		Status:      "error",
		Message:     &message,
		CreatedAt:   now,
	}); err != nil {
		t.Fatal(err)
	}
	exists, err = notify.DedupExists(ctx, q, userID, notify.TriggerDebtOverdue, notify.ChannelTelegram, entityID, dedupDate)
	if err != nil {
		t.Fatal(err)
	}
	if !exists {
		t.Fatal("sent row must still dedup when an error row exists for the same key")
	}

	retryEntity := "debt-retry"
	if err := q.InsertNotificationLog(ctx, sqlcdb.InsertNotificationLogParams{
		ID:          uuid.NewString(),
		UserID:      userID,
		TriggerType: notify.TriggerDebtOverdue,
		Channel:     notify.ChannelTelegram,
		EntityID:    &retryEntity,
		DedupDate:   &dedupDate,
		Status:      "error",
		Message:     &message,
		CreatedAt:   now,
	}); err != nil {
		t.Fatal(err)
	}
	exists, err = notify.DedupExists(ctx, q, userID, notify.TriggerDebtOverdue, notify.ChannelTelegram, retryEntity, dedupDate)
	if err != nil {
		t.Fatal(err)
	}
	if exists {
		t.Fatal("error log must not block retry")
	}

	cases := []struct {
		name      string
		trigger   string
		channel   string
		entityID  string
		dedupDate string
	}{
		{name: "different trigger", trigger: notify.TriggerDebtDueSoon, channel: notify.ChannelTelegram, entityID: entityID, dedupDate: dedupDate},
		{name: "different channel", trigger: notify.TriggerDebtOverdue, channel: notify.ChannelMax, entityID: entityID, dedupDate: dedupDate},
		{name: "different entity", trigger: notify.TriggerDebtOverdue, channel: notify.ChannelTelegram, entityID: "debt-2", dedupDate: dedupDate},
		{name: "different date", trigger: notify.TriggerDebtOverdue, channel: notify.ChannelTelegram, entityID: entityID, dedupDate: "2026-06-25"},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			found, err := notify.DedupExists(ctx, q, userID, tc.trigger, tc.channel, tc.entityID, tc.dedupDate)
			if err != nil {
				t.Fatal(err)
			}
			if found {
				t.Fatalf("expected no dedup hit for case %q", tc.name)
			}
		})
	}
}
