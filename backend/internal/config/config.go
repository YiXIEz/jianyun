package config

import (
	"bufio"
	"os"
	"strconv"
	"strings"
)

type Config struct {
	Port            string
	APIToken        string
	DBDriver        string // "sqlite" | "postgres"
	DBDSN           string
	StorageDriver   string // "local" | "s3"
	LocalStorageDir string
	S3Endpoint      string
	S3Region        string
	S3Bucket        string
	S3AccessKeyID   string
	S3SecretKey     string
	S3PublicBaseURL string
	WebDistDir      string
	MaxUploadMB     int64
}

// Load reads optional .env file and environment variables.
func Load() *Config {
	loadDotEnv(".env")

	cfg := &Config{
		Port:            envOr("PORT", "8080"),
		APIToken:        envOr("API_TOKEN", "jianyun-dev-token"),
		DBDriver:        strings.ToLower(envOr("DB_DRIVER", "sqlite")),
		DBDSN:           envOr("DB_DSN", "./data/jianyun.db"),
		StorageDriver:   strings.ToLower(envOr("STORAGE_DRIVER", "local")),
		LocalStorageDir: envOr("LOCAL_STORAGE_DIR", "./data/uploads"),
		S3Endpoint:      os.Getenv("S3_ENDPOINT"),
		S3Region:        envOr("S3_REGION", "auto"),
		S3Bucket:        os.Getenv("S3_BUCKET"),
		S3AccessKeyID:   os.Getenv("S3_ACCESS_KEY_ID"),
		S3SecretKey:     os.Getenv("S3_SECRET_ACCESS_KEY"),
		S3PublicBaseURL: strings.TrimRight(os.Getenv("S3_PUBLIC_BASE_URL"), "/"),
		WebDistDir:      envOr("WEB_DIST_DIR", "../web/dist"),
		MaxUploadMB:     envInt64Or("MAX_UPLOAD_MB", 200),
	}

	if cfg.DBDriver == "postgres" && strings.HasPrefix(cfg.DBDSN, "./") {
		if dsn := os.Getenv("DATABASE_URL"); dsn != "" {
			cfg.DBDSN = dsn
		}
	}
	if os.Getenv("DATABASE_URL") != "" && os.Getenv("DB_DRIVER") == "" {
		cfg.DBDriver = "postgres"
		cfg.DBDSN = os.Getenv("DATABASE_URL")
	}

	return cfg
}

func envOr(key, fallback string) string {
	if v := strings.TrimSpace(os.Getenv(key)); v != "" {
		return v
	}
	return fallback
}

func envInt64Or(key string, fallback int64) int64 {
	if v := strings.TrimSpace(os.Getenv(key)); v != "" {
		if n, err := strconv.ParseInt(v, 10, 64); err == nil && n > 0 {
			return n
		}
	}
	return fallback
}

func loadDotEnv(path string) {
	f, err := os.Open(path)
	if err != nil {
		return
	}
	defer f.Close()

	scanner := bufio.NewScanner(f)
	for scanner.Scan() {
		line := strings.TrimSpace(scanner.Text())
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}
		k, v, ok := strings.Cut(line, "=")
		if !ok {
			continue
		}
		k = strings.TrimSpace(k)
		v = strings.Trim(strings.TrimSpace(v), `"'`)
		if k != "" && os.Getenv(k) == "" {
			_ = os.Setenv(k, v)
		}
	}
}
