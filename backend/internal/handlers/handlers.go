// Package handlers wires the HTTP API to the service layer.
package handlers

import (
	"encoding/json"
	"errors"
	"io"
	"mime"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/go-chi/chi/v5"
	chimw "github.com/go-chi/chi/v5/middleware"

	"github.com/AbdelrahmanKhatab9/IOT_project/backend/internal/config"
	"github.com/AbdelrahmanKhatab9/IOT_project/backend/internal/cv"
	"github.com/AbdelrahmanKhatab9/IOT_project/backend/internal/httpx"
	"github.com/AbdelrahmanKhatab9/IOT_project/backend/internal/middleware"
	"github.com/AbdelrahmanKhatab9/IOT_project/backend/internal/models"
	"github.com/AbdelrahmanKhatab9/IOT_project/backend/internal/repository"
	"github.com/AbdelrahmanKhatab9/IOT_project/backend/internal/service"
)

// Handler holds the dependencies shared by every route.
type Handler struct {
	svc *service.Service
	cfg config.Config
}

// New builds the handler set.
func New(svc *service.Service) *Handler {
	return &Handler{svc: svc, cfg: svc.Config()}
}

// Router assembles the complete HTTP surface.
func (h *Handler) Router() http.Handler {
	r := chi.NewRouter()
	r.Use(middleware.RequestID)
	r.Use(middleware.Logger)
	r.Use(middleware.Recoverer)
	r.Use(middleware.CORS(h.cfg.CORSOrigins))
	r.Use(chimw.Compress(5))
	r.Use(middleware.APIKey(h.cfg))

	r.NotFound(func(w http.ResponseWriter, r *http.Request) {
		httpx.WriteError(w, httpx.ErrNotFound("route"))
	})
	r.MethodNotAllowed(func(w http.ResponseWriter, r *http.Request) {
		httpx.WriteError(w, &httpx.APIError{
			Status:  http.StatusMethodNotAllowed,
			Code:    "METHOD_NOT_ALLOWED",
			Message: "method not allowed for this route",
		})
	})

	r.Get("/", h.Root)
	r.Get("/health", h.Health)
	r.Get("/version", h.Health)
	r.Get("/stats", h.GlobalStats)

	r.Route("/api/v1", func(r chi.Router) {
		r.Get("/health", h.Health)
		r.Post("/auth/login", h.AdminLogin)
		r.Get("/public/jobs", h.ListPublicJobs)
		r.Get("/stats", h.GlobalStats)
		r.Get("/applications", h.ListAllApplications)
		r.Post("/jobs", h.CreateJob)
		r.Get("/jobs", h.ListJobs)
		r.Get("/jobs/{job_id}", h.GetJob)
		r.Patch("/jobs/{job_id}", h.UpdateJob)
		r.Put("/jobs/{job_id}", h.UpdateJob)
		r.Delete("/jobs/{job_id}", h.DeleteJob)
		r.Post("/jobs/{job_id}/close", h.CloseJob)
		r.Post("/jobs/{job_id}/reopen", h.ReopenJob)
		r.Get("/jobs/{job_id}/public", h.PublicJob)
		r.Post("/jobs/{job_id}/applications", h.SubmitApplication)
		r.Post("/jobs/{job_id}/applications/batch", h.SubmitBatch)
		r.Get("/jobs/{job_id}/applications", h.ListApplications)
		r.Get("/jobs/{job_id}/applications/{application_id}", h.GetApplication)
		r.Get("/jobs/{job_id}/applications/{application_id}/cv", h.DownloadCV)
		r.Get("/jobs/{job_id}/applications/{application_id}/notes", h.ApplicationNotes)
		r.Post("/jobs/{job_id}/applications/{application_id}/notes", h.AddApplicationNote)
		r.Post("/jobs/{job_id}/applications/{application_id}/score", h.ScoreApplication)
		r.Post("/jobs/{job_id}/applications/{application_id}/decision", h.Decision)
		r.Get("/jobs/{job_id}/compare", h.CompareApplications)
		r.Post("/jobs/{job_id}/rescore", h.RescoreJob)
		r.Get("/jobs/{job_id}/leaderboard", h.Leaderboard)
		r.Get("/jobs/{job_id}/changes", h.Changes)
		r.Get("/jobs/{job_id}/stream", h.Stream)
		r.Get("/jobs/{job_id}/stats", h.JobStats)
		r.Get("/jobs/{job_id}/analytics", h.Analytics)
		r.Get("/applications/lookup", h.LookupApplications)
		r.Get("/applications/{application_id}", h.CandidateStatus)
	})

	r.Get("/dashboard/{job_id}", h.Dashboard)
	r.Get("/api/v1/dashboard/{job_id}", h.Dashboard)
	return r
}

