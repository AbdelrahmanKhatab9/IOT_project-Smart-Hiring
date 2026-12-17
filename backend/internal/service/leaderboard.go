package service

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/AbdelrahmanKhatab9/IOT_project/backend/internal/httpx"
	"github.com/AbdelrahmanKhatab9/IOT_project/backend/internal/models"
	"github.com/AbdelrahmanKhatab9/IOT_project/backend/internal/repository"
)

// LeaderboardFilter narrows the leaderboard page.
type LeaderboardFilter struct {
	Search            string
	Limit             int
	Offset            int
	IncludeKnockedOut bool
	Decision          string
	MinScore          *float64
}

// LeaderboardResponse is the payload of GET /jobs/{job_id}/leaderboard.
type LeaderboardResponse struct {
	JobID       int64                  `json:"job_id"`
	BlindReview bool                   `json:"blind_review"`
	Items       []models.LeaderboardItem `json:"items"`
	Total       int64                  `json:"total"`
	UpdatedAt   string                 `json:"updated_at"`
}

// Leaderboard returns the ranked shortlist. Redis is the fast path; whenever
// Redis is unavailable (or an unsupported filter is requested) the same
// ordering is produced from PostgreSQL.
func (s *Service) Leaderboard(ctx context.Context, jobID int64, f LeaderboardFilter) (*LeaderboardResponse, error) {
	if err := s.requireDB(); err != nil {
		return nil, err
	}
	job, err := s.GetJob(ctx, jobID)
	if err != nil {
		return nil, err
	}
	if f.Limit <= 0 {
		f.Limit = job.TopN
	}
	if f.Limit <= 0 {
		f.Limit = 10
	}
	if f.Limit > 100 {
		f.Limit = 100
	}
	if f.Offset < 0 {
		f.Offset = 0
	}

	resp := &LeaderboardResponse{
		JobID:       jobID,
		BlindReview: job.BlindReview,
		Items:       []models.LeaderboardItem{},
		UpdatedAt:   nowUTC().Format(time.RFC3339),
	}

	// Redis cannot filter by search/decision/min score, so use the indexed SQL path there.
	if s.cache == nil || f.Search != "" || f.Decision != "" || f.MinScore != nil {
		return s.leaderboardFromDB(ctx, job, f, resp)
	}

	entries, total, cacheErr := s.cache.Leaderboard(ctx, fmt.Sprintf("%d", jobID), f.Offset, f.Limit, f.IncludeKnockedOut)
	if cacheErr != nil || total == 0 {
		// Degrade gracefully when Redis is unavailable or empty (e.g. seeded DB / Redis restart).
		return s.leaderboardFromDB(ctx, job, f, resp)
	}
	ids := make([]string, 0, len(entries))
	for _, e := range entries {
		ids = append(ids, e.ApplicationID)
	}
	apps, err := s.db.ApplicationsByIDs(ctx, jobID, ids)
	if err != nil {
		return s.leaderboardFromDB(ctx, job, f, resp)
	}
	for i, e := range entries {
		app, ok := apps[e.ApplicationID]
		if !ok {
			continue
		}
		maskIfBlind(job, &app)
		item := toLeaderboardItem(app, e.Score, f.Offset+i+1)
		if e.KnockedOut {
			item.KnockedOut = true
		}
		resp.Items = append(resp.Items, item)
	}
	resp.Total = total
	return resp, nil
}

func (s *Service) leaderboardFromDB(ctx context.Context, job *models.Job, f LeaderboardFilter, resp *LeaderboardResponse) (*LeaderboardResponse, error) {
	apps, total, err := s.db.ListApplications(ctx, job.JobID, repository.ApplicationFilter{
		Search:            f.Search,
		Decision:          f.Decision,
		ProcessingStatus:  models.StatusScored,
		MinScore:          f.MinScore,
		IncludeKnockedOut: f.IncludeKnockedOut,
		Sort:              "score",
		Order:             "desc",
		Limit:             f.Limit,
		Offset:            f.Offset,
	})
	if err != nil {
		return nil, httpx.ErrInternal(err)
	}
	for i := range apps {
		app := apps[i]
		maskIfBlind(job, &app)
		score := 0.0
		if app.Score != nil {
			score = *app.Score
		}
		resp.Items = append(resp.Items, toLeaderboardItem(app, score, f.Offset+i+1))
	}
	resp.Total = total
	return resp, nil
}

func toLeaderboardItem(app models.Application, score float64, rank int) models.LeaderboardItem {
	applied := ""
	if !app.AppliedAt.IsZero() {
		applied = app.AppliedAt.UTC().Format("2006-01-02T15:04:05.000Z")
	}
	return models.LeaderboardItem{
		Rank:            rank,
		ApplicationID:   app.ApplicationID,
		Name:            app.Name,
		Score:           score,
		MatchedSkills:   nonNil(app.MatchedSkills),
		MissingSkills:   nonNil(app.MissingSkills),
		YearsExperience: app.YearsExperience,
		Education:       app.Education,
		Decision:        app.Decision,
		KnockedOut:      app.KnockedOut,
		AppliedAt:       applied,
		Masked:          app.Masked,
	}
}

func nonNil(in []string) []string {
	if in == nil {
		return []string{}
	}
	return in
}

// ErrNoLeaderboard is used by callers that need to distinguish empty state.
var ErrNoLeaderboard = errors.New("leaderboard is empty")
