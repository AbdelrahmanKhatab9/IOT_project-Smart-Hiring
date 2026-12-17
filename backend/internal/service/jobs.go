package service

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"strings"
	"time"

	"github.com/AbdelrahmanKhatab9/IOT_project/backend/internal/httpx"
	"github.com/AbdelrahmanKhatab9/IOT_project/backend/internal/models"
	"github.com/AbdelrahmanKhatab9/IOT_project/backend/internal/repository"
	"github.com/AbdelrahmanKhatab9/IOT_project/backend/internal/scoring"
)

// CreateJob validates and persists a new vacancy.
func (s *Service) CreateJob(ctx context.Context, in models.JobUpsertInput) (*models.Job, error) {
	if err := s.requireDB(); err != nil {
		return nil, err
	}
	job := &models.Job{
		Weights: models.DefaultWeights(),
		TopN:    10,
		Status:  models.JobOpen,
		Version: 1,
		Requirements: models.Requirements{
			MinEducation: models.EduNone,
			RequiredSkills: []models.SkillRequirement{},
			NiceToHaveSkills: []string{},
		},
	}
	if in.JobID != nil && *in.JobID > 0 {
		job.JobID = *in.JobID
	} else {
		job.JobID = time.Now().UnixMilli()
	}
	if err := applyJobInput(job, in, true); err != nil {
		return nil, err
	}
	if err := s.db.CreateJob(ctx, job); err != nil {
		if strings.Contains(err.Error(), "already exists") {
			return nil, httpx.ErrConflict(fmt.Sprintf("job_id %d already exists", job.JobID))
		}
		return nil, httpx.ErrInternal(err)
	}
	if s.cache != nil {
		_ = s.cache.SetJobCache(ctx, fmt.Sprintf("%d", job.JobID), job)
	}
	return job, nil
}

// GetJob returns one vacancy.
func (s *Service) GetJob(ctx context.Context, jobID int64) (*models.Job, error) {
	if err := s.requireDB(); err != nil {
		return nil, err
	}
	job, err := s.db.GetJob(ctx, jobID)
	if errors.Is(err, repository.ErrNotFound) {
		return nil, httpx.ErrNotFound("job")
	}
	if err != nil {
		return nil, httpx.ErrInternal(err)
	}
	return job, nil
}

// PublicJob returns the candidate-facing projection.
func (s *Service) PublicJob(ctx context.Context, jobID int64) (*models.PublicJob, error) {
	job, err := s.GetJob(ctx, jobID)
	if err != nil {
		return nil, err
	}
	pub := job.Public()
	return &pub, nil
}

// ListJobs lists vacancies with optional filters.
func (s *Service) ListJobs(ctx context.Context, status, search string, limit, offset int) ([]models.Job, int64, error) {
	if err := s.requireDB(); err != nil {
		return nil, 0, err
	}
	jobs, total, err := s.db.ListJobs(ctx, status, search, limit, offset)
	if err != nil {
		return nil, 0, httpx.ErrInternal(err)
	}
	return jobs, total, nil
}

// ListPublicJobs lists open vacancies as candidate-safe projections without weights.
func (s *Service) ListPublicJobs(ctx context.Context, search string, limit, offset int) ([]models.PublicJob, int64, error) {
	if err := s.requireDB(); err != nil {
		return nil, 0, err
	}
	jobs, total, err := s.db.ListJobs(ctx, models.JobOpen, search, limit, offset)
	if err != nil {
		return nil, 0, httpx.ErrInternal(err)
	}
	out := make([]models.PublicJob, 0, len(jobs))
	for i := range jobs {
		if jobs[i].IsOpen() {
			out = append(out, jobs[i].Public())
		} else if total > 0 {
			total--
		}
	}
	return out, total, nil
}

