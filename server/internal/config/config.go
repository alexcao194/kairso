package config

import (
	"fmt"
	"log/slog"
	"net/url"
	"os"
	"strings"
	"time"

	"github.com/joho/godotenv"
)

type Config struct {
	DB      DBConfig
	App     AppConfig
	Redis   RedisConfig
	Storage StorageConfig
	PDF     PDFConfig
}
type DBConfig struct {
	Host     string
	Port     string
	User     string
	Password string
	Name     string
	SSLMode  string
	MaxConns string
}
type RedisConfig struct {
	Port    string
	Address string
}
type StorageConfig struct {
	Endpoint        string
	AccessKeyID     string
	SecretAccessKey string
	Bucket          string
	UseSSL          bool
	PublicURL       string
	// Region of the bucket (MINIO_REGION, default us-east-1, MinIO's default). Known up
	// front so presigning never has to ask the server, which the public URL may not allow.
	Region string
}

// PDFConfig drives server-side PDF export.
type PDFConfig struct {
	// FontDir holds the Times New Roman .ttf files; the system fonts are searched after it,
	// then Liberation Serif.
	FontDir string
}

// SMTPConfig sends the sign-in emails (reset password, confirm email). Off when Host is empty.
type SMTPConfig struct {
	Host, Port, User, Password, From string
	AllowPlain                       bool
}

type AppConfig struct {
	JWTSecret            string
	AccessTokenDuration  time.Duration
	RefreshTokenDuration time.Duration
	// FirebaseCredentialsPath turns on Google/Apple sign-in and push notifications; empty = without Firebase.
	FirebaseCredentialsPath string
	// PublicURL is where people open the web app, for links in emails.
	PublicURL      string
	SMTP           SMTPConfig
	AppTokenSecret string
	// WebhookAllowPrivateHosts lets outgoing webhooks, and Jira imports read from the Jira API,
	// target loopback/private addresses (off by default to prevent SSRF on shared deployments).
	WebhookAllowPrivateHosts bool
	// AdminEmails (ADMIN_EMAILS, comma separated) become instance admins when they sign in.
	// Without it, the first account to sign in on an install with no admin becomes one.
	AdminEmails []string

	// Telemetry: a daily anonymous ping so the project knows how many servers run Kairso.
	// On unless KAIRSO_TELEMETRY=false. TelemetryURL is the collector (api.kairso.com).
	Telemetry    bool
	TelemetryURL string
	// TelemetryCollector (TELEMETRY_COLLECTOR=true) makes this server receive pings and show the
	// instance count to the admins listed in ADMIN_EMAILS. Only the project's own server sets it.
	TelemetryCollector bool
}

func (db DBConfig) DatabaseURL() string {
	return fmt.Sprintf("postgresql://%s:%s@%s:%s/%s?sslmode=%s&pool_max_conns=%s",
		url.QueryEscape(db.User), url.QueryEscape(db.Password), db.Host, db.Port, db.Name, db.SSLMode,
		url.QueryEscape(db.MaxConns),
	)
}
func Load() Config {
	if err := godotenv.Load(); err != nil {
		slog.Info("No .env file found, reading from environment")
	}

	return Config{
		DB: DBConfig{
			Host:     mustEnv("DB_HOST"),
			Port:     mustEnv("DB_PORT"),
			User:     mustEnv("DB_USER"),
			Password: mustEnv("DB_PASSWORD"),
			Name:     mustEnv("DB_NAME"),
			SSLMode:  mustEnv("DB_SSLMODE"),
			MaxConns: envDefault("DB_MAX_CONNS", "20"),
		},
		App: AppConfig{
			JWTSecret:               mustEnv("JWT_SECRET"),
			AccessTokenDuration:     parseDuration(mustEnv("JWT_ACCESS_EXPIRATION")),
			RefreshTokenDuration:    parseDuration(mustEnv("JWT_REFRESH_EXPIRATION")),
			FirebaseCredentialsPath: envDefault("FIREBASE_CREDENTIALS_PATH", ""),
			PublicURL:               envDefault("PUBLIC_URL", ""),
			SMTP: SMTPConfig{
				Host:       envDefault("SMTP_HOST", ""),
				Port:       orDefault(envDefault("SMTP_PORT", ""), "587"),
				User:       envDefault("SMTP_USER", ""),
				Password:   envDefault("SMTP_PASSWORD", ""),
				From:       envDefault("SMTP_FROM", ""),
				AllowPlain: parseBool(envDefault("SMTP_ALLOW_PLAIN", "false")),
			},
			AppTokenSecret:           mustEnv("APP_TOKEN_SECRET"),
			WebhookAllowPrivateHosts: parseBool(envDefault("WEBHOOK_ALLOW_PRIVATE_HOSTS", "false")),
			AdminEmails:              parseList(envDefault("ADMIN_EMAILS", "")),
			Telemetry:                parseBool(envDefault("KAIRSO_TELEMETRY", "true")),
			TelemetryURL:             envDefault("TELEMETRY_URL", "https://api.kairso.com/public/telemetry"),
			TelemetryCollector:       parseBool(envDefault("TELEMETRY_COLLECTOR", "false")),
		},
		PDF: PDFConfig{
			FontDir: envDefault("PDF_FONT_DIR", ""),
		},
		Redis: RedisConfig{
			Port:    mustEnv("REDIS_PORT"),
			Address: fmt.Sprintf("%s:%s", mustEnv("REDIS_HOST"), mustEnv("REDIS_PORT")),
		},
		Storage: StorageConfig{
			Endpoint:        mustEnv("MINIO_ENDPOINT"),
			AccessKeyID:     mustEnv("MINIO_ACCESS_KEY"),
			SecretAccessKey: mustEnv("MINIO_SECRET_KEY"),
			Bucket:          mustEnv("MINIO_BUCKET"),
			UseSSL:          parseBool(envDefault("MINIO_USE_SSL", "false")),
			PublicURL:       envDefault("MINIO_PUBLIC_URL", ""),
			Region:          envDefault("MINIO_REGION", "us-east-1"),
		},
	}
}

// parseList splits a comma-separated value into trimmed, lower-cased, non-empty items.
func parseList(s string) []string {
	var out []string
	for _, p := range strings.Split(s, ",") {
		if p = strings.ToLower(strings.TrimSpace(p)); p != "" {
			out = append(out, p)
		}
	}
	return out
}

func parseBool(s string) bool {
	return s == "true" || s == "1"
}
func envDefault(key, fallback string) string {
	value, ok := os.LookupEnv(key)
	if !ok {
		return fallback
	}
	return value
}
func orDefault(v, fallback string) string {
	if v == "" {
		return fallback
	}
	return v
}
func parseDuration(s string) time.Duration {
	d, err := time.ParseDuration(s)
	if err != nil {
		slog.Error("Invalid duration format", "duration", s, "error", err)
		os.Exit(1)
	}
	return d
}
func mustEnv(key string) string {
	value, ok := os.LookupEnv(key)
	if !ok || value == "" {
		slog.Error("Required environment variable is not set", "key", key)
		os.Exit(1)
	}
	return value
}
