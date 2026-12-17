package config

import (
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"
)

// Config holds every runtime knob. Defaults are chosen so that
// `go run ./cmd/api` works with the Docker Compose infrastructure as-is.
type Config struct {
	Env             string
	HTTPAddr        string
	ReadTimeout     time.Duration
	WriteTimeout    time.Duration
	ShutdownTimeout time.Duration

	// Auth
	AuthEnabled   bool
	APIKey        string
	AdminUsername string
	AdminPassword string

	// PostgreSQL
	DatabaseURL string

	// Redis
	RedisAddr     string
	RedisPassword string
	RedisDB       int

	// MongoDB
	MongoURI string
	MongoDB  string

	// Kafka / queue
	KafkaBrokers []string
	KafkaApps    string
	KafkaRescore string
	KafkaGroup   string
	KafkaDLQ     string
	KafkaParts   int
	QueueDriver  string // kafka | memory
	InProcess    bool   // run the scoring worker inside the API process (memory driver)

	// HTTP
	CORSOrigins []string

	// Migrations / uploads
	AutoMigrate   bool
	AutoSeed      bool
	MigrationsDir string
	UploadDir     string

	// Worker
	WorkerConcurrency int

	// Ops
	StrictDependencies bool
	LogLevel           string
}

func Load() Config {
	loadDotEnv(".env", "../.env", "../../.env")
	cfg := Config{
		Env:             getEnv("APP_ENV", "development"),
		HTTPAddr:        getEnv("HTTP_ADDR", ":8080"),
		ReadTimeout:     getDuration("HTTP_READ_TIMEOUT", 15*time.Second),
		WriteTimeout:    getDuration("HTTP_WRITE_TIMEOUT", 0), // 0 = no timeout (SSE)
		ShutdownTimeout: getDuration("HTTP_SHUTDOWN_TIMEOUT", 10*time.Second),

		AuthEnabled:   getBool("AUTH", false),
		APIKey:        getEnv("API_KEY", "dev-recruiter-key"),
		AdminUsername: getEnv("ADMIN_USERNAME", "admin"),
		AdminPassword: getEnv("ADMIN_PASSWORD", "admin123"),

		DatabaseURL: getEnv("DATABASE_URL", "postgres://postgres:postgres@localhost:5432/smart_hiring?sslmode=disable"),

		RedisAddr:     getEnv("REDIS_ADDR", "localhost:6379"),
		RedisPassword: getEnv("REDIS_PASSWORD", ""),
		RedisDB:       getInt("REDIS_DB", 0),

		MongoURI: getEnv("MONGO_URI", "mongodb://root:rootpassword@localhost:27017"),
		MongoDB:  getEnv("MONGO_DB", "smart_hiring"),

		KafkaBrokers: splitCSV(getEnv("KAFKA_BROKERS", "localhost:9092")),
		KafkaApps:    getEnv("KAFKA_TOPIC_APPLICATIONS", "applications"),
		KafkaRescore: getEnv("KAFKA_TOPIC_RESCORE", "rescore"),
		KafkaGroup:   getEnv("KAFKA_GROUP", "scoring-workers"),
		KafkaDLQ:     getEnv("KAFKA_TOPIC_DLQ", "applications.dlq"),
		KafkaParts:   getInt("KAFKA_PARTITIONS", 24),
		QueueDriver:  strings.ToLower(getEnv("QUEUE_DRIVER", "auto")),
		InProcess:    getBool("WORKER_IN_PROCESS", true),

		CORSOrigins: splitCSV(getEnv("CORS_ORIGINS", "http://localhost:5173,http://127.0.0.1:5173,http://localhost:3000,http://localhost:8081")),

		AutoMigrate:   getBool("AUTO_MIGRATE", true),
		AutoSeed:      getBool("AUTO_SEED", false),
		MigrationsDir: getEnv("MIGRATIONS_DIR", ""),
		UploadDir:     getEnv("UPLOAD_DIR", "./tmp/uploads"),

		WorkerConcurrency: getInt("WORKER_CONCURRENCY", 8),

		StrictDependencies: getBool("STRICT_DEPENDENCIES", false),
		LogLevel:           strings.ToLower(getEnv("LOG_LEVEL", "info")),
	}

	cfg.MigrationsDir = resolveMigrationsDir(cfg.MigrationsDir)
	cfg.QueueDriver = resolveQueueDriver(cfg.QueueDriver, cfg.KafkaBrokers)
	if cfg.QueueDriver == "kafka" && len(cfg.KafkaBrokers) == 0 {
		cfg.QueueDriver = "memory"
	}
	return cfg
}

