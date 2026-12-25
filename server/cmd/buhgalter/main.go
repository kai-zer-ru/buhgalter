package main

import (
	"context"
	"database/sql"
	"errors"
	"log"
	"log/slog"
	"net/http"
	"os"
	"os/signal"
	"path/filepath"
	"strings"
	"syscall"
	"time"

	"github.com/kai-zer-ru/buhgalter/internal/audit"
	"github.com/kai-zer-ru/buhgalter/internal/backup"
	"github.com/kai-zer-ru/buhgalter/internal/balance_hooks"
	"github.com/kai-zer-ru/buhgalter/internal/balance_topup"
	"github.com/kai-zer-ru/buhgalter/internal/bank"
	"github.com/kai-zer-ru/buhgalter/internal/budget_notify"
	"github.com/kai-zer-ru/buhgalter/internal/config"
	"github.com/kai-zer-ru/buhgalter/internal/db"
	sqlcdb "github.com/kai-zer-ru/buhgalter/internal/db/sqlc"
	"github.com/kai-zer-ru/buhgalter/internal/deposit"
	"github.com/kai-zer-ru/buhgalter/internal/discovery"
	"github.com/kai-zer-ru/buhgalter/internal/http_server"
	"github.com/kai-zer-ru/buhgalter/internal/import_export"
	"github.com/kai-zer-ru/buhgalter/internal/legacy"
	"github.com/kai-zer-ru/buhgalter/internal/locale"
	"github.com/kai-zer-ru/buhgalter/internal/notify"
	appsched "github.com/kai-zer-ru/buhgalter/internal/scheduler"
	"github.com/kai-zer-ru/buhgalter/internal/setup"
	"github.com/kai-zer-ru/buhgalter/internal/wallet"
	_ "github.com/kai-zer-ru/buhgalter/internal/wallet_balance"
)

var (
	version       = "2.0.0"
	installMethod = "dev"
	buildCommit   = "unknown"
	buildTime     = ""
)

