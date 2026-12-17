package service

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"strings"
	"sync"
	"time"

	"github.com/google/uuid"

	"github.com/AbdelrahmanKhatab9/IOT_project/backend/internal/cv"
	"github.com/AbdelrahmanKhatab9/IOT_project/backend/internal/httpx"
	"github.com/AbdelrahmanKhatab9/IOT_project/backend/internal/models"
	"github.com/AbdelrahmanKhatab9/IOT_project/backend/internal/repository"
	"github.com/AbdelrahmanKhatab9/IOT_project/backend/internal/scoring"
	"github.com/AbdelrahmanKhatab9/IOT_project/cache"
)

// Upload is an optional CV file attached to a submission.
type Upload struct {
	Filename    string
	ContentType string
	Data        []byte
}

// commonSkills is the vocabulary used to enrich CVs that omit a skills list.
var commonSkills = []string{
	"go", "python", "java", "javascript", "typescript", "react", "vue", "angular", "node.js",
	"next.js", "sql", "postgresql", "mysql", "mongodb", "redis", "kafka", "docker", "kubernetes",
	"aws", "azure", "gcp", "git", "linux", "rest", "graphql", "grpc", "microservices", "ci/cd",
	"terraform", "ansible", "elasticsearch", "rabbitmq", "c++", "c#", ".net", "php", "ruby",
	"rust", "swift", "kotlin", "machine learning", "tensorflow", "pytorch", "pandas", "numpy",
	"html", "css", "tailwind", "figma", "spring", "django", "flask", "express", "laravel",
}