// UpdateJob patches a vacancy, bumps its version and triggers a rescore.
func (s *Service) UpdateJob(ctx context.Context, jobID int64, in models.JobUpsertInput) (*models.Job, error) {
	if err := s.requireDB(); err != nil {
		return nil, err
	}
	job, err := s.GetJob(ctx, jobID)
	if err != nil {
		return nil, err
	}
	if err := applyJobInput(job, in, false); err != nil {
		return nil, err
	}
	version, updated, err := s.db.UpdateJob(ctx, job)
	if errors.Is(err, repository.ErrNotFound) {
		return nil, httpx.ErrNotFound("job")
	}
	if err != nil {
		return nil, httpx.ErrInternal(err)
	}
	job.Version = version
	job.UpdatedAt = updated

	if s.cache != nil {
		_ = s.cache.InvalidateJob(ctx, fmt.Sprintf("%d", jobID))
	}
	s.appendChange(ctx, jobID, models.ChangeJobUpdated, map[string]any{
		"version": version,
		"title":   job.Title,
	}, true)

	event := models.RescoreEvent{
		Event:       "job.rescore_requested",
		JobID:       jobID,
		JobVersion:  version,
		RequestedAt: nowUTC(),
	}
	if err := s.publish(ctx, s.cfg.KafkaRescore, fmt.Sprintf("%d", jobID), event); err != nil {
		slog.Error("rescore publish failed after job update", "job_id", jobID, "error", err)
	}
	return job, nil
}

// CloseJob closes a vacancy and emits JOB_CLOSED.
func (s *Service) CloseJob(ctx context.Context, jobID int64) (*models.Job, error) {
	if err := s.requireDB(); err != nil {
		return nil, err
	}
	job, err := s.GetJob(ctx, jobID)
	if err != nil {
		return nil, err
	}
	if job.Status == models.JobClosed {
		return job, nil
	}
	version, updated, err := s.db.CloseJob(ctx, jobID)
	if err != nil {
		return nil, httpx.ErrInternal(err)
	}
	job.Status = models.JobClosed
	job.Version = version
	job.UpdatedAt = updated
	if s.cache != nil {
		_ = s.cache.InvalidateJob(ctx, fmt.Sprintf("%d", jobID))
	}
	s.appendChange(ctx, jobID, models.ChangeJobClosed, map[string]any{"version": version}, true)
	return job, nil
}

// ReopenJob reopens a closed vacancy and emits JOB_UPDATED.
func (s *Service) ReopenJob(ctx context.Context, jobID int64) (*models.Job, error) {
	if err := s.requireDB(); err != nil {
		return nil, err
	}
	job, err := s.GetJob(ctx, jobID)
	if err != nil {
		return nil, err
	}
	if job.Status == models.JobOpen {
		return job, nil
	}
	version, updated, err := s.db.ReopenJob(ctx, jobID)
	if err != nil {
		return nil, httpx.ErrInternal(err)
	}
	job.Status = models.JobOpen
	job.Version = version
	job.UpdatedAt = updated
	if s.cache != nil {
		_ = s.cache.InvalidateJob(ctx, fmt.Sprintf("%d", jobID))
	}
	s.appendChange(ctx, jobID, models.ChangeJobUpdated, map[string]any{
		"version": version,
		"status":  models.JobOpen,
	}, true)
	return job, nil
}

// DeleteJob removes a vacancy and cascades its applications.
func (s *Service) DeleteJob(ctx context.Context, jobID int64) error {
	if err := s.requireDB(); err != nil {
		return err
	}
	err := s.db.DeleteJob(ctx, jobID)
	if errors.Is(err, repository.ErrNotFound) {
		return httpx.ErrNotFound("job")
	}
	if err != nil {
		return httpx.ErrInternal(err)
	}
	if s.cache != nil {
		_ = s.cache.InvalidateJob(ctx, fmt.Sprintf("%d", jobID))
	}
	return nil
}