// Root is a tiny JSON index.
func (h *Handler) Root(w http.ResponseWriter, r *http.Request) {
	httpx.WriteJSON(w, http.StatusOK, map[string]any{
		"service":     "smart-hiring-api",
		"version":     service.Version,
		"api":         "/api/v1",
		"health":      "/health",
		"dashboard":   "/dashboard/{job_id}",
		"docs":        "docs/api-contract.md",
		"queue_driver": h.cfg.QueueDriver,
	})
}

// Health reports dependency status without failing the request.
func (h *Handler) Health(w http.ResponseWriter, r *http.Request) {
	httpx.WriteJSON(w, http.StatusOK, h.svc.Health(r.Context()))
}

// GlobalStats returns global counters.
func (h *Handler) GlobalStats(w http.ResponseWriter, r *http.Request) {
	stats, err := h.svc.GlobalStats(r.Context())
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	httpx.WriteJSON(w, http.StatusOK, stats)
}

// CreateJob handles POST /jobs.
func (h *Handler) CreateJob(w http.ResponseWriter, r *http.Request) {
	var in models.JobUpsertInput
	if err := httpx.DecodeJSON(w, r, &in); err != nil {
		httpx.WriteError(w, err)
		return
	}
	job, err := h.svc.CreateJob(r.Context(), in)
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	httpx.WriteJSON(w, http.StatusCreated, map[string]any{
		"status":  "created",
		"job_id":  job.JobID,
		"version": job.Version,
	})
}

// ListJobs handles GET /jobs.
func (h *Handler) ListJobs(w http.ResponseWriter, r *http.Request) {
	limit, offset := httpx.Pagination(r, 50, 200)
	jobs, total, err := h.svc.ListJobs(r.Context(), r.URL.Query().Get("status"), r.URL.Query().Get("search"), limit, offset)
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	httpx.WriteJSON(w, http.StatusOK, map[string]any{
		"jobs":   jobs,
		"count":  len(jobs),
		"total":  total,
		"limit":  limit,
		"offset": offset,
	})
}

// GetJob handles GET /jobs/{job_id}.
func (h *Handler) GetJob(w http.ResponseWriter, r *http.Request) {
	jobID, err := httpx.JobID(r)
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	job, err := h.svc.GetJob(r.Context(), jobID)
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	httpx.WriteJSON(w, http.StatusOK, job)
}

// UpdateJob handles PATCH /jobs/{job_id}.
func (h *Handler) UpdateJob(w http.ResponseWriter, r *http.Request) {
	jobID, err := httpx.JobID(r)
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	var in models.JobUpsertInput
	if err := httpx.DecodeJSON(w, r, &in); err != nil {
		httpx.WriteError(w, err)
		return
	}
	job, err := h.svc.UpdateJob(r.Context(), jobID, in)
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	httpx.WriteJSON(w, http.StatusOK, job)
}

// CloseJob handles POST /jobs/{job_id}/close.
func (h *Handler) CloseJob(w http.ResponseWriter, r *http.Request) {
	jobID, err := httpx.JobID(r)
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	job, err := h.svc.CloseJob(r.Context(), jobID)
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	httpx.WriteJSON(w, http.StatusOK, job)
}

// AdminLogin verifies admin credentials and returns the API key used by the admin UI.
func (h *Handler) AdminLogin(w http.ResponseWriter, r *http.Request) {
	var in struct {
		Username string `json:"username"`
		Password string `json:"password"`
		APIKey   string `json:"api_key"`
	}
	if err := httpx.DecodeJSON(w, r, &in); err != nil {
		httpx.WriteError(w, err)
		return
	}
	keyMatch := strings.TrimSpace(in.APIKey) != "" && strings.TrimSpace(in.APIKey) == h.cfg.APIKey
	userMatch := strings.EqualFold(strings.TrimSpace(in.Username), h.cfg.AdminUsername) &&
		(in.Password == h.cfg.AdminPassword || in.Password == h.cfg.APIKey)
	if !keyMatch && !userMatch {
		httpx.WriteError(w, httpx.ErrUnauthorized())
		return
	}
	httpx.WriteJSON(w, http.StatusOK, map[string]any{
		"role":         "admin",
		"username":     h.cfg.AdminUsername,
		"api_key":      h.cfg.APIKey,
		"auth_enabled": h.cfg.AuthEnabled,
	})
}

