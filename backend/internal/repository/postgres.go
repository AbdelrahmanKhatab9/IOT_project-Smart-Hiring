package repository

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/AbdelrahmanKhatab9/IOT_project/backend/internal/models"
)

// Postgres is the authoritative relational store.
type Postgres struct {
	pool *pgxpool.Pool
}

// NewPostgres opens a pool and verifies connectivity.
func NewPostgres(ctx context.Context, dsn string) (*Postgres, error) {
	cfg, err := pgxpool.ParseConfig(dsn)
	if err != nil {
		return nil, fmt.Errorf("parse database url: %w", err)
	}
	cfg.MaxConns = 24
	cfg.MinConns = 2
	cfg.MaxConnLifetime = time.Hour
	cfg.MaxConnIdleTime = 15 * time.Minute
	cfg.HealthCheckPeriod = 30 * time.Second

	pool, err := pgxpool.NewWithConfig(ctx, cfg)
	if err != nil {
		return nil, err
	}
	pingCtx, cancel := context.WithTimeout(ctx, 5*time.Second)
	defer cancel()
	if err := pool.Ping(pingCtx); err != nil {
		pool.Close()
		return nil, fmt.Errorf("ping postgres: %w", err)
	}
	return &Postgres{pool: pool}, nil
}

// NewPostgresPool wraps an existing pool (used by tests).
func NewPostgresPool(pool *pgxpool.Pool) *Postgres { return &Postgres{pool: pool} }

// Pool exposes the underlying pool (migrations, health checks).
func (p *Postgres) Pool() *pgxpool.Pool { return p.pool }

// Close releases all connections.
func (p *Postgres) Close() {
	if p.pool != nil {
		p.pool.Close()
	}
}

// Ping checks connectivity.
func (p *Postgres) Ping(ctx context.Context) error {
	if p == nil || p.pool == nil {
		return errors.New("postgres not configured")
	}
	return p.pool.Ping(ctx)
}

const jobColumns = `job_id, title, description, COALESCE(location, ''), remote, requirements, weights,
	top_n, blind_review, status, version, closes_at, created_at, updated_at`

// CreateJob inserts a new vacancy.
func (p *Postgres) CreateJob(ctx context.Context, job *models.Job) error {
	requirements, err := json.Marshal(job.Requirements)
	if err != nil {
		return err
	}
	weights, err := json.Marshal(job.Weights)
	if err != nil {
		return err
	}
	const q = `INSERT INTO jobs
		(job_id, title, description, location, remote, requirements, weights, top_n, blind_review, status, version, closes_at)
		VALUES ($1,$2,$3,NULLIF($4,''),$5,$6,$7,$8,$9,$10,$11,$12)
		RETURNING created_at, updated_at`
	err = p.pool.QueryRow(ctx, q,
		job.JobID, job.Title, job.Description, job.Location, job.Remote,
		requirements, weights, job.TopN, job.BlindReview, job.Status, job.Version, job.ClosesAt,
	).Scan(&job.CreatedAt, &job.UpdatedAt)
	if err != nil {
		if isUniqueViolation(err) {
			return fmt.Errorf("job_id %d already exists", job.JobID)
		}
		return err
	}
	return nil
}

// GetJob loads one vacancy with its application count.
func (p *Postgres) GetJob(ctx context.Context, jobID int64) (*models.Job, error) {
	const q = `SELECT ` + jobColumns + `,
		(SELECT count(*) FROM applications a WHERE a.job_id = jobs.job_id) AS applications_count
		FROM jobs WHERE job_id = $1`
	row := p.pool.QueryRow(ctx, q, jobID)
	job, err := scanJob(row, true)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, ErrNotFound
	}
	if err != nil {
		return nil, err
	}
	return job, nil
}

// JobsByIDs loads minimal job metadata for a batch of job IDs in a single query.
func (p *Postgres) JobsByIDs(ctx context.Context, ids []int64) (map[int64]*models.Job, error) {
	out := make(map[int64]*models.Job, len(ids))
	if len(ids) == 0 {
		return out, nil
	}
	const q = `SELECT ` + jobColumns + ` FROM jobs WHERE job_id = ANY($1)`
	rows, err := p.pool.Query(ctx, q, ids)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	for rows.Next() {
		job, err := scanJob(rows, false)
		if err != nil {
			return nil, err
		}
		out[job.JobID] = job
	}
	return out, rows.Err()
}

