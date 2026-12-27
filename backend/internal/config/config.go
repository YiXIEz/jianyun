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
	S3Endpoint       string
	S3PublicEndpoint string
	S3Region         string
	S3Bucket         string
	S3KeyPrefix      string
	S3AccessKeyID    string
	S3SecretKey      string
	S3PublicBaseURL  string
	S3DirectUpload   bool
	WebDistDir      string
	MaxUploadMB     int64
}

// Load reads optional .env/.env.local files and environment variables.
func Load() *Config {
	loadDotEnv(".env")
	loadDotEnv(".env.local")
	loadDotEnv("../.env.local")

	s3Endpoint := firstEnv("S3_ENDPOINT", "AWS_ENDPOINT_URL_S3")
	s3PublicEndpoint := strings.TrimRight(firstEnv("S3_PUBLIC_ENDPOINT"), "/")
	s3Region := firstEnv("S3_REGION", "AWS_REGION")
	if s3Region == "" {
		s3Region = "us-east-1"
	}
	s3AccessKey := firstEnv("S3_ACCESS_KEY_ID", "S3_ACCESS_KEY", "AWS_ACCESS_KEY_ID")
	s3SecretKey := firstEnv("S3_SECRET_ACCESS_KEY", "S3_SECRET_KEY", "AWS_SECRET_ACCESS_KEY")
	s3Bucket := envOr("S3_BUCKET", "uploads")
	s3KeyPrefix := strings.Trim(strings.TrimSpace(os.Getenv("S3_KEY_PREFIX")), "/")

	storageDriver := strings.ToLower(strings.TrimSpace(os.Getenv("STORAGE_DRIVER")))
	if storageDriver == "" {
		if s3Endpoint != "" && s3AccessKey != "" && s3SecretKey != "" {
			storageDriver = "s3"
		} else {
			storageDriver = "local"
		}
	}

	cfg := &Config{
		Port:             envOr("PORT", "8080"),
		APIToken:         envOr("API_TOKEN", "jianyun-dev-token"),
		DBDriver:         strings.ToLower(envOr("DB_DRIVER", "sqlite")),
		DBDSN:            envOr("DB_DSN", "./data/jianyun.db"),
		StorageDriver:    storageDriver,
		LocalStorageDir:  envOr("LOCAL_STORAGE_DIR", "./data/uploads"),
		S3Endpoint:       s3Endpoint,
		S3PublicEndpoint: s3PublicEndpoint,
		S3Region:         s3Region,
		S3Bucket:         s3Bucket,
		S3KeyPrefix:      s3KeyPrefix,
		S3AccessKeyID:    s3AccessKey,
		S3SecretKey:      s3SecretKey,
		S3PublicBaseURL:  strings.TrimRight(os.Getenv("S3_PUBLIC_BASE_URL"), "/"),
		S3DirectUpload:   strings.EqualFold(os.Getenv("S3_DIRECT_UPLOAD"), "true") || os.Getenv("S3_DIRECT_UPLOAD") == "1",
		WebDistDir:       envOr("WEB_DIST_DIR", "../web/dist"),
		MaxUploadMB:      envInt64Or("MAX_UPLOAD_MB", 200),
	}

	if dsn := strings.TrimSpace(os.Getenv("DATABASE_URL")); dsn != "" {
		if cfg.DBDriver == "postgres" || strings.TrimSpace(os.Getenv("DB_DRIVER")) == "" {
			cfg.DBDriver = "postgres"
			if !strings.HasPrefix(cfg.DBDSN, "postgres://") && !strings.HasPrefix(cfg.DBDSN, "postgresql://") {
				cfg.DBDSN = dsn
			}
		}
	}

	return cfg
}

func firstEnv(keys ...string) string {
	for _, k := range keys {
		if v := strings.TrimSpace(os.Getenv(k)); v != "" {
			return v
		}
	}
	return ""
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