// ListPublicJobs handles GET /public/jobs for candidates browsing open positions.
func (h *Handler) ListPublicJobs(w http.ResponseWriter, r *http.Request) {
	limit, offset := httpx.Pagination(r, 20, 100)
	search := r.URL.Query().Get("search")
	jobs, total, err := h.svc.ListPublicJobs(r.Context(), search, limit, offset)
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	httpx.WriteJSON(w, http.StatusOK, map[string]any{
		"items":  jobs,
		"count":  len(jobs),
		"total":  total,
		"limit":  limit,
		"offset": offset,
	})
}

// DeleteJob handles DELETE /jobs/{job_id}.
func (h *Handler) DeleteJob(w http.ResponseWriter, r *http.Request) {
	jobID, err := httpx.JobID(r)
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	if err := h.svc.DeleteJob(r.Context(), jobID); err != nil {
		httpx.WriteError(w, err)
		return
	}
	httpx.WriteJSON(w, http.StatusOK, map[string]any{
		"deleted": true,
		"job_id":  jobID,
	})
}

// ReopenJob handles POST /jobs/{job_id}/reopen.
func (h *Handler) ReopenJob(w http.ResponseWriter, r *http.Request) {
	jobID, err := httpx.JobID(r)
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	job, err := h.svc.ReopenJob(r.Context(), jobID)
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	httpx.WriteJSON(w, http.StatusOK, job)
}

// PublicJob handles GET /jobs/{job_id}/public.
func (h *Handler) PublicJob(w http.ResponseWriter, r *http.Request) {
	jobID, err := httpx.JobID(r)
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	job, err := h.svc.PublicJob(r.Context(), jobID)
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	httpx.WriteJSON(w, http.StatusOK, job)
}

// SubmitApplication accepts JSON or multipart applications.
func (h *Handler) SubmitApplication(w http.ResponseWriter, r *http.Request) {
	jobID, err := httpx.JobID(r)
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	contentType := r.Header.Get("Content-Type")
	var (
		in     models.ApplicationInput
		upload *service.Upload
	)
	if strings.HasPrefix(contentType, "multipart/form-data") {
		in, upload, err = parseMultipart(w, r)
	} else {
		err = httpx.DecodeJSON(w, r, &in)
	}
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	result, err := h.svc.SubmitApplication(r.Context(), jobID, in, upload)
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	httpx.WriteJSON(w, http.StatusAccepted, result)
}

// SubmitBatch handles POST /jobs/{job_id}/applications/batch.
func (h *Handler) SubmitBatch(w http.ResponseWriter, r *http.Request) {
	jobID, err := httpx.JobID(r)
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	var in models.BatchInput
	if err := httpx.DecodeJSON(w, r, &in); err != nil {
		httpx.WriteError(w, err)
		return
	}
	result, err := h.svc.SubmitBatch(r.Context(), jobID, in)
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	httpx.WriteJSON(w, http.StatusAccepted, result)
}

func parseApplicationFilter(r *http.Request) (repository.ApplicationFilter, int, int, error) {
	limit, offset := httpx.Pagination(r, 50, 200)
	q := r.URL.Query()
	filter := repository.ApplicationFilter{
		Search:            q.Get("search"),
		Decision:          strings.ToUpper(strings.TrimSpace(q.Get("decision"))),
		ProcessingStatus:  strings.ToUpper(strings.TrimSpace(q.Get("processing_status"))),
		IncludeKnockedOut: httpx.BoolQuery(r, "include_knocked_out", false),
		Sort:              strings.ToLower(strings.TrimSpace(q.Get("sort"))),
		Order:             strings.ToLower(strings.TrimSpace(q.Get("order"))),
		Limit:             limit,
		Offset:            offset,
	}
	if raw := q.Get("min_score"); raw != "" {
		v, err := strconv.ParseFloat(raw, 64)
		if err != nil {
			return filter, 0, 0, httpx.ErrValidation("min_score must be a number")
		}
		filter.MinScore = &v
	}
	if raw := q.Get("max_score"); raw != "" {
		v, err := strconv.ParseFloat(raw, 64)
		if err != nil {
			return filter, 0, 0, httpx.ErrValidation("max_score must be a number")
		}
		filter.MaxScore = &v
	}
	if filter.MinScore != nil && filter.MaxScore != nil && *filter.MinScore > *filter.MaxScore {
		return filter, 0, 0, httpx.ErrValidation("min_score cannot be greater than max_score")
	}
	return filter, limit, offset, nil
}