// ListJobs returns a filtered page plus the total count.
func (p *Postgres) ListJobs(ctx context.Context, status, search string, limit, offset int) ([]models.Job, int64, error) {
	where := []string{"1=1"}
	args := []any{}
	if s := strings.TrimSpace(strings.ToUpper(status)); s == models.JobOpen || s == models.JobClosed {
		args = append(args, s)
		where = append(where, fmt.Sprintf("status = $%d", len(args)))
	}
	if search = strings.TrimSpace(search); search != "" {
		args = append(args, "%"+search+"%")
		where = append(where, fmt.Sprintf("(title ILIKE $%d OR description ILIKE $%d)", len(args), len(args)))
	}
	clause := strings.Join(where, " AND ")

	args = append(args, limit, offset)
	q := fmt.Sprintf(`SELECT `+jobColumns+`,
		(SELECT count(*) FROM applications a WHERE a.job_id = jobs.job_id) AS applications_count,
		COUNT(*) OVER() AS total_count
		FROM jobs WHERE %s ORDER BY created_at DESC, job_id DESC LIMIT $%d OFFSET $%d`,
		clause, len(args)-1, len(args))
	rows, err := p.pool.Query(ctx, q, args...)
	if err != nil {
		return nil, 0, err
	}
	defer rows.Close()

	var total int64
	jobs := []models.Job{}
	for rows.Next() {
		job, err := scanJob(rows, true, &total)
		if err != nil {
			return nil, 0, err
		}
		jobs = append(jobs, *job)
	}
	if err := rows.Err(); err != nil {
		return nil, 0, err
	}
	if len(jobs) == 0 && offset > 0 {
		if err := p.pool.QueryRow(ctx, `SELECT count(*) FROM jobs WHERE `+clause, args[:len(args)-2]...).Scan(&total); err != nil {
			return nil, 0, err
		}
	}
	return jobs, total, nil
}

// UpdateJob updates editable fields and bumps the version.
func (p *Postgres) UpdateJob(ctx context.Context, job *models.Job) (int, time.Time, error) {
	requirements, err := json.Marshal(job.Requirements)
	if err != nil {
		return 0, time.Time{}, err
	}
	weights, err := json.Marshal(job.Weights)
	if err != nil {
		return 0, time.Time{}, err
	}
	const q = `UPDATE jobs SET title=$2, description=$3, location=NULLIF($4,''), remote=$5,
		requirements=$6, weights=$7, top_n=$8, blind_review=$9, closes_at=$10,
		version=version+1, updated_at=now()
		WHERE job_id=$1
		RETURNING version, updated_at`
	var version int
	var updated time.Time
	err = p.pool.QueryRow(ctx, q, job.JobID, job.Title, job.Description, job.Location, job.Remote,
		requirements, weights, job.TopN, job.BlindReview, job.ClosesAt).Scan(&version, &updated)
	if errors.Is(err, pgx.ErrNoRows) {
		return 0, time.Time{}, ErrNotFound
	}
	return version, updated, err
}

// CloseJob marks a vacancy CLOSED and bumps the version.
func (p *Postgres) CloseJob(ctx context.Context, jobID int64) (int, time.Time, error) {
	const q = `UPDATE jobs SET status='CLOSED', version=version+1, updated_at=now()
		WHERE job_id=$1 AND status='OPEN' RETURNING version, updated_at`
	var version int
	var updated time.Time
	err := p.pool.QueryRow(ctx, q, jobID).Scan(&version, &updated)
	if err == nil {
		return version, updated, nil
	}
	if !errors.Is(err, pgx.ErrNoRows) {
		return 0, time.Time{}, err
	}
	// Either already closed or missing.
	job, getErr := p.GetJob(ctx, jobID)
	if getErr != nil {
		return 0, time.Time{}, getErr
	}
	return job.Version, job.UpdatedAt, nil
}