// resolveQueueDriver implements QUEUE_DRIVER=auto: use Kafka when brokers are configured.
func resolveQueueDriver(driver string, brokers []string) string {
	switch driver {
	case "memory", "kafka":
		return driver
	default:
		if len(brokers) > 0 && strings.TrimSpace(brokers[0]) != "" {
			return "kafka"
		}
		return "memory"
	}
}

// resolveMigrationsDir finds the SQL directory regardless of whether the
// binary is started from the repository root or from backend/.
func resolveMigrationsDir(explicit string) string {
	candidates := []string{}
	if explicit != "" {
		candidates = append(candidates, explicit)
	}
	candidates = append(candidates,
		"backend/migrations",
		"migrations",
		"../backend/migrations",
		filepath.Join("..", "migrations"),
	)
	for _, c := range candidates {
		if st, err := os.Stat(c); err == nil && st.IsDir() {
			abs, _ := filepath.Abs(c)
			return abs
		}
	}
	if explicit != "" {
		return explicit
	}
	return "backend/migrations"
}

func getEnv(key, fallback string) string {
	if v, ok := os.LookupEnv(key); ok {
		return v
	}
	return fallback
}

// loadDotEnv populates unset environment variables from the first .env file found.
func loadDotEnv(paths ...string) {
	for _, p := range paths {
		data, err := os.ReadFile(p)
		if err != nil {
			continue
		}
		for _, line := range strings.Split(string(data), "\n") {
			line = strings.TrimSpace(line)
			if line == "" || strings.HasPrefix(line, "#") {
				continue
			}
			k, v, ok := strings.Cut(line, "=")
			if !ok {
				continue
			}
			key := strings.TrimSpace(k)
			if key == "" {
				continue
			}
			if _, exists := os.LookupEnv(key); !exists {
				val := strings.Trim(strings.TrimSpace(v), `"'`)
				_ = os.Setenv(key, val)
			}
		}
		return
	}
}

func getBool(key string, fallback bool) bool {
	v, ok := os.LookupEnv(key)
	if !ok {
		return fallback
	}
	switch strings.ToLower(strings.TrimSpace(v)) {
	case "1", "true", "yes", "on":
		return true
	case "0", "false", "no", "off":
		return false
	default:
		return fallback
	}
}

func getInt(key string, fallback int) int {
	v, ok := os.LookupEnv(key)
	if !ok {
		return fallback
	}
	n, err := strconv.Atoi(strings.TrimSpace(v))
	if err != nil {
		return fallback
	}
	return n
}

func getDuration(key string, fallback time.Duration) time.Duration {
	v, ok := os.LookupEnv(key)
	if !ok {
		return fallback
	}
	d, err := time.ParseDuration(strings.TrimSpace(v))
	if err != nil {
		return fallback
	}
	return d
}

func splitCSV(v string) []string {
	parts := strings.Split(v, ",")
	out := make([]string, 0, len(parts))
	for _, p := range parts {
		p = strings.TrimSpace(p)
		if p != "" {
			out = append(out, p)
		}
	}
	return out
}

func (c Config) String() string {
	return fmt.Sprintf("env=%s addr=%s auth=%v queue=%s inProcess=%v db=%s redis=%s mongo=%s",
		c.Env, c.HTTPAddr, c.AuthEnabled, c.QueueDriver, c.InProcess,
		redactDSN(c.DatabaseURL), c.RedisAddr, c.MongoDB)
}

func redactDSN(dsn string) string {
	at := strings.LastIndex(dsn, "@")
	scheme := strings.Index(dsn, "://")
	if scheme < 0 {
		return "postgres://***"
	}
	if at < 0 {
		return dsn
	}
	return dsn[:scheme+3] + "***" + dsn[at:]
}