// SubmitApplication accepts a candidate application, stores it as QUEUED and
// publishes an event for asynchronous scoring.
func (s *Service) SubmitApplication(ctx context.Context, jobID int64, in models.ApplicationInput, upload *Upload) (*models.SubmitResult, error) {
	if err := s.requireDB(); err != nil {
		return nil, err
	}
	job, err := s.cachedJob(ctx, jobID)
	if err != nil {
		return nil, err
	}
	if !job.IsOpen() {
		return nil, httpx.ErrJobClosed()
	}

	// Validate identity.
	in.Name = strings.TrimSpace(in.Name)
	in.Email = strings.ToLower(strings.TrimSpace(in.Email))
	in.Phone = strings.TrimSpace(in.Phone)
	in.Location = strings.TrimSpace(in.Location)
	if in.Name == "" {
		return nil, httpx.ErrValidation("name is required")
	}
	if len(in.Name) > 120 {
		return nil, httpx.ErrValidation("name must be at most 120 characters")
	}
	if !emailRe.MatchString(in.Email) || len(in.Email) > 254 {
		return nil, httpx.ErrValidation("email is not a valid address")
	}
	if in.YearsExperience < 0 || in.YearsExperience > 60 {
		return nil, httpx.ErrValidation("years_experience must be between 0 and 60")
	}
	education, ok := canonicalEducation(in.Education)
	if !ok {
		return nil, httpx.ErrValidation("education must be one of NONE, HIGH_SCHOOL, BACHELOR, MASTER, PHD")
	}
	in.Education = education

	appID, clientSupplied, err := s.allocateApplicationID(ctx, in.ApplicationID)
	if err != nil {
		return nil, err
	}
	in.ApplicationID = appID

	// Idempotent replay: same client-supplied id + same job + same email is accepted again.
	if clientSupplied {
		if exists, err := s.db.ApplicationExists(ctx, appID); err != nil {
			return nil, httpx.ErrInternal(err)
		} else if exists {
			existing, err := s.db.GetApplication(ctx, appID)
			if err != nil {
				return nil, httpx.ErrInternal(err)
			}
			if existing.JobID != jobID {
				return nil, httpx.ErrConflict("application_id already exists for a different job")
			}
			if !strings.EqualFold(existing.Email, in.Email) {
				return nil, httpx.ErrConflict("application_id already exists for a different candidate")
			}
			if existing.Name != in.Name {
				return nil, httpx.ErrConflict("application_id already exists with a different payload")
			}
			if trimmed := strings.TrimSpace(in.CVText); trimmed != "" {
				if len(trimmed) > 300_000 {
					trimmed = trimmed[:300_000]
				}
				sum := sha256.Sum256([]byte(trimmed))
				if upload == nil && hex.EncodeToString(sum[:]) != existing.CVSHA256 {
					return nil, httpx.ErrConflict("application_id already exists with a different payload")
				}
			}
			if upload != nil && len(upload.Data) > 0 {
				sum := sha256.Sum256(upload.Data)
				if hex.EncodeToString(sum[:]) != existing.CVSHA256 {
					return nil, httpx.ErrConflict("application_id already exists with a different payload")
				}
			}
			return &models.SubmitResult{
				Status:           "accepted",
				ApplicationID:    existing.ApplicationID,
				JobID:            existing.JobID,
				ProcessingStatus: existing.ProcessingStatus,
				Score:            existing.Score,
			}, nil
		}
	}

	// Extract CV text.
	cvText := strings.TrimSpace(in.CVText)
	extractionStatus := "SUCCESS"
	extractionErr := ""
	pages := 0
	originalName := ""
	fileType := "text/plain"
	var sizeBytes int64
	hashInput := []byte(cvText)

	if upload != nil && len(upload.Data) > 0 {
		if len(upload.Data) > cv.MaxFileSize {
			return nil, httpx.ErrPayloadTooLarge()
		}
		ext := cv.DetectExtension(upload.Filename, upload.Data)
		if _, allowed := cv.AllowedExtensions[ext]; !allowed {
			return nil, httpx.ErrUnsupportedMedia(ext)
		}
		originalName = cv.SafeFilename(upload.Filename)
		fileType = cv.AllowedExtensions[ext]
		sizeBytes = int64(len(upload.Data))
		hashInput = upload.Data
		extraction, extractErr := cv.Extract(originalName, upload.Data)
		if extractErr != nil {
			extractionStatus = "FAILED"
			extractionErr = extractErr.Error()
			slog.Warn("cv extraction failed", "application_id", appID, "error", extractErr)
		} else {
			if strings.TrimSpace(extraction.Text) != "" {
				cvText = extraction.Text
			}
			pages = extraction.Pages
		}
	}
	if len(cvText) > 300_000 {
		cvText = cvText[:300_000]
	}
	if cvText == "" && extractionStatus != "FAILED" {
		return nil, httpx.ErrValidation("cv_text or a readable CV file is required")
	}

	// Enrich skills from CV text when the candidate omits explicit skills.
	skills := scoring.NormalizeSkills(in.Skills)
	if len(skills) == 0 && cvText != "" {
		vocab := make([]string, 0, len(commonSkills)+len(job.Requirements.RequiredSkills)+len(job.Requirements.NiceToHaveSkills))
		vocab = append(vocab, commonSkills...)
		for _, r := range job.Requirements.RequiredSkills {
			vocab = append(vocab, r.Name)
		}
		vocab = append(vocab, job.Requirements.NiceToHaveSkills...)
		skills = scoring.ExtractSkillsFromText(cvText, vocab)
	}
	if in.YearsExperience == 0 && cvText != "" {
		if inferred := scoring.YearsFromText(cvText); inferred > 0 {
			in.YearsExperience = inferred
		}
	}
	if skills == nil {
		skills = []string{}
	}
	hash := sha256.Sum256(hashInput)

	appliedAt := nowUTC().Truncate(time.Millisecond)
	if in.AppliedAt != nil && !in.AppliedAt.IsZero() {
		appliedAt = in.AppliedAt.UTC().Truncate(time.Millisecond)
	}

	app := &models.Application{
		ApplicationID:    appID,
		JobID:            jobID,
		Name:             in.Name,
		Email:            in.Email,
		Phone:            in.Phone,
		Location:         in.Location,
		CVText:           cvText,
		CVSHA256:         hex.EncodeToString(hash[:]),
		Skills:           skills,
		YearsExperience:  in.YearsExperience,
		Education:        in.Education,
		ProcessingStatus: models.StatusQueued,
		Decision:         models.DecisionNew,
		AppliedAt:        appliedAt,
	}

	// Fast duplicate check and reservation in Redis.
	jobKey := fmt.Sprintf("%d", jobID)
	token := newToken()
	reserved := false
	if s.cache != nil {
		if err := s.cache.ReserveEmail(ctx, jobKey, app.Email, token); err != nil {
			if errors.Is(err, cache.ErrDuplicateApplication) {
				return nil, httpx.ErrDuplicate()
			}
			slog.Warn("redis email reservation unavailable; relying on database constraint", "error", err)
		} else {
			reserved = true
		}
	}

	if err := s.db.CreateApplication(ctx, app); err != nil {
		if reserved {
			_ = s.cache.ReleaseEmail(ctx, jobKey, app.Email, token)
		}
		if errors.Is(err, repository.ErrDuplicateApplication) {
			return nil, httpx.ErrDuplicate()
		}
		return nil, httpx.ErrInternal(err)
	}
	if reserved {
		if err := s.cache.ConfirmEmail(ctx, jobKey, app.Email, token, app.ApplicationID); err != nil {
			slog.Warn("redis email confirmation failed", "application_id", appID, "error", err)
		}
	}

	// Persist the CV document in MongoDB asynchronously (best effort) and save original upload.
	s.enqueueMongo(func(mctx context.Context) {
		s.saveCVDocument(mctx, jobID, app, originalName, fileType, sizeBytes, extractionStatus, extractionErr, pages)
	})
	if upload != nil && len(upload.Data) > 0 {
		if path, err := cv.SaveOriginal(s.cfg.UploadDir, appID, originalName, upload.Data); err != nil {
			slog.Warn("original CV could not be stored", "application_id", appID, "error", err)
		} else if path != "" {
			slog.Debug("original CV stored", "application_id", appID, "path", path)
		}
	}

	// Publish the asynchronous scoring event.
	event := models.ApplicationEvent{
		Event:         "application.submitted",
		JobID:         jobID,
		ApplicationID: appID,
		JobVersion:    job.Version,
		Candidate:     models.Candidate{Name: app.Name, Email: app.Email},
		CVText:        cvText,
		Skills:        skills,
		YearsExperience: in.YearsExperience,
		Education:     app.Education,
		ReceivedAt:    appliedAt,
	}
	if err := s.publish(ctx, s.cfg.KafkaApps, appID, event); err != nil {
		slog.Error("application accepted but queue publish failed", "application_id", appID, "error", err)
		_ = s.db.MarkFailed(ctx, appID)
		return nil, httpx.ErrUnavailable("application was stored but could not be queued for scoring; please retry")
	}

	return &models.SubmitResult{
		Status:           "accepted",
		ApplicationID:    appID,
		JobID:            jobID,
		ProcessingStatus: models.StatusQueued,
		Score:            nil,
	}, nil
}