// ListAllApplications handles GET /applications across every job.
func (h *Handler) ListAllApplications(w http.ResponseWriter, r *http.Request) {
	filter, limit, offset, err := parseApplicationFilter(r)
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	apps, total, err := h.svc.ListAllApplications(r.Context(), filter)
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	httpx.WriteJSON(w, http.StatusOK, map[string]any{
		"items":  apps,
		"total":  total,
		"limit":  limit,
		"offset": offset,
	})
}

// ListApplications handles recruiter searches.
func (h *Handler) ListApplications(w http.ResponseWriter, r *http.Request) {
	jobID, err := httpx.JobID(r)
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	filter, limit, offset, err := parseApplicationFilter(r)
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	apps, total, err := h.svc.ListApplications(r.Context(), jobID, filter)
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	httpx.WriteJSON(w, http.StatusOK, map[string]any{
		"job_id": jobID,
		"items":  apps,
		"total":  total,
		"limit":  limit,
		"offset": offset,
	})
}

// GetApplication returns one application with its CV document.
func (h *Handler) GetApplication(w http.ResponseWriter, r *http.Request) {
	jobID, err := httpx.JobID(r)
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	appID, err := httpx.ApplicationID(r)
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	app, err := h.svc.RecruiterApplication(r.Context(), jobID, appID)
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	httpx.WriteJSON(w, http.StatusOK, app)
}

// DownloadCV streams the original uploaded CV file (or text fallback) to an admin.
func (h *Handler) DownloadCV(w http.ResponseWriter, r *http.Request) {
	jobID, err := httpx.JobID(r)
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	appID, err := httpx.ApplicationID(r)
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	dl, err := h.svc.RecruiterCVFile(r.Context(), jobID, appID)
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	disposition := "attachment"
	if r.URL.Query().Get("inline") == "1" {
		disposition = "inline"
	}
	if formatted := mime.FormatMediaType(disposition, map[string]string{"filename": dl.Filename}); formatted != "" {
		w.Header().Set("Content-Disposition", formatted)
	}
	w.Header().Set("X-Content-Type-Options", "nosniff")
	if dl.FilePath != "" {
		w.Header().Set("Content-Type", dl.ContentType)
		http.ServeFile(w, r, dl.FilePath)
		return
	}
	w.Header().Set("Content-Type", dl.ContentType)
	w.WriteHeader(http.StatusOK)
	_, _ = w.Write(dl.Data)
}

// ScoreApplication re-queues one application.
func (h *Handler) ScoreApplication(w http.ResponseWriter, r *http.Request) {
	jobID, err := httpx.JobID(r)
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	appID, err := httpx.ApplicationID(r)
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	if err := h.svc.RescoreApplication(r.Context(), jobID, appID); err != nil {
		httpx.WriteError(w, err)
		return
	}
	httpx.WriteJSON(w, http.StatusAccepted, map[string]any{
		"status":         "queued",
		"application_id": appID,
		"job_id":         jobID,
	})
}

// Decision handles POST /jobs/{job_id}/applications/{application_id}/decision.
func (h *Handler) Decision(w http.ResponseWriter, r *http.Request) {
	jobID, err := httpx.JobID(r)
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	appID, err := httpx.ApplicationID(r)
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	var in models.DecisionInput
	if err := httpx.DecodeJSON(w, r, &in); err != nil {
		httpx.WriteError(w, err)
		return
	}
	actor := in.Actor
	if strings.TrimSpace(actor) == "" {
		actor = r.Header.Get("X-Actor")
	}
	app, err := h.svc.SetDecisionWithActor(r.Context(), jobID, appID, in.Decision, in.Note, actor)
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	httpx.WriteJSON(w, http.StatusOK, map[string]any{
		"status":         "updated",
		"application_id": app.ApplicationID,
		"decision":       app.Decision,
		"decision_note":  app.DecisionNote,
	})
}

