// Package service implements the business logic between HTTP handlers,
// PostgreSQL, MongoDB, Redis and the queue.
package service

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"crypto/rand"
	"regexp"
	"strings"
	"sync"
	"time"

	"github.com/AbdelrahmanKhatab9/IOT_project/backend/internal/config"
	"github.com/AbdelrahmanKhatab9/IOT_project/backend/internal/httpx"
	"github.com/AbdelrahmanKhatab9/IOT_project/backend/internal/models"
	"github.com/AbdelrahmanKhatab9/IOT_project/backend/internal/queue"
	"github.com/AbdelrahmanKhatab9/IOT_project/backend/internal/repository"
	"github.com/AbdelrahmanKhatab9/IOT_project/backend/internal/scoring"
	"github.com/AbdelrahmanKhatab9/IOT_project/cache"
)

// Service is the application core.
type Service struct {
	cfg       config.Config
	db        Store
	mongo     CVStore
	cache     RankingCache
	broker    queue.Broker
	calc      *scoring.Calculator
	start     time.Time
	mongoOnce sync.Once
	mongoQ    chan func(context.Context)
}

// New wires the service using concrete infrastructure clients.
func New(cfg config.Config, db *repository.Postgres, mongo *repository.Mongo, cacheClient *cache.Client, broker queue.Broker) *Service {
	var store Store
	if db != nil {
		store = db
	}
	var cvStore CVStore
	if mongo != nil {
		cvStore = mongo
	}
	var rc RankingCache
	if cacheClient != nil {
		rc = cacheClient
	}
	return NewWithDeps(cfg, store, cvStore, rc, broker)
}

// NewWithDeps wires the service using abstract store/cache interfaces (for tests and custom wiring).
func NewWithDeps(cfg config.Config, db Store, mongo CVStore, cacheClient RankingCache, broker queue.Broker) *Service {
	return &Service{
		cfg:    cfg,
		db:     db,
		mongo:  mongo,
		cache:  cacheClient,
		broker: broker,
		calc:   scoring.New(),
		start:  time.Now().UTC(),
		mongoQ: make(chan func(context.Context), 2048),
	}
}

// enqueueMongo runs best-effort CV document/history writes off the critical path
// with bounded concurrency so MongoDB latency cannot stall ingestion or scoring.
func (s *Service) enqueueMongo(fn func(context.Context)) {
	if s.mongo == nil || !s.mongo.Enabled() || fn == nil {
		return
	}
	s.mongoOnce.Do(func() {
		for range 4 {
			go func() {
				for task := range s.mongoQ {
					c, cancel := context.WithTimeout(context.Background(), 5*time.Second)
					task(c)
					cancel()
				}
			}()
		}
	})
	select {
	case s.mongoQ <- fn:
	default:
		slog.Warn("mongo async queue full; dropping best-effort write")
	}
}

// Config exposes runtime configuration (handlers need limits/flags).
func (s *Service) Config() config.Config { return s.cfg }

// Cache exposes the Redis client for the SSE handler and health checks.
func (s *Service) Cache() RankingCache { return s.cache }

// Mongo exposes the document store (may be disabled).
func (s *Service) Mongo() CVStore { return s.mongo }

// DB exposes the relational store.
func (s *Service) DB() Store { return s.db }

// Uptime returns the process uptime in seconds.
func (s *Service) Uptime() int64 { return int64(time.Since(s.start).Seconds()) }

var (
	emailRe  = regexp.MustCompile(`^[A-Za-z0-9._%+\-]+@[A-Za-z0-9.\-]+\.[A-Za-z]{2,}$`)
	appIDRe  = regexp.MustCompile(`^[A-Za-z0-9_.:\-]{1,64}$`)
	jobIDMin = int64(1)
)

func nowUTC() time.Time { return time.Now().UTC() }

func (s *Service) requireDB() error {
	if s.db == nil {
		return httpx.ErrUnavailable("PostgreSQL is not available; start the infrastructure with docker compose")
	}
	return nil
}

// appendChange writes a change to Redis (fast path) and optionally to Postgres.
// Durable types survive a Redis flush and power the polling fallback.
func (s *Service) appendChange(ctx context.Context, jobID int64, changeType string, payload map[string]any, durable bool) int64 {
	if payload == nil {
		payload = map[string]any{}
	}
	job := fmt.Sprintf("%d", jobID)
	var seq int64
	var err error
	if s.cache != nil {
		seq, err = s.cache.AppendChange(ctx, job, changeType, payload)
	} else {
		err = errors.New("cache not configured")
	}
	if err != nil {
		slog.Warn("redis change append failed", "job_id", jobID, "type", changeType, "error", err)
		if !durable || s.db == nil {
			return 0
		}
		last, maxErr := s.db.MaxChangeSeq(ctx, jobID)
		if maxErr != nil {
			return 0
		}
		seq = last + 1
	}
	if durable && s.db != nil {
		raw, _ := json.Marshal(payload)
		if err := s.db.InsertJobChange(ctx, jobID, models.JobChange{
			Seq: seq, Type: changeType, Payload: raw, TS: nowUTC(),
		}); err != nil {
			slog.Warn("durable change insert failed", "job_id", jobID, "type", changeType, "error", err)
		}
	}
	return seq
}