// SubmitBatch processes a batch, reporting per-item outcomes in input order.
func (s *Service) SubmitBatch(ctx context.Context, jobID int64, in models.BatchInput) (*models.BatchResult, error) {
	if len(in.Applications) == 0 {
		return nil, httpx.ErrValidation("applications must contain at least one item")
	}
	if len(in.Applications) > 500 {
		return nil, httpx.ErrValidation("a batch may contain at most 500 applications")
	}
	items := make([]models.BatchResultItem, len(in.Applications))
	var firstPass []int
	var dupPass []int
	seenEmails := make(map[string]struct{}, len(in.Applications))

	for i, item := range in.Applications {
		if strings.TrimSpace(item.ApplicationID) != "" {
			appID, err := validateNewApplicationID(item.ApplicationID)
			if err != nil {
				items[i] = models.BatchResultItem{ApplicationID: item.ApplicationID, Status: "rejected", Error: "VALIDATION_ERROR"}
				continue
			}
			in.Applications[i].ApplicationID = appID
		}
		normEmail := strings.ToLower(strings.TrimSpace(item.Email))
		if normEmail != "" {
			if _, exists := seenEmails[normEmail]; exists {
				dupPass = append(dupPass, i)
				continue
			}
			seenEmails[normEmail] = struct{}{}
		}
		firstPass = append(firstPass, i)
	}

	submitAt := func(idx int) {
		item := in.Applications[idx]
		res, err := s.SubmitApplication(ctx, jobID, item, nil)
		if err != nil {
			apiErr := httpx.AsAPIError(err)
			items[idx] = models.BatchResultItem{
				ApplicationID: item.ApplicationID,
				Status:        "rejected",
				Error:         apiErr.Code,
			}
			return
		}
		items[idx] = models.BatchResultItem{ApplicationID: res.ApplicationID, Status: "accepted"}
	}

	if len(firstPass) > 1 {
		sem := make(chan struct{}, 16)
		var wg sync.WaitGroup
		for _, idx := range firstPass {
			wg.Add(1)
			sem <- struct{}{}
			go func(i int) {
				defer wg.Done()
				defer func() { <-sem }()
				submitAt(i)
			}(idx)
		}
		wg.Wait()
	} else if len(firstPass) == 1 {
		submitAt(firstPass[0])
	}

	// Process repeated emails after first-seen emails finish so duplicate rejection is deterministic.
	for _, idx := range dupPass {
		submitAt(idx)
	}

	result := &models.BatchResult{Results: items}
	for _, it := range items {
		if it.Status == "accepted" {
			result.Accepted++
		} else {
			result.Rejected++
		}
	}
	return result, nil
}

