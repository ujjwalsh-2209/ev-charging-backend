package config

import (
	"fmt"
	"net"
	"net/url"
	"os"
	"strconv"
	"strings"
	"time"

	"github.com/joho/godotenv"
)

type Config struct {
	Env              string
	Port             string
	DBHost           string
	DBPort           string
	DBUser           string
	DBPassword       string
	DBName           string
	JWTSecret        string
	JWTTTL           time.Duration
	OCPPPort         int
	OCPPSharedSecret string
	SessionHoldPaise int64

	RedisAddr         string
	PaymentGateway    string
	MockWebhookSecret string
	TrustedProxies    []string

	// Jobs. The API runs them in development; cmd/worker runs them otherwise.
	RunJobsInAPI     bool
	JobsInterval     time.Duration
	SessionSilentFor time.Duration
	StuckStartAfter  time.Duration
	ReconcileAfter   time.Duration
}

func Load() (*Config, error) {
	_ = godotenv.Load()

	ttlMinutes, err := strconv.Atoi(getEnv("JWT_TTL_MINUTES", "60"))
	if err != nil || ttlMinutes <= 0 {
		return nil, fmt.Errorf("JWT_TTL_MINUTES must be a positive integer")
	}

	ocppPort, err := strconv.Atoi(getEnv("OCPP_PORT", "8887"))
	if err != nil || ocppPort <= 0 || ocppPort > 65535 {
		return nil, fmt.Errorf("OCPP_PORT must be a valid port number")
	}

	holdPaise, err := strconv.ParseInt(getEnv("SESSION_HOLD_PAISE", "20000"), 10, 64)
	if err != nil || holdPaise <= 0 {
		return nil, fmt.Errorf("SESSION_HOLD_PAISE must be a positive integer (paise)")
	}

	cfg := &Config{
		Env:               getEnv("APP_ENV", "development"),
		Port:              getEnv("APP_PORT", "8080"),
		DBHost:            getEnv("DB_HOST", "localhost"),
		DBPort:            getEnv("DB_PORT", "5432"),
		DBUser:            os.Getenv("DB_USER"),
		DBPassword:        os.Getenv("DB_PASSWORD"),
		DBName:            os.Getenv("DB_NAME"),
		JWTSecret:         os.Getenv("JWT_SECRET"),
		JWTTTL:            time.Duration(ttlMinutes) * time.Minute,
		OCPPPort:          ocppPort,
		OCPPSharedSecret:  os.Getenv("OCPP_SHARED_SECRET"),
		SessionHoldPaise:  holdPaise,
		RedisAddr:         os.Getenv("REDIS_ADDR"),
		PaymentGateway:    getEnv("PAYMENT_GATEWAY", "mock"),
		MockWebhookSecret: getEnv("MOCK_WEBHOOK_SECRET", "dev_mock_webhook_secret_change_me"),
		RunJobsInAPI:      getEnv("RUN_JOBS_IN_API", "true") == "true",
		JobsInterval:      30 * time.Second,
		SessionSilentFor:  getDuration("SESSION_SILENT_FOR", 10*time.Minute),
		StuckStartAfter:   getDuration("STUCK_START_AFTER", 60*time.Second),
		ReconcileAfter:    getDuration("RECONCILE_AFTER", 15*time.Minute),
	}

	for _, p := range strings.Split(os.Getenv("TRUSTED_PROXIES"), ",") {
		if p = strings.TrimSpace(p); p != "" {
			cfg.TrustedProxies = append(cfg.TrustedProxies, p)
		}
	}

	var missing []string
	if cfg.DBUser == "" {
		missing = append(missing, "DB_USER")
	}
	if cfg.DBPassword == "" {
		missing = append(missing, "DB_PASSWORD")
	}
	if cfg.DBName == "" {
		missing = append(missing, "DB_NAME")
	}
	if cfg.JWTSecret == "" {
		missing = append(missing, "JWT_SECRET")
	}
	if cfg.Env == "production" {
		if cfg.OCPPSharedSecret == "" {
			missing = append(missing, "OCPP_SHARED_SECRET")
		}
		if cfg.PaymentGateway == "mock" && cfg.MockWebhookSecret == "dev_mock_webhook_secret_change_me" {
			missing = append(missing, "MOCK_WEBHOOK_SECRET (must not be the development default in production)")
		}
		if len(cfg.JWTSecret) < 32 {
			return nil, fmt.Errorf("JWT_SECRET must be at least 32 characters in production")
		}
	}
	if cfg.PaymentGateway != "mock" {
		missing = append(missing, "PAYMENT_GATEWAY (only 'mock' is implemented; refusing to silently use it in production)")
	}
	if len(missing) > 0 {
		return nil, fmt.Errorf("missing required environment variables: %s", strings.Join(missing, ", "))
	}
	return cfg, nil
}

func (c *Config) DatabaseURL() string {
	u := url.URL{
		Scheme:   "postgres",
		User:     url.UserPassword(c.DBUser, c.DBPassword),
		Host:     net.JoinHostPort(c.DBHost, c.DBPort),
		Path:     c.DBName,
		RawQuery: "sslmode=disable",
	}
	return u.String()
}

func getDuration(key string, fallback time.Duration) time.Duration {
	v := os.Getenv(key)
	if v == "" {
		return fallback
	}
	d, err := time.ParseDuration(v)
	if err != nil || d <= 0 {
		return fallback
	}
	return d
}

func getEnv(key, fallback string) string {
	if v := os.Getenv(key); v != "" {
		return v
	}
	return fallback
}
