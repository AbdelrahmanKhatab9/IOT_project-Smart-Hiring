package service

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"strings"
	"sync"
	"time"

	"github.com/AbdelrahmanKhatab9/IOT_project/backend/internal/models"
	"github.com/AbdelrahmanKhatab9/IOT_project/backend/internal/queue"
	"github.com/AbdelrahmanKhatab9/IOT_project/backend/internal/repository"
	"github.com/AbdelrahmanKhatab9/IOT_project/backend/internal/scoring"
	"github.com/AbdelrahmanKhatab9/IOT_project/cache"
)

// ProcessApplication scores one stored application against the current job
// definition and publishes the result to Redis/Postgres/MongoDB.
//
// force must be true for explicit re-scoring requests: it allows overwriting a
// score produced by the same job version (normal Kafka redeliveries are
// ignored by the Lua script).
func (s *Service) ProcessApplication(ctx context.Context, jobID int64, appID string, force bool) error {
	if s.db == nil {
		return errors.New("postgres is not available")
	}
	job, err := s.jobForScoring(ctx, jobID)
	if err != nil {
		return fmt.Errorf("load job %d: %w", jobID, err)
	}
	app, err := s.db.GetApplicationForJob(ctx, jobID, appID)
	if errors.Is(err, repository.ErrNotFound) {
		slog.Warn("application disappeared before scoring", "job_id", jobID, "application_id", appID)
		return nil
	}
	if err != nil {
		return fmt.Errorf("load application %s: %w", appID, err)
	}
	if strings.TrimSpace(app.CVText) == "" {
		if err := s.db.MarkFailed(ctx, appID); err != nil {
			return fmt.Errorf("mark empty cv failed: %w", err)
		}
		return nil
	}

	skills := scoring.NormalizeSkills(app.Skills)
	if len(skills) == 0 && app.CVText != "" {
		vocab := make([]string, 0, len(job.Requirements.RequiredSkills)+len(job.Requirements.NiceToHaveSkills))
		for _, r := range job.Requirements.RequiredSkills {
			vocab = append(vocab, r.Name)
		}
		vocab = append(vocab, job.Requirements.NiceToHaveSkills...)
		skills = scoring.ExtractSkillsFromText(app.CVText, vocab)
	}
	candidate := scoring.Candidate{
		Skills:          skills,
		YearsExperience: app.YearsExperience,
		Education:       app.Education,
		CVText:          app.CVText,
	}
	result := s.calc.Score(job, candidate)
	breakdown, err := json.Marshal(result.Breakdown)
	if err != nil {
		return err
	}

	matched := result.MatchedSkills
	missing := result.MissingSkills
	if matched == nil {
		matched = []string{}
	}
	if missing == nil {
		missing = []string{}
	}

	saved, err := s.db.SaveScore(ctx, repository.ScoreUpdate{
		ApplicationID:   appID,
		JobID:           jobID,
		Score:           result.Breakdown.FinalScore,
		Breakdown:       result.Breakdown,
		MatchedSkills:   matched,
		MissingSkills:   missing,
		KnockedOut:      result.KnockedOut,
		JobVersion:      job.Version,
		Skills:          app.Skills,
		YearsExperience: app.YearsExperience,
		Education:       app.Education,
	})
	if err != nil {
		return fmt.Errorf("save score: %w", err)
	}
	if !saved {
		slog.Debug("stale score ignored", "application_id", appID, "job_version", job.Version)
		return nil
	}

	// Audit trail in MongoDB (best effort, off the scoring critical path).
	if s.mongo != nil && s.mongo.Enabled() {
		history := &models.ExtractionHistory{
			ApplicationID:   appID,
			JobID:           jobID,
			Version:         job.Version,
			Status:          models.StatusScored,
			ExtractedSkills: app.Skills,
			Experience:      app.YearsExperience,
			Education:       app.Education,
			Score:           result.Breakdown.FinalScore,
			CreatedAt:       nowUTC(),
		}
		s.enqueueMongo(func(mctx context.Context) {
			if err := s.mongo.AppendHistory(mctx, history); err != nil {
				slog.Debug("mongo history append failed", "application_id", appID, "error", err)
			}
		})
	}

	// Ranking in Redis. Capture the previous top-N so TOP_CHANGED is only
	// emitted when the ranking actually moved.
	if s.cache == nil {
		return nil
	}
	jobKey := fmt.Sprintf("%d", jobID)
	before, beforeErr := s.cache.TopApplicationIDs(ctx, jobKey, 10)
	scoreRes := cache.ScoreResult{
		JobID:         jobKey,
		ApplicationID: appID,
		JobVersion:    job.Version,
		Score:         result.Breakdown.FinalScore,
		KnockedOut:    result.KnockedOut,
		AppliedAt:     app.AppliedAt,
		BreakdownJSON: string(breakdown),
		Force:         force,
	}
	seq, cacheErr := s.cache.ApplyScore(ctx, scoreRes)
	if cacheErr != nil {
		slog.Warn("redis ranking update failed", "application_id", appID, "error", cacheErr)
		// APPLICATION_SCORED is ephemeral (not persisted in job_changes CHECK constraint).
		s.appendChange(ctx, jobID, models.ChangeScored, map[string]any{
			"application_id": appID,
			"score":          result.Breakdown.FinalScore,
			"job_version":    job.Version,
			"knocked_out":    result.KnockedOut,
		}, false)
		return nil
	}
	if seq == 0 {
		// Redelivery or stale version: Postgres already holds the newest score.
		return nil
	}

	after, afterErr := s.cache.TopApplicationIDs(ctx, jobKey, 10)
	if beforeErr == nil && afterErr == nil && !equalStrings(before, after) {
		s.appendChange(ctx, jobID, models.ChangeTop, map[string]any{"top": after}, true)
	}
	return nil
}