func (s *Service) saveCVDocument(ctx context.Context, jobID int64, app *models.Application, filename, fileType string, size int64, status, extractionErr string, pages int) {
	if s.mongo == nil || !s.mongo.Enabled() {
		return
	}
	if fileType == "" {
		fileType = "text/plain"
	}
	doc := &models.CVDoc{
		ApplicationID:    app.ApplicationID,
		JobID:            jobID,
		OriginalFilename: filename,
		FileType:         fileType,
		SizeBytes:        size,
		ExtractionStatus: status,
		ExtractionError:  extractionErr,
		Pages:            pages,
		ExtractedText:    app.CVText,
		CreatedAt:        nowUTC(),
		Metadata:         map[string]string{"source": "api"},
	}
	if err := s.mongo.SaveDocument(ctx, doc); err != nil {
		slog.Warn("mongo cv save failed", "application_id", app.ApplicationID, "error", err)
	}
}

// ListApplications searches applications of a job.
func (s *Service) ListApplications(ctx context.Context, jobID int64, filter repository.ApplicationFilter) ([]models.Application, int64, error) {
	if err := s.requireDB(); err != nil {
		return nil, 0, err
	}
	job, err := s.GetJob(ctx, jobID)
	if err != nil {
		return nil, 0, err
	}
	apps, total, err := s.db.ListApplications(ctx, jobID, filter)
	if err != nil {
		return nil, 0, httpx.ErrInternal(err)
	}
	for i := range apps {
		maskIfBlind(job, &apps[i])
	}
	return apps, total, nil
}

// ListAllApplications searches applications across every job for admin review.
func (s *Service) ListAllApplications(ctx context.Context, filter repository.ApplicationFilter) ([]models.Application, int64, error) {
	if err := s.requireDB(); err != nil {
		return nil, 0, err
	}
	apps, total, err := s.db.ListApplications(ctx, 0, filter)
	if err != nil {
		return nil, 0, httpx.ErrInternal(err)
	}
	if len(apps) == 0 {
		return apps, total, nil
	}
	seen := make(map[int64]struct{}, len(apps))
	jobIDs := make([]int64, 0, len(apps))
	for i := range apps {
		if _, ok := seen[apps[i].JobID]; !ok {
			seen[apps[i].JobID] = struct{}{}
			jobIDs = append(jobIDs, apps[i].JobID)
		}
	}
	if jobMap, err := s.db.JobsByIDs(ctx, jobIDs); err == nil {
		for i := range apps {
			if j, ok := jobMap[apps[i].JobID]; ok {
				apps[i].JobTitle = j.Title
				maskIfBlind(j, &apps[i])
			}
		}
	}
	return apps, total, nil
}

// RecruiterApplication returns a full application with its CV document.
func (s *Service) RecruiterApplication(ctx context.Context, jobID int64, appID string) (*models.Application, error) {
	if err := s.requireDB(); err != nil {
		return nil, err
	}
	job, err := s.cachedJob(ctx, jobID)
	if err != nil {
		return nil, err
	}
	app, err := s.db.GetApplicationForJob(ctx, jobID, appID)
	if errors.Is(err, repository.ErrNotFound) {
		return nil, httpx.ErrNotFound("application")
	}
	if err != nil {
		return nil, httpx.ErrInternal(err)
	}
	s.attachCV(ctx, app)
	maskIfBlind(job, app)
	return app, nil
}

