package zoomsdk

import (
	"encoding/json"
	"fmt"
	"net/http"
	"strings"
	"unicode"
	"unicode/utf8"
)

// ConfigError describes invalid configuration input.
type ConfigError struct {
	Field   string
	Message string
}

func (e *ConfigError) Error() string {
	if e.Field == "" {
		return e.Message
	}
	return fmt.Sprintf("%s: %s", e.Field, e.Message)
}

// ValidationError describes schema or payload validation failures.
type ValidationError struct {
	Message string
}

func (e *ValidationError) Error() string {
	return e.Message
}

// maxAPIErrorMessageBytes caps the Zoom error message kept on an APIError.
const maxAPIErrorMessageBytes = 512

// APIError describes a non-2xx response from the Zoom API. Callers can read
// its fields with errors.As. The raw response body is never retained.
type APIError struct {
	StatusCode int
	Code       int    // Zoom's "code"; 0 when absent or unparsable.
	Message    string // Zoom's "message"; control characters stripped, length-capped.
	RequestID  string // x-request-id response header.
	TrackingID string // x-zm-trackingid response header.
}

func (e *APIError) Error() string {
	text := fmt.Sprintf("request failed with status %d", e.StatusCode)
	if e.Code != 0 {
		text += fmt.Sprintf(" (zoom code %d)", e.Code)
	}
	if e.Message != "" {
		text += ": " + e.Message
	}
	return text
}

// newAPIError builds an APIError from a non-2xx response. Body read or parse
// failures are ignored so the status-level error is always returned.
func newAPIError(response *http.Response) *APIError {
	apiErr := &APIError{
		StatusCode: response.StatusCode,
		RequestID:  response.Header.Get("x-request-id"),
		TrackingID: response.Header.Get("x-zm-trackingid"),
	}
	if response.Body == nil {
		return apiErr
	}
	body, err := readBoundedResponseBody(response.Body)
	if err != nil || len(body) == 0 {
		return apiErr
	}
	var parsed struct {
		Code    json.RawMessage `json:"code"`
		Message json.RawMessage `json:"message"`
	}
	if json.Unmarshal(body, &parsed) != nil {
		return apiErr
	}
	var code int
	if json.Unmarshal(parsed.Code, &code) == nil {
		apiErr.Code = code
	}
	var message string
	if json.Unmarshal(parsed.Message, &message) == nil {
		apiErr.Message = sanitizeAPIErrorMessage(message)
	}
	return apiErr
}

func sanitizeAPIErrorMessage(message string) string {
	var builder strings.Builder
	for _, r := range message {
		if r == utf8.RuneError || unicode.IsControl(r) {
			continue
		}
		if builder.Len()+utf8.RuneLen(r) > maxAPIErrorMessageBytes {
			break
		}
		builder.WriteRune(r)
	}
	return builder.String()
}