// ReopenJob marks a vacancy OPEN and bumps the version.
func (p *Postgres) ReopenJob(ctx context.Context, jobID int64) (int, time.Time, error) {
	const q = `UPDATE jobs SET status='OPEN', version=version+1, updated_at=now()
		WHERE job_id=$1 AND status='CLOSED' RETURNING version, updated_at`
	var version int
	var updated time.Time
	err := p.pool.QueryRow(ctx, q, jobID).Scan(&version, &updated)
	if err == nil {
		return version, updated, nil
	}
	if !errors.Is(err, pgx.ErrNoRows) {
		return 0, time.Time{}, err
	}
	// Either already open or missing.
	job, getErr := p.GetJob(ctx, jobID)
	if getErr != nil {
		return 0, time.Time{}, getErr
	}
	return job.Version, job.UpdatedAt, nil
}

// DeleteJob removes a vacancy (cascades applications and changes).
func (p *Postgres) DeleteJob(ctx context.Context, jobID int64) error {
	tag, err := p.pool.Exec(ctx, `DELETE FROM jobs WHERE job_id=$1`, jobID)
	if err != nil {
		return err
	}
	if tag.RowsAffected() == 0 {
		return ErrNotFound
	}
	return nil
}

func scanJob(row pgx.Row, withCount bool, extra ...any) (*models.Job, error) {
	var job models.Job
	var requirements, weights []byte
	dest := []any{
		&job.JobID, &job.Title, &job.Description, &job.Location, &job.Remote,
		&requirements, &weights, &job.TopN, &job.BlindReview, &job.Status,
		&job.Version, &job.ClosesAt, &job.CreatedAt, &job.UpdatedAt,
	}
	if withCount {
		dest = append(dest, &job.ApplicationsCount)
	}
	dest = append(dest, extra...)
	if err := row.Scan(dest...); err != nil {
		return nil, err
	}
	if err := json.Unmarshal(requirements, &job.Requirements); err != nil {
		return nil, fmt.Errorf("decode requirements: %w", err)
	}
	if err := json.Unmarshal(weights, &job.Weights); err != nil {
		return nil, fmt.Errorf("decode weights: %w", err)
	}
	if job.Requirements.RequiredSkills == nil {
		job.Requirements.RequiredSkills = []models.SkillRequirement{}
	}
	if job.Requirements.NiceToHaveSkills == nil {
		job.Requirements.NiceToHaveSkills = []string{}
	}
	if job.Requirements.MinEducation == "" {
		job.Requirements.MinEducation = models.EduNone
	}
	return &job, nil
}

const applicationColumns = `application_id, job_id, name, email, COALESCE(phone,''), COALESCE(location,''),
	cv_text, cv_sha256, COALESCE(skills, '{}'), years_experience, education, processing_status,
	score, breakdown, COALESCE(matched_skills, '{}'), COALESCE(missing_skills, '{}'), knocked_out,
	decision, COALESCE(decision_note,''), scored_version, applied_at, scored_at`

// applicationSummaryColumns omits cv_text TOAST blobs on paginated list endpoints.
const applicationSummaryColumns = `application_id, job_id, name, email, COALESCE(phone,''), COALESCE(location,''),
	''::text, cv_sha256, COALESCE(skills, '{}'), years_experience, education, processing_status,
	score, breakdown, COALESCE(matched_skills, '{}'), COALESCE(missing_skills, '{}'), knocked_out,
	decision, COALESCE(decision_note,''), scored_version, applied_at, scored_at`

// CreateApplication inserts a QUEUED application row.
func (p *Postgres) CreateApplication(ctx context.Context, app *models.Application) error {
	const q = `INSERT INTO applications
		(application_id, job_id, name, email, phone, location, cv_text, cv_sha256, skills,
		 years_experience, education, processing_status, decision, applied_at)
		VALUES ($1,$2,$3,$4,NULLIF($5,''),NULLIF($6,''),$7,$8,$9,$10,$11,'QUEUED','NEW',$12)`
	_, err := p.pool.Exec(ctx, q,
		app.ApplicationID, app.JobID, app.Name, app.Email, app.Phone, app.Location,
		app.CVText, app.CVSHA256, app.Skills, app.YearsExperience, app.Education, app.AppliedAt)
	if err != nil && isUniqueViolation(err) {
		return ErrDuplicateApplication
	}
	return err
}