// allocateApplicationID validates a caller-supplied id or generates a fresh non-colliding reference code.
func (s *Service) allocateApplicationID(ctx context.Context, rawID string) (string, bool, error) {
	trimmed := strings.TrimSpace(rawID)
	if trimmed != "" {
		appID, err := validateNewApplicationID(trimmed)
		return appID, true, err
	}
	for range 5 {
		candidate := generateReferenceCode()
		exists, err := s.db.ApplicationExists(ctx, candidate)
		if err != nil {
			return "", false, httpx.ErrInternal(err)
		}
		if !exists {
			return candidate, false, nil
		}
	}
	return "", false, httpx.ErrInternal(errors.New("failed to allocate unique application reference code"))
}

// CandidateStatus returns the public status projection.
func (s *Service) CandidateStatus(ctx context.Context, appID string) (*models.CandidateStatus, error) {
	if err := s.requireDB(); err != nil {
		return nil, err
	}
	appID = strings.TrimSpace(appID)
	app, err := s.db.GetApplication(ctx, appID)
	if errors.Is(err, repository.ErrNotFound) {
		if upper := strings.ToUpper(appID); upper != appID {
			app, err = s.db.GetApplication(ctx, upper)
		}
	}
	if errors.Is(err, repository.ErrNotFound) {
		return nil, httpx.ErrNotFound("application")
	}
	if err != nil {
		return nil, httpx.ErrInternal(err)
	}
	var jobTitle string
	if job, err := s.cachedJob(ctx, app.JobID); err == nil && job != nil {
		jobTitle = job.Title
	}
	return &models.CandidateStatus{
		ApplicationID:    app.ApplicationID,
		JobID:            app.JobID,
		JobTitle:         jobTitle,
		ProcessingStatus: app.ProcessingStatus,
		Score:            app.Score,
		Breakdown:        app.Breakdown,
		Decision:         app.Decision,
		DecisionNote:     app.DecisionNote,
		AppliedAt:        app.AppliedAt,
		ScoredAt:         app.ScoredAt,
	}, nil
}

// LookupApplicationsByEmail returns public application status summaries matching the candidate's email.
func (s *Service) LookupApplicationsByEmail(ctx context.Context, email string) (*models.EmailLookupResult, error) {
	if err := s.requireDB(); err != nil {
		return nil, err
	}
	email = strings.ToLower(strings.TrimSpace(email))
	if !emailRe.MatchString(email) || len(email) > 254 {
		return nil, httpx.ErrValidation("email is not a valid address")
	}
	apps, err := s.db.GetApplicationsByEmail(ctx, email)
	if err != nil {
		return nil, httpx.ErrInternal(err)
	}
	jobIDs := make([]int64, 0, len(apps))
	seenJobs := make(map[int64]struct{}, len(apps))
	for _, app := range apps {
		if _, ok := seenJobs[app.JobID]; !ok {
			seenJobs[app.JobID] = struct{}{}
			jobIDs = append(jobIDs, app.JobID)
		}
	}
	jobsByID := map[int64]*models.Job{}
	if len(jobIDs) > 0 {
		if loaded, err := s.db.JobsByIDs(ctx, jobIDs); err == nil {
			jobsByID = loaded
		}
	}
	out := make([]models.CandidateStatus, 0, len(apps))
	for _, app := range apps {
		var jobTitle string
		if job, ok := jobsByID[app.JobID]; ok && job != nil {
			jobTitle = job.Title
		}
		out = append(out, models.CandidateStatus{
			ApplicationID:    app.ApplicationID,
			JobID:            app.JobID,
			JobTitle:         jobTitle,
			ProcessingStatus: app.ProcessingStatus,
			Score:            app.Score,
			Breakdown:        app.Breakdown,
			Decision:         app.Decision,
			DecisionNote:     app.DecisionNote,
			AppliedAt:        app.AppliedAt,
			ScoredAt:         app.ScoredAt,
		})
	}
	return &models.EmailLookupResult{
		Email:        email,
		Applications: out,
	}, nil
}

// SetDecision records a shortlist/reject/hire decision.
func (s *Service) SetDecision(ctx context.Context, jobID int64, appID, decision, note string) (*models.Application, error) {
	return s.SetDecisionWithActor(ctx, jobID, appID, decision, note, "Recruiter")
}

