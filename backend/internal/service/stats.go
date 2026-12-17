package service

import (
	"context"
	"fmt"
	"time"

	"github.com/AbdelrahmanKhatab9/IOT_project/backend/internal/httpx"
	"github.com/AbdelrahmanKhatab9/IOT_project/backend/internal/models"
)

// GlobalStats returns database counters plus process uptime.
func (s *Service) GlobalStats(ctx context.Context) (*models.GlobalStats, error) {
	if err := s.requireDB(); err != nil {
		return nil, err
	}
	stats, err := s.db.GlobalStats(ctx)
	if err != nil {
		return nil, httpx.ErrInternal(err)
	}
	stats.UptimeSeconds = s.Uptime()
	return &stats, nil
}

// JobStats aggregates the dashboard cards for one vacancy.
func (s *Service) JobStats(ctx context.Context, jobID int64) (*models.JobStats, error) {
	if err := s.requireDB(); err != nil {
		return nil, err
	}
	job, err := s.GetJob(ctx, jobID)
	if err != nil {
		return nil, err
	}
	statuses, err := s.db.CountsByStatus(ctx, jobID)
	if err != nil {
		return nil, httpx.ErrInternal(err)
	}
	decisions, err := s.db.CountsByDecision(ctx, jobID)
	if err != nil {
		return nil, httpx.ErrInternal(err)
	}
	avg, _, knocked, histogram, err := s.db.ScoreSummary(ctx, jobID)
	if err != nil {
		return nil, httpx.ErrInternal(err)
	}
	skills, err := s.db.SkillCoverage(ctx, jobID, 12)
	if err != nil {
		return nil, httpx.ErrInternal(err)
	}

	if s.cache != nil {
		if cached, cerr := s.cache.Histogram(ctx, fmt.Sprintf("%d", jobID)); cerr == nil && hasCounts(cached) {
			histogram = cached
		}
	}

	apps := map[string]int64{
		"total":  statuses[models.StatusQueued] + statuses[models.StatusScored] + statuses[models.StatusFailed],
		"queued": statuses[models.StatusQueued],
		"scored": statuses[models.StatusScored],
		"failed": statuses[models.StatusFailed],
	}
	if total, err := s.db.ApplicationsCount(ctx, jobID); err == nil && total > apps["total"] {
		apps["total"] = total
	}
	decisionCounts := map[string]int64{
		models.DecisionNew:         0,
		models.DecisionShortlisted: 0,
		models.DecisionRejected:    0,
		models.DecisionHired:       0,
	}
	for k, v := range decisions {
		decisionCounts[k] = v
	}

	top := []models.TopRow{}
	if board, err := s.Leaderboard(ctx, jobID, LeaderboardFilter{Limit: 5}); err == nil {
		for _, item := range board.Items {
			row := models.TopRow{Rank: item.Rank, ApplicationID: item.ApplicationID, Score: item.Score}
			if !job.BlindReview {
				row.Name = item.Name
			}
			top = append(top, row)
		}
	}

	return &models.JobStats{
		JobID:          jobID,
		Applications:   apps,
		Decisions:      decisionCounts,
		ScoreHistogram: histogram,
		AverageScore:   roundTo(avg, 2),
		KnockedOut:     knocked,
		Top:            top,
		Skills:         skills,
		UpdatedAt:      nowUTC().Format(time.RFC3339),
	}, nil
}

// Analytics returns the funnel, histogram, skill coverage and score bands.
func (s *Service) Analytics(ctx context.Context, jobID int64) (*models.Analytics, error) {
	if err := s.requireDB(); err != nil {
		return nil, err
	}
	if _, err := s.GetJob(ctx, jobID); err != nil {
		return nil, err
	}
	statuses, err := s.db.CountsByStatus(ctx, jobID)
	if err != nil {
		return nil, httpx.ErrInternal(err)
	}
	decisions, err := s.db.CountsByDecision(ctx, jobID)
	if err != nil {
		return nil, httpx.ErrInternal(err)
	}
	education, err := s.db.CountsByEducation(ctx, jobID)
	if err != nil {
		return nil, httpx.ErrInternal(err)
	}
	avg, med, _, histogram, err := s.db.ScoreSummary(ctx, jobID)
	if err != nil {
		return nil, httpx.ErrInternal(err)
	}
	skills, err := s.db.SkillCoverage(ctx, jobID, 12)
	if err != nil {
		return nil, httpx.ErrInternal(err)
	}

	applied := statuses[models.StatusQueued] + statuses[models.StatusScored] + statuses[models.StatusFailed]
	if total, err := s.db.ApplicationsCount(ctx, jobID); err == nil && total > applied {
		applied = total
	}
	funnel := map[string]int64{
		"applied":     applied,
		"scored":      statuses[models.StatusScored],
		"shortlisted": decisions[models.DecisionShortlisted],
		"hired":       decisions[models.DecisionHired],
	}
	return &models.Analytics{
		JobID:          jobID,
		Funnel:         funnel,
		ScoreHistogram: histogram,
		Skills:         skills,
		AverageScore:   roundTo(avg, 2),
		MedianScore:    roundTo(med, 2),
		EducationMix:   education,
		UpdatedAt:      nowUTC().Format(time.RFC3339),
	}, nil
}

func hasCounts(hist map[string]int64) bool {
	for _, v := range hist {
		if v > 0 {
			return true
		}
	}
	return false
}

func roundTo(v float64, places int) float64 {
	pow := 1.0
	for i := 0; i < places; i++ {
		pow *= 10
	}
	return float64(int64(v*pow+0.5)) / pow
}
