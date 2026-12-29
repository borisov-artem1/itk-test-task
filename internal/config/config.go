package config

import (
	"errors"
	"fmt"
	"github.com/joho/godotenv"
	"net"
	"net/url"
	"os"
	"strconv"
	"strings"
	"time"
)

type Config struct {
	ServerPort string

	HTTPReadTimeout  time.Duration
	HTTPWriteTimeout time.Duration
	HTTPIdleTimeout  time.Duration
	ShutdownTimeout  time.Duration

	DBHost           string
	DBPort           string
	DBUser           string
	DBPassword       string
	DBName           string
	DBSSLMode        string
	DBMaxConns       int32
	DBMinConns       int32
	DBConnectTimeout time.Duration
	DBQueryTimeout   time.Duration
}

func Load() (Config, error) {
	if err := godotenv.Load("config.env"); err != nil && !errors.Is(err, os.ErrNotExist) {
		return Config{}, fmt.Errorf("error while load config.env: %w", err)
	}

	l := &loader{}

	cfg := Config{
		ServerPort: l.str("SERVER_PORT", "8080"),

		HTTPReadTimeout:  l.duration("HTTP_READ_TIMEOUT", 30*time.Second),
		HTTPWriteTimeout: l.duration("HTTP_WRITE_TIMEOUT", 30*time.Second),
		HTTPIdleTimeout:  l.duration("HTTP_IDLE_TIMEOUT", 60*time.Second),
		ShutdownTimeout:  l.duration("SHUTDOWN_TIMEOUT", 10*time.Second),

		DBHost:           l.str("DB_HOST", "localhost"),
		DBPort:           l.str("DB_PORT", "5432"),
		DBUser:           l.str("DB_USER", "postgres"),
		DBPassword:       l.str("DB_PASSWORD", "postgres"),
		DBName:           l.str("DB_NAME", "wallet"),
		DBSSLMode:        l.str("DB_SSLMODE", "disable"),
		DBMaxConns:       l.int32("DB_MAX_CONNS", 50),
		DBMinConns:       l.int32("DB_MIN_CONNS", 10),
		DBConnectTimeout: l.duration("DB_CONNECT_TIMEOUT", 10*time.Second),
		DBQueryTimeout:   l.duration("DB_QUERY_TIMEOUT", 30*time.Second),
	}

	if l.err != nil {
		return Config{}, l.err
	}

	if err := cfg.validate(); err != nil {
		return Config{}, err
	}

	return cfg, nil
}

func (c Config) DSN() string {
	u := &url.URL{
		Scheme: "postgres",
		User:   url.UserPassword(c.DBUser, c.DBPassword),
		Host:   net.JoinHostPort(c.DBHost, c.DBPort),
		Path:   c.DBName,
	}

	q := u.Query()
	q.Set("sslmode", c.DBSSLMode)
	u.RawQuery = q.Encode()

	return u.String()
}

func (c Config) validate() error {

	if c.ServerPort == "" {
		return errors.New("SERVER_PORT must not be empty")
	}
	if c.DBMaxConns <= 0 {
		return errors.New("DB_MAX_CONNS must be positive")
	}
	if c.DBMinConns < 0 || c.DBMinConns > c.DBMaxConns {
		return errors.New("DB_MIN_CONNS must be between 0 and DB_MAX_CONNS")
	}
	if c.DBConnectTimeout <= 0 {
		return errors.New("DB_CONNECT_TIMEOUT must be positive")
	}
	if c.DBQueryTimeout <= 0 {
		return errors.New("DB_QUERY_TIMEOUT must be positive")
	}
	if c.HTTPReadTimeout <= 0 || c.HTTPWriteTimeout <= 0 {
		return errors.New("HTTP timeouts must be positive")
	}
	return nil
}

type loader struct {
	err error
}

func (l *loader) str(key, fallback string) string {
	if value := strings.TrimSpace(os.Getenv(key)); value != "" {
		return value
	}
	return fallback
}

func (l *loader) int32(key string, fallback int32) int32 {
	raw := strings.TrimSpace(os.Getenv(key))
	if raw == "" {
		return fallback
	}

	value, err := strconv.ParseInt(raw, 10, 32)

	if err != nil {
		l.err = fmt.Errorf("error while parse key - %s: %w", key, err)
		return fallback
	}
	return int32(value)
}

func (l *loader) duration(key string, fallback time.Duration) time.Duration {
	raw := strings.TrimSpace(os.Getenv(key))

	if raw == "" {
		return fallback
	}

	value, err := time.ParseDuration(raw)
	if err != nil {
		l.err = fmt.Errorf("error while parse key - %s: %w", key, err)
		return fallback
	}

	return value
}