// applyJobInput merges the request into job, validating everything.
func applyJobInput(job *models.Job, in models.JobUpsertInput, create bool) error {
	if in.Title != nil {
		job.Title = strings.TrimSpace(*in.Title)
	}
	if in.Description != nil {
		job.Description = strings.TrimSpace(*in.Description)
	}
	if in.Location != nil {
		job.Location = strings.TrimSpace(*in.Location)
	}
	if in.Remote != nil {
		job.Remote = *in.Remote
	}
	if in.TopN != nil {
		job.TopN = *in.TopN
	}
	if in.BlindReview != nil {
		job.BlindReview = *in.BlindReview
	}
	if in.ClosesAt != nil {
		t := in.ClosesAt.UTC()
		job.ClosesAt = &t
	}

	req := job.Requirements
	if in.Requirements != nil {
		req = *in.Requirements
	}
	if in.RequiredSkills != nil {
		req.RequiredSkills = in.RequiredSkills
	}
	if in.NiceToHaveSkills != nil {
		req.NiceToHaveSkills = in.NiceToHaveSkills
	}
	if in.MinYearsExperience != nil {
		req.MinYearsExperience = *in.MinYearsExperience
	}
	if in.MinEducation != nil {
		req.MinEducation = *in.MinEducation
	}

	required, err := normalizeRequirements(req.RequiredSkills)
	if err != nil {
		return err
	}
	req.RequiredSkills = required
	req.NiceToHaveSkills = scoring.NormalizeSkills(req.NiceToHaveSkills)
	if req.NiceToHaveSkills == nil {
		req.NiceToHaveSkills = []string{}
	}
	if req.MinYearsExperience < 0 || req.MinYearsExperience > 60 {
		return httpx.ErrValidation("min_years_experience must be between 0 and 60")
	}
	edu, ok := canonicalEducation(req.MinEducation)
	if !ok {
		return httpx.ErrValidation("min_education must be one of NONE, HIGH_SCHOOL, BACHELOR, MASTER, PHD")
	}
	req.MinEducation = edu
	job.Requirements = req

	if in.Weights != nil {
		if in.Weights.Skills != nil {
			job.Weights.Skills = *in.Weights.Skills
		}
		if in.Weights.Experience != nil {
			job.Weights.Experience = *in.Weights.Experience
		}
		if in.Weights.Education != nil {
			job.Weights.Education = *in.Weights.Education
		}
		if in.Weights.TextSimilarity != nil {
			job.Weights.TextSimilarity = *in.Weights.TextSimilarity
		}
	}
	if err := scoring.ValidateWeights(job.Weights); err != nil {
		return httpx.ErrValidation(err.Error(), "weights: skills, experience, education and text_similarity must sum to 1.0")
	}

	if create && job.JobID <= 0 {
		return httpx.ErrValidation("job_id must be a positive integer")
	}
	if strings.TrimSpace(job.Title) == "" {
		return httpx.ErrValidation("title is required and cannot be blank")
	}
	if len(job.Title) > 200 {
		return httpx.ErrValidation("title must be at most 200 characters")
	}
	if strings.TrimSpace(job.Description) == "" {
		return httpx.ErrValidation("description is required and cannot be blank")
	}
	if len(req.RequiredSkills) == 0 {
		return httpx.ErrValidation("required_skills must contain at least one skill")
	}
	if job.TopN < 1 || job.TopN > 100 {
		return httpx.ErrValidation("top_n must be between 1 and 100")
	}
	return nil
}

// normalizeRequirements trims, canonicalises and de-duplicates required skills.
func normalizeRequirements(in []models.SkillRequirement) ([]models.SkillRequirement, error) {
	seen := map[string]int{}
	out := make([]models.SkillRequirement, 0, len(in))
	for _, r := range in {
		name := scoring.NormalizeSkill(r.Name)
		if name == "" {
			return nil, httpx.ErrValidation("required skill names cannot be blank")
		}
		if r.Weight <= 0 {
			return nil, httpx.ErrValidation("required skill weight must be greater than 0", "skill: "+name)
		}
		if idx, dup := seen[name]; dup {
			out[idx].MustHave = out[idx].MustHave || r.MustHave
			if r.Weight > out[idx].Weight {
				out[idx].Weight = r.Weight
			}
			continue
		}
		seen[name] = len(out)
		out = append(out, models.SkillRequirement{Name: name, Weight: r.Weight, MustHave: r.MustHave})
	}
	return out, nil
}