// SetDecisionWithActor records a recruiter decision and logs an auditable activity entry.
func (s *Service) SetDecisionWithActor(ctx context.Context, jobID int64, appID, decision, note, actor string) (*models.Application, error) {
	if err := s.requireDB(); err != nil {
		return nil, err
	}
	decision = strings.ToUpper(strings.TrimSpace(decision))
	switch decision {
	case models.DecisionNew, models.DecisionShortlisted, models.DecisionRejected, models.DecisionHired:
	default:
		return nil, httpx.ErrValidation("decision must be one of NEW, SHORTLISTED, REJECTED, HIRED")
	}
	if len(note) > 1000 {
		return nil, httpx.ErrValidation("note must be at most 1000 characters")
	}
	if _, err := s.GetJob(ctx, jobID); err != nil {
		return nil, err
	}
	prevDecision := ""
	if prev, err := s.db.GetApplicationForJob(ctx, jobID, appID); err == nil && prev != nil {
		prevDecision = prev.Decision
	}
	app, err := s.db.SetDecision(ctx, jobID, appID, decision, note)
	if errors.Is(err, repository.ErrNotFound) {
		return nil, httpx.ErrNotFound("application")
	}
	if err != nil {
		return nil, httpx.ErrInternal(err)
	}
	actor = normalizeActor(actor)
	if err := s.db.AddApplicationActivity(ctx, &models.ActivityEntry{
		ApplicationID: appID,
		JobID:         jobID,
		Actor:         actor,
		Action:        "DECISION_CHANGED",
		OldValue:      prevDecision,
		NewValue:      decision,
		Details:       strings.TrimSpace(note),
	}); err != nil {
		slog.Warn("activity log insert failed", "application_id", appID, "error", err)
	}
	if s.cache != nil {
		_ = s.cache.InvalidateApplication(ctx, appID)
	}
	s.appendChange(ctx, jobID, models.ChangeDecision, map[string]any{
		"application_id": appID,
		"decision":       decision,
	}, true)
	return &app, nil
}

// ApplicationNotesAndActivity returns private recruiter notes and activity history for an application.
func (s *Service) ApplicationNotesAndActivity(ctx context.Context, jobID int64, appID string) (*models.ApplicationNotesResponse, error) {
	if err := s.requireDB(); err != nil {
		return nil, err
	}
	if _, err := s.cachedJob(ctx, jobID); err != nil {
		return nil, err
	}
	if _, err := s.db.GetApplicationForJob(ctx, jobID, appID); errors.Is(err, repository.ErrNotFound) {
		return nil, httpx.ErrNotFound("application")
	} else if err != nil {
		return nil, httpx.ErrInternal(err)
	}
	notes, err := s.db.ListApplicationNotes(ctx, jobID, appID)
	if err != nil {
		return nil, httpx.ErrInternal(err)
	}
	activities, err := s.db.ListApplicationActivities(ctx, jobID, appID)
	if err != nil {
		return nil, httpx.ErrInternal(err)
	}
	if notes == nil {
		notes = []models.RecruiterNote{}
	}
	if activities == nil {
		activities = []models.ActivityEntry{}
	}
	return &models.ApplicationNotesResponse{
		ApplicationID: appID,
		JobID:         jobID,
		Notes:         notes,
		Activities:    activities,
	}, nil
}

// AddRecruiterNote saves a private recruiter note and appends a corresponding activity entry.
func (s *Service) AddRecruiterNote(ctx context.Context, jobID int64, appID, author, content string) (*models.RecruiterNote, error) {
	if err := s.requireDB(); err != nil {
		return nil, err
	}
	content = strings.TrimSpace(content)
	if content == "" {
		return nil, httpx.ErrValidation("content is required")
	}
	if len(content) > 2000 {
		return nil, httpx.ErrValidation("content must be at most 2000 characters")
	}
	if _, err := s.cachedJob(ctx, jobID); err != nil {
		return nil, err
	}
	if _, err := s.db.GetApplicationForJob(ctx, jobID, appID); errors.Is(err, repository.ErrNotFound) {
		return nil, httpx.ErrNotFound("application")
	} else if err != nil {
		return nil, httpx.ErrInternal(err)
	}
	actor := normalizeActor(author)
	note := &models.RecruiterNote{
		ApplicationID: appID,
		JobID:         jobID,
		Author:        actor,
		Content:       content,
	}
	if err := s.db.AddApplicationNote(ctx, note); err != nil {
		return nil, httpx.ErrInternal(err)
	}
	if err := s.db.AddApplicationActivity(ctx, &models.ActivityEntry{
		ApplicationID: appID,
		JobID:         jobID,
		Actor:         actor,
		Action:        "NOTE_ADDED",
		Details:       content,
	}); err != nil {
		slog.Warn("activity log insert failed after note", "application_id", appID, "error", err)
	}
	return note, nil
}