// ErrDuplicateApplication mirrors the Redis duplicate error at the DB level.
var ErrDuplicateApplication = errors.New("duplicate application")

// GetApplication loads one application by id.
func (p *Postgres) GetApplication(ctx context.Context, applicationID string) (*models.Application, error) {
	const q = `SELECT ` + applicationColumns + ` FROM applications WHERE application_id=$1`
	app, err := scanApplication(p.pool.QueryRow(ctx, q, applicationID))
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, ErrNotFound
	}
	return app, err
}

// GetApplicationForJob loads one application scoped to its job.
func (p *Postgres) GetApplicationForJob(ctx context.Context, jobID int64, applicationID string) (*models.Application, error) {
	const q = `SELECT ` + applicationColumns + ` FROM applications WHERE job_id=$1 AND application_id=$2`
	app, err := scanApplication(p.pool.QueryRow(ctx, q, jobID, applicationID))
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, ErrNotFound
	}
	return app, err
}

// GetApplicationsByEmail returns recent applications matching a lowercase email address.
func (p *Postgres) GetApplicationsByEmail(ctx context.Context, email string) ([]models.Application, error) {
	const q = `SELECT ` + applicationSummaryColumns + ` FROM applications
		WHERE email = LOWER($1)
		ORDER BY applied_at DESC, application_id ASC
		LIMIT 25`
	rows, err := p.pool.Query(ctx, q, strings.TrimSpace(email))
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	apps := make([]models.Application, 0)
	for rows.Next() {
		app, err := scanApplication(rows)
		if err != nil {
			return nil, err
		}
		apps = append(apps, *app)
	}
	return apps, rows.Err()
}

// ApplicationExists reports whether an application id exists (idempotency check).
func (p *Postgres) ApplicationExists(ctx context.Context, applicationID string) (bool, error) {
	var exists bool
	err := p.pool.QueryRow(ctx, `SELECT EXISTS(SELECT 1 FROM applications WHERE application_id=$1)`, applicationID).Scan(&exists)
	return exists, err
}

// ApplicationFilter drives the search endpoint.
type ApplicationFilter struct {
	Search            string
	Decision          string
	ProcessingStatus  string
	MinScore          *float64
	MaxScore          *float64
	IncludeKnockedOut bool
	Sort              string
	Order             string
	Limit             int
	Offset            int
}

// ListApplications returns a filtered page plus total. Pass jobID <= 0 to list across all jobs.
func (p *Postgres) ListApplications(ctx context.Context, jobID int64, f ApplicationFilter) ([]models.Application, int64, error) {
	where := []string{}
	args := []any{}
	if jobID > 0 {
		args = append(args, jobID)
		where = append(where, fmt.Sprintf("job_id = $%d", len(args)))
	} else {
		where = append(where, "1 = 1")
	}

	if !f.IncludeKnockedOut {
		where = append(where, "knocked_out = FALSE")
	}
	if f.Search = strings.TrimSpace(f.Search); f.Search != "" {
		args = append(args, "%"+f.Search+"%")
		where = append(where, fmt.Sprintf("(name ILIKE $%d OR email ILIKE $%d OR application_id ILIKE $%d)", len(args), len(args), len(args)))
	}
	if f.Decision != "" {
		args = append(args, strings.ToUpper(f.Decision))
		where = append(where, fmt.Sprintf("decision = $%d", len(args)))
	}
	if f.ProcessingStatus != "" {
		args = append(args, strings.ToUpper(f.ProcessingStatus))
		where = append(where, fmt.Sprintf("processing_status = $%d", len(args)))
	}
	if f.MinScore != nil {
		args = append(args, *f.MinScore)
		where = append(where, fmt.Sprintf("score >= $%d", len(args)))
	}
	if f.MaxScore != nil {
		args = append(args, *f.MaxScore)
		where = append(where, fmt.Sprintf("score <= $%d", len(args)))
	}
	clause := strings.Join(where, " AND ")

	order := "DESC"
	if strings.EqualFold(f.Order, "asc") {
		order = "ASC"
	}
	orderBy := "score " + order + " NULLS LAST, applied_at ASC, application_id ASC"
	switch strings.ToLower(f.Sort) {
	case "applied_at":
		orderBy = "applied_at " + order + ", application_id ASC"
	case "name":
		orderBy = "name " + order + ", application_id ASC"
	case "score", "":
		// default
	}

	args = append(args, f.Limit, f.Offset)
	q := fmt.Sprintf(`SELECT `+applicationSummaryColumns+`, COUNT(*) OVER() AS total_count FROM applications WHERE %s
		ORDER BY %s LIMIT $%d OFFSET $%d`, clause, orderBy, len(args)-1, len(args))
	rows, err := p.pool.Query(ctx, q, args...)
	if err != nil {
		return nil, 0, err
	}
	defer rows.Close()

	var total int64
	apps := []models.Application{}
	for rows.Next() {
		app, err := scanApplication(rows, &total)
		if err != nil {
			return nil, 0, err
		}
		apps = append(apps, *app)
	}
	if err := rows.Err(); err != nil {
		return nil, 0, err
	}
	if len(apps) == 0 && f.Offset > 0 {
		if err := p.pool.QueryRow(ctx, `SELECT count(*) FROM applications WHERE `+clause, args[:len(args)-2]...).Scan(&total); err != nil {
			return nil, 0, err
		}
	}
	return apps, total, nil
}