// RunWorker consumes the applications and rescore topics until ctx is done.
// It is safe to run in-process (memory driver) or in a dedicated worker binary.
func (s *Service) RunWorker(ctx context.Context) error {
	if s.broker == nil {
		return errors.New("queue is not configured")
	}
	concurrency := s.cfg.WorkerConcurrency
	if concurrency <= 0 {
		concurrency = 8
	}
	sem := make(chan struct{}, concurrency)

	apps := s.broker.NewConsumer(s.cfg.KafkaApps, s.cfg.KafkaGroup)
	rescore := s.broker.NewConsumer(s.cfg.KafkaRescore, s.cfg.KafkaGroup)

	var wg sync.WaitGroup
	wg.Add(2)
	go func() {
		defer wg.Done()
		err := apps.Run(ctx, func(ctx context.Context, msg queue.Message) error {
			s.handleApplicationMessage(ctx, msg, sem)
			return nil
		})
		if err != nil && ctx.Err() == nil {
			slog.Error("applications consumer stopped", "error", err)
		}
	}()
	go func() {
		defer wg.Done()
		err := rescore.Run(ctx, func(ctx context.Context, msg queue.Message) error {
			s.handleRescoreMessage(ctx, msg, sem)
			return nil
		})
		if err != nil && ctx.Err() == nil {
			slog.Error("rescore consumer stopped", "error", err)
		}
	}()

	slog.Info("scoring worker started", "driver", s.broker.Name(), "concurrency", concurrency)
	<-ctx.Done()
	_ = apps.Close()
	_ = rescore.Close()
	wg.Wait()
	return nil
}

func (s *Service) handleApplicationMessage(ctx context.Context, msg queue.Message, sem chan struct{}) {
	var event models.ApplicationEvent
	if err := json.Unmarshal(msg.Value, &event); err != nil {
		slog.Error("invalid application event", "error", err)
		return
	}
	if event.JobID <= 0 || event.ApplicationID == "" {
		slog.Error("application event missing identifiers", "event", event.Event)
		return
	}
	select {
	case sem <- struct{}{}:
		defer func() { <-sem }()
	case <-ctx.Done():
		return
	}
	cctx, cancel := context.WithTimeout(ctx, 30*time.Second)
	defer cancel()
	if err := s.ProcessApplication(cctx, event.JobID, event.ApplicationID, false); err != nil {
		slog.Error("scoring failed", "job_id", event.JobID, "application_id", event.ApplicationID, "error", err)
		if markErr := s.db.MarkFailed(cctx, event.ApplicationID); markErr != nil {
			slog.Warn("mark failed failed", "application_id", event.ApplicationID, "error", markErr)
		}
	}
}

func (s *Service) handleRescoreMessage(ctx context.Context, msg queue.Message, sem chan struct{}) {
	var event models.RescoreEvent
	if err := json.Unmarshal(msg.Value, &event); err != nil {
		slog.Error("invalid rescore event", "error", err)
		return
	}
	if event.ApplicationID != nil && *event.ApplicationID != "" {
		select {
		case sem <- struct{}{}:
			defer func() { <-sem }()
		case <-ctx.Done():
			return
		}
		cctx, cancel := context.WithTimeout(ctx, 30*time.Second)
		defer cancel()
		if err := s.ProcessApplication(cctx, event.JobID, *event.ApplicationID, true); err != nil {
			slog.Error("single rescore failed", "job_id", event.JobID, "application_id", *event.ApplicationID, "error", err)
		}
		return
	}

	ids, err := s.db.ApplicationIDsForJob(ctx, event.JobID)
	if err != nil {
		slog.Error("rescore fan-out failed", "job_id", event.JobID, "error", err)
		return
	}
	processed := 0
	var mu sync.Mutex
	var wg sync.WaitGroup
	for _, id := range ids {
		id := id
		select {
		case sem <- struct{}{}:
		case <-ctx.Done():
			wg.Wait()
			return
		}
		wg.Add(1)
		go func() {
			defer wg.Done()
			defer func() { <-sem }()
			cctx, cancel := context.WithTimeout(ctx, 30*time.Second)
			defer cancel()
			if err := s.ProcessApplication(cctx, event.JobID, id, true); err != nil {
				slog.Error("rescore failed", "job_id", event.JobID, "application_id", id, "error", err)
				return
			}
			mu.Lock()
			processed++
			mu.Unlock()
		}()
	}
	wg.Wait()
	s.appendChange(ctx, event.JobID, models.ChangeRescore, map[string]any{
		"job_version": event.JobVersion,
		"processed":   processed,
	}, true)
}

func equalStrings(a, b []string) bool {
	if len(a) != len(b) {
		return false
	}
	for i := range a {
		if a[i] != b[i] {
			return false
		}
	}
	return true
}