// CompareApplications returns 2-5 applications side by side alongside the job requirements.
func (s *Service) CompareApplications(ctx context.Context, jobID int64, ids []string) (*models.CandidateComparisonResponse, error) {
	if err := s.requireDB(); err != nil {
		return nil, err
	}
	seen := make(map[string]struct{}, len(ids))
	cleanIDs := make([]string, 0, len(ids))
	for _, raw := range ids {
		id := strings.TrimSpace(raw)
		if id == "" {
			continue
		}
		if _, ok := seen[id]; ok {
			continue
		}
		seen[id] = struct{}{}
		cleanIDs = append(cleanIDs, id)
	}
	if len(cleanIDs) < 2 || len(cleanIDs) > 5 {
		return nil, httpx.ErrValidation("select between 2 and 5 candidates to compare")
	}
	job, err := s.cachedJob(ctx, jobID)
	if err != nil {
		return nil, err
	}
	byID, err := s.db.ApplicationsByIDs(ctx, jobID, cleanIDs)
	if err != nil {
		return nil, httpx.ErrInternal(err)
	}
	candidates := make([]models.Application, 0, len(cleanIDs))
	for _, id := range cleanIDs {
		app, ok := byID[id]
		if !ok {
			return nil, httpx.ErrNotFound("application " + id)
		}
		maskIfBlind(job, &app)
		candidates = append(candidates, app)
	}
	reqSkills := job.Requirements.RequiredSkills
	if reqSkills == nil {
		reqSkills = []models.SkillRequirement{}
	}
	niceSkills := job.Requirements.NiceToHaveSkills
	if niceSkills == nil {
		niceSkills = []string{}
	}
	return &models.CandidateComparisonResponse{
		JobID:              job.JobID,
		JobTitle:           job.Title,
		BlindReview:        job.BlindReview,
		MinYearsExperience: job.Requirements.MinYearsExperience,
		MinEducation:       job.Requirements.MinEducation,
		RequiredSkills:     reqSkills,
		NiceToHaveSkills:   niceSkills,
		Candidates:         candidates,
	}, nil
}

func normalizeActor(raw string) string {
	actor := strings.TrimSpace(raw)
	if actor == "" {
		return "Recruiter"
	}
	if len(actor) > 80 {
		return actor[:80]
	}
	return actor
}

// RescoreJob asks workers to re-score every application of a job.
func (s *Service) RescoreJob(ctx context.Context, jobID int64) (*models.Job, error) {
	job, err := s.GetJob(ctx, jobID)
	if err != nil {
		return nil, err
	}
	event := models.RescoreEvent{
		Event:       "job.rescore_requested",
		JobID:       jobID,
		JobVersion:  job.Version,
		RequestedAt: nowUTC(),
	}
	if err := s.publish(ctx, s.cfg.KafkaRescore, fmt.Sprintf("%d", jobID), event); err != nil {
		return nil, httpx.ErrInternal(err)
	}
	return job, nil
}

// RescoreApplication asks workers to re-score a single application.
func (s *Service) RescoreApplication(ctx context.Context, jobID int64, appID string) error {
	if _, err := s.GetJob(ctx, jobID); err != nil {
		return err
	}
	if _, err := s.db.GetApplicationForJob(ctx, jobID, appID); errors.Is(err, repository.ErrNotFound) {
		return httpx.ErrNotFound("application")
	} else if err != nil {
		return httpx.ErrInternal(err)
	}
	job, err := s.GetJob(ctx, jobID)
	if err != nil {
		return err
	}
	id := appID
	event := models.RescoreEvent{
		Event:         "job.rescore_requested",
		JobID:         jobID,
		JobVersion:    job.Version,
		ApplicationID: &id,
		RequestedAt:   nowUTC(),
	}
	if err := s.publish(ctx, s.cfg.KafkaRescore, fmt.Sprintf("%d", jobID), event); err != nil {
		return httpx.ErrInternal(err)
	}
	return nil
}