func scanApplication(row pgx.Row, extra ...any) (*models.Application, error) {
	var app models.Application
	var breakdown []byte
	dest := []any{
		&app.ApplicationID, &app.JobID, &app.Name, &app.Email, &app.Phone, &app.Location,
		&app.CVText, &app.CVSHA256, &app.Skills, &app.YearsExperience, &app.Education,
		&app.ProcessingStatus, &app.Score, &breakdown, &app.MatchedSkills, &app.MissingSkills,
		&app.KnockedOut, &app.Decision, &app.DecisionNote, &app.ScoredVersion, &app.AppliedAt, &app.ScoredAt,
	}
	dest = append(dest, extra...)
	if err := row.Scan(dest...); err != nil {
		return nil, err
	}
	if len(breakdown) > 0 {
		var b models.Breakdown
		if err := json.Unmarshal(breakdown, &b); err != nil {
			return nil, fmt.Errorf("decode breakdown: %w", err)
		}
		app.Breakdown = &b
	}
	if app.Skills == nil {
		app.Skills = []string{}
	}
	if app.MatchedSkills == nil {
		app.MatchedSkills = []string{}
	}
	if app.MissingSkills == nil {
		app.MissingSkills = []string{}
	}
	return &app, nil
}

// ScoreUpdate is one computed scoring outcome to persist.
type ScoreUpdate struct {
	ApplicationID   string
	JobID           int64
	Score           float64
	Breakdown       models.Breakdown
	MatchedSkills   []string
	MissingSkills   []string
	KnockedOut      bool
	JobVersion      int
	Skills          []string
	YearsExperience float64
	Education       string
}

// SaveScore persists a score, refusing to overwrite a newer version.
// Returns false when the write was stale.
func (p *Postgres) SaveScore(ctx context.Context, u ScoreUpdate) (bool, error) {
	breakdown, err := json.Marshal(u.Breakdown)
	if err != nil {
		return false, err
	}
	const q = `UPDATE applications SET
		processing_status='SCORED', score=$3, breakdown=$4, matched_skills=$5, missing_skills=$6,
		knocked_out=$7, scored_version=$8, scored_at=now(),
		skills=$9, years_experience=$10, education=$11
		WHERE application_id=$1 AND job_id=$2
		  AND (scored_version IS NULL OR scored_version <= $8)`
	tag, err := p.pool.Exec(ctx, q, u.ApplicationID, u.JobID, u.Score, breakdown,
		u.MatchedSkills, u.MissingSkills, u.KnockedOut, u.JobVersion,
		u.Skills, u.YearsExperience, u.Education)
	if err != nil {
		return false, err
	}
	return tag.RowsAffected() > 0, nil
}

// MarkFailed flips a QUEUED application to FAILED.
func (p *Postgres) MarkFailed(ctx context.Context, applicationID string) error {
	_, err := p.pool.Exec(ctx, `UPDATE applications SET processing_status='FAILED'
		WHERE application_id=$1 AND processing_status <> 'SCORED'`, applicationID)
	return err
}