// publish sends a message with bounded retries.
func (s *Service) publish(ctx context.Context, topic, key string, payload any) error {
	if s.broker == nil {
		return errors.New("queue is not configured")
	}
	data, err := queue.Encode(payload)
	if err != nil {
		return err
	}
	var lastErr error
	for attempt := 0; attempt < 3; attempt++ {
		if attempt > 0 {
			select {
			case <-time.After(time.Duration(attempt*150) * time.Millisecond):
			case <-ctx.Done():
				return ctx.Err()
			}
		}
		if err := s.broker.Publish(ctx, queue.Message{Topic: topic, Key: key, Value: data}); err == nil {
			return nil
		} else {
			lastErr = err
		}
	}
	return fmt.Errorf("publish %s: %w", topic, lastErr)
}

// jobForScoring loads a job through the cache (invalidated on updates).
func (s *Service) jobForScoring(ctx context.Context, jobID int64) (*models.Job, error) {
	key := fmt.Sprintf("%d", jobID)
	var cached models.Job
	if s.cache != nil {
		if ok, err := s.cache.GetJobCache(ctx, key, &cached); err == nil && ok && cached.JobID != 0 {
			return &cached, nil
		}
	}
	job, err := s.db.GetJob(ctx, jobID)
	if err != nil {
		return nil, err
	}
	if s.cache != nil {
		if err := s.cache.SetJobCache(ctx, key, job); err != nil {
			slog.Debug("job cache set failed", "job_id", jobID, "error", err)
		}
	}
	return job, nil
}

// cachedJob loads a job from Redis first and translates repository errors to HTTP errors.
func (s *Service) cachedJob(ctx context.Context, jobID int64) (*models.Job, error) {
	if err := s.requireDB(); err != nil {
		return nil, err
	}
	job, err := s.jobForScoring(ctx, jobID)
	if errors.Is(err, repository.ErrNotFound) {
		return nil, httpx.ErrNotFound("job")
	}
	if err != nil {
		return nil, httpx.ErrInternal(err)
	}
	return job, nil
}

// HealthReport is the /health payload.
type HealthReport struct {
	Status       string            `json:"status"`
	Dependencies map[string]string `json:"dependencies"`
	Version      string            `json:"version"`
}

// Version is reported by /health and the root endpoint.
const Version = "1.0.0"

// Health checks every dependency concurrently without failing the request.
func (s *Service) Health(ctx context.Context) HealthReport {
	deps := map[string]string{}
	var mu sync.Mutex
	var wg sync.WaitGroup
	check := func(name string, fn func(context.Context) error) {
		wg.Add(1)
		go func() {
			defer wg.Done()
			c, cancel := context.WithTimeout(ctx, 2*time.Second)
			defer cancel()
			status := "ok"
			if err := fn(c); err != nil {
				status = "down"
			}
			mu.Lock()
			deps[name] = status
			mu.Unlock()
		}()
	}
	check("postgres", func(c context.Context) error {
		if s.db == nil {
			return errors.New("not configured")
		}
		return s.db.Health(c)
	})
	check("redis", func(c context.Context) error {
		if s.cache == nil {
			return errors.New("not configured")
		}
		return s.cache.Ping(c)
	})
	check("mongo", func(c context.Context) error {
		if s.mongo == nil {
			return errors.New("not configured")
		}
		return s.mongo.Health(c)
	})
	check("kafka", func(c context.Context) error {
		if s.broker == nil {
			return errors.New("not configured")
		}
		return s.broker.Healthy(c)
	})
	wg.Wait()

	status := "ok"
	for _, name := range []string{"postgres", "redis"} {
		if deps[name] != "ok" {
			status = "degraded"
		}
	}
	if s.broker != nil && s.broker.Name() == "kafka" && deps["kafka"] != "ok" {
		status = "degraded"
	}
	return HealthReport{Status: status, Dependencies: deps, Version: Version}
}

const refCodeAlphabet = "23456789ABCDEFGHJKLMNPQRSTUVWXYZ"

// generateReferenceCode returns a short, readable, unambiguous tracking code (e.g. APP-7K4M9P2X).
func generateReferenceCode() string {
	var code [8]byte
	var buf [16]byte
	filled := 0
	for filled < len(code) {
		if _, err := rand.Read(buf[:]); err != nil {
			// Fallback to timestamp entropy only if OS CSPRNG fails.
			v := uint64(time.Now().UnixNano())
			for i := filled; i < len(code); i++ {
				code[i] = refCodeAlphabet[v%uint64(len(refCodeAlphabet))]
				v /= uint64(len(refCodeAlphabet))
			}
			break
		}
		for _, b := range buf {
			// Reject values >= 224 (7 * 32) to avoid modulo bias over the 32-char alphabet.
			if b >= 224 {
				continue
			}
			code[filled] = refCodeAlphabet[int(b)%len(refCodeAlphabet)]
			filled++
			if filled == len(code) {
				break
			}
		}
	}
	return "APP-" + string(code[:])
}

// validateNewApplicationID generates a short tracking code when the client did not supply one.
func validateNewApplicationID(id string) (string, error) {
	id = strings.TrimSpace(id)
	if id == "" {
		return generateReferenceCode(), nil
	}
	if !appIDRe.MatchString(id) {
		return "", httpx.ErrValidation("application_id must be 1-64 characters of letters, digits, '.', '_', ':' or '-'")
	}
	return id, nil
}

// canonicalEducation validates free-text education levels without silently
// accepting unknown values such as "diploma".
func canonicalEducation(level string) (string, bool) {
	raw := strings.ToLower(strings.TrimSpace(level))
	if raw == "" {
		return models.EduNone, true
	}
	canon := scoring.NormalizeEducation(raw)
	if canon != models.EduNone {
		return canon, true
	}
	switch raw {
	case "none", "no", "na", "n/a", "any", "not specified":
		return models.EduNone, true
	}
	return "", false
}
