package zoomsdk

import (
	"bytes"
	"context"
	"encoding/json"
	"io"
	"net/http"
	"strings"
	"testing"
)

func TestWithLoggerReceivesResponseTraceID(t *testing.T) {
	var buf bytes.Buffer
	logger := NewLogger(&buf)
	client, err := NewClient(DefaultSettings(), "test-token", WithLogger(logger))
	if err != nil {
		t.Fatalf("new client: %v", err)
	}
	if client.logger != logger || client.tokenManager.logger != logger {
		t.Fatal("logger not applied to client and token manager")
	}
	client.httpClient.Transport = roundTripFunc(func(r *http.Request) (*http.Response, error) {
		return &http.Response{
			StatusCode: http.StatusNotFound,
			Header:     http.Header{"X-Zm-Trackingid": []string{"track-42"}},
			Body:       io.NopCloser(strings.NewReader(`{"code":1001,"message":"User does not exist"}`)),
		}, nil
	})
	if _, err := client.Request(context.Background(), "GET", "/users/{userId}", RequestOptions{PathParams: map[string]string{"userId": "me"}}); err == nil {
		t.Fatal("expected error for 404")
	}
	found := false
	for _, line := range strings.Split(strings.TrimSpace(buf.String()), "\n") {
		var record map[string]any
		if json.Unmarshal([]byte(line), &record) != nil {
			continue
		}
		if record["event"] == "response_received" && record["trace_id"] == "track-42" {
			found = true
		}
	}
	if !found {
		t.Fatalf("response_received with trace_id not logged:\n%s", buf.String())
	}
}

func TestNewClientDefaultLoggerIsSilent(t *testing.T) {
	for _, opts := range [][]ClientOption{nil, {WithLogger(nil)}, {nil}} {
		client, err := NewClient(DefaultSettings(), "test-token", opts...)
		if err != nil {
			t.Fatalf("new client: %v", err)
		}
		if client.logger.base.Writer() != io.Discard || client.tokenManager.logger.base.Writer() != io.Discard {
			t.Fatal("default logger should discard output")
		}
	}
}