// SetDecision records a recruiter decision.
func (p *Postgres) SetDecision(ctx context.Context, jobID int64, applicationID, decision, note string) (models.Application, error) {
	const q = `UPDATE applications SET decision=$3, decision_note=NULLIF($4,'')
		WHERE job_id=$1 AND application_id=$2
		RETURNING application_id, name, email, decision, COALESCE(decision_note, '')`
	var app models.Application
	err := p.pool.QueryRow(ctx, q, jobID, applicationID, decision, note).
		Scan(&app.ApplicationID, &app.Name, &app.Email, &app.Decision, &app.DecisionNote)
	if errors.Is(err, pgx.ErrNoRows) {
		return app, ErrNotFound
	}
	if err != nil {
		return app, err
	}
	app.JobID = jobID
	return app, nil
}

// AddApplicationNote inserts a private recruiter note and populates its generated ID and timestamp.
func (p *Postgres) AddApplicationNote(ctx context.Context, note *models.RecruiterNote) error {
	const q = `INSERT INTO application_notes (application_id, job_id, author, content)
		VALUES ($1,$2,$3,$4) RETURNING id, created_at`
	return p.pool.QueryRow(ctx, q, note.ApplicationID, note.JobID, note.Author, note.Content).
		Scan(&note.ID, &note.CreatedAt)
}

