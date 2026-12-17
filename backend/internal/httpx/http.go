package httpx

import (
	"encoding/json"
	"log/slog"
	"net/http"
	"strconv"
	"strings"

	"github.com/go-chi/chi/v5"
)

const maxJSONBody = 2 << 20 // 2 MB

// WriteJSON writes a JSON response with the given status.
func WriteJSON(w http.ResponseWriter, status int, payload any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.Header().Set("X-Content-Type-Options", "nosniff")
	w.WriteHeader(status)
	if payload == nil {
		return
	}
	if err := json.NewEncoder(w).Encode(payload); err != nil {
		slog.Error("write json failed", "error", err)
	}
}

// WriteError writes the standard error envelope.
func WriteError(w http.ResponseWriter, err error) {
	apiErr := AsAPIError(err)
	WriteJSON(w, apiErr.Status, ErrorBody{Error: apiErr})
}

// DecodeJSON decodes a JSON request body, rejecting trailing garbage.
func DecodeJSON(w http.ResponseWriter, r *http.Request, dst any) error {
	r.Body = http.MaxBytesReader(w, r.Body, maxJSONBody)
	dec := json.NewDecoder(r.Body)
	if err := dec.Decode(dst); err != nil {
		return ErrValidation("invalid JSON body: " + err.Error())
	}
	if dec.More() {
		return ErrValidation("invalid JSON body: unexpected trailing content")
	}
	return nil
}

// JobID parses the {job_id} URL parameter.
func JobID(r *http.Request) (int64, error) {
	raw := chi.URLParam(r, "job_id")
	if raw == "" {
		return 0, ErrValidation("job_id is required")
	}
	id, err := strconv.ParseInt(raw, 10, 64)
	if err != nil || id <= 0 {
		return 0, ErrValidation("job_id must be a positive integer")
	}
	return id, nil
}

// ApplicationID reads the {application_id} URL parameter.
func ApplicationID(r *http.Request) (string, error) {
	id := strings.TrimSpace(chi.URLParam(r, "application_id"))
	if id == "" {
		return "", ErrValidation("application_id is required")
	}
	if len(id) > 64 {
		return "", ErrValidation("application_id must be at most 64 characters")
	}
	return id, nil
}

// Pagination extracts limit/offset query parameters with sane bounds.
func Pagination(r *http.Request, defaultLimit, maxLimit int) (limit, offset int) {
	limit = defaultLimit
	if raw := r.URL.Query().Get("limit"); raw != "" {
		if n, err := strconv.Atoi(raw); err == nil && n > 0 {
			limit = n
		}
	}
	if limit > maxLimit {
		limit = maxLimit
	}
	if raw := r.URL.Query().Get("offset"); raw != "" {
		if n, err := strconv.Atoi(raw); err == nil && n >= 0 {
			offset = n
		}
	}
	return limit, offset
}

// BoolQuery parses a boolean query parameter.
func BoolQuery(r *http.Request, key string, fallback bool) bool {
	raw := strings.ToLower(strings.TrimSpace(r.URL.Query().Get(key)))
	switch raw {
	case "1", "true", "yes":
		return true
	case "0", "false", "no":
		return false
	default:
		return fallback
	}
}
