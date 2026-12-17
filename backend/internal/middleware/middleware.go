package middleware

import (
	"log/slog"
	"net/http"
	"runtime/debug"
	"strings"
	"time"

	"github.com/google/uuid"

	"github.com/AbdelrahmanKhatab9/IOT_project/backend/internal/config"
	"github.com/AbdelrahmanKhatab9/IOT_project/backend/internal/httpx"
)

// RequestID adds an X-Request-ID header and request-scoped logger.
func RequestID(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		id := r.Header.Get("X-Request-ID")
		if id == "" {
			id = uuid.NewString()
		}
		w.Header().Set("X-Request-ID", id)
		next.ServeHTTP(w, r)
	})
}

// Logger logs one structured line per request (SSE excluded).
func Logger(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		start := time.Now()
		ww := &statusWriter{ResponseWriter: w, status: http.StatusOK}
		next.ServeHTTP(ww, r)
		if strings.Contains(r.Header.Get("Accept"), "text/event-stream") {
			return
		}
		slog.Info("http",
			"method", r.Method,
			"path", r.URL.Path,
			"status", ww.status,
			"duration_ms", time.Since(start).Milliseconds(),
		)
	})
}

// Recoverer converts panics into JSON 500 responses.
func Recoverer(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		defer func() {
			if rec := recover(); rec != nil {
				slog.Error("panic recovered", "panic", rec, "path", r.URL.Path, "stack", string(debug.Stack()))
				httpx.WriteError(w, httpx.ErrInternal(nil))
			}
		}()
		next.ServeHTTP(w, r)
	})
}

// CORS allows the configured frontend origins, including preflight.
func CORS(origins []string) func(http.Handler) http.Handler {
	allowed := make(map[string]bool, len(origins))
	for _, o := range origins {
		allowed[o] = true
	}
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			origin := r.Header.Get("Origin")
			if origin != "" && (allowed[origin] || allowed["*"]) {
				w.Header().Set("Access-Control-Allow-Origin", origin)
				w.Header().Set("Vary", "Origin")
				w.Header().Set("Access-Control-Allow-Credentials", "true")
			}
			w.Header().Set("Access-Control-Allow-Methods", "GET,POST,PATCH,PUT,DELETE,OPTIONS")
			w.Header().Set("Access-Control-Allow-Headers", "Content-Type,Authorization,X-API-Key,X-Request-ID,Last-Event-ID")
			w.Header().Set("Access-Control-Expose-Headers", "X-Request-ID")
			if r.Method == http.MethodOptions {
				w.WriteHeader(http.StatusNoContent)
				return
			}
			next.ServeHTTP(w, r)
		})
	}
}

// APIKey protects recruiter routes when auth is enabled.
// Candidate-facing routes stay public so the apply form and status page work.
func APIKey(cfg config.Config) func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			if !cfg.AuthEnabled || isPublic(r) {
				next.ServeHTTP(w, r)
				return
			}
			key := r.Header.Get("X-API-Key")
			if key == "" {
				key = strings.TrimPrefix(r.Header.Get("Authorization"), "Bearer ")
			}
			if key != cfg.APIKey {
				httpx.WriteError(w, httpx.ErrUnauthorized())
				return
			}
			next.ServeHTTP(w, r)
		})
	}
}

func isPublic(r *http.Request) bool {
	p := r.URL.Path
	if r.Method == http.MethodOptions {
		return true
	}
	if p == "/health" || p == "/api/v1/health" || p == "/" || p == "/version" {
		return true
	}
	if r.Method == http.MethodPost && p == "/api/v1/auth/login" {
		return true
	}
	if r.Method == http.MethodGet && strings.HasPrefix(p, "/api/v1/public/") {
		return true
	}
	if strings.HasPrefix(p, "/dashboard") || strings.HasPrefix(p, "/api/v1/dashboard") {
		return true
	}
	// Candidate routes.
	if r.Method == http.MethodGet && strings.HasPrefix(p, "/api/v1/applications/") {
		return true
	}
	// GET /api/v1/jobs/{id}/public
	if r.Method == http.MethodGet && strings.HasSuffix(p, "/public") {
		return true
	}
	// GET /api/v1/jobs/{id}/stream (SSE EventSource cannot send custom headers)
	if r.Method == http.MethodGet && strings.HasSuffix(p, "/stream") {
		return true
	}
	// POST /api/v1/jobs/{id}/applications (exact, not /batch and not subpaths)
	if r.Method == http.MethodPost {
		parts := strings.Split(strings.Trim(p, "/"), "/")
		// api v1 jobs {id} applications
		if len(parts) == 5 && parts[0] == "api" && parts[1] == "v1" && parts[2] == "jobs" && parts[4] == "applications" {
			return true
		}
	}
	return false
}

type statusWriter struct {
	http.ResponseWriter
	status int
	wrote  bool
}

func (w *statusWriter) WriteHeader(status int) {
	if !w.wrote {
		w.status = status
		w.wrote = true
	}
	w.ResponseWriter.WriteHeader(status)
}

func (w *statusWriter) Write(b []byte) (int, error) {
	if !w.wrote {
		w.wrote = true
	}
	return w.ResponseWriter.Write(b)
}

// Flush forwards to the underlying writer (needed for SSE).
func (w *statusWriter) Flush() {
	if f, ok := w.ResponseWriter.(http.Flusher); ok {
		f.Flush()
	}
}