func main() {
	cfg, err := config.Load(version, installMethod, buildCommit, buildTime)
	if err != nil {
		log.Fatalf("config load error: %v", err)
	}
	if err := locale.Load(cfg.LocalesDir); err != nil {
		log.Fatalf("locales (%s): %v", cfg.LocalesDir, err)
	}

	if err := os.MkdirAll(cfg.DataDir, 0o755); err != nil {
		log.Fatalf("data dir: %v", err)
	}

	logger, logCloser, err := http_server.InitLogger(cfg.LogDir, cfg.LogMode)
	if err != nil {
		log.Fatalf("logger: %v", err)
	}
	defer func() {
		if err := logCloser.Close(); err != nil {
			log.Printf("logger close: %v", err)
		}
	}()
	// Package-level slog.* calls in handlers must reach app.log too.
	slog.SetDefault(logger)
	if len(cfg.AllowedHosts) > 0 {
		logger.Info("direct access hosts", "hosts", cfg.AllowedHosts, "env_file", cfg.EnvFilePath)
	}

	if strings.TrimSpace(cfg.DatabaseURL) == "" {
		log.Fatalf("database: BUHGALTER_DATABASE_URL is required")
	}

	manager, err := db.NewManager(cfg.DatabaseURL)
	if err != nil {
		log.Fatalf("database: %v", err)
	}
	defer func() {
		if err := manager.Close(); err != nil {
			logger.Error("database close", "err", err)
		}
	}()

	if err := syncAppVersion(manager.DB(), cfg.Version); err != nil {
		log.Fatalf("sync app version: %v", err)
	}

	if err := setup.SyncMarkerFromDB(cfg.DataDir, manager.DB()); err != nil {
		log.Fatalf("setup marker: %v", err)
	}

	if empty, err := db.UserDataEmpty(context.Background(), manager.DB()); err != nil {
		log.Fatalf("inspect user data: %v", err)
	} else if empty {
		oldDB := legacy.FindOldDB(cfg.DataDir, http_server.BackupDir(cfg.DataDir), cfg.DBPath)
		if len(oldDB) > 0 {
			names := make([]string, 0, len(oldDB))
			for _, f := range oldDB {
				names = append(names, f.Filename)
			}
			logger.Info("first start: postgres has no user records; v1 sqlite file found, setup/restore offers import",
				"files", strings.Join(names, ","))
		} else {
			logger.Info("first start: postgres has no user records")
		}
	}

	if err := bank.SeedIfEmpty(context.Background(), manager.DB()); err != nil {
		log.Fatalf("bank seed: %v", err)
	}
	if affected, err := import_export.RecoverInterruptedJobs(context.Background(), manager.DB()); err != nil {
		log.Fatalf("recover import jobs: %v", err)
	} else if affected > 0 {
		logger.Info("recovered interrupted import jobs", "count", affected)
	}
	auditLogger := audit.New(cfg.LogDir + "/audit")
	backupSvc := &backup.Service{
		Manager:   manager,
		BackupDir: http_server.BackupDir(cfg.DataDir),
		Logger:    logger,
	}
	backupScheduler := backup.NewScheduler(backupSvc, logger)
	backupScheduler.Start()
	defer backupScheduler.Stop()

	creditSched := appsched.New(&appsched.CreditRunner{
		DB: manager.DB(),
		Audit: func(action, userID, login, ip string, details map[string]any) error {
			return auditLogger.Log(action, userID, login, ip, details)
		},
		Logger: logger,
	}, &appsched.RecurringRunner{
		DB:     manager.DB(),
		Logger: logger,
	}, &appsched.SubscriptionRunner{
		DB:     manager.DB(),
		Logger: logger,
	}, &appsched.FutureRunner{
		DB:     manager.DB(),
		Logger: logger,
	}, logger)
	creditSched.Budget = &appsched.BudgetRunner{DB: manager.DB()}
	deposit.SetCalendarDir(filepath.Join(cfg.DataDir, "calendar"))
	creditSched.Deposit = &appsched.DepositRunner{DB: manager.DB(), Logger: logger, Calendar: deposit.DefaultCalendar()}
	creditSched.Start()
	defer creditSched.Stop()

	notifyWorker := notify.NewWorker(manager.DB(), logger)
	notify.BudgetThresholdChecker = budget_notify.CheckThresholdsForUser
	balance_hooks.AfterRefresh = balance_topup.CheckAfterRefresh
	balance_hooks.NotifyAll = balance_topup.CheckAllForUser
	wallet.AfterAutoTopupConfigured = func(ctx context.Context, db *sql.DB, userID, walletID string) {
		balance_topup.CheckAfterRefresh(ctx, db, userID, time.Time{}, walletID)
	}
	notifyWorker.Start()
	defer notifyWorker.Stop()

	srv := http_server.New(cfg, manager, logger, auditLogger, backupSvc)

	var mdnsAdvertiser *discovery.Advertiser
	if cfg.MDNSEnabled {
		adv, err := discovery.NewAdvertiser(discovery.AdvertiseConfig{
			Addr:         cfg.Addr,
			InstanceName: cfg.MDNSName,
			Version:      cfg.Version,
		}, logger)
		if err != nil {
			logger.Warn("mdns disabled", "err", err)
		} else if err := adv.Start(); err != nil {
			logger.Warn("mdns start failed", "err", err)
		} else {
			mdnsAdvertiser = adv
			defer mdnsAdvertiser.Stop()
		}
	}

	httpServer := &http.Server{
		Addr:         cfg.Addr,
		Handler:      srv.Handler(),
		ReadTimeout:  http_server.ReadTimeout,
		WriteTimeout: http_server.WriteTimeout,
		IdleTimeout:  http_server.IdleTimeout,
	}

	go func() {
		logger.Info("server starting", "addr", cfg.Addr, "version", cfg.Version)
		if err := httpServer.ListenAndServe(); err != nil && !errors.Is(err, http.ErrServerClosed) {
			log.Fatalf("listen: %v", err)
		}
	}()

	stop := make(chan os.Signal, 1)
	signal.Notify(stop, syscall.SIGINT, syscall.SIGTERM)
	<-stop

	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	if err := httpServer.Shutdown(ctx); err != nil {
		logger.Error("shutdown", "err", err)
	}
	logger.Info("server stopped")
}

func syncAppVersion(db *sql.DB, version string) error {
	if version == "" {
		return nil
	}

	q := sqlcdb.New(db)
	current, err := q.GetAppVersion(context.Background())
	if err != nil {
		return err
	}
	currentVersion := strings.TrimSpace(current)
	if currentVersion == version {
		return nil
	}
	ctx := context.Background()
	if currentVersion == "" {
		return q.SetAppVersionFirst(ctx, version)
	}
	prev := currentVersion
	return q.SetAppVersionUpgrade(ctx, sqlcdb.SetAppVersionUpgradeParams{
		PreviousAppVersion: &prev,
		AppVersion:         version,
	})
}