// ListApplicationNotes returns private recruiter notes for an application, newest first.
func (p *Postgres) ListApplicationNotes(ctx context.Context, jobID int64, applicationID string) ([]models.RecruiterNote, error) {
	const q = `SELECT id, application_id, job_id, author, content, created_at
		FROM application_notes WHERE job_id=$1 AND application_id=$2
		ORDER BY created_at DESC, id DESC`
	rows, err := p.pool.Query(ctx, q, jobID, applicationID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	notes := []models.RecruiterNote{}
	for rows.Next() {
		var n models.RecruiterNote
		if err := rows.Scan(&n.ID, &n.ApplicationID, &n.JobID, &n.Author, &n.Content, &n.CreatedAt); err != nil {
			return nil, err
		}
		notes = append(notes, n)
	}
	return notes, rows.Err()
}

// AddApplicationActivity appends an audit activity entry for an application.
func (p *Postgres) AddApplicationActivity(ctx context.Context, entry *models.ActivityEntry) error {
	const q = `INSERT INTO application_activities (application_id, job_id, actor, action, old_value, new_value, details)
		VALUES ($1,$2,$3,$4,$5,$6,$7) RETURNING id, created_at`
	return p.pool.QueryRow(ctx, q,
		entry.ApplicationID, entry.JobID, entry.Actor, entry.Action, entry.OldValue, entry.NewValue, entry.Details,
	).Scan(&entry.ID, &entry.CreatedAt)
}

// ListApplicationActivities returns the activity timeline for an application, newest first.
func (p *Postgres) ListApplicationActivities(ctx context.Context, jobID int64, applicationID string) ([]models.ActivityEntry, error) {
	const q = `SELECT id, application_id, job_id, actor, action, COALESCE(old_value,''), COALESCE(new_value,''), COALESCE(details,''), created_at
		FROM application_activities WHERE job_id=$1 AND application_id=$2
		ORDER BY created_at DESC, id DESC`
	rows, err := p.pool.Query(ctx, q, jobID, applicationID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	entries := []models.ActivityEntry{}
	for rows.Next() {
		var e models.ActivityEntry
		if err := rows.Scan(&e.ID, &e.ApplicationID, &e.JobID, &e.Actor, &e.Action, &e.OldValue, &e.NewValue, &e.Details, &e.CreatedAt); err != nil {
			return nil, err
		}
		entries = append(entries, e)
	}
	return entries, rows.Err()
}

// ApplicationsByIDs hydrates a set of application ids for one job.
func (p *Postgres) ApplicationsByIDs(ctx context.Context, jobID int64, ids []string) (map[string]models.Application, error) {
	out := make(map[string]models.Application, len(ids))
	if len(ids) == 0 {
		return out, nil
	}
	const q = `SELECT ` + applicationSummaryColumns + ` FROM applications
		WHERE job_id=$1 AND application_id = ANY($2)`
	rows, err := p.pool.Query(ctx, q, jobID, ids)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	for rows.Next() {
		app, err := scanApplication(rows)
		if err != nil {
			return nil, err
		}
		out[app.ApplicationID] = *app
	}
	return out, rows.Err()
}

// ApplicationIDsForJob lists every application id of a job (rescore fan-out).
func (p *Postgres) ApplicationIDsForJob(ctx context.Context, jobID int64) ([]string, error) {
	rows, err := p.pool.Query(ctx, `SELECT application_id FROM applications WHERE job_id=$1 ORDER BY applied_at`, jobID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var ids []string
	for rows.Next() {
		var id string
		if err := rows.Scan(&id); err != nil {
			return nil, err
		}
		ids = append(ids, id)
	}
	return ids, rows.Err()
}

// InsertJobChange appends a durable change.
func (p *Postgres) InsertJobChange(ctx context.Context, jobID int64, change models.JobChange) error {
	payload := change.Payload
	if len(payload) == 0 {
		payload = []byte("{}")
	}
	_, err := p.pool.Exec(ctx, `INSERT INTO job_changes (job_id, seq, type, payload, ts)
		VALUES ($1,$2,$3,$4,COALESCE($5, now())) ON CONFLICT (job_id, seq) DO NOTHING`,
		jobID, change.Seq, change.Type, []byte(payload), nullableTime(change.TS))
	return err
}

// ListJobChanges reads durable changes after a cursor.
func (p *Postgres) ListJobChanges(ctx context.Context, jobID, afterSeq int64, limit int) ([]models.JobChange, error) {
	rows, err := p.pool.Query(ctx, `SELECT seq, type, payload, ts FROM job_changes
		WHERE job_id=$1 AND seq > $2 ORDER BY seq ASC LIMIT $3`, jobID, afterSeq, limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []models.JobChange{}
	for rows.Next() {
		var c models.JobChange
		var payload []byte
		if err := rows.Scan(&c.Seq, &c.Type, &payload, &c.TS); err != nil {
			return nil, err
		}
		c.Payload = json.RawMessage(payload)
		out = append(out, c)
	}
	return out, rows.Err()
}

// MaxChangeSeq returns the last durable sequence for a job.
func (p *Postgres) MaxChangeSeq(ctx context.Context, jobID int64) (int64, error) {
	var seq int64
	err := p.pool.QueryRow(ctx, `SELECT COALESCE(MAX(seq),0) FROM job_changes WHERE job_id=$1`, jobID).Scan(&seq)
	return seq, err
}

// GlobalStats computes the /stats payload.
func (p *Postgres) GlobalStats(ctx context.Context) (models.GlobalStats, error) {
	var s models.GlobalStats
	err := p.pool.QueryRow(ctx, `SELECT
		(SELECT count(*) FROM jobs),
		(SELECT count(*) FROM jobs WHERE status='OPEN'),
		(SELECT count(*) FROM applications),
		(SELECT count(*) FROM applications WHERE processing_status='QUEUED'),
		(SELECT count(*) FROM applications WHERE processing_status='SCORED'),
		(SELECT count(*) FROM applications WHERE processing_status='FAILED')`).
		Scan(&s.Jobs, &s.OpenJobs, &s.Applications, &s.Queued, &s.Scored, &s.Failed)
	return s, err
}

// ApplicationsCount returns the number of applications for a job.
func (p *Postgres) ApplicationsCount(ctx context.Context, jobID int64) (int64, error) {
	var n int64
	err := p.pool.QueryRow(ctx, `SELECT count(*) FROM applications WHERE job_id=$1`, jobID).Scan(&n)
	return n, err
}

// CountsByStatus returns application counts by processing status.
func (p *Postgres) CountsByStatus(ctx context.Context, jobID int64) (map[string]int64, error) {
	return p.groupCount(ctx, `SELECT processing_status, count(*) FROM applications WHERE job_id=$1 GROUP BY 1`, jobID)
}

// CountsByDecision returns application counts by decision.
func (p *Postgres) CountsByDecision(ctx context.Context, jobID int64) (map[string]int64, error) {
	return p.groupCount(ctx, `SELECT decision, count(*) FROM applications WHERE job_id=$1 GROUP BY 1`, jobID)
}

// CountsByEducation returns application counts by education.
func (p *Postgres) CountsByEducation(ctx context.Context, jobID int64) (map[string]int64, error) {
	return p.groupCount(ctx, `SELECT education, count(*) FROM applications WHERE job_id=$1 GROUP BY 1`, jobID)
}

func (p *Postgres) groupCount(ctx context.Context, q string, jobID int64) (map[string]int64, error) {
	rows, err := p.pool.Query(ctx, q, jobID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := map[string]int64{}
	for rows.Next() {
		var k string
		var n int64
		if err := rows.Scan(&k, &n); err != nil {
			return nil, err
		}
		out[k] = n
	}
	return out, rows.Err()
}

// SkillCoverage returns the most common skills across applications of a job.
func (p *Postgres) SkillCoverage(ctx context.Context, jobID int64, limit int) (map[string]int64, error) {
	rows, err := p.pool.Query(ctx, `SELECT skill, count(*) FROM (
		SELECT unnest(skills) AS skill FROM applications WHERE job_id=$1
	) t GROUP BY skill ORDER BY count(*) DESC, skill LIMIT $2`, jobID, limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := map[string]int64{}
	for rows.Next() {
		var k string
		var n int64
		if err := rows.Scan(&k, &n); err != nil {
			return nil, err
		}
		out[k] = n
	}
	return out, rows.Err()
}

// ScoreSummary computes average, median, knocked-out count, and 10-bucket histogram inside PostgreSQL.
func (p *Postgres) ScoreSummary(ctx context.Context, jobID int64) (float64, float64, int64, map[string]int64, error) {
	hist := make(map[string]int64, 10)
	for i := 0; i < 10; i++ {
		hist[fmt.Sprintf("%d", i)] = 0
	}
	var avg, med float64
	var knocked int64
	const aggQ = `SELECT
		COALESCE(AVG(score), 0),
		COALESCE(PERCENTILE_CONT(0.5) WITHIN GROUP (ORDER BY score), 0),
		count(*) FILTER (WHERE knocked_out)
		FROM applications WHERE job_id=$1 AND score IS NOT NULL`
	if err := p.pool.QueryRow(ctx, aggQ, jobID).Scan(&avg, &med, &knocked); err != nil {
		return 0, 0, 0, hist, err
	}
	const histQ = `SELECT LEAST(9, GREATEST(0, FLOOR(score * 10 / 100)::int)) AS bucket, count(*)
		FROM applications WHERE job_id=$1 AND score IS NOT NULL GROUP BY 1`
	rows, err := p.pool.Query(ctx, histQ, jobID)
	if err != nil {
		return 0, 0, 0, hist, err
	}
	defer rows.Close()
	for rows.Next() {
		var b int
		var cnt int64
		if err := rows.Scan(&b, &cnt); err != nil {
			return 0, 0, 0, hist, err
		}
		hist[fmt.Sprintf("%d", b)] = cnt
	}
	return avg, med, knocked, hist, rows.Err()
}

// TodayApplications is a small helper for dashboards (not exposed yet).
func (p *Postgres) TodayApplications(ctx context.Context, jobID int64) (int64, error) {
	var n int64
	err := p.pool.QueryRow(ctx, `SELECT count(*) FROM applications
		WHERE job_id=$1 AND applied_at >= date_trunc('day', now())`, jobID).Scan(&n)
	return n, err
}

// Health is used by /health.
func (p *Postgres) Health(ctx context.Context) error {
	if p == nil || p.pool == nil {
		return errors.New("postgres not configured")
	}
	ctx, cancel := context.WithTimeout(ctx, 2*time.Second)
	defer cancel()
	return p.pool.Ping(ctx)
}

func nullableTime(t time.Time) any {
	if t.IsZero() {
		return nil
	}
	return t
}

func isUniqueViolation(err error) bool {
	if err == nil {
		return false
	}
	return strings.Contains(err.Error(), "SQLSTATE 23505") || strings.Contains(err.Error(), "duplicate key value")
}
