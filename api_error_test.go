package zoomsdk

import (
	"context"
	"errors"
	"io"
	"net/http"
	"strings"
	"testing"
)

func newAPIErrorTestClient(t *testing.T, status int, header http.Header, body string) *Client {
	t.Helper()
	settings := DefaultSettings()
	settings.BaseURL = "https://api.zoom.us/v2"
	httpClient := &http.Client{Transport: roundTripFunc(func(r *http.Request) (*http.Response, error) {
		return &http.Response{StatusCode: status, Header: header, Body: io.NopCloser(strings.NewReader(body))}, nil
	})}
	return &Client{
		settings:   settings,
		httpClient: httpClient,
		logger:     DefaultLogger(),
		schemaRegistry: &SchemaRegistry{
			operations: []SchemaOperation{{
				SchemaName:   "Phone",
				Method:       "PATCH",
				TemplatePath: "/phone/users/{userId}",
				PathRegex:    templatePathToRegex("/phone/users/{userId}"),
				Responses:    map[string]any{"204": map[string]any{}},
				Spec:         map[string]any{},
			}},
			validator: &SchemaValidator{tools: &OpenAPITools{}},
		},
		tokenManager: NewTokenManager(httpClient, settings, "test-token", DefaultLogger()),
	}
}

func requestAPIErrors(t *testing.T, client *Client) []*APIError {
	t.Helper()
	opts := RequestOptions{PathParams: map[string]string{"userId": "u1"}}
	_, err1 := client.Request(context.Background(), "PATCH", "/phone/users/{userId}", opts)
	_, err2 := client.RequestRawBody(context.Background(), "PATCH", "/phone/users/{userId}", opts)
	var out []*APIError
	for _, err := range []error{err1, err2} {
		var apiErr *APIError
		if !errors.As(err, &apiErr) {
			t.Fatalf("expected *APIError, got %T %v", err, err)
		}
		if !strings.HasPrefix(err.Error(), "request failed with status ") {
			t.Fatalf("error text lost compatible prefix: %q", err.Error())
		}
		out = append(out, apiErr)
	}
	return out
}

func TestAPIErrorCarriesZoomCodeAndMessage(t *testing.T) {
	header := http.Header{"Content-Type": []string{"application/json"}, "X-Zm-Trackingid": []string{"track-1"}, "X-Request-Id": []string{"req-1"}}
	client := newAPIErrorTestClient(t, http.StatusBadRequest, header, `{"code":300,"message":"Extension number already\nexists."}`)
	for _, apiErr := range requestAPIErrors(t, client) {
		if apiErr.StatusCode != 400 || apiErr.Code != 300 || apiErr.Message != "Extension number alreadyexists." || apiErr.TrackingID != "track-1" || apiErr.RequestID != "req-1" {
			t.Fatalf("unexpected APIError: %+v", apiErr)
		}
		if apiErr.Error() != "request failed with status 400 (zoom code 300): Extension number alreadyexists." {
			t.Fatalf("unexpected Error(): %q", apiErr.Error())
		}
	}
}

func TestAPIErrorToleratesNonJSONAndEmptyBodies(t *testing.T) {
	for _, body := range []string{"", "<html>bad gateway</html>", `{"code":"abc","message":42}`, `[1,2]`} {
		client := newAPIErrorTestClient(t, http.StatusBadRequest, http.Header{}, body)
		for _, apiErr := range requestAPIErrors(t, client) {
			if apiErr.StatusCode != 400 || apiErr.Code != 0 || apiErr.Message != "" {
				t.Fatalf("body %q: unexpected APIError: %+v", body, apiErr)
			}
			if apiErr.Error() != "request failed with status 400" {
				t.Fatalf("body %q: unexpected Error(): %q", body, apiErr.Error())
			}
		}
	}
}

func TestAPIErrorTruncatesOversizedMessage(t *testing.T) {
	long := strings.Repeat("é", maxAPIErrorMessageBytes)
	client := newAPIErrorTestClient(t, http.StatusBadRequest, http.Header{}, `{"code":1,"message":"`+long+`"}`)
	for _, apiErr := range requestAPIErrors(t, client) {
		if len(apiErr.Message) == 0 || len(apiErr.Message) > maxAPIErrorMessageBytes || !strings.HasPrefix(long, apiErr.Message) {
			t.Fatalf("message not truncated on a rune boundary: %d bytes", len(apiErr.Message))
		}
	}
}
