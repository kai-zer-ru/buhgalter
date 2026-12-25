package config

import (
	"os"
	"strings"

	"github.com/kai-zer-ru/buhgalter/internal/locale"
)

type Config struct {
	Addr          string
	DatabaseURL   string
	DBPath        string
	DataDir       string
	LogDir        string
	LogMode       string
	EnvFilePath   string
	CORSOrigins   []string
	AllowedHosts  []string
	Version       string
	InstallMethod string
	BuildCommit   string
	BuildTime     string
	StaticEmbed   bool
	LocalesDir    string
	MDNSEnabled   bool
	MDNSName      string
}

func Load(version, installMethod, buildCommit, buildTime string) (Config, error) {
	envFile := ResolveEnvFilePath()
	err := LoadDotEnv(envFile)
	if err != nil {
		return Config{}, err
	}
	dataDir := envOr("BUHGALTER_DATA_DIR", "./data")

	cfg := Config{
		Addr:          envOr("BUHGALTER_ADDR", ":8765"),
		DatabaseURL:   strings.TrimSpace(os.Getenv("BUHGALTER_DATABASE_URL")),
		DBPath:        envOr("BUHGALTER_DB_PATH", "./data/buhgalter.db"),
		DataDir:       dataDir,
		LogDir:        envOr("BUHGALTER_LOG_DIR", "./logs"),
		LogMode:       envOr("BUHGALTER_LOG_MODE", "prod"),
		EnvFilePath:   envFile,
		Version:       version,
		InstallMethod: installMethod,
		BuildCommit:   buildCommit,
		BuildTime:     buildTime,
		StaticEmbed:   envOr("BUHGALTER_STATIC_EMBED", "true") != "false",
		LocalesDir:    locale.ResolveDir(envOr("BUHGALTER_LOCALES_DIR", "")),
		MDNSEnabled:   envOr("BUHGALTER_MDNS_ENABLED", "true") != "false",
		MDNSName:      strings.TrimSpace(envOr("BUHGALTER_MDNS_NAME", "Buhgalter")),
	}

	// "*" reflects request Origin (required with session cookies; literal "*" is forbidden with credentials).
	origins := envOr("BUHGALTER_CORS_ORIGINS", "*")
	for _, o := range strings.Split(origins, ",") {
		o = strings.TrimSpace(o)
		if o != "" {
			cfg.CORSOrigins = append(cfg.CORSOrigins, o)
		}
	}
	cfg.AllowedHosts = ParseHostList(os.Getenv(allowedHostsEnvKey))
	return cfg, nil
}

func envOr(key, fallback string) string {
	if v := os.Getenv(key); v != "" {
		return v
	}
	return fallback
}