// ApplicationNotes handles GET /jobs/{job_id}/applications/{application_id}/notes.
func (h *Handler) ApplicationNotes(w http.ResponseWriter, r *http.Request) {
	jobID, err := httpx.JobID(r)
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	appID, err := httpx.ApplicationID(r)
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	res, err := h.svc.ApplicationNotesAndActivity(r.Context(), jobID, appID)
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	httpx.WriteJSON(w, http.StatusOK, res)
}

// AddApplicationNote handles POST /jobs/{job_id}/applications/{application_id}/notes.
func (h *Handler) AddApplicationNote(w http.ResponseWriter, r *http.Request) {
	jobID, err := httpx.JobID(r)
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	appID, err := httpx.ApplicationID(r)
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	var in models.RecruiterNoteInput
	if err := httpx.DecodeJSON(w, r, &in); err != nil {
		httpx.WriteError(w, err)
		return
	}
	author := in.Author
	if strings.TrimSpace(author) == "" {
		author = r.Header.Get("X-Actor")
	}
	note, err := h.svc.AddRecruiterNote(r.Context(), jobID, appID, author, in.Content)
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	httpx.WriteJSON(w, http.StatusCreated, note)
}

// CompareApplications handles GET /jobs/{job_id}/compare?ids=id1,id2,...
func (h *Handler) CompareApplications(w http.ResponseWriter, r *http.Request) {
	jobID, err := httpx.JobID(r)
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	raw := r.URL.Query().Get("ids")
	var ids []string
	if raw != "" {
		ids = strings.Split(raw, ",")
	}
	res, err := h.svc.CompareApplications(r.Context(), jobID, ids)
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	httpx.WriteJSON(w, http.StatusOK, res)
}

// RescoreJob re-scores every application of a job.
func (h *Handler) RescoreJob(w http.ResponseWriter, r *http.Request) {
	jobID, err := httpx.JobID(r)
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	job, err := h.svc.RescoreJob(r.Context(), jobID)
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	httpx.WriteJSON(w, http.StatusAccepted, map[string]any{
		"status":      "accepted",
		"job_id":      jobID,
		"job_version": job.Version,
	})
}

// Leaderboard handles GET /jobs/{job_id}/leaderboard.
func (h *Handler) Leaderboard(w http.ResponseWriter, r *http.Request) {
	jobID, err := httpx.JobID(r)
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	q := r.URL.Query()
	limit, offset := httpx.Pagination(r, 0, 100)
	filter := service.LeaderboardFilter{
		Search:            strings.TrimSpace(q.Get("search")),
		Limit:             limit,
		Offset:            offset,
		IncludeKnockedOut: httpx.BoolQuery(r, "include_knocked_out", false),
		Decision:          strings.ToUpper(strings.TrimSpace(q.Get("decision"))),
	}
	if raw := q.Get("min_score"); raw != "" {
		v, err := strconv.ParseFloat(raw, 64)
		if err != nil {
			httpx.WriteError(w, httpx.ErrValidation("min_score must be a number"))
			return
		}
		filter.MinScore = &v
	}
	board, err := h.svc.Leaderboard(r.Context(), jobID, filter)
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	httpx.WriteJSON(w, http.StatusOK, board)
}

// Changes handles GET /jobs/{job_id}/changes.
func (h *Handler) Changes(w http.ResponseWriter, r *http.Request) {
	jobID, err := httpx.JobID(r)
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	after := parseInt64(r.URL.Query().Get("after_seq"), 0)
	limit, _ := httpx.Pagination(r, 100, 500)
	page, err := h.svc.Changes(r.Context(), jobID, after, limit)
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	httpx.WriteJSON(w, http.StatusOK, page)
}

// LookupApplications handles GET /applications/lookup?email=...
func (h *Handler) LookupApplications(w http.ResponseWriter, r *http.Request) {
	res, err := h.svc.LookupApplicationsByEmail(r.Context(), r.URL.Query().Get("email"))
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	httpx.WriteJSON(w, http.StatusOK, res)
}

