package service

import (
	"context"
	"time"

	"github.com/AbdelrahmanKhatab9/IOT_project/backend/internal/models"
	"github.com/AbdelrahmanKhatab9/IOT_project/backend/internal/repository"
	"github.com/AbdelrahmanKhatab9/IOT_project/cache"
)

// Store abstracts relational persistence (implemented by *repository.Postgres).
type Store interface {
	CreateJob(ctx context.Context, job *models.Job) error
	GetJob(ctx context.Context, jobID int64) (*models.Job, error)
	JobsByIDs(ctx context.Context, ids []int64) (map[int64]*models.Job, error)
	ListJobs(ctx context.Context, status, search string, limit, offset int) ([]models.Job, int64, error)
	UpdateJob(ctx context.Context, job *models.Job) (int, time.Time, error)
	CloseJob(ctx context.Context, jobID int64) (int, time.Time, error)
	ReopenJob(ctx context.Context, jobID int64) (int, time.Time, error)
	DeleteJob(ctx context.Context, jobID int64) error

	CreateApplication(ctx context.Context, app *models.Application) error
	GetApplication(ctx context.Context, applicationID string) (*models.Application, error)
	GetApplicationForJob(ctx context.Context, jobID int64, applicationID string) (*models.Application, error)
	GetApplicationsByEmail(ctx context.Context, email string) ([]models.Application, error)
	ApplicationExists(ctx context.Context, applicationID string) (bool, error)
	ListApplications(ctx context.Context, jobID int64, f repository.ApplicationFilter) ([]models.Application, int64, error)
	SaveScore(ctx context.Context, u repository.ScoreUpdate) (bool, error)
	MarkFailed(ctx context.Context, applicationID string) error
	SetDecision(ctx context.Context, jobID int64, applicationID, decision, note string) (models.Application, error)
	AddApplicationNote(ctx context.Context, note *models.RecruiterNote) error
	ListApplicationNotes(ctx context.Context, jobID int64, applicationID string) ([]models.RecruiterNote, error)
	AddApplicationActivity(ctx context.Context, entry *models.ActivityEntry) error
	ListApplicationActivities(ctx context.Context, jobID int64, applicationID string) ([]models.ActivityEntry, error)
	ApplicationsByIDs(ctx context.Context, jobID int64, ids []string) (map[string]models.Application, error)
	ApplicationIDsForJob(ctx context.Context, jobID int64) ([]string, error)

	InsertJobChange(ctx context.Context, jobID int64, change models.JobChange) error
	ListJobChanges(ctx context.Context, jobID, afterSeq int64, limit int) ([]models.JobChange, error)
	MaxChangeSeq(ctx context.Context, jobID int64) (int64, error)

	GlobalStats(ctx context.Context) (models.GlobalStats, error)
	ApplicationsCount(ctx context.Context, jobID int64) (int64, error)
	CountsByStatus(ctx context.Context, jobID int64) (map[string]int64, error)
	CountsByDecision(ctx context.Context, jobID int64) (map[string]int64, error)
	CountsByEducation(ctx context.Context, jobID int64) (map[string]int64, error)
	SkillCoverage(ctx context.Context, jobID int64, limit int) (map[string]int64, error)
	ScoreSummary(ctx context.Context, jobID int64) (float64, float64, int64, map[string]int64, error)
	Health(ctx context.Context) error
}

// CVStore abstracts document persistence (implemented by *repository.Mongo).
type CVStore interface {
	Enabled() bool
	SaveDocument(ctx context.Context, doc *models.CVDoc) error
	GetDocument(ctx context.Context, applicationID string) (*models.CVDoc, error)
	AppendHistory(ctx context.Context, h *models.ExtractionHistory) error
	Health(ctx context.Context) error
}

// RankingCache abstracts Redis cache, dedup, and ranking operations (implemented by *cache.Client).
type RankingCache interface {
	SetJobCache(ctx context.Context, jobID string, payload any) error
	GetJobCache(ctx context.Context, jobID string, dest any) (bool, error)
	InvalidateJob(ctx context.Context, jobID string) error
	InvalidateApplication(ctx context.Context, appID string) error

	ReserveEmail(ctx context.Context, jobID, email, token string) error
	ConfirmEmail(ctx context.Context, jobID, email, token, applicationID string) error
	ReleaseEmail(ctx context.Context, jobID, email, token string) error

	ApplyScore(ctx context.Context, r cache.ScoreResult) (int64, error)
	TopApplicationIDs(ctx context.Context, jobID string, n int) ([]string, error)
	Leaderboard(ctx context.Context, jobID string, offset, limit int, includeKnockedOut bool) ([]cache.BoardEntry, int64, error)
	Histogram(ctx context.Context, jobID string) (map[string]int64, error)
	AppendChange(ctx context.Context, jobID, changeType string, payload map[string]any) (int64, error)
	ReadChanges(ctx context.Context, jobID string, afterSeq int64, limit int64) ([]cache.Change, error)
	CurrentSeq(ctx context.Context, jobID string) (int64, error)
	Ping(ctx context.Context) error
}