// CVDownload describes a CV file or generated text fallback for recruiter download.
type CVDownload struct {
	Filename    string
	ContentType string
	FilePath    string
	Data        []byte
}

// RecruiterCVFile returns the original uploaded CV file or a plain-text CV fallback.
func (s *Service) RecruiterCVFile(ctx context.Context, jobID int64, appID string) (*CVDownload, error) {
	if err := s.requireDB(); err != nil {
		return nil, err
	}
	job, err := s.cachedJob(ctx, jobID)
	if err != nil {
		return nil, err
	}
	if job.BlindReview {
		return nil, &httpx.APIError{
			Status:  http.StatusForbidden,
			Code:    "BLIND_REVIEW",
			Message: "CV download is disabled while blind review is active",
		}
	}
	app, err := s.db.GetApplicationForJob(ctx, jobID, appID)
	if errors.Is(err, repository.ErrNotFound) {
		return nil, httpx.ErrNotFound("application")
	}
	if err != nil {
		return nil, httpx.ErrInternal(err)
	}
	if path, filename, contentType, err := cv.FindOriginal(s.cfg.UploadDir, app.ApplicationID); err == nil {
		return &CVDownload{
			Filename:    filename,
			ContentType: contentType,
			FilePath:    path,
		}, nil
	}
	text := strings.TrimSpace(app.CVText)
	if text == "" && s.mongo != nil && s.mongo.Enabled() {
		if doc, err := s.mongo.GetDocument(ctx, app.ApplicationID); err == nil && doc != nil {
			text = strings.TrimSpace(doc.ExtractedText)
		}
	}
	if text == "" {
		return nil, httpx.ErrNotFound("cv file")
	}
	return &CVDownload{
		Filename:    cv.SafeFilename(app.ApplicationID) + "_cv.txt",
		ContentType: "text/plain; charset=utf-8",
		Data:        []byte(text),
	}, nil
}

func (s *Service) attachCV(ctx context.Context, app *models.Application) {
	_, origName, origType, findErr := cv.FindOriginal(s.cfg.UploadDir, app.ApplicationID)
	hasOriginal := findErr == nil

	var doc *models.CVDoc
	if s.mongo != nil && s.mongo.Enabled() {
		fetched, err := s.mongo.GetDocument(ctx, app.ApplicationID)
		if err != nil {
			if !errors.Is(err, repository.ErrNotFound) {
				slog.Debug("mongo cv fetch failed", "application_id", app.ApplicationID, "error", err)
			}
		} else if fetched != nil {
			doc = fetched.WithExcerpt(400)
			doc.FullText = fetched.ExtractedText
		}
	}

	fullText := strings.TrimSpace(app.CVText)
	if doc != nil && strings.TrimSpace(doc.FullText) != "" {
		fullText = doc.FullText
	} else if doc != nil && fullText != "" {
		doc.FullText = app.CVText
	}

	if doc == nil && (hasOriginal || fullText != "") {
		fname := origName
		ftype := origType
		if fname == "" {
			fname = cv.SafeFilename(app.ApplicationID) + "_cv.txt"
		}
		if ftype == "" {
			ftype = "text/plain"
		}
		doc = (&models.CVDoc{
			ApplicationID:    app.ApplicationID,
			JobID:            app.JobID,
			OriginalFilename: fname,
			FileType:         ftype,
			SizeBytes:        int64(len(app.CVText)),
			ExtractionStatus: "SUCCESS",
			ExtractedText:    app.CVText,
			FullText:         app.CVText,
		}).WithExcerpt(400)
	}

	if doc != nil {
		if doc.OriginalFilename == "" && hasOriginal {
			doc.OriginalFilename = origName
			doc.FileType = origType
		}
		doc.Downloadable = hasOriginal || fullText != ""
		app.CVDoc = doc
	}
}

func maskIfBlind(job *models.Job, app *models.Application) {
	if job == nil || !job.BlindReview || app == nil {
		return
	}
	app.MaskIdentity()
	app.CVText = ""
	if app.CVDoc != nil {
		app.CVDoc.Excerpt = ""
		app.CVDoc.FullText = ""
		app.CVDoc.OriginalFilename = ""
		app.CVDoc.ExtractedText = ""
		app.CVDoc.Downloadable = false
	}
}

func newToken() string {
	return uuid.NewString()
}