// CandidateStatus handles GET /applications/{application_id}.
func (h *Handler) CandidateStatus(w http.ResponseWriter, r *http.Request) {
	appID, err := httpx.ApplicationID(r)
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	status, err := h.svc.CandidateStatus(r.Context(), appID)
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	httpx.WriteJSON(w, http.StatusOK, status)
}

// JobStats handles GET /jobs/{job_id}/stats.
func (h *Handler) JobStats(w http.ResponseWriter, r *http.Request) {
	jobID, err := httpx.JobID(r)
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	stats, err := h.svc.JobStats(r.Context(), jobID)
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	httpx.WriteJSON(w, http.StatusOK, stats)
}

// Analytics handles GET /jobs/{job_id}/analytics.
func (h *Handler) Analytics(w http.ResponseWriter, r *http.Request) {
	jobID, err := httpx.JobID(r)
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	analytics, err := h.svc.Analytics(r.Context(), jobID)
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	httpx.WriteJSON(w, http.StatusOK, analytics)
}

func parseInt64(raw string, fallback int64) int64 {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return fallback
	}
	v, err := strconv.ParseInt(raw, 10, 64)
	if err != nil || v < 0 {
		return fallback
	}
	return v
}

// parseMultipart reads the candidate form, including the optional CV file.
func parseMultipart(w http.ResponseWriter, r *http.Request) (models.ApplicationInput, *service.Upload, error) {
	var in models.ApplicationInput
	// Leave headroom for the text fields around the file.
	r.Body = http.MaxBytesReader(w, r.Body, cv.MaxFileSize+2<<20)
	if err := r.ParseMultipartForm(4 << 20); err != nil {
		return in, nil, httpx.ErrValidation("invalid multipart body: " + err.Error())
	}
	form := r.MultipartForm
	if form == nil {
		return in, nil, httpx.ErrValidation("multipart form is empty")
	}
	first := func(key string) string {
		if vs := form.Value[key]; len(vs) > 0 {
			return strings.TrimSpace(vs[0])
		}
		return ""
	}
	in.ApplicationID = first("application_id")
	in.Name = first("name")
	in.Email = first("email")
	in.Phone = first("phone")
	in.Location = first("location")
	in.CVText = first("cv_text")
	in.Education = first("education")
	if raw := first("years_experience"); raw != "" {
		v, err := strconv.ParseFloat(raw, 64)
		if err != nil {
			return in, nil, httpx.ErrValidation("years_experience must be a number")
		}
		in.YearsExperience = v
	}
	if raw := first("applied_at"); raw != "" {
		t, err := time.Parse(time.RFC3339, raw)
		if err != nil {
			return in, nil, httpx.ErrValidation("applied_at must be an RFC3339 timestamp")
		}
		in.AppliedAt = &t
	}
	skills, err := parseSkills(form.Value["skills"])
	if err != nil {
		return in, nil, err
	}
	in.Skills = skills

	var upload *service.Upload
	file, header, err := r.FormFile("cv")
	if err == nil {
		defer file.Close()
		data, err := readLimited(file, cv.MaxFileSize)
		if err != nil {
			return in, nil, err
		}
		upload = &service.Upload{Filename: header.Filename, ContentType: header.Header.Get("Content-Type"), Data: data}
	} else if !errors.Is(err, http.ErrMissingFile) {
		return in, nil, httpx.ErrValidation("could not read cv upload: " + err.Error())
	}
	return in, upload, nil
}

func parseSkills(values []string) ([]string, error) {
	var out []string
	for _, raw := range values {
		raw = strings.TrimSpace(raw)
		if raw == "" {
			continue
		}
		if strings.HasPrefix(raw, "[") {
			var arr []string
			if err := json.Unmarshal([]byte(raw), &arr); err != nil {
				return nil, httpx.ErrValidation("skills must be a JSON array or repeated fields")
			}
			out = append(out, arr...)
			continue
		}
		for _, part := range strings.Split(raw, ",") {
			part = strings.TrimSpace(part)
			if part != "" {
				out = append(out, part)
			}
		}
	}
	return out, nil
}

func readLimited(r io.Reader, max int64) ([]byte, error) {
	data, err := io.ReadAll(io.LimitReader(r, max+1))
	if err != nil {
		return nil, httpx.ErrValidation("could not read uploaded file: " + err.Error())
	}
	if int64(len(data)) > max {
		return nil, httpx.ErrPayloadTooLarge()
	}
	return data, nil
}
