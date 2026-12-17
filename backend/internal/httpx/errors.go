package httpx

import (
	"errors"
	"fmt"
	"net/http"
)

// APIError is a typed error that maps directly to an HTTP response.
type APIError struct {
	Status  int      `json:"-"`
	Code    string   `json:"code"`
	Message string   `json:"message"`
	Details []string `json:"details,omitempty"`
}

func (e *APIError) Error() string {
	return fmt.Sprintf("%s: %s", e.Code, e.Message)
}

// WithDetails returns a copy carrying validation details.
func (e *APIError) WithDetails(details ...string) *APIError {
	cp := *e
	cp.Details = append(append([]string{}, e.Details...), details...)
	return &cp
}

// Constructors.

func ErrValidation(message string, details ...string) *APIError {
	return &APIError{Status: http.StatusBadRequest, Code: "VALIDATION_ERROR", Message: message, Details: details}
}

func ErrUnauthorized() *APIError {
	return &APIError{Status: http.StatusUnauthorized, Code: "UNAUTHORIZED", Message: "missing or invalid X-API-Key"}
}

func ErrNotFound(what string) *APIError {
	return &APIError{Status: http.StatusNotFound, Code: "NOT_FOUND", Message: what + " not found"}
}

func ErrJobClosed() *APIError {
	return &APIError{Status: http.StatusForbidden, Code: "JOB_CLOSED", Message: "job is closed and no longer accepts applications"}
}

func ErrDuplicate() *APIError {
	return &APIError{Status: http.StatusConflict, Code: "DUPLICATE_APPLICATION", Message: "this email has already applied to this job"}
}

func ErrConflict(message string) *APIError {
	return &APIError{Status: http.StatusConflict, Code: "CONFLICT", Message: message}
}

func ErrInternal(err error) *APIError {
	msg := "unexpected server error"
	if err != nil {
		msg = err.Error()
	}
	return &APIError{Status: http.StatusInternalServerError, Code: "INTERNAL", Message: msg}
}

func ErrUnavailable(message string) *APIError {
	return &APIError{Status: http.StatusServiceUnavailable, Code: "UNAVAILABLE", Message: message}
}

func ErrPayloadTooLarge() *APIError {
	return &APIError{Status: http.StatusRequestEntityTooLarge, Code: "PAYLOAD_TOO_LARGE", Message: "CV upload exceeds the 10 MB limit"}
}

func ErrUnsupportedMedia(ext string) *APIError {
	return &APIError{Status: http.StatusUnsupportedMediaType, Code: "UNSUPPORTED_MEDIA_TYPE",
		Message: "unsupported CV format " + ext + " (allowed: .pdf, .docx, .txt)"}
}

// AsAPIError normalises arbitrary errors into an APIError.
func AsAPIError(err error) *APIError {
	var apiErr *APIError
	if errors.As(err, &apiErr) {
		return apiErr
	}
	return ErrInternal(err)
}

// ErrorBody is the wire envelope for errors.
type ErrorBody struct {
	Error *APIError `json:"error"`
}
